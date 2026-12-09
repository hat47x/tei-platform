package main

import (
	"strings"
	"testing"
)

// Drawing one target is a view of the same plan: the fingerprint does not
// change, and the other targets are absent from the drawing.
func TestPlanForTargetRestrictsOneDrawing(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	full, err := PlanFingerprint(plan)
	if err != nil {
		t.Fatal(err)
	}
	filtered, err := planForTarget(plan, "gcp")
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Targets) != 1 || filtered.Targets[0].Target != "gcp" {
		t.Fatalf("filtered plan targets: %#v", filtered.Targets)
	}
	// The plan keeps every target; only the drawing is restricted.
	if len(plan.Targets) != 3 {
		t.Fatalf("the original plan was mutated: %d targets", len(plan.Targets))
	}
	originalFingerprint, err := PlanFingerprint(plan)
	if err != nil {
		t.Fatal(err)
	}
	if originalFingerprint != full {
		t.Fatalf("filtering mutated the original plan fingerprint: %s vs %s", originalFingerprint, full)
	}
	text, err := RenderDiagram(filtered, "ascii")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "target gcp") {
		t.Fatalf("drawing does not contain gcp:\n%s", text)
	}
	if strings.Contains(text, "target aws") || strings.Contains(text, "target onprem") {
		t.Fatalf("drawing contains a target that was filtered out:\n%s", text)
	}
}

func TestPlanForTargetRefusesUnknownTarget(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	_, err := planForTarget(plan, "azure")
	refusal, ok := err.(*Refusal)
	if !ok || refusal.Code != "TARGET_NOT_IN_PLAN" {
		t.Fatalf("refusal = %#v", err)
	}
	// An empty target means "all targets" and is not a refusal.
	same, err := planForTarget(plan, "")
	if err != nil || len(same.Targets) != len(plan.Targets) {
		t.Fatalf("empty target: %#v %v", same.Targets, err)
	}
}

// The CLI carries the target in its result and writes the filtered drawing.
func TestRunDiagramTargetFilter(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	rawPlan, err := canonicalJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	planPath := dir + "/plan.json"
	if err := writeText(planPath, string(rawPlan)); err != nil {
		t.Fatal(err)
	}
	envelope := runDiagram([]string{"-plan", planPath, "-format", "mermaid", "-target", "aws"})
	if !envelope.OK {
		t.Fatalf("diagram was refused: %#v", envelope.Error)
	}
	result, ok := envelope.Result.(diagramResult)
	if !ok {
		t.Fatalf("diagram result is %T", envelope.Result)
	}
	if result.Target != "aws" {
		t.Fatalf("result target = %q", result.Target)
	}
	if strings.Contains(result.Diagram, "target_gcp") || strings.Contains(result.Diagram, "target_onprem") {
		t.Fatalf("filtered diagram renders other targets:\n%s", result.Diagram)
	}
}
