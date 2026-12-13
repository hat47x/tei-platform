package main

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestEmptyStringGuardsAreDeclaredFlags checks the C5 migration of the runtime
// empty-string guard: every guarded flag belongs to the command's declared
// accepted flags, and the derived map still guards the flags a caller relies on
// (a closed value set, an exact selector, a fingerprint).
func TestEmptyStringGuardsAreDeclaredFlags(t *testing.T) {
	records := map[string]cliCommandRecord{}
	for _, record := range commandCatalog().Commands {
		records[record.Name] = record
	}
	guarded := 0
	for _, declaration := range declaredCommandDecls() {
		for _, guard := range declaration.EmptyStringGuards {
			flag := strings.TrimPrefix(guard, "-")
			record, ok := records[declaration.Name]
			if !ok {
				t.Errorf("%s declares an empty-string guard but is not advertised", declaration.Name)
				continue
			}
			if !sliceContainsString(record.RequiredFlags, flag) && !sliceContainsString(record.OptionalFlags, flag) {
				t.Errorf("%s guards -%s as non-empty but does not accept it", declaration.Name, flag)
			}
			if !emptyStringGuardedFlags[declaration.Name][flag] {
				t.Errorf("%s -%s is declared guarded but the derived map does not guard it", declaration.Name, flag)
			}
			guarded++
		}
	}
	if guarded == 0 {
		t.Fatal("no empty-string guards were compared; the check would be vacuous")
	}
	for command, want := range map[string][]string{
		"trace":                {"mode", "direction", "expected-fingerprint", "scope", "subject-kind", "subject-id"},
		"inspect":              {"subject-kind", "subject-id", "expected-fingerprint"},
		"graph":                {"figure", "graph-op", "direction", "subject-kind", "subject-id"},
		"model catalog":        {"namespace"},
		"model locate":         {"workspace", "subject-kind", "subject-id", "expected-fingerprint"},
		"model document-draft": {"workspace", "subject-kind", "subject-id", "relation-id", "document-kind", "application"},
		"validate":             {},
	} {
		for _, flag := range want {
			if !emptyStringGuardedFlags[command][flag] {
				t.Errorf("%s no longer guards -%s", command, flag)
			}
		}
	}
}

// TestSelectedFlagsComeFromDeclarations is the C5 direction check: the runtime
// allowlist is derived from each declaration's AcceptedFlags, and for commands
// that parse the shared FlagSet it must be exactly the flag set `tei commands`
// publishes (required + optional). A difference would mean the declaration and
// the published record disagree about what a command accepts.
//
// Commands that parse their own FlagSet are excluded: they have no allowlist
// entry because the shared allowlist is not their grammar (selfParsedFlagNames
// names them). C5's remaining work is to declare their grammar in the same
// record and derive the parser from it.
func TestSelectedFlagsComeFromDeclarations(t *testing.T) {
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
