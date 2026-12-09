package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

// The SVG view is a standalone document: no renderer and no network. This test
// pins that it is well-formed XML and carries the target/placement facts.
func TestSVGDiagramOfOrderEntrySheet(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	text, err := RenderDiagram(plan, "svg")
	if err != nil {
		t.Fatalf("render svg: %v", err)
	}
	// Well-formed XML: the decoder reaches EOF without error.
	decoder := xml.NewDecoder(strings.NewReader(text))
	for {
		_, err := decoder.Token()
		if err != nil {
			if err.Error() == "EOF" || strings.Contains(err.Error(), "EOF") {
				break
			}
			t.Fatalf("svg is not well-formed XML: %v", err)
		}
	}
	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg"`,
		"infrastructure composition: order_entry",
		"aws (satisfied)",
		"order_entry.web",
		"ecs-fargate-service x2",
		"onprem (unresolved)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("svg does not contain %q", want)
		}
	}
	if strings.Contains(text, "<script") {
		t.Fatal("the SVG view loads a script; it must not need a renderer or network")
	}
}

func TestSVGDiagramIsDeterministic(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	first, err := RenderDiagram(plan, "svg")
	if err != nil {
		t.Fatal(err)
	}
	second, err := RenderDiagram(plan, "svg")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("two SVG drawings of the same plan differ")
	}
}

func TestAllFourDiagramFormatsShowTheSamePlacements(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	if len(DiagramFormats()) != 4 {
		t.Fatalf("diagram formats = %v, want four", DiagramFormats())
	}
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
