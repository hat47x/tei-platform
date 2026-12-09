package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// A Workspace the product refuses to read is not one to generate from.
//
// The failure being prevented is specific: a query realization that maps a
// result column to an Attribute outside the Query's result Data. The product
// reports it as CONTRACT_QUERY_SQL_RESULT_ATTRIBUTE_OUTSIDE_RESULT_DATA and
// refuses the read; a generation that ignored it would emit a reader filling
// an Attribute the Workspace never declared, and the failure would appear at
// run time in the generated program.
func TestAGenerationRefusesAWorkspaceTheProductRejects(t *testing.T) {
	root := copyReferenceWorkspace(t)
	// Rewrite the shipped realization so one column maps to an Attribute that
	// is not part of the Query's result Data. The expected diagnostic is the
	// product's own code, not a message this test invents.
	declaration := filepath.Join(root, "databases", "sales-core", "query-realizations",
		"order-line-find-by-order.tei")
	raw, err := os.ReadFile(declaration)
	if err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	const good = "column item_code -> sales.order_line.item_code"
	const bad = "column item_code -> sales.order_line.undeclared_attribute"
	if !strings.Contains(string(raw), good) {
		t.Fatalf("the declaration does not carry the mapping the test rewrites:\n%s", raw)
	}
	revised := strings.Replace(string(raw), good, bad, 1)
	if err := os.WriteFile(declaration, []byte(revised), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.line_number_positive"},
	})
	if err == nil {
		t.Fatal("a generation from a Workspace the product rejects succeeded")
	}
	if !strings.Contains(err.Error(), "does not validate") {
		t.Fatalf("the refusal does not say the Workspace does not validate:\n%v", err)
	}
	if !strings.Contains(err.Error(), "CONTRACT_QUERY_SQL_RESULT_ATTRIBUTE_OUTSIDE_RESULT_DATA") {
		t.Fatalf("the refusal does not name the product's diagnostic:\n%v", err)
	}
}

// A Workspace the product reads with warnings only still generates, and the
// warnings are carried so a caller can report them. A warning is not a refusal.
func TestAGenerationCarriesTheWorkspaceWarnings(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive"},
	})
	if err != nil {
		t.Fatalf("the shipped Workspace did not generate: %v", err)
	}
	// The shipped Workspace reports warnings (declared rules without a
	// physical constraint, historical contracts with no current definition).
	if len(app.Warnings) == 0 {
		t.Fatal("the shipped Workspace reports warnings, but the generation carried none")
	}
	for _, warning := range app.Warnings {
		if !strings.Contains(warning, ":") {
			t.Fatalf("a carried warning names no diagnostic code: %q", warning)
		}
	}
}

// copyReferenceWorkspace copies the shipped reference Workspace into a
// temporary directory so a test can rewrite one file.
func copyReferenceWorkspace(t *testing.T) string {
	t.Helper()
	source := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(source, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	destination := t.TempDir()
	err := filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o600)
	})
	if err != nil {
		t.Fatalf("copy the reference Workspace: %v", err)
	}
	return destination
}
