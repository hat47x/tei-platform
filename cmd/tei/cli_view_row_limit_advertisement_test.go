package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// TestViewAdvertisesRowLimit pins `-row-limit`, the browse-read cap published
// in the CLI JSON output contract for `-environment` with a browse `-pattern`.
// The command accepted the flag and validated it, but the read-only
// advertisement and `-h` did not list it because the view allowlist was not
// updated when the flag was added (#7055).
func TestViewAdvertisesRowLimit(t *testing.T) {
	record, ok := discoveryRecord("view")
	if !ok {
		t.Fatal("view is not advertised")
	}
	found := false
	for _, name := range record.OptionalFlags {
		if name == "row-limit" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("view optionalFlags does not name row-limit: %v", record.OptionalFlags)
	}

	var help bytes.Buffer
	if code, err := runViewCommand([]string{"-h"}, &help); err != nil || code != 0 {
		t.Fatalf("view -h: code=%d err=%v", code, err)
	}
	if !strings.Contains(help.String(), "\n  -row-limit") {
		t.Fatalf("view -h does not list -row-limit: %q", help.String())
	}

	// A non-default cap outside an environment browse is refused before any
	// read, with the command's normal failure envelope.
	root := filepath.Join("..", "..", "reference", "workspace")
	var out bytes.Buffer
	if code, err := runViewCommand([]string{"-workspace", root, "-application", "order_entry", "-row-limit", "5"}, &out); err != nil || code != 2 {
		t.Fatalf("view -row-limit outside a browse: code=%d err=%v out=%q", code, err, out.String())
	}
	if !strings.Contains(out.String(), "INVALID_ARGUMENT") ||
		!strings.Contains(out.String(), "applies only to -environment with a browse -pattern") {
		t.Fatalf("view -row-limit outside a browse lost its refusal: %q", out.String())
	}
}
