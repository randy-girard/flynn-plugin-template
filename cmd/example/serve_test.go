package main

import (
	"testing"

	"github.com/randy-girard/flynn/pkg/pluginkit/pluginhttp/pluginhttptest"
)

// A stop of the job ended the requests that it ran in the middle (PLAT-33).
func TestMainEndsOnSIGTERM(t *testing.T) {
	pluginhttptest.MainEnds(t, main)
}
