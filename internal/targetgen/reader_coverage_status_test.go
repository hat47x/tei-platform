package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// A reader whose relation storage is not declared cannot establish what "every
// row" means. `tei view` reports `unestablished` for that workspace (#8693), so
// the generated application must use the same word instead of turning "nothing
// established" into "a part was read".
func TestReaderCarriesTheCoverageWordTheViewReports(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	loaded, err := workspace.LoadForGeneration(root)
	if err != nil {
		t.Fatal(err)
	}
	const readerID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	statusOf := func(t *testing.T, loaded workspace.Result) string {
		t.Helper()
		readers, err := targetgen.DeclaredReaders(loaded)
		if err != nil {
			t.Fatalf("declared readers: %v", err)
		}
		for _, reader := range readers {
			if reader.ID != readerID {
				continue
			}
			if reader.Coverage == nil {
				t.Fatalf("reader %s carries no coverage", readerID)
			}
			return reader.Coverage.Status
		}
		t.Fatalf("reader %s was not declared", readerID)
		return ""
	}
	// The reference Workspace declares the storage, so this read is complete.
	if status := statusOf(t, loaded); status != "complete" {
		t.Fatalf("reference reader status=%q, want complete", status)
	}
	// Removing the relation storage leaves nothing that says how the rows are
	// stored. The shared qualifier reports unestablished, not partial.
	for i := range loaded.World.Persistence {
		loaded.World.Persistence[i].RelationStorage = nil
	}
	if status := statusOf(t, loaded); status != "unestablished" {
		t.Fatalf("reader without relation storage status=%q, want unestablished", status)
	}
}

// The generated reader carries the word as a constant, so an application built
// from a workspace whose storage is not declared reports it rather than
// claiming that a part was read.
func TestTheGeneratedReaderNamesTheUnestablishedCoverage(t *testing.T) {
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	storagePath := filepath.Join(root, "databases", "sales-core", "relation-storage", "order-line.tei")
	if err := os.Remove(storagePath); err != nil {
		t.Fatalf("cannot remove the relation storage declaration: %v", err)
	}
	// The parent-key index only makes sense while the relation storage declares
	// the component column, so the same workspace drops it with the storage.
	mappingPath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	mapping, err := os.ReadFile(mappingPath)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(mapping), "\n") {
		if strings.Contains(line, "index order_lines_order_idx") {
			continue
		}
		kept = append(kept, line)
	}
	if err := os.WriteFile(mappingPath, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{"sales.order_line.quantity_positive"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var readerFile string
	for _, file := range app.Files {
		if strings.Contains(string(file.Content), "readerCoverageStatus") {
			readerFile = string(file.Content)
		}
	}
	if readerFile == "" {
		t.Fatal("the generation carries no reader coverage statement")
	}
	if !strings.Contains(readerFile, `const readerCoverageStatus = "unestablished"`) {
		t.Fatalf("the generated reader does not carry the unestablished coverage:\n%s", readerFile)
	}
}
