package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The getting-started guide tells a reader which subcommands exist and what each
// requires. Before this section existed, the guide did not mention the CLI at
// all, so a reader had to find the grammar in the code (#6326). These
// expectations check the guide against the same discovery table the CLI
// publishes, so the document cannot drift from the implementation.

const gettingStartedPath = "../../docs/getting-started.md"

func readGettingStarted(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(gettingStartedPath)
	if err != nil {
		t.Fatalf("read getting-started: %v", err)
	}
	return string(raw)
}

// The guide names every subcommand the dispatch table publishes, and it names no
// other subcommand: an invented command would send a reader to a command that
// does not exist.
func TestGettingStartedNamesEveryThreeElementSubcommand(t *testing.T) {
	guide := readGettingStarted(t)
	table := threeElementSubcommands
	if len(table) == 0 {
		t.Fatalf("no subcommands were read from the dispatch table")
	}

	section := threeElementGuideSection(t, guide)
	for _, sub := range table {
		if !strings.Contains(section, "`"+sub.Name+"`") {
			t.Errorf("the guide does not name subcommand %q", sub.Name)
		}
	}

	// Every backticked token in the table rows must be a subcommand name or a
	// flag; an unknown command name would be caught by the reverse check. The
	// reverse check is the set of names in the table, so a row for a command that
	// does not exist shows up as a name the implementation never dispatches.
	rows := regexp.MustCompile("\\| `([a-z][a-z-]*)` \\|").FindAllStringSubmatch(section, -1)
	known := map[string]bool{}
	for _, sub := range table {
		known[sub.Name] = true
	}
	for _, row := range rows {
		if !known[row[1]] {
			t.Errorf("the guide's table documents %q, which is not a subcommand", row[1])
		}
	}
}

// The guide lists each subcommand's required flags from the dispatch table, so a
// reader is not told to pass a flag the command does not require (or to omit one
// it does).
// guideOptionalFlagGaps names the subcommands whose guide row does not list every
// optional flag it accepts, with the reason. The check skips only these, so a gap in
// any other subcommand fails.
var guideOptionalFlagGaps = map[string]bool{
	// Their rows list only -evidence; the remaining flags are described by the rea
	// workflow documents rather than this guide. Filling them needs knowledge of what
	// each flag does, which this branch does not have.
	"rea-intake":     true,
	"rea-candidates": true,
	"rea-compare":    true,
}

func TestGettingStartedListsTheRequiredFlagsOfEachSubcommand(t *testing.T) {
	guide := readGettingStarted(t)
	section := threeElementGuideSection(t, guide)

	row := regexp.MustCompile("\\| `([a-z][a-z-]*)` \\| ([^|]*) \\|")
	for _, match := range row.FindAllStringSubmatch(section, -1) {
		name := match[1]
		var sub *cliSubcommandRecord
		for i := range threeElementSubcommands {
			if threeElementSubcommands[i].Name == name {
				sub = &threeElementSubcommands[i]
			}
		}
		if sub == nil {
			continue // reported by the previous test
		}
		flagsColumn := match[2]
		for _, required := range sub.RequiredFlags {
			if !strings.Contains(flagsColumn, "`-"+required+"`") {
				t.Errorf("the guide's row for %q does not list the required flag -%s", name, required)
			}
		}
		// An OPTIONAL flag is a capability too. `-gate` and `-rows-file` were absent
		// from the guide because the guard only checked required flags, so a reader
		// could not discover a gate the build runs or a way to judge their own data.
		// The `required` check above proves the section's rows are reachable, so
		// extending it here is enough.
		if guideOptionalFlagGaps[name] {
			// Recorded gap: these rows predate the check that would have required them,
			// and documenting their optional flags needs domain knowledge this branch
			// does not have. The exemption is per-subcommand on purpose, so it cannot
			// mask a gap in a subcommand this branch owns.
			continue
		}
		for _, optional := range sub.OptionalFlags {
			if !strings.Contains(flagsColumn, "`-"+optional+"`") {
				t.Errorf("the guide's row for %q does not list the optional flag -%s; "+
					"a reader cannot discover it", name, optional)
			}
		}
	}
}

// The guide states the reading rules that the CLI's own authority limits state,
// so the two documents agree about what `ok` and an empty list mean.
func TestGettingStartedStatesTheReadingRules(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))
	for _, rule := range []struct {
		needle string
		why    string
	}{
		{"structural-diagnostics-only", "the guide must say ok is structural only"},
		{"projection-produced-only", "the guide must say crud/cross-reference ok is projection only"},
		{"notCoveredReasons", "the guide must explain the reasons field"},
		{"not-representable", "the guide must say a concept can have no field"},
		{"identical-fingerprints-are-not-guaranteed-by-empty-diff", "the guide must say an empty diff is not proof"},
		{"STALE_SNAPSHOT", "the guide must say crud-cell rejects a stale fingerprint"},
	} {
		if !strings.Contains(section, rule.needle) {
			t.Errorf("the guide is missing %q (%s)", rule.needle, rule.why)
		}
	}
}

// threeElementGuideSection returns the guide's three-element section, so the
// checks above do not match text from another section.
func threeElementGuideSection(t *testing.T, guide string) string {
	t.Helper()
	start := strings.Index(guide, "## 10. 三要素分析モデルを読み取り専用で検査する")
	if start < 0 {
		t.Fatalf("the guide has no three-element section")
	}
	rest := guide[start:]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		return rest[:end]
	}
	return rest
}
