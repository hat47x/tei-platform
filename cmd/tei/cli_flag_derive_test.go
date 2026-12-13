package main

import (
	"reflect"
	"sort"
	"testing"
)

// TestHandWrittenFlagAllowlistMatchesTheDeclaredFlags is the C5 direction
// check: for commands that parse the shared FlagSet, the hand-written allowlist
// must be exactly the flag set `tei commands` publishes (required + optional).
// A difference would mean the declaration and the parser disagree about what a
// command accepts.
//
// Commands that parse their own FlagSet are excluded: they have no allowlist
// entry because the shared allowlist is not their grammar (selfParsedFlagNames
// names them). C5's remaining work is to declare their grammar in the same
// record and derive the parser from it.
func TestHandWrittenFlagAllowlistMatchesTheDeclaredFlags(t *testing.T) {
	records := map[string]cliCommandRecord{}
	for _, record := range commandCatalog().Commands {
		records[record.Name] = record
	}
	ownParser := func(command string) bool {
		_, ok := selfParsedFlagNames[command]
		return ok
	}
	var compared int
	for command, allowed := range selectedReadOnlyFlagAllowlist {
		record, ok := records[command]
		if !ok {
			t.Errorf("%s has an allowlist but no discovery record", command)
			continue
		}
		declared := append([]string(nil), record.RequiredFlags...)
		declared = append(declared, record.OptionalFlags...)
		sort.Strings(allowed)
		sort.Strings(declared)
		if !reflect.DeepEqual(allowed, declared) {
			t.Errorf("%s allowlist=%v declared=%v", command, allowed, declared)
		}
		compared++
	}
	if compared == 0 {
		t.Fatal("no shared-parser command was compared; the check would be vacuous")
	}
	for command, record := range records {
		if _, ok := selectedReadOnlyFlagAllowlist[command]; ok {
			continue
		}
		if ownParser(command) {
			continue
		}
		if len(record.RequiredFlags) == 0 && len(record.OptionalFlags) == 0 {
			continue
		}
		t.Errorf("%s is advertised with flags %v/%v but has no allowlist and does not parse its own FlagSet",
			command, record.RequiredFlags, record.OptionalFlags)
	}
}
