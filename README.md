# Flynn plugin template

[![coverage](.github/badges/coverage.svg)](https://github.com/randy-girard/flynn-plugin-template/actions/workflows/ci.yml)

Skeleton repository for a Flynn plugin. Copy this layout for a new first-party
cluster app: a resource provider (Redis, MariaDB, MongoDB, Kafka, ClickHouse)
or something that is not a database, such as a dashboard.

A plugin is a **git repo** with `flynn-plugin.json` at the root — not a user
`git push` app. `flynn-host plugin:install` (cluster operator, not the user
`flynn` CLI) reads that manifest, pulls a **prebuilt Flynn Artifact** from GitHub
Releases, runs an optional **install hook** against the cluster, and deploys a
system app. Resource-provider plugins also register a provider; `app` plugins
do not.

## Plugin kinds

| `kind` | Use for | On install |
|--------|---------|------------|
| `app` | Dashboard, UI, other first-party cluster software | Deploy the system app. No `add-provider`. |
| `resource-provider` | Redis, MariaDB, and other datastores | Deploy the system app and register `provider`. |
| `scheduler` | Cron/interval job runner (`flynn-plugin-scheduler`) | Deploy the system app; its `cli` is published on the user `flynn` CLI like a resource provider. |

This template is an `app` (a small HTTP service). Database plugins add
`provider`, set `flynn-datastore` on the app, and usually omit install hooks.

## Layout

```text
flynn-plugin.json     Install contract (name, kind, app spec, optional provider/cli/hooks/dashboard)
img/packages.sh       apt packages over Flynn's ubuntu-noble layer
cmd/<name>/           Plugin process
internal/dashui/      Copy-paste kit: SSO, HTML chrome, card JSON, metric events
compose.yaml          Local mock dashboard UI (`docker compose up`)
mock/                 Air image for local dashboard-dev
cmd/plugin-build/     Writes dist/image.json + squashfs layers Flynn pulls
script/plugin-build   Wrapper: CGO_ENABLED=0 go run ./cmd/plugin-build
script/install.sh     Optional hook: cluster setup before the app is deployed
script/uninstall.sh   Optional hook: cluster cleanup before the app is deleted
.github/workflows/    CI (unit tests) and manual Build and Release
```

## Dashboard addon pages

The cluster dashboard hosts plugin UIs (Heroku add-on style). Declare a
`dashboard` block in `flynn-plugin.json`. Install stamps it on the plugin app;
the dashboard discovers pages from that meta, not a compiled-in list.

```json
"dashboard": {
  "base_url": "http://example-plugin.discoverd/dashboard",
  "surfaces": ["app.resources"],
  "card": {"title": "Example", "description": "Template plugin UI"},
  "routes": [
    {"path": "/", "title": "Overview"},
    {"path": "/metrics", "title": "Metrics"}
  ]
}
```

Copy `internal/dashui` into the new plugin. Serve HTML under `base_url`. The
dashboard reverse-proxies those pages at `/apps/:id/resources/<plugin>/…` and
sends a short-lived ES256 SSO JWT. List `DASHBOARD_SSO_JWKS_URL` in `inject_env`.
Install copies `http://dashboard.discoverd/.well-known/jwks.json` from the
dashboard app. Verification (`github.com/randy-girard/flynn/pkg/pluginui`)
fails closed: a missing URL, a JWKS fetch error, a bad signature, a missing or
wrong `kid`, `iss`, `aud` or `exp`, or a `plugin` claim other than this plugin
rejects the request. Set `dashui.PluginName` to the manifest `name` (a test
checks it). Write routes must check `pluginui.CanWrite(sess.Permissions)`,
which denies a session with no permissions.
`DASHBOARD_SSO_OPTIONAL=1` is only for local tests. Never send `CONTROLLER_KEY`
to the browser.

The look of the pages comes from the same package. `dashui.WriteHTML` puts
`pluginui.Style()` in the page, so do not add CSS. The dashboard shows a page with
its own styles, and a `<button>` without a class has none there. Use the helpers:

```go
pluginui.Toolbar(`<h2>Keys</h2>`, pluginui.AddLink("Add key", "keys/new")) // the head of a section
pluginui.SubmitButton("Save key", "key-form")                             // the foot of a side panel
```

What adds something, and what sends a side panel, is `btn btn-primary btn-sm`. In a
test, `pluginuitest.CheckButtons(t, page, "Add key")` checks a rendered page.

API calls the controller proxies to a plugin arrive with the controller key
whoever the user is. Read the caller from the signed `X-Flynn-Caller` header
with `plugincaller.FromRequest(r, controllerKey)`
(`github.com/randy-girard/flynn/pkg/plugincaller`): it gives the admin flag,
user id, personal account, and app grants (`Can`, `AppIDs`). Refuse a header
that does not verify, and treat a non-admin call with no header as having no
access to account-scoped data. See Flynn's
[plugin docs](https://github.com/randy-girard/flynn/blob/main/docs/content/plugins.md#caller-identity-on-controller-proxied-calls).

`GET /card` returns `{status, attached, summary, env_count, details}` for the
Resources tile. Datastore plugins POST per-app samples to
`http://dashboard.discoverd/webhooks/plugin-metrics`:

```json
{"app_id":"demo","resource_id":"res-1","plugin":"example","timestamp":"2026-09-20T21:00:00Z","series":{"connections":1}}
```

Document series names here so alerts can hook them. `DASHBOARD_SSO_OPTIONAL=1`
accepts `X-Flynn-Dashboard-App` for local tests and must not be set on a cluster.

## Local UI

No Flynn cluster is required. Docker Compose serves the example plugin dashboard pages
with in-memory mock data (Air rebuilds when you edit Go):

```text
docker compose up --build
```

Open http://localhost:8097/dashboard/?app_id=demo

`compose.yaml` and `mock/` are development-only and are not copied into the
plugin image. Do not set `DASHBOARD_DEV` on a real cluster.


## Install hooks

If the plugin needs cluster work **before** its app starts (create a route,
seed controller data, wait on postgres, register OAuth), set:

```json
"hooks": {
  "install": "script/install.sh",
  "upgrade": "script/upgrade.sh",
  "uninstall": "script/uninstall.sh"
}
```

`flynn-host plugin:install` runs `hooks.install` on a cluster node with
cluster-admin credentials (`CONTROLLER_KEY`, `CLUSTER_DOMAIN`,
`FLYNN_PLUGIN_NAME`, `FLYNN_PLUGIN_KIND`, `FLYNN_PLUGIN_ROOT`). Working
directory is the plugin checkout. A non-zero exit aborts install.

Hooks are optional. Redis does not need one; a dashboard often does. Scripts
must be idempotent: `plugin:update` runs `hooks.upgrade` if set, otherwise
`hooks.install` again.

`flynn-host plugin:uninstall` runs `hooks.uninstall` (if set) before deleting
the plugin app. A non-zero exit aborts uninstall. Resource-provider plugins
with leftover provisioned resources refuse unless `--force`.

## What Flynn pulls

`script/plugin-build` produces Flynn's Artifact format (`type: flynn`):

| File | Role |
|------|------|
| `dist/image.json` | Controller Artifact: `manifest`, `hashes` (`sha512_256`), `layer_url_template` |
| `dist/<manifest-id>.json` | ImageManifest bytes that `artifact.uri` points at |
| `dist/layers/<layer-id>.squashfs` | Flynn ubuntu-noble (local overlay only) plus plugin packages and binaries |
| `dist/flynn-plugin.json` | Manifest with `artifacts.image` set to the Artifact URL |

The GitHub Release publishes the **plugin packages and binaries** squashfs files next to `image.json`.
Flynn ubuntu-noble stays on the Flynn GitHub Release (same layer id); hosts
fetch it from artifact meta `flynn.plugin.base`. Re-uploading that OS layer from
every plugin (~200MiB × N jobs) 502s `uploads.github.com`.

```text
https://github.com/<owner>/<plugin-repo>/releases/download/<tag>/{layer-id}.squashfs
https://github.com/<owner>/flynn/releases/download/<flynn-tag>/{ubuntu-noble-id}.squashfs
```

`{id}` is the layer ID (sha512_256 of the squashfs file).

When `-github-repo` / `GITHUB_REPOSITORY` and a release `-version` (git tag) are
set, those HTTPS URLs are written into `image.json`. Local builds use `file://`
paths under `dist/`.

## Build locally

Image builds are Linux/amd64. `plugin-build` pulls Flynn's **ubuntu-noble** squashfs
from a Flynn GitHub Release (`images.json.gz`). Named `ubuntu-noble` is often
omitted from that file; plugin-build then takes layer 0 of `postgres` /
`gitreceive` / similar (not `blobstore`, which is busybox after image-slim).
It squashfs **two plugin layers**: `img/packages.sh` (cached under
`.plugin-build-cache/` while those scripts and the Flynn OS layer stay the same)
and gobuild/copy. A Go-only rebuild skips apt. Set
`PLUGIN_BUILD_NO_PACKAGES_CACHE=1` to force a packages rebuild. `GOCACHE` is
also kept in `.plugin-build-cache/go-build`. If you add a `web/` SPA, `script/lib/embed-web.sh`
skips `npm ci` / `npm run build` when sources are unchanged, and re-runs `npm ci --include=optional` when the OS/arch or rollup native binding does not match this machine.

Default Flynn source is `randy-girard/flynn` **latest published** tag. Pin a
release for reproducible plugin images:

```bash
./script/plugin-build -flynn-version v20260911.0
# or in flynn-plugin.json build.base.version, or FLYNN_VERSION=
```

On **Linux**, `./script/plugin-build` runs that natively (`squashfs-tools` + sudo + overlayfs).

On **macOS**, the same commands use Docker Desktop (linux/amd64, privileged),
the same split as Flynn `script/run-unit-tests`. That is only a Linux userland
for overlay/squashfs and `go test` — not Flynn’s ZFS/Vagrant cluster path.

```bash
./script/run-unit-tests
./script/plugin-build
./script/plugin-build -skip-image
make test-unit
make plugin-build
```

Unit tests write HTML coverage under `coverage/` (gitignored): open `coverage/index.html`. Set `PLUGIN_SKIP_COVERAGE=1` to skip the report.

`PLUGIN_BUILD_DOCKER=0` forces native (fails on macOS without Linux deps).
`PLUGIN_BUILD_DOCKER=1` forces Docker even on Linux.

## GitHub Actions

- **CI** (`ci.yml`): `gofmt`, release-note checks, and `go test` on push/PR (same split as Flynn unit tests).
- **Build and Release** (`release.yml`): **manual only** (`workflow_dispatch`). Enter a version
  like `v20260914.0.0` (`vYYYYMMDD.N.P`). Leave empty to pick the next tag; plugin-only rebuilds increment the last number while Flynn stays `vYYYYMMDD.N`. Default is a published GitHub Release (not draft, not
  prerelease). Notes group conventional commits the same way Flynn does, with a
  Full Changelog compare link and install commands. The workflow builds squashfs
  layers, then creates the GitHub Release with `image.json`, `<manifest-id>.json`,
  hook scripts, and the plugin **delta** squashfs (not Flynn ubuntu-noble).

`flynn-host plugin:install` pulls `artifacts.image` from the release (stable
name `image.json`). Production plugins publish those layers.

## flynn-plugin.json

`flynn-plugin.json` is the install contract. Controller apps use `app.name`
`<plugin>-plugin` so `flynn-host ps` prints `example-plugin` (via
`flynn-controller.app_name`), not `example`. The web process discoverd service
matches that name (`example-plugin.discoverd`, HTTP `/ping`). Resource-provider
plugins keep `provider.name` as the resource type (`mongodb`) so
`flynn addons:create mongodb` still works.

See the example in this repo (`kind: app`). Resource-provider plugins also set:

- `provider.name` / `provider.url` — controller `add-provider` (discoverd URL)
- `image_env` — e.g. `{ "REDIS_IMAGE_ID": "self" }` so child jobs use this image

Common fields:

- `kind` — `app`, `resource-provider`, or `scheduler`
- `app` — system app spec. `app.name` is `<plugin>-plugin` (`example-plugin`) so
  `flynn-host ps` shows the controller app with that suffix. The top-level
  `name` stays the install alias (`example`).
- `inject_env` — cluster secrets the installer copies in (`CONTROLLER_KEY`, …)
- `cli` — optional user `flynn` command. After install the laptop fetches this
  from the cluster (`command`, `usage`, `doc`, `actions`). The CLI does not
  compile plugin handlers; runnable plugins set `doc` (docopt) and `actions`
  (cluster jobs using the plugin/resource image). See Flynn `docs/content/plugins.md`.
  This template declares `cli.subcommands: ["ping"]` as a placeholder: there is
  no `doc`/`actions` spec, so `flynn example` does not appear on `flynn help`
  until you add those fields (or omit `cli` entirely for an HTTP system app).
- `setup` — optional TTY prompts (`env`, `prompt`, `default`, `secret`, `optional`, `generate`, `choices`, `when`)
- `resources` — existing providers to attach on first install (for example `postgres`)
- `routes` — HTTP/TCP routes (`${CLUSTER_DOMAIN}` expanded; `auto_tls` for ACME)
- `webhooks` — `flynn-host` webhooks (`url`, `headers`, `secret_env`) registered on install
- `aliases` / `github_repo` — extra install names and the `owner/repo` used for GitHub installs
- `wait` — URL the installer polls before `hooks.ready`
- `hooks.install` / `hooks.upgrade` / `hooks.uninstall` / `hooks.ready` — optional scripts
- `build.entrypoint` — Flynn ImageManifest args
- `build.base` — Flynn GitHub repo/tag/`images.json` key for ubuntu-noble (`version: latest` or a pin like `v20260911.0`)
- `build.packages` — chroot apt overlay on that base (own squashfs layer; reused when `img/` is unchanged)
- `build.go` / `build.copy` — binaries and scripts in a second plugin layer
- `artifacts.image` — filled by `plugin-build` / the release workflow

Flynn APIs are declared in `go.mod` as `require github.com/randy-girard/flynn`.
Builds use `-mod=mod` (no `vendor/` directory). Do not pin a sibling `../flynn` replace.

## Install

```text
sudo flynn-host plugin:install example
sudo flynn-host plugin:install /path/to/this-repo
sudo flynn-host plugin:install https://github.com/OWNER/flynn-plugin-example.git --ref v20260914.0.0
sudo flynn-host plugin:update example --ref v20260914.0.0
sudo flynn-host plugin:uninstall example
```

The user `flynn` CLI never installs plugins. After install it shows commands
listed in that cluster's CLI catalog when `cli.doc` and `cli.actions` are set
(`cli` is optional; an `app` plugin may have none). Each action sets `scope`:
`app` (honours global `-a` / `-r` / `-c`), `account` (on `flynn`, rejects `-a` /
`-r`), or `cluster` (on `flynn-host` under the same command name). Global `-a` /
`-r` / `-c` are consumed by flynn before the plugin command is parsed; do not
put them in `cli.doc`.
