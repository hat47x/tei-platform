package dslsurface

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureBytes reads a fixture from the package's own fixtures directory, so
// the explanation tests review the same source the other tests lower.
func fixtureBytes(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestExplainSourceNamesTheReaderForms fixes the comprehension projection
// against the integration fixture: the reader saw one namespace, one type, one
// macro, one macro call, one data, several operators and rules.
func TestReadFilePreservesSourcePathOnEveryForm(t *testing.T) {
	forms, err := ReadFile("fixtures/integration.demo.dsl", fixtureBytes(t, "integration.demo.dsl"))
	if err != nil {
		t.Fatal(err)
	}
	var walk func([]Form)
	walk = func(items []Form) {
		for _, form := range items {
			if form.File != "fixtures/integration.demo.dsl" {
				t.Errorf("%s form at %d:%d has file %q", form.String(), form.Line, form.Col, form.File)
			}
			walk(form.Children)
		}
	}
	walk(forms)
}

func TestExplainReaderFileOriginDoesNotChangeMeaningDigest(t *testing.T) {
	source := fixtureBytes(t, "integration.demo.dsl")
	withoutPath := ExplainSource(source)
	forms, err := ReadFile("copy/sales.dsl", source)
	if err != nil {
		t.Fatal(err)
	}
	withPath := ExplainForms(forms)
	if withoutPath.Digest == "" || withPath.Digest != withoutPath.Digest {
		t.Fatalf("source identity changed semantic digest: without=%q with=%q", withoutPath.Digest, withPath.Digest)
	}
	for _, form := range withPath.Forms {
		if form.File != "copy/sales.dsl" {
			t.Errorf("form origin=%q", form.File)
		}
	}
}

func TestExplainSourceNamesTheReaderForms(t *testing.T) {
	explanation := ExplainSource(fixtureBytes(t, "integration.demo.dsl"))
	if len(explanation.Diagnostics) != 0 {
		t.Fatalf("diagnostics=%v", explanation.Diagnostics)
	}
	if explanation.Namespace != "demo" {
		t.Fatalf("namespace=%q", explanation.Namespace)
	}
	heads := map[string]int{}
	for _, form := range explanation.Forms {
		heads[form.Head]++
	}
	for head, want := range map[string]int{
		"namespace": 1,
		"type":      1,
		"macro":     1,
		"defline":   1,
		"data":      1,
		"rule":      6,
	} {
		if heads[head] != want {
			t.Errorf("reader form %q count=%d want %d (all=%v)", head, heads[head], want, heads)
		}
	}
	// Every form carries the position the reader can look up.
	for _, form := range explanation.Forms {
		if form.Line <= 0 {
			t.Errorf("form %q has no line", form.Head)
		}
	}
	if !strings.HasPrefix(explanation.Digest, "sha256:") {
		t.Fatalf("digest=%q", explanation.Digest)
	}
}

// TestExplainSourceRecordsMacroProvenance fixes the expansion trace: the
// defline call generated the demo.line data, and the call site is the authored
// line, not a generated line.
func TestExplainSourceRecordsMacroProvenance(t *testing.T) {
	source := fixtureBytes(t, "integration.demo.dsl")
	forms, err := ReadFile("fixtures/integration.demo.dsl", source)
	if err != nil {
		t.Fatal(err)
	}
	explanation := ExplainForms(forms)
	if len(explanation.Expansions) != 1 {
		t.Fatalf("expansions=%d want 1", len(explanation.Expansions))
	}
	expansion := explanation.Expansions[0]
	if expansion.Macro != "defline" {
		t.Fatalf("macro=%q", expansion.Macro)
	}
	if expansion.Round != 0 {
		t.Fatalf("round=%d", expansion.Round)
	}
	if len(expansion.Generated) != 1 {
		t.Fatalf("generated=%d want 1", len(expansion.Generated))
	}
	if expansion.Generated[0].Head != "data" || expansion.Generated[0].FirstSymbol != "Line" {
		t.Fatalf("expected the expanded spelling data Line: %+v", expansion.Generated[0])
	}
	if !strings.Contains(explanation.Markdown(), fmt.Sprintf("| %s | %d | %d | `defline` | 0 | %s: data Line |", expansion.File, expansion.Line, expansion.Col, expansion.File)) {
		t.Fatal("macro trace omitted the source file or generated declaration spelling")
	}
	// The call site and the generated form inherit the same span, so the
	// explanation shows the line the author wrote, not a synthetic position.
	if expansion.Generated[0].Line != expansion.Line {
		t.Fatalf("generated line=%d call line=%d", expansion.Generated[0].Line, expansion.Line)
	}
	// The authored view keeps the macro declaration and the call, because the
	// reader saw both; the generated demo.line data is only in the trace.
	for _, form := range explanation.Forms {
		if form.Head == "data" && form.Line == expansion.Line {
			t.Errorf("the generated data form appears in the authored view")
		}
	}
}

// TestExplainSourceShowsRuleMeaning fixes the rule table: subject, operator,
// selected implementation, scope and inputs are the facts a reviewer checks.
func TestExplainSourceShowsRuleMeaning(t *testing.T) {
	explanation := ExplainSource(fixtureBytes(t, "integration.demo.dsl"))
	if len(explanation.Rules) != 6 {
		t.Fatalf("rules=%d want 6", len(explanation.Rules))
	}
	// Rules are in source order, so a reviewer reads the table top-down.
	for i := 1; i < len(explanation.Rules); i++ {
		if explanation.Rules[i-1].Line > explanation.Rules[i].Line {
			t.Fatalf("rule %d (%s) sorts after rule %d (%s)",
				i-1, explanation.Rules[i-1].ID, i, explanation.Rules[i].ID)
		}
	}
	byID := map[string]ExplainedRule{}
	for _, rule := range explanation.Rules {
		byID[rule.ID] = rule
	}
	qty, ok := byID["demo.ticket.qty_at_most"]
	if !ok {
		t.Fatalf("rules=%v", explanation.Rules)
	}
	if qty.Subject != "demo.ticket" || qty.Attribute != "demo.ticket.qty" {
		t.Fatalf("subject=%q attribute=%q", qty.Subject, qty.Attribute)
	}
	if qty.Operator != "demo.at_most" {
		t.Fatalf("operator=%q", qty.Operator)
	}
	if qty.Implementation != "tei.number.at-most" {
		t.Fatalf("implementation=%q", qty.Implementation)
	}
	// qty_at_most binds limit to an attribute; the input list names the
	// canonical references, which is what a reviewer checks against the rule
	// subject.
	joinedQty := strings.Join(qty.Inputs, "; ")
	if !strings.Contains(joinedQty, "value=demo.ticket.qty") || !strings.Contains(joinedQty, "limit=demo.ticket.cap") {
		t.Fatalf("qty inputs=%v", qty.Inputs)
	}
	note, ok := byID["demo.ticket.note_short"]
	if !ok {
		t.Fatalf("note_short missing")
	}
	if !strings.Contains(strings.Join(note.Inputs, "; "), "limit=8") {
		t.Fatalf("note inputs=%v", note.Inputs)
	}
	// The row-scoped rule carries its scope relation, which is the fact a
	// reviewer needs to see that this rule is decided per relation row.
	line, ok := byID["demo.line.qty_at_most"]
	if !ok {
		t.Fatalf("line qty_at_most missing")
	}
	if line.ScopeRelation != "demo.ticket.lines" {
		t.Fatalf("scope=%q", line.ScopeRelation)
	}
	if len(note.OperatorInputs) != 2 || note.OperatorInputs[0].Name != "value" || note.OperatorInputs[0].Type != "text" ||
		note.OperatorInputs[1].Name != "limit" || note.OperatorInputs[1].Type != "number" {
		t.Fatalf("declared inputs must describe the signature, not the bindings: %+v", note.OperatorInputs)
	}
	if len(line.OperatorInputs) != 2 || !line.OperatorInputs[0].OfEachRow || line.OperatorInputs[1].OfEachRow {
		t.Fatalf("declared input row scope: %+v", line.OperatorInputs)
	}
	markdown := explanation.Markdown()
	if !strings.Contains(markdown, "| line | rule | subject | kind | operator | implementation | scope | group by | inputs | source |") {
		t.Fatal("Markdown omitted the grouping dimension from its rules table")
	}
	if !strings.Contains(markdown, "| `demo.line.qty_at_most` | `value` | number | each relation row | not stated | `demo.line.qty` | not stated | no |") {
		t.Fatal("the explanation omitted the row-scoped value binding")
	}
	if !strings.Contains(markdown, "| `demo.line.qty_at_most` | `limit` | number | once | not stated | `demo.line.cap` | not stated | no |") {
		t.Fatal("Markdown omitted the named limit binding")
	}
}

// TestExplainSourceShowsTypeChainsAndValues fixes the type table: values and
// the underlying chain are what make a type checkable by eye.
func TestExplainSourceShowsTypeChainsAndValues(t *testing.T) {
	explanation := ExplainSource(fixtureBytes(t, "integration.demo.dsl"))
	if len(explanation.Types) != 1 {
		t.Fatalf("types=%d want 1", len(explanation.Types))
	}
	grade := explanation.Types[0]
	if grade.ID != "demo.grade" {
		t.Fatalf("type=%q", grade.ID)
	}
	if strings.Join(grade.Values, ",") != "A,B" {
		t.Fatalf("values=%v", grade.Values)
	}
	if len(grade.Chain) != 1 || grade.Chain[0] != "std.text" {
		t.Fatalf("chain=%v", grade.Chain)
	}
	if grade.Cycle {
		t.Fatal("a one-link chain is not a cycle")
	}
}

// TestExplainSourceKeepsDiagnosticsForARefusedSource fixes the review path for
// a refused source: the explanation still shows the reader forms and the
// diagnostics, so the author can fix the source from the packet alone.
func TestExplainSourceKeepsDiagnosticsForARefusedSource(t *testing.T) {
	source := []byte("namespace demo\n\ndata Broken\n  attribute qty std.decimal\n  unknownkey value\n")
	explanation := ExplainSource(source)
	if len(explanation.Diagnostics) == 0 {
		t.Fatal("a refused source produced no diagnostics")
	}
	for _, diagnostic := range explanation.Diagnostics {
		if diagnostic.Line <= 0 {
			t.Fatalf("diagnostic %s has no line", diagnostic.Code)
		}
	}
	if len(explanation.Rules) != 0 {
		t.Fatalf("rules=%v", explanation.Rules)
	}
	markdown := explanation.Markdown()
	if !strings.Contains(markdown, "Fix the diagnostics first") {
		t.Fatalf("markdown does not lead with the diagnostics:\n%s", markdown)
	}
}

// TestExplainMarkdownIsDeterministicAndComplete checks the review packet:
// the same source yields the same packet, and the packet carries the three
// facts review needs together.
func TestExplainGroupedRuleShowsGroupingInMarkdown(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "groups.demo.dsl"))
	var want *ExplainedRule
	for _, rule := range ExplainWorkspace(w).Rules {
		if rule.ID == "sales.order_line.total_at_most" {
			copy := rule
			want = &copy
			break
		}
	}
	if want == nil || want.GroupBy != "sales.order_line.order_id" || want.ScopeRelation != "sales.order.lines" {
		t.Fatalf("grouped rule explanation = %+v", want)
	}
	markdown := ExplainWorkspace(w).Markdown()
	for _, want := range []string{
		"| 26 | `sales.order_line.total_at_most` | `sales.order_line.amount` | operator | `tei.number.sum_at_most` | `tei.number.sum-at-most` | sales.order.lines | `sales.order_line.order_id` |",
		"| `sales.order_line.total_at_most` | `limit` | number | once | not stated | `sales.order_line.limit` | not stated | no |",
		"| `sales.order_line.count_at_most` | `value` | presence | each relation row | not stated | `sales.order_line.amount` | not stated | no |",
	} {
		if !strings.Contains(markdown, want) {
			t.Errorf("grouped explanation lacks %q", want)
		}
	}
}

func TestMarkdownCodeSpanPreservesSource(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"demo.item.qty", "`demo.item.qty`"},
		{"a`b", "``a`b``"},
		{"a``b", "```a``b```"},
		{"`a`", "`` `a` ``"},
		{"a|b", "`a\\|b`"},
		{"a\nb", "`a b`"},
		{"<draft>", "`<draft>`"},
	} {
		if got := markdownCodeSpan(tc.value); got != tc.want {
			t.Errorf("markdownCodeSpan(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestExplainMarkdownKeepsDiagnosticValuesInsideTheirCells(t *testing.T) {
	packet := Explanation{Diagnostics: []Diagnostic{{
		Code:    "E_MARKDOWN_SCAN",
		File:    "notes|<draft>.tei.md",
		Message: "bad | <script>\nsecond line",
		Line:    4,
		Col:     7,
	}}}.Markdown()
	for _, forbidden := range []string{"|notes|<draft>", "<script>", "\nsecond line"} {
		if strings.Contains(packet, forbidden) {
			t.Errorf("diagnostic escaped its table cell or inserted markup %q:\\n%s", forbidden, packet)
		}
	}
	for _, expected := range []string{`notes\|&lt;draft&gt;.tei.md`, `bad \| &lt;script&gt; second line`} {
		if !strings.Contains(packet, expected) {
			t.Errorf("diagnostic escaped output lacks %q:\\n%s", expected, packet)
		}
	}
}

func TestExplainMarkdownIsDeterministicAndComplete(t *testing.T) {
	source := fixtureBytes(t, "integration.demo.dsl")
	first := ExplainSource(source).Markdown()
	second := ExplainSource(source).Markdown()
	if first != second {
		t.Fatal("two explanations of one source differ")
	}
	for _, want := range []string{
		"## Reader forms",
		"call line | call col | macro | round | generated",
		"## Macro expansions",
		"## Rules",
		"Each row names one input from the selected operator's declaration.",
		"contract type | row scope | declared absence | rule assignment | assignment absence | if-present",
		"means the rule did not assign that declared input;",
		"absence has no declared remapping.",
		"A displayed scalar comparison is a bounded reading of the selected implementation, not a decision.",
		"comparison of present values only",
		"scope | group by | inputs",
		"(not scoped) | (not grouped)",
		"partitions that read before evaluation",
		"one relation group, not one database row",
		"## Types",
		"`demo.ticket.qty_at_most`",
		"`tei.number.at-most`",
		"attribute reference or a constant; it does not show a runtime value read.",
		"\n\nA comparison hint is only about two present attribute references; it does not decide missing, unread, or partial input.",
		"## What to check before accepting",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("packet lacks %q", want)
		}
	}
}

// TestExplainWorkspaceWithoutFormsIsStillUseful pins the Shell path: a
// Workspace loaded through workspace.Load keeps its own forms, and a caller
// that explains it gets the same rule table as from the source.
func TestExplainWorkspaceWithoutFormsIsStillUseful(t *testing.T) {
	workspace, err := LowerSource("integration.demo.dsl", fixtureBytes(t, "integration.demo.dsl"))
	if err != nil {
		t.Fatal(err)
	}
	explanation := ExplainWorkspace(workspace)
	if explanation.Namespace != "demo" || len(explanation.Rules) != 6 {
		t.Fatalf("namespace=%q rules=%d", explanation.Namespace, len(explanation.Rules))
	}
	// The Shell's workspace keeps the authored forms, so the expansion trace
	// is available on this path too.
	if len(explanation.Expansions) != 1 {
		t.Fatalf("expansions=%d", len(explanation.Expansions))
	}
}

// TestExplainSurfaceSpellingsAgreeOnTheMeaning is the integration check for
// the three spellings of one carrier: indented, parenthesized and macro
// sources lower to the same rules, so a reviewer reads the same rule table
// whichever spelling the generating AI chose. The reader forms differ (that
// is the spelling), the meaning does not.
func TestExplainSurfaceSpellingsAgreeOnTheMeaning(t *testing.T) {
	type ruleKey struct {
		id       string
		operator string
	}
	var tables []map[ruleKey]ExplainedRule
	var macroExpansions int
	for _, name := range []string{"indented.dsl", "parenthesized.dsl", "macro.dsl"} {
		explanation := ExplainSource(fixtureBytes(t, filepath.Join("surfaces", name)))
		if len(explanation.Diagnostics) != 0 {
			t.Fatalf("%s: diagnostics=%v", name, explanation.Diagnostics)
		}
		table := map[ruleKey]ExplainedRule{}
		for _, rule := range explanation.Rules {
			table[ruleKey{id: rule.ID, operator: rule.Operator}] = rule
		}
		tables = append(tables, table)
		if name == "macro.dsl" {
			macroExpansions = len(explanation.Expansions)
		}
	}
	for i := 1; i < len(tables); i++ {
		if len(tables[i]) != len(tables[0]) {
			t.Fatalf("spelling %d has %d rules, first has %d", i, len(tables[i]), len(tables[0]))
		}
		for key, rule := range tables[i] {
			first, ok := tables[0][key]
			if !ok {
				t.Fatalf("spelling %d has rule %v the first spelling lacks", i, key)
			}
			if first.Implementation != rule.Implementation {
				t.Fatalf("rule %v implementation %q vs %q", key, first.Implementation, rule.Implementation)
			}
		}
	}
	// The macro spelling reaches the same meaning through expansion, and the
	// packet says so: the reviewer sees which declarations were generated.
	if macroExpansions != 1 {
		t.Fatalf("macro expansions=%d want 1", macroExpansions)
	}
}
