package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// TestViewAdvertisesPostgresStore pins the flag the generic PostgreSQL save
// path added to `tei view -execute -postgres-store`. The flag was accepted by
// the command and tested against a real database, but the read-only
// advertisement and `-h` still listed only its sibling -reference-store, so a
// caller that reads `tei commands` could not discover it (#6612 C, #6958).
func TestViewAdvertisesPostgresStore(t *testing.T) {
	record, ok := discoveryRecord("view")
	if !ok {
		t.Fatal("view is not advertised")
	}
	found := false
	for _, name := range record.OptionalFlags {
		if name == "postgres-store" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("view optionalFlags does not name postgres-store: %v", record.OptionalFlags)
	}

	var help bytes.Buffer
	if code, err := runViewCommand([]string{"-h"}, &help); err != nil || code != 0 {
		t.Fatalf("view -h: code=%d err=%v", code, err)
	}
	if !strings.Contains(help.String(), "\n  -postgres-store") {
		t.Fatalf("view -h does not list -postgres-store: %q", help.String())
	}

	// The flag is only meaningful with -execute; naming it alone must fail with
	// the same envelope the command uses for every argument problem. The
	// application-only projection returns before the execution flags are
	// examined, so the refusal is asked for through a pattern mode.
	root := filepath.Join("..", "..", "reference", "workspace")
	var out bytes.Buffer
	if code, err := runViewCommand([]string{"-workspace", root, "-application", "order_entry", "-pattern", "order_entry.order_lines", "-postgres-store"}, &out); err != nil || code != 2 {
		t.Fatalf("view -postgres-store without -execute: code=%d err=%v out=%q", code, err, out.String())
	}
	if !strings.Contains(out.String(), "INVALID_ARGUMENT") || !strings.Contains(out.String(), "postgres-store") {
		t.Fatalf("view -postgres-store without -execute lost its refusal: %q", out.String())
	}
}
