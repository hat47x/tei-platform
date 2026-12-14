package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

// The DSL surface projects a one-concept Workspace (type values, a macro-made
// Data, a Relation with a qualified key, an selected operator and a rule). The
// projection must pass the product's own validate, not only load back. This test
// runs the product validate entry on the checked-in projection so a product-side
// change that would reject the projection fails in the product suite itself,
// rather than only at the reference boundary.
func TestProjectedOneConceptWorkspaceValidates(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "workspace-one-concept")
	var report bytes.Buffer
	code, err := validateWorkspace(&report, root)
	if err != nil {
		t.Fatalf("validate returned an error: %v", err)
	}
	if code != 0 {
		t.Fatalf("tei validate refused the projected Workspace (exit %d):\n%s", code, report.String())
	}
}
