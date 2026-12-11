package main

import (
	"testing"

	"tei/internal/workspace"
)

// loadProbe loads a probe workspace for the resolver tests.
func loadProbe(t *testing.T, root string) workspace.Result {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the probe workspace: %v", err)
	}
	return loaded
}
