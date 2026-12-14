package main

import (
	"strings"
	"testing"
)

// The ASCII drawing is the third view of one plan. It must show the same
// targets, requirement answers and placements as the other two views.
func TestASCIIDiagramOfOrderEntrySheet(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	text, err := RenderDiagram(plan, "ascii")
	if err != nil {
		t.Fatalf("render ascii: %v", err)
	}
	for _, want := range []string{
		"plan order_entry",
		"  target aws (satisfied)",
		"    requirements",
		"      availability satisfied (multi-availability-zone)",
		"    placements",
		"      order_entry.web ecs-fargate-service x2",
		"  target onprem (unresolved)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ascii diagram does not contain %q:\n%s", want, text)
		}
	}
}

func TestAllDiagramFormatsShowTheSamePlacements(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	for _, format := range DiagramFormats() {
		text, err := RenderDiagram(plan, format)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		for _, tv := range plan.Targets {
			for _, placement := range tv.Placements {
				if !strings.Contains(text, placement.ID) {
					t.Fatalf("%s omits placement %s", format, placement.ID)
				}
			}
		}
	}
}
