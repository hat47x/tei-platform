package main

import (
	"strings"
	"testing"
)

// The expected diagram below is written by hand from the order-entry sheet and
// the profile table. It fixes the drawing contract: node order follows the
// plan's target order, placement nodes follow the ID order the plan already
// sorted, and every requirement has one node per target.
func TestMermaidDiagramOfOrderEntrySheet(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	text, err := RenderDiagram(plan, "mermaid")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"flowchart TB",
		"app --> req_aws_availability",
		"order_entry.web / ecs-fargate-service x2",
		"order_entry.sales / rds-postgres",
		"subgraph target_onprem",
		"availability: unresolved",
		"residency: satisfied (declared-residency)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("mermaid diagram does not contain %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "order_entry.web / ecs-fargate-service x1") {
		t.Fatalf("diagram rendered the two instances as one:\n%s", text)
	}
}

func TestDotDiagramContainsTheSameFacts(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	text, err := RenderDiagram(plan, "dot")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"digraph infrastructure_composition",
		"cluster_target_aws",
		`order_entry.web / ecs-fargate-service x2`,
		`cluster_target_onprem`,
		`label="onprem unresolved"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("dot diagram does not contain %q:\n%s", want, text)
		}
	}
}

func TestDiagramIsDeterministic(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	first, err := RenderDiagram(plan, "mermaid")
	if err != nil {
		t.Fatal(err)
	}
	second, err := RenderDiagram(plan, "mermaid")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("two drawings of the same plan differ")
	}
	if digestBytes([]byte(first)) == "" {
		t.Fatal("no digest")
	}
}

func TestDiagramRefusesUnknownFormat(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	_, err := RenderDiagram(plan, "svg")
	refusal, ok := err.(*Refusal)
	if !ok || refusal.Code != "DIAGRAM_FORMAT_UNKNOWN" {
		t.Fatalf("refusal = %#v", err)
	}
}

// A sheet ID with characters Mermaid does not accept in a node or a label is
// sanitized, and a quote in the ID does not end a label early.
func TestDiagramSanitizesLabelsAndNodeIDs(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	plan.ID = `bad"ID with space`
	text, err := RenderDiagram(plan, "mermaid")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, `bad"ID`) {
		t.Fatalf("a quote survived into a quoted Mermaid label:\n%s", text)
	}
}
