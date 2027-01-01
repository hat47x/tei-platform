package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Boundary inputs of the destination order change, asked one record at a time
// of the application `tei target -build -verify` builds from the reference
// workspace. The expected answers in testdata/destination-order-change/verify
// are written by hand from the rule text (quantity positive, unit price
// positive, then non-negative) and from the agreed meaning of an absent value
// (undecided); they are not copied from the generated application.

func verifyOrderBoundary(t *testing.T, root, casesFile string, rules ...string) {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "destination-order-change", "verify", casesFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Cases []json.RawMessage `json:"cases"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	args := []string{"-workspace", root, "-out", filepath.Join(t.TempDir(), "app"),
		"-module", "example.com/boundary", "-build", "-no-checkout", "-verify", path}
	for _, rule := range rules {
		args = append(args, "-rule", rule)
	}
	code, envelope := runTarget(t, args...)
	if code != 0 || !envelope.OK || envelope.Result.Verification == nil {
		t.Fatalf("code=%d error=%+v", code, envelope.Error)
	}
	report := envelope.Result.Verification
	if report.Agreeing != len(cases.Cases) || report.NotAgreeing != 0 {
		t.Fatalf("agreeing=%d notAgreeing=%d, want %d/0: %+v", report.Agreeing, report.NotAgreeing, len(cases.Cases), report.Cases)
	}
}

func TestDestinationOrderChangeVerifiesBoundaryInputsOfTheFirstChange(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the generated application")
	}
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	document, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "edit", "unit-price.tei.md"))
	if err != nil {
		t.Fatal(err)
	}
	applyDestinationEdit(t, root, string(document))
	verifyOrderBoundary(t, root, "first-change.json", "sales.order_line.quantity_positive", "sales.order_line.unit_price_positive")
}

func TestDestinationOrderChangeVerifiesBoundaryInputsOfTheSecondChange(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the generated application")
	}
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	edit := filepath.Join("..", "..", "testdata", "destination-order-change", "edit")
	first, err := os.ReadFile(filepath.Join(edit, "unit-price.tei.md"))
	if err != nil {
		t.Fatal(err)
	}
	applyDestinationEdit(t, root, string(first))
	second, err := os.ReadFile(filepath.Join(edit, "rewrite-unit-price.tei.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "unit-price.tei.md"), second, 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const old = "uses validation sales.order_line.unit_price_positive\n"
	if strings.Count(string(content), old) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", old)
	}
	rewritten := strings.Replace(string(content), old, "uses validation sales.order_line.unit_price_non_negative\n", 1)
	if err := os.WriteFile(application, []byte(rewritten), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	body, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(body), "\n") {
		body = append(body, '\n')
	}
	body = append(body, "  - operator: sales.non_negative\n    use: tei.number.non-negative\n"...)
	if err := os.WriteFile(manifest, body, 0o644); err != nil {
		t.Fatal(err)
	}
	verifyOrderBoundary(t, root, "second-change.json", "sales.order_line.quantity_positive", "sales.order_line.unit_price_non_negative")
}
