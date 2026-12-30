package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// One source, one lowering, many surfaces: the integration fixture declares a
// value-carrying alias, a macro-made Data, a Relation, six operators from six
// different families, and rules that use them. The same typed rows decide
// through the Shell-free evaluator and through a product Workspace re-read of
// the projection, without a second meaning source.
func TestIntegrationSourceCoversEverySurface(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "integration.demo.dsl"))

	rows := func(qty, cap float64, note, shipped string, flag bool) Rows {
		return Rows{
			"demo.ticket": RowSet{Rows: []Row{{
				"demo.ticket.code":    {Kind: ValueText, Text: "A"},
				"demo.ticket.qty":     {Kind: ValueNumber, Number: qty},
				"demo.ticket.cap":     {Kind: ValueNumber, Number: cap},
				"demo.ticket.note":    {Kind: ValueText, Text: note},
				"demo.ticket.flag":    {Kind: ValueTruth, Truth: flag},
				"demo.ticket.shipped": {Kind: ValueText, Text: shipped},
				"demo.ticket.cutoff":  {Kind: ValueText, Text: "2026-04-01"},
			}}, Coverage: CoverageComplete},
			"demo.line": RowSet{Rows: []Row{
				{"demo.line.qty": {Kind: ValueNumber, Number: 3}, "demo.line.cap": {Kind: ValueNumber, Number: 5}},
				{"demo.line.qty": {Kind: ValueNumber, Number: 4}, "demo.line.cap": {Kind: ValueNumber, Number: 5}},
			}, Coverage: CoverageComplete},
		}
	}
	decide := func(ruleID string, set Rows) Decision {
		t.Helper()
		got, err := w.Decide(ruleID, set)
		if err != nil {
			t.Fatalf("decide %s: %v", ruleID, err)
		}
		return got
	}

	// Every family holds on the good rows.
	good := rows(5, 10, "short", "2026-03-31", false)
	for _, ruleID := range []string{
		"demo.ticket.qty_at_most",
		"demo.ticket.note_short",
		"demo.ticket.flag_false",
		"demo.ticket.shipped_not_after",
		"demo.line.qty_present",
		"demo.line.qty_at_most",
	} {
		got := decide(ruleID, good)
		if got.State != StateSatisfied {
			t.Fatalf("%s on good rows: %+v", ruleID, got)
		}
	}

	// Each family refutes on its own counterexample, from the same source.
	cases := []struct {
		ruleID string
		set    Rows
	}{
		{"demo.ticket.qty_at_most", rows(11, 10, "short", "2026-03-31", false)},
		{"demo.ticket.note_short", rows(5, 10, "far too long", "2026-03-31", false)},
		{"demo.ticket.flag_false", rows(5, 10, "short", "2026-03-31", true)},
		{"demo.ticket.shipped_not_after", rows(5, 10, "short", "2026-04-02", false)},
	}
	for _, tc := range cases {
		if got := decide(tc.ruleID, tc.set); got.State != StateNotSatisfied {
			t.Fatalf("%s counterexample: %+v", tc.ruleID, got)
		}
	}

	// The row-scoped rules refute on a line over its cap, and the presence rule
	// goes undecided when a line's qty was not read.
	badLines := Rows{
		"demo.ticket": RowSet{Rows: []Row{{
			"demo.ticket.qty":     {Kind: ValueNumber, Number: 5},
			"demo.ticket.cap":     {Kind: ValueNumber, Number: 10},
			"demo.ticket.note":    {Kind: ValueText, Text: "short"},
			"demo.ticket.flag":    {Kind: ValueTruth, Truth: false},
			"demo.ticket.shipped": {Kind: ValueText, Text: "2026-03-31"},
			"demo.ticket.cutoff":  {Kind: ValueText, Text: "2026-04-01"},
		}}, Coverage: CoverageComplete},
		"demo.line": RowSet{Rows: []Row{
			{"demo.line.qty": {Kind: ValueNumber, Number: 9}, "demo.line.cap": {Kind: ValueNumber, Number: 5}},
		}, Coverage: CoverageComplete},
	}
	if got := decide("demo.line.qty_at_most", badLines); got.State != StateNotSatisfied {
		t.Fatalf("row-scoped counterexample: %+v", got)
	}
	unreadLines := Rows{"demo.line": RowSet{Rows: []Row{
		{"demo.line.qty": {Kind: ValueUnread}, "demo.line.cap": {Kind: ValueNumber, Number: 5}},
	}, Coverage: CoverageComplete}}
	if got := decide("demo.line.qty_present", unreadLines); got.State != StateUndecided ||
		!strings.Contains(got.Reason, "value-not-read-at-row-1") {
		t.Fatalf("presence unread: %+v", got)
	}

	// The Shell answers from the same lowering: the tour lists every view and
	// a digest, without a second meaning source.
	script, err := os.ReadFile(filepath.Join("fixtures", "integration.script"))
	if err != nil {
		t.Fatalf("read script: %v", err)
	}
	var out strings.Builder
	sh := &Shell{Workspace: w, Out: &out, Rows: good}
	if code, err := sh.RunScript(string(script)); err != nil || code != ShellOK {
		t.Fatalf("script: code=%d err=%v\n%s", code, err, out.String())
	}
	for _, want := range []string{"type demo.grade", "operator demo.at_most", "rule demo.ticket.qty_at_most", "sha256:"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("shell output missing %q", want)
		}
	}

	// The projection reloads as a product Workspace and decides the same rows.
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("native: %v", err)
	}
	rules, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("rules: %v", err)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_integration\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: demo.at_most\n    use: tei.number.at-most\n  - operator: demo.note_at_most\n    use: tei.text.at-most-length\n  - operator: demo.flag_false\n    use: tei.truth.is-false\n  - operator: demo.shipped_not_after\n    use: tei.day.not-after\n  - operator: demo.lines_present\n    use: tei.presence.every-present\n  - operator: demo.lines_at_most\n    use: tei.number.every-at-most\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+rules+"```\n"), 0o644); err != nil {
		t.Fatalf("rules: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "demo")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Rules) != 6 {
		t.Fatalf("rules = %d", len(loaded.Rules))
	}
	for _, ruleID := range []string{"demo.ticket.qty_at_most", "demo.ticket.note_short", "demo.ticket.flag_false"} {
		got, err := loaded.Decide(ruleID, good)
		if err != nil {
			t.Fatalf("product decide %s: %v", ruleID, err)
		}
		if got.State != StateSatisfied {
			t.Fatalf("product %s: %+v", ruleID, got)
		}
	}
}
