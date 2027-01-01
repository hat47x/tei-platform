package targetgen_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/targetgen"
)

// referenceApplicationForPlacement generates the reference Workspace's two
// Rules, which is the application a Host places.
func referenceApplicationForPlacement(t *testing.T) targetgen.Application {
	t.Helper()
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
	return app
}

// A placement writes its members beside the Host's own files and leaves them
// alone.
func TestPlacementWritesBesideHostFiles(t *testing.T) {
	host := t.TempDir()
	if err := os.WriteFile(filepath.Join(host, "README.md"), []byte("the Host's readme\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := referenceApplicationForPlacement(t)
	outcome, err := app.PublishWithOptions(host, targetgen.PublicationOptions{Place: true})
	if err != nil {
		t.Fatalf("place: %v", err)
	}
	if !outcome.HostAware {
		t.Fatal("the placement does not report the Host directory")
	}
	if _, err := os.Stat(filepath.Join(host, "app.go")); err != nil {
		t.Fatalf("the placement wrote no member: %v", err)
	}
	readme, err := os.ReadFile(filepath.Join(host, "README.md"))
	if err != nil || string(readme) != "the Host's readme\n" {
		t.Fatalf("the placement changed the Host's readme: %q %v", readme, err)
	}
	// The manifest names only the files the generation wrote; the Host's own
	// readme is not claimed.
	previous, _, exists, err := publish.ReadPrevious(host)
	if err != nil || !exists {
		t.Fatalf("the placement wrote no manifest: %v %v", exists, err)
	}
	for _, member := range previous.Files {
		if member.Path == "README.md" {
			t.Fatal("the placement claims the Host's readme")
		}
	}
}

// A member path the Host already holds is refused before anything is written.
func TestPlacementRefusesAHostPathItWouldOverwrite(t *testing.T) {
	host := t.TempDir()
	app := referenceApplicationForPlacement(t)
	// app.go is the generated caller, so a Host file at that path conflicts.
	if err := os.WriteFile(filepath.Join(host, "app.go"), []byte("package handwritten\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := app.PublishWithOptions(host, targetgen.PublicationOptions{Place: true})
	if !errors.Is(err, publish.ErrConflict) {
		t.Fatalf("place error=%v, want ErrConflict", err)
	}
	if _, statErr := os.Stat(filepath.Join(host, publish.ManifestName)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the refused placement wrote a manifest: %v", statErr)
	}
	if body, _ := os.ReadFile(filepath.Join(host, "app.go")); string(body) != "package handwritten\n" {
		t.Fatalf("the refused placement changed the Host's file: %q", body)
	}
}

// A plan of a placement writes nothing.
func TestPlacementPlanWritesNothing(t *testing.T) {
	host := t.TempDir()
	app := referenceApplicationForPlacement(t)
	planned, err := app.PlanWithOptions(host, targetgen.PublicationOptions{Place: true})
	if err != nil {
		t.Fatalf("plan place: %v", err)
	}
	if _, err := os.Stat(filepath.Join(host, "app.go")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a placement plan wrote a member: %v", err)
	}
	if !planned.HostAware {
		t.Fatal("the placement plan does not report the Host directory")
	}
}

// A placement never takes over the Host's module files, even when the build
// produced module files for the generation.
func TestPlacementRefusesToTakeOverTheHostsModule(t *testing.T) {
	host := t.TempDir()
	if err := os.WriteFile(filepath.Join(host, "go.mod"), []byte("module host.example/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := referenceApplicationForPlacement(t)
	_, err := app.PublishWithOptions(host, targetgen.PublicationOptions{
		Place: true,
		GoMod: []byte("module example.com/generated\n\ngo 1.25\n"),
	})
	if err == nil || !strings.Contains(err.Error(), "does not take over a Host's module files") {
		t.Fatalf("place error=%v", err)
	}
}
