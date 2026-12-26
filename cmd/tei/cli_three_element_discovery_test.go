package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// The per-subcommand grammar is advertised from a table, and a table can drift
// from the code that parses the arguments. These expectations compare the two:
// the accepted set comes from the subcommand's own FlagSet, printed by its own
// help, and the required set comes from the refusal the subcommand produces
// when a required flag is omitted. Neither side is restated by hand.
//
// A subcommand that gains a flag and not a table row fails here, and so does a
// table row naming a flag the subcommand does not read (#6113).

// helpFlagNames reads the flag names a subcommand prints in its own help. The
// listing is produced by writeFlagHelp from the same FlagSet that parses the
// arguments, so it is the accepted set and not a second advertisement.
func subcommandHelpFlagNames(t *testing.T, subcommand string) []string {
	t.Helper()
	var out strings.Builder
	code, err := runThreeElementCommand([]string{subcommand, "-h"}, &out)
	if err != nil || code != 0 {
		t.Fatalf("%s -h: exit=%d err=%v body=%s", subcommand, code, err, out.String())
	}
	// The listing prints one flag per line as "  -name type".
	var names []string
	for _, match := range regexp.MustCompile(`(?m)^\s{2}-([a-z][a-z0-9-]*)`).FindAllStringSubmatch(out.String(), -1) {
		names = append(names, match[1])
	}
	return names
}

// dispatchedSubcommandNames is the dispatch order of runThreeElementCommand.
// It is written here from the command's own dispatch so the comparison is
// between two independent statements, not between a table and itself.
func dispatchedSubcommandNames() []string {
	return []string{
		"dev-check", "check-rows", "persistence", "test-data", "diagnose-progress", "diagnose", "validate", "crud", "crud-snapshot", "crud-gaps", "crud-cell",
		"cross-reference", "diff", "obligation-regression", "obligations", "impact", "merge",
		"merge-currentness", "review-aggregate", "review-resolve", "history", "claims", "rea-intake", "rea-candidates", "rea-compare",
	}
}

func advertisedSubcommands(t *testing.T) []cliSubcommandRecord {
	t.Helper()
	for _, record := range commandCatalog().Commands {
		if record.Name == "three-element" {
			return record.Subcommands
		}
	}
	t.Fatal("three-element is not in the catalogue")
	return nil
}

// Every dispatched subcommand is advertised, in the same order, and every
// advertised subcommand is dispatched.
func TestThreeElementSubcommandsMatchTheDispatch(t *testing.T) {
	dispatched := dispatchedSubcommandNames()
	var advertised []string
	for _, sub := range advertisedSubcommands(t) {
		advertised = append(advertised, sub.Name)
	}
	if strings.Join(dispatched, "|") != strings.Join(advertised, "|") {
		t.Fatalf("dispatch and advertisement differ:\n dispatch:   %v\n advertised: %v",
			dispatched, advertised)
	}
}

// The prose in commands presents choices to a human or coding assistant.
// Match it to the typed record and to what the same binary accepts.
func TestThreeElementDiscoveryChoicesMatchTheCLI(t *testing.T) {
	binary := sharedCLIBinary(t)
	raw, code := runCLIProcess(t, binary, "commands")
	var catalog cliCommandCatalog
	if err := json.Unmarshal(raw, &catalog); code != 0 || err != nil || catalog.SchemaVersion != "tei.cli.discovery/v0" {
		t.Fatalf("commands exit=%d decode=%v schemaVersion=%q", code, err, catalog.SchemaVersion)
	}
	var parent *cliCommandRecord
	for i := range catalog.Commands {
		if catalog.Commands[i].Name == "three-element" {
			parent = &catalog.Commands[i]
			break
		}
	}
	if parent == nil || len(parent.Subcommands) == 0 {
		t.Fatal("commands did not publish the three-element subcommands")
	}
	var names []string
	for _, subcommand := range parent.Subcommands {
		names = append(names, subcommand.Name)
	}
	choices := strings.Join(names, "|")
	if len(parent.Required) != 1 || parent.Required[0] != "a subcommand: "+choices {
		t.Errorf("human choices = %q, want all typed choices: %s", parent.Required, choices)
	}

	help, code := runCLIProcess(t, binary, "three-element", "-help")
	usage, _, _ := strings.Cut(string(help), "\n")
	if code != 0 || usage != "usage: tei three-element <"+choices+"> [options]" {
		t.Errorf("three-element -help exit=%d usage=%q, want choices %s", code, usage, choices)
	}

	failure, code := runCLIProcess(t, binary, "three-element")
	var refusal threeElementResponse
	if err := json.Unmarshal(failure, &refusal); code != 2 || err != nil || refusal.OK || refusal.Error == nil ||
		refusal.Error.Code != "INVALID_ARGUMENT" || refusal.Error.Message != "three-element requires a subcommand: "+choices {
		t.Errorf("three-element without a subcommand exit=%d decode=%v response=%s", code, err, failure)
	}
}

// An unknown subcommand still reports that it is unknown, so the list a caller
// reads is the list the parent accepts.
func TestThreeElementAdvertisedNamesAreAcceptedByTheParent(t *testing.T) {
	for _, sub := range advertisedSubcommands(t) {
		var out strings.Builder
		code, err := runThreeElementCommand([]string{sub.Name, "-h"}, &out)
		if err != nil || code != 0 {
			t.Fatalf("%s -h: exit=%d err=%v body=%s", sub.Name, code, err, out.String())
		}
		if strings.Contains(out.String(), "unknown three-element subcommand") {
			t.Fatalf("%s is advertised but the parent refuses it", sub.Name)
		}
	}
}

// The advertised accepted set must be exactly the set the subcommand prints.
func TestAdvertisedSubcommandFlagsAreTheAcceptedSet(t *testing.T) {
	for _, sub := range advertisedSubcommands(t) {
		t.Run(sub.Name, func(t *testing.T) {
			accepted := subcommandHelpFlagNames(t, sub.Name)
			advertised := append([]string(nil), sub.RequiredFlags...)
			advertised = append(advertised, sub.OptionalFlags...)
			if !sameStrings(sortedFlagNames(accepted), sortedFlagNames(advertised)) {
				t.Fatalf("%s advertises %v but its FlagSet accepts %v",
					sub.Name, sortedFlagNames(advertised), sortedFlagNames(accepted))
			}
		})
	}
}

// A required flag must really be required: omitting it makes the subcommand
// answer INVALID_ARGUMENT instead of running. The expectation runs the
// subcommand without the flag and reads the response; it does not inspect the
// implementation's condition.
func TestAdvertisedRequiredSubcommandFlagsAreRefused(t *testing.T) {
	const placeholder = "placeholder"
	for _, sub := range advertisedSubcommands(t) {
		if len(sub.RequiredFlags) == 0 {
			continue
		}
		first := sub.RequiredFlags[0]
		t.Run(sub.Name+"/"+first, func(t *testing.T) {
			var arguments []string
			for _, name := range sub.RequiredFlags[1:] {
				arguments = append(arguments, "-"+name, placeholder)
			}
			// The first required flag is omitted on purpose; the others are
			// given a placeholder so the refusal is about the omitted one.
			var out strings.Builder
			code, err := runThreeElementCommand(append([]string{sub.Name}, arguments...), &out)
			if err != nil {
				t.Fatalf("%s: %v", sub.Name, err)
			}
			if code != 2 {
				t.Fatalf("%s without -%s exited %d, want 2 (refused): %s", sub.Name, first, code, out.String())
			}
			if !strings.Contains(out.String(), "INVALID_ARGUMENT") {
				t.Fatalf("%s without -%s did not answer INVALID_ARGUMENT: %s", sub.Name, first, out.String())
			}
		})
	}
}

// An advertised optional flag is accepted: the subcommand must not answer
// INVALID_ARGUMENT for a flag the table says it reads. The call may fail later
// for another reason (a missing file, a required flag), so only the refusal
// code and message are checked here.
func TestAdvertisedOptionalSubcommandFlagsAreReadable(t *testing.T) {
	const placeholder = "placeholder"
	for _, sub := range advertisedSubcommands(t) {
		for _, name := range sub.OptionalFlags {
			if name == "workspace" || name == "mapping" {
				// These change where the command reads from; a placeholder
				// path is still the right probe for the grammar question.
			}
			t.Run(sub.Name+"/"+name, func(t *testing.T) {
				var out strings.Builder
				arguments := []string{sub.Name, "-" + name, placeholder}
				for _, required := range sub.RequiredFlags {
					arguments = append(arguments, "-"+required, placeholder)
				}
				code, err := runThreeElementCommand(arguments, &out)
				if err != nil {
					t.Fatalf("%s: %v", sub.Name, err)
				}
				if code == 2 && strings.Contains(out.String(), "flag provided but not defined") {
					t.Fatalf("%s advertises -%s but refuses it: %s", sub.Name, name, out.String())
				}
			})
		}
	}
}

// Every subcommand advertises the success schemaVersion it writes, so a caller
// can tell a subcommand's response apart before running it.
func TestAdvertisedSubcommandOutputsAreTheDocumentedVersions(t *testing.T) {
	want := map[string]string{
		"check-rows":            "tei.cli.three-element.check-rows/v0",
		"test-data":             "tei.cli.three-element.test-data/v0",
		"dev-check":             "tei.cli.three-element.dev-check/v0",
		"diagnose-progress":     "tei.cli.three-element.diagnose-progress/v0",
		"diagnose":              "tei.cli.three-element.diagnose/v0",
		"validate":              "tei.cli.three-element.validate/v0",
		"crud":                  "tei.cli.three-element.crud/v0",
		"crud-snapshot":         "tei.cli.three-element.crud-snapshot/v0",
		"crud-gaps":             "tei.cli.three-element.crud-gaps/v0",
		"crud-cell":             "tei.cli.three-element.crud-cell/v0",
		"cross-reference":       "tei.cli.three-element.cross-reference/v0",
		"diff":                  "tei.cli.three-element.diff/v0",
		"persistence":           "tei.cli.three-element.persistence/v0",
		"obligation-regression": "tei.cli.three-element.obligation-regression/v0",
		"obligations":           "tei.cli.three-element.obligations/v0",
		"impact":                "tei.cli.three-element.impact/v0",
		"merge":                 "tei.cli.three-element.merge/v0",
		"merge-currentness":     "tei.cli.three-element.merge-currentness/v0",
		"review-aggregate":      "tei.cli.three-element.review-aggregate/v0",
		"review-resolve":        "tei.cli.three-element.review-resolve/v0",
		"history":               "tei.cli.three-element.history/v0",
		"claims":                "tei.cli.three-element.claims/v0",
		"rea-intake":            "tei.cli.three-element.rea-intake/v0",
		"rea-candidates":        "tei.cli.three-element.rea-candidates/v0",
		"rea-compare":           "tei.cli.three-element.rea-compare/v0",
	}
	subs := advertisedSubcommands(t)
	if len(want) != len(subs) {
		t.Fatalf("this test names %d subcommands; the table has %d", len(want), len(subs))
	}
	for _, sub := range subs {
		if sub.Output != want[sub.Name] {
			t.Fatalf("%s advertises %q, want %q", sub.Name, sub.Output, want[sub.Name])
		}
	}
}
