package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A decision may state where one of its truth inputs comes from:
//
//	<!-- tei: decision of governance.exception_coverage unique derives exception_granted from governance.exception.approved_on_is_stated -->
//
// This file fixes what that statement is read as, and what is refused. The
// expected words are written here from the declaration, not read back from the
// parser.

const derivationManifest = "workspace: decision_derivation_test\nformatVersion: 1\nsources:\n  - semantic\n" +
	"languages:\n  - tei.authoring/v1\n" +
	"implementations:\n  - operator: governance.exception.stated\n    use: tei.presence.is-present\n"

const derivationNative = `namespace governance

data Exception {
    attribute approvedOn type std.date
    attribute approvedBy type std.text
    attribute validFrom type std.date
}
`

const derivationOperators = "```tei\nnamespace governance\n\n" +
	"operator governance.exception.stated:\n" +
	"  takes value: presence\n\n" +
	"operator governance.exception_coverage:\n" +
	"  takes exception_granted: truth\n" +
	"  takes exception_in_period: truth\n\n" +
	"operator governance.exception_note:\n" +
	"  takes note: text\n" +
	"```\n"

const derivationRules = "```tei\nnamespace governance\n\n" +
	"rule governance.exception.approved_on_is_stated:\n" +
	"  governance.exception.approved_on is governance.exception.stated\n\n" +
	"rule governance.exception.approved_by_is_stated:\n" +
	"  governance.exception.approved_by is governance.exception.stated\n" +
	"```\n"

func derivationWorkspace(t *testing.T, markdown string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":                   derivationManifest,
		"semantic/governance/exception.tei":    derivationNative,
		"semantic/governance/operators.tei.md": derivationOperators,
		"semantic/governance/rules.tei.md":     derivationRules,
		"semantic/governance/decisions.tei.md": markdown,
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func derivationDecisionTable(t *testing.T, markdown string) DecisionTable {
	t.Helper()
	loaded, err := Load(derivationWorkspace(t, markdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	return loaded.DecisionTables[0]
}

// TestDecisionReadsTheDerivationTheMarkStates checks that the derivation is read
// and kept: the input, the rule it names, and where both are written.
func TestDecisionReadsTheDerivationTheMarkStates(t *testing.T) {
	markdown := "# exception coverage\n\n" + `<!-- tei: decision of governance.exception_coverage unique derives exception_granted from governance.exception.approved_on_is_stated -->
| exception_granted | exception_in_period | answer |
| --- | --- | --- |
| true | true | "exception-covers" |
| false | true | "control-required" |
`
	table := derivationDecisionTable(t, markdown)
	if len(table.Derivations) != 1 {
		t.Fatalf("derivations = %d, want 1", len(table.Derivations))
	}
	derivation := table.Derivations[0]
	if derivation.Input != "exception_granted" {
		t.Fatalf("derivation input = %q, want exception_granted", derivation.Input)
	}
	if len(derivation.Rules) != 1 || derivation.Rules[0] != "governance.exception.approved_on_is_stated" {
		t.Fatalf("derivation rules = %v", derivation.Rules)
	}
	if len(derivation.RuleRanges) != 1 {
		t.Fatalf("rule ranges = %v, want one", derivation.RuleRanges)
	}
}

// TestDecisionRefusesADerivationWithoutAColumn checks that a derivation names
// one of the table's own inputs. An input the table does not read has no value
// to fill, so the statement names something the table cannot use.
func TestDecisionRefusesADerivationWithoutAColumn(t *testing.T) {
	markdown := "# exception coverage\n\n" + `<!-- tei: decision of governance.exception_coverage unique derives omitted from governance.exception.approved_on_is_stated -->
| exception_granted | exception_in_period | answer |
| --- | --- | --- |
| true | true | "exception-covers" |
`
	_, err := Load(derivationWorkspace(t, markdown))
	if err == nil || !strings.Contains(err.Error(), "has no column") {
		t.Fatalf("err = %v, want a refusal that the input has no column", err)
	}
}

// TestDecisionRefusesADerivationOfATextInput checks that only a truth input
// can be derived from rules: rules answer with one of three verdicts, which is
// what a truth input reads, and not what a text input reads.
func TestDecisionRefusesADerivationOfATextInput(t *testing.T) {
	markdown := "# exception coverage\n\n" + `<!-- tei: decision of governance.exception_note unique derives note from governance.exception.approved_on_is_stated -->
| note | answer |
| --- | --- |
| "kept" | "noted" |
`
	_, err := Load(derivationWorkspace(t, markdown))
	if err == nil || !strings.Contains(err.Error(), "fills a truth input") {
		t.Fatalf("err = %v, want a refusal that a derivation fills a truth input", err)
	}
}

// TestDecisionRefusesADerivationOfAnUndeclaredRule checks that the rule the
// derivation names exists in the Workspace: a derivation that points at nothing
// would leave the input silently unfilled.
func TestDecisionRefusesADerivationOfAnUndeclaredRule(t *testing.T) {
	markdown := "# exception coverage\n\n" + `<!-- tei: decision of governance.exception_coverage unique derives exception_granted from governance.exception.no_such_rule -->
| exception_granted | exception_in_period | answer |
| --- | --- | --- |
| true | true | "exception-covers" |
`
	_, err := Load(derivationWorkspace(t, markdown))
	if err == nil || !strings.Contains(err.Error(), "no source declares that rule") {
		t.Fatalf("err = %v, want a refusal that no source declares the rule", err)
	}
}

// TestDecisionRefusesTheSameInputDerivedTwice checks that one input has one
// derivation: two statements about where the same fact comes from would have to
// be merged by picking one, which the declaration does not say.
func TestDecisionRefusesTheSameInputDerivedTwice(t *testing.T) {
	markdown := "# exception coverage\n\n" + `<!-- tei: decision of governance.exception_coverage unique derives exception_granted from governance.exception.approved_on_is_stated derives exception_granted from governance.exception.approved_on_is_stated -->
| exception_granted | exception_in_period | answer |
| --- | --- | --- |
| true | true | "exception-covers" |
`
	_, err := Load(derivationWorkspace(t, markdown))
	if err == nil || !strings.Contains(err.Error(), "derived more than once") {
		t.Fatalf("err = %v, want a refusal that the input is derived twice", err)
	}
}

// TestDecisionRefusesADerivationWithoutFrom checks the shape of the words: the
// mark says where the input comes from, so `from` is required.
func TestDecisionRefusesADerivationWithoutFrom(t *testing.T) {
	markdown := "# exception coverage\n\n" + `<!-- tei: decision of governance.exception_coverage unique derives exception_granted governance.exception.approved_on_is_stated -->
| exception_granted | exception_in_period | answer |
| --- | --- | --- |
| true | true | "exception-covers" |
`
	_, err := Load(derivationWorkspace(t, markdown))
	if err == nil || !strings.Contains(err.Error(), "derives states where the input comes from") {
		t.Fatalf("err = %v, want a refusal of the derivation shape", err)
	}
}
