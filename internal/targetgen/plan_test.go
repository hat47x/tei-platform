package targetgen_test

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/targetgen"
)

// A plan reports the members and the change Publish would produce and writes
// nothing: the output directory is still absent after the plan, and the plan's
// manifest digest is the digest the publish reports.
func TestPlanWithOptionsReportsThePublicationWithoutWriting(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "generated")
	planned, err := app.PlanWithOptions(outDir, targetgen.PublicationOptions{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
		t.Fatalf("a plan wrote the output directory: %v", statErr)
	}
	if planned.Manifest.Input == "" {
		t.Fatalf("plan result=%+v", planned)
	}

	written, err := app.PublishWithOptions(outDir, targetgen.PublicationOptions{})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if written.ManifestDigest != planned.ManifestDigest {
		t.Fatalf("plan manifest digest %q, publish %q", planned.ManifestDigest, written.ManifestDigest)
	}
	if len(written.Manifest.Files) != len(planned.Manifest.Files) {
		t.Fatalf("plan members %d, publish members %d", len(planned.Manifest.Files), len(written.Manifest.Files))
	}
	if _, err := os.Stat(filepath.Join(outDir, publish.ManifestName)); err != nil {
		t.Fatalf("the publish wrote no manifest: %v", err)
	}
}

// A plan against a published generation reports the same difference the next
// publish reports, so a caller can see the change before placing it.
func TestPlanWithOptionsReportsTheChangeFromThePublishedGeneration(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	first, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "generated")
	if _, err := first.Publish(outDir, false); err != nil {
		t.Fatalf("publish: %v", err)
	}
	second, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	planned, err := second.PlanWithOptions(outDir, targetgen.PublicationOptions{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	added := planned.Diff.Added
	found := false
	for _, one := range added {
		if one == "line_number_is_positive.go" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the plan does not name the added rule file: %+v", planned.Diff)
	}
	// The plan did not write the added member: the published generation is the
	// one the first publish wrote.
	if _, err := os.Stat(filepath.Join(outDir, "line_number_is_positive.go")); !os.IsNotExist(err) {
		t.Fatalf("the plan wrote the member it reported as added: %v", err)
	}
}
