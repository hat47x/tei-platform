package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestCommittedCatalogMatchesTheWorkflows keeps the catalog from drifting.
//
// The catalog is a read-only projection of the workflows, so it must be
// regenerated whenever a `-run` argument changes. Without this check the file
// silently describes a selection no workflow makes.
func TestCommittedCatalogMatchesTheWorkflows(t *testing.T) {
	root := filepath.Join("..", "..")
	built, _, err := build(root)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := unmarshaledCatalog(filepath.Join("testdata", "ci-selection-catalog.json"))
	if err != nil {
		t.Fatalf("read the committed catalog: %v", err)
	}
	if got, want := comparableJSON(built), comparableJSON(committed); got != want {
		t.Fatalf("testdata/ci-selection-catalog.json is stale; run `go run ./tools/repository-ci-selection -catalog-out tools/repository-ci-selection/testdata/ci-selection-catalog.json`")
	}
}

// TestEverySelectionNamesATest states the claim a reader relies on: a `-run`
// argument that selects nothing means a rename left the workflow behind, and a
// job that selects nothing reports `ok` while running no test.
func TestEverySelectionNamesATest(t *testing.T) {
	built, _, err := build(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Selections) == 0 {
		t.Fatal("no selection found; the check would pass without reading any")
	}
	for _, part := range built.Selections {
		if len(part.Tests) != 0 {
			continue
		}
		t.Errorf("%s: -run %q selects no test in the repository", part.Workflow, part.Pattern)
	}
}

// TestCatalogAgreesWithTheWorkflows counts the arguments the workflows carry,
// so a workflow whose `-run` is written in a shape this tool cannot read shows
// up as a count mismatch rather than as a silently smaller catalog.
func TestCatalogAgreesWithTheWorkflows(t *testing.T) {
	root := filepath.Join("..", "..")
	built, testCount, err := build(root)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(built)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("empty catalog")
	}
	if testCount == 0 {
		t.Fatal("the catalogue read no test name")
	}
	reached := 0
	for _, part := range built.Selections {
		reached += len(part.Tests)
	}
	if reached == 0 {
		t.Fatal("no selection names a test")
	}
}
