package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"tei/internal/syntax"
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

// The read-only CLI observation path also answers from the projected Workspace:
// the same fixture the product validate accepts decides through tei dsl.
func TestDslWorkspaceDecidesProjectedOneConcept(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")
	out := &bytes.Buffer{}
	code, err := runDslCommand([]string{
		"-workspace", filepath.Join(fixtureDir, "workspace-one-concept"),
		"-namespace", "demo",
		"-rows", filepath.Join(fixtureDir, "one-concept.rows.json"),
		"-decide", "demo.pair.qty_positive",
		"-json",
	}, out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	var decision struct {
		Rule  string `json:"rule"`
		State string `json:"state"`
	}
	if err := json.Unmarshal(out.Bytes(), &decision); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if decision.Rule != "demo.pair.qty_positive" || decision.State != "satisfied" {
		t.Fatalf("decision = %+v", decision)
	}
}

// The product CLI can also print the projection it uses: -project-native and
// -project write the same native and authoring surfaces the reference projects,
// and the printed native text must be readable by the product parser.
func TestDslProjectNativeIsReadableByTheProductParser(t *testing.T) {
	out := &bytes.Buffer{}
	code, err := runDslCommand([]string{
		"-file", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "integration.demo.dsl"),
		"-project-native",
	}, out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	parsed, parseErr := syntax.NewParser(out.String()).ParseSemanticFile()
	if parseErr != nil {
		t.Fatalf("product parser refused the printed native surface: %v\n%s", parseErr, out.String())
	}
	names := map[string]bool{}
	for _, data := range parsed.Data {
		names[string(data.ID)] = true
	}
	for _, want := range []string{"demo.line", "demo.ticket"} {
		if !names[want] {
			t.Fatalf("parsed data missing %q; got %v", want, names)
		}
	}
}
