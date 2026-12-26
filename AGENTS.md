# Agent notes

This is a Flynn **plugin** repo (`flynn-plugin.json`). Copy it for `kind: app` or `kind: resource-provider` plugins. Go 1.24, `GOFLAGS=-mod=mod`. Images are Linux/amd64 squashfs layered on Flynn’s published ubuntu-noble (GitHub `images.json.gz`). `plugin-build` caches the `img/packages.sh` layer and Go’s compile cache under `.plugin-build-cache/` so a Go-only rebuild does not reinstall apt packages. If you add `web/package.json`, `script/lib/embed-web.sh` skips npm when the UI sources are unchanged, and re-runs `npm ci --include=optional` when the OS/arch or rollup native binding does not match this machine.

## Tests are required

Do not land behavior without tests in the **same change**.

- New or changed Go logic: `*_test.go` next to the code (`go test ./...`).
- `cmd/plugin-build` (manifest, Flynn base selection, layer verify): unit tests in `cmd/plugin-build/*_test.go`.
- Install hooks and scripts: if they grow real logic, add a test or a grep-guard so the path cannot silently disappear.
- Run `./script/run-unit-tests` (native on Linux; Docker on macOS). `gofmt -s` must be clean. Unit tests write HTML coverage under `coverage/` (gitignored).

Skip tests only when the change cannot regress (typo in comments, LICENSE). Say so in the commit body.

## Keep docs in sync

Do not land behavior without docs in the **same change**.

- `README.md`: install/update/uninstall commands, usage, the commands table, injected env vars, ports/TLS, layout, and the release flow must match `flynn-plugin.json` and the code. Commands use the canonical `noun:verb` form; the space form is only an alias.
- `AGENTS.md`: update when the test layout, plugin contract, or agent-facing workflow changes.
- `flynn-plugin.json` is documentation too: `cli.doc`, `cli.usage`, `setup` prompts, `dashboard` (addon UI contract), and `resource_missing` text are what users see. Keep them accurate and in `noun:verb` form.
- `internal/dashui` is the copy-paste SSO/HTML/metrics kit. New plugins copy that directory; do not import this template module. SSO verification and the write check live in `github.com/randy-girard/flynn/pkg/pluginui`; set `dashui.PluginName` to the manifest name. The stylesheet and the buttons of the pages come from the same package (`pluginui.Style`, `AddLink`, `SubmitButton`, `Toolbar`, `Button`). Do not add CSS or a `<button>` without a class to this repo. Check a page with buttons with `pluginuitest.CheckButtons` in a test.
- The Flynn repo mirrors this plugin in `docs/content/plugins.md` (and `docs/content/databases/<engine>.md` for resource providers). When behavior visible to Flynn users changes, make the matching change in `randy-girard/flynn` (sibling `../flynn` checkout) or note it in the commit body / PR.

Skip docs only when the change cannot be seen by a user or operator (internal refactor, test-only). Say so in the commit body. See `.cursor/rules/docs-sync.mdc`.

## Semantic git commits

Use [Conventional Commits](https://www.conventionalcommits.org/):

```text
<type>(optional-scope): <imperative summary>
```

Types: `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `ci`, `build`, `chore`.

- **Always commit logically**: one concern per commit. Do not dump an entire session or mixed features into one catch-all commit.
- Do not mix a feature with an unrelated cleanup, rename, or formatting pass.
- Subject is why it matters, not a file list. No trailing period required; keep it to one line.
- Put tests in the same commit as the behavior they cover (`feat`/`fix` with tests), not a later `test:` dump unless the commit is tests-only.
- Stage whole files by path. Do not use `git add -p` or `git add -i`. If one file mixes concerns, still commit the other files separately.
- Do not commit `dist/`, `.plugin-build-cache/`, or `script/docker/dev/.image-built`.

Examples:

```text
feat: overlay plugin packages on Flynn ubuntu-noble
fix: verify Flynn layers by sha512_256, not build-input id
perf: reuse cached packages layer on Go-only plugin-build
test: skip busybox blobstore when picking ubuntu-noble
docs: document FLYNN_VERSION pinning for plugin-build
ci: pass GITHUB_TOKEN when resolving the Flynn release
```

Commit when asked. Push only when asked.

## Plugin contract

- Do not rebuild Ubuntu from a cloud image; `plugin-build` must pull Flynn’s ubuntu-noble layer.
- Pin Flynn with `build.base.version` / `-flynn-version` for published releases; `latest` is for local builds.
- Import Flynn APIs as `github.com/randy-girard/flynn/...`. `go.mod` must `require github.com/randy-girard/flynn`. Do not vendor Flynn and do not `replace` it with a sibling `../flynn`.
- Do not put datastore packages in a shared Flynn base. This template’s image is the example app only.
- `flynn-host plugin:install` is operator-only; the user `flynn` CLI does not install plugins.

## Environment

Cluster, test, and CI steps are the `flynn-environment` skill in the sibling Flynn checkout: `../flynn/.cursor/skills/flynn-environment/SKILL.md`. Read it before booting VMs, running e2e, or pushing. This file stays the repo-specific contract.

## Tests come first

A behavior change or bug fix starts with a test that fails for the missing behavior. Run that test, then change the code until it and the rest of the unit tests pass.
