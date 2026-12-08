package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
)

// TestMigrationApplyHelpListsItsWholeGrammar pins #7802's flags against `-h`.
// When the command gained the declared-migration path, its help still answered
// from sharedFlagNamesForDispatch, which was written before -workspace and
// -version existed; the listing named five of the seven flags the command
// accepts. The fallback now derives the listing from migrationApplyFlagSet, so
// a flag added to the grammar cannot be missing from -h.
func TestMigrationApplyHelpListsItsWholeGrammar(t *testing.T) {
	var args migrationApplyArgs
	accepted := map[string]bool{}
	migrationApplyFlagSet(&args).VisitAll(func(f *flag.Flag) { accepted[f.Name] = true })
	if len(accepted) == 0 {
		t.Fatal("migrationApplyFlagSet accepted no flags; the shape changed")
	}

	var out bytes.Buffer
	code, err := runMigrationApplyCommand([]string{"-h"}, &out)
	if err != nil || code != 0 {
		t.Fatalf("migration-apply -h: code=%d err=%v", code, err)
	}
	text := out.String()
	if !strings.Contains(text, "usage: tei migration-apply [options]") {
		t.Fatalf("help lost its usage line: %q", text)
	}
	for name := range accepted {
		if !strings.Contains(text, "\n  -"+name) {
			t.Errorf("-h does not name the accepted flag -%s: %q", name, text)
		}
	}
	if strings.Contains(text, "the flags below are the ones its dispatch reads") {
		t.Fatalf("help still answers from the shared fallback map: %q", text)
	}
	// The two flags #7802 added are the ones the fallback used to omit; name
	// them explicitly so a refactor that drops the branch is visible even if
	// the FlagSet also changes.
	for _, name := range []string{"-workspace", "-version"} {
		if !strings.Contains(text, "\n  "+name) {
			t.Errorf("-h does not name %s: %q", name, text)
		}
	}
}
