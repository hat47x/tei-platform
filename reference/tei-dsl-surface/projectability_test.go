package dslsurface

import (
	"path/filepath"
	"testing"
)

// ProjectabilityBoundaries is an observation, not a decision: it names what the
// product would refuse if this source were projected. These tests fix the two
// differences D5/D6 record, and that a projected-clean source reports nothing.
func TestProjectabilityBoundariesAreReported(t *testing.T) {
	partial := lowerFiles(t, filepath.Join("fixtures", "sales.partial.dsl"))
	codes := map[string]bool{}
	for _, d := range ProjectabilityBoundaries(partial) {
		codes[d.Code] = true
	}
	if !codes["E_PRODUCT_RULE_ROW_FLAG"] {
		t.Fatalf("sales.partial: refutes-on-per-record operator not reported: %+v", ProjectabilityBoundaries(partial))
	}

	aggregates := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	codes = map[string]bool{}
	for _, d := range ProjectabilityBoundaries(aggregates) {
		codes[d.Code] = true
	}
	if !codes["E_PRODUCT_NAMESPACE"] {
		t.Fatalf("aggregates: foreign-namespace declaration not reported")
	}
}

func TestCleanSourceHasNoProjectabilityBoundary(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "concepts.demo.dsl"))
	if ds := ProjectabilityBoundaries(w); len(ds) != 0 {
		t.Fatalf("concepts.demo reports boundaries: %+v", ds)
	}
}
