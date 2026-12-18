package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/targetgen"
)

// The trace has to work on the records a real generation writes, not only on
// hand built ones. This test generates from the shipped reference Workspace,
// publishes, and then derives both directions from the published records alone:
// the Rule leads to the Source line it was declared at and to the member that
// carries it, and the member leads back to the Rule and the same line.
const tracedRuleID = "sales.order_line.quantity_positive"

func TestARealGenerationCanBeTracedBothWays(t *testing.T) {
	root := copyReferenceWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{tracedRuleID}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "generated")
	if _, err := app.PublishWithOptions(dir, targetgen.PublicationOptions{}); err != nil {
		t.Fatalf("publish: %v", err)
	}

	trace, err := publish.TraceGeneration(dir)
	if err != nil {
		t.Fatalf("TraceGeneration: %v", err)
	}

	// Forward: the lowered Rule leads to its Source span and to its member.
	var rule publish.TracedRule
	for _, candidate := range trace.Rules {
		if candidate.ID == tracedRuleID {
			rule = candidate
		}
	}
	if rule.ID == "" {
		t.Fatalf("the trace does not name the lowered Rule: %+v", trace.Rules)
	}
	if rule.ArtifactPath != "semantic/sales/validation.tei" {
		t.Fatalf("the Rule's Source is %q, want semantic/sales/validation.tei", rule.ArtifactPath)
	}
	if rule.Range.Start.Line == 0 || rule.Range.Start.Column == 0 {
		t.Fatalf("the Rule's Source span names no line or column: %+v", rule.Range)
	}
	if len(rule.Members) != 1 {
		t.Fatalf("the Rule's members are %v, want exactly the generated member", rule.Members)
	}

	// Reverse: the member's header names the Rule, and it is the member the
	// forward direction found. The two directions agree on the member.
	var member publish.TracedMember
	for _, candidate := range trace.Members {
		if candidate.Path == rule.Members[0] {
			member = candidate
		}
	}
	if member.Path == "" {
		t.Fatalf("the trace does not name the member the forward direction found")
	}
	if len(member.Subjects) != 1 || member.Subjects[0] != tracedRuleID {
		t.Fatalf("the member's header names %v, want [%s]", member.Subjects, tracedRuleID)
	}
	if !strings.HasPrefix(member.Path, "quantity") {
		t.Fatalf("the member path %q does not look like the generated rule file", member.Path)
	}

	// The recorded span still describes the Source the caller has: the reverse
	// direction checks the bytes rather than assuming them.
	sources := publish.TraceSource(trace, root)
	if len(sources) != 1 {
		t.Fatalf("the trace checked %d Source spans, want 1", len(sources))
	}
	if !sources[0].Matches {
		t.Fatalf("the recorded span does not match the Source: %+v", sources[0])
	}
	if sources[0].Line != rule.Range.Start.Line {
		t.Fatalf("the traced line %d differs from the recorded line %d", sources[0].Line, rule.Range.Start.Line)
	}

	// The trace of the record pair needs neither the Workspace nor a TEI
	// process: copying the published directory away from the checkout still
	// derives both directions from the two records and the members.
	copied := filepath.Join(t.TempDir(), "copied")
	if err := os.MkdirAll(copied, 0o700); err != nil {
		t.Fatal(err)
	}
	copyTree(t, dir, copied)
	detached, err := publish.TraceGeneration(copied)
	if err != nil {
		t.Fatalf("TraceGeneration on a published copy: %v", err)
	}
	if len(detached.Rules) != len(trace.Rules) || len(detached.Members) != len(trace.Members) {
		t.Fatalf("the copied trace differs: rules %d/%d members %d/%d",
			len(detached.Rules), len(trace.Rules), len(detached.Members), len(trace.Members))
	}
	var detachedRule publish.TracedRule
	for _, candidate := range detached.Rules {
		if candidate.ID == tracedRuleID {
			detachedRule = candidate
		}
	}
	if detachedRule.ID == "" || len(detachedRule.Members) != 1 {
		t.Fatalf("the copied trace does not resolve the Rule to its member: %+v", detachedRule)
	}
}

// A Workspace whose Source has moved since the generation is not reported as
// traced: the reverse direction says the bytes at the span are not the recorded
// ones, so a person does not look at a line that no longer holds the Rule.
func TestATraceReportsASourceThatMovedAfterGeneration(t *testing.T) {
	root := copyReferenceWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{tracedRuleID}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "generated")
	if _, err := app.PublishWithOptions(dir, targetgen.PublicationOptions{}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	trace, err := publish.TraceGeneration(dir)
	if err != nil {
		t.Fatalf("TraceGeneration: %v", err)
	}

	// Insert a line above the Rule's definition: the offsets and the line the
	// record names no longer hold the Rule's text.
	sourcePath := filepath.Join(root, "semantic", "sales", "validation.tei")
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	edited := append([]byte("namespace sales\n"), []byte("\n// inserted after generation\n")...)
	edited = append(edited, raw[len("namespace sales\n"):]...)
	if err := os.WriteFile(sourcePath, edited, 0o644); err != nil {
		t.Fatal(err)
	}

	sources := publish.TraceSource(trace, root)
	if len(sources) != 1 {
		t.Fatalf("the trace checked %d Source spans, want 1", len(sources))
	}
	if sources[0].Matches {
		t.Fatal("the trace reports the moved Source span as matching")
	}
	if sources[0].Reason == "" {
		t.Fatal("the trace reports a mismatch without a reason")
	}
}
