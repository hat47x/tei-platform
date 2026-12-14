package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestCollectionSaveHelpListsItsOwnFlags fixes the same contract as the
// shared-dispatch fallback (#6612) for the one command that answers -h from its
// own FlagSet: `tei collection-save -h` must name every flag it reads, so a
// caller sees the command is usable even though it has no shared-map entry.
func TestCollectionSaveHelpListsItsOwnFlags(t *testing.T) {
	var out bytes.Buffer
	code, err := runCollectionSaveCommand([]string{"-h"}, &out)
	if err != nil || code != 0 {
		t.Fatalf("collection-save -h: code=%d err=%v", code, err)
	}
	text := out.String()
	if !strings.Contains(text, "usage: tei collection-save") {
		t.Fatalf("help omits the usage line:\n%s", text)
	}
	for _, flag := range []string{"-workspace", "-application", "-operation", "-record", "-receipts"} {
		if !strings.Contains(text, flag) {
			t.Fatalf("help for collection-save omits %s:\n%s", flag, text)
		}
	}
}
