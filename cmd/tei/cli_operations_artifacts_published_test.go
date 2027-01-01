package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/artifact"
)

// #2604: a failure after the switch says the set is published, and the evidence
// that was published with it already names the published directory.
func TestArtifactsFailureAfterPublicationSaysTheSetIsPublished(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "standard-crud", "workspace")
	outDir := t.TempDir()
	missing := filepath.Join(t.TempDir(), "no-such-dir", "verification.json")

	err := runArtifactsCommand(workspace, "ledger", outDir, false, missing)
	if err == nil || !strings.Contains(err.Error(), "already published") {
		t.Fatalf("expected a failure that says the set is published, got %v", err)
	}
	if _, _, err := artifact.ReadPublishedManifest(outDir); err != nil {
		t.Fatalf("the set must be published: %v", err)
	}
	var bundle artifact.EvidenceBundle
	if err := json.Unmarshal([]byte(readPublicationFile(t, outDir, "evidence.json")), &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.Output == nil || bundle.Output.Directory != outDir {
		t.Fatalf("evidence must name the published directory, got %+v", bundle.Output)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatalf("a temporary directory stayed: %s", entry.Name())
		}
	}
}

// #2604: the evidence lists the published files, so the next publication can
// remove its own stale ones without touching anything else.
func TestArtifactsEvidenceListsThePublishedFiles(t *testing.T) {
	outDir := t.TempDir()
	if err := runArtifactsCommand(filepath.Join("..", "..", "reference", "standard-crud", "workspace"), "ledger", outDir, false, ""); err != nil {
		t.Fatal(err)
	}
	var bundle artifact.EvidenceBundle
	if err := json.Unmarshal([]byte(readPublicationFile(t, outDir, "evidence.json")), &bundle); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	// Everything but manifest.json and evidence.json is listed.
	if bundle.Output == nil || len(bundle.Output.Files) != len(entries)-2 {
		t.Fatalf("evidence must list the published files, got %+v", bundle.Output)
	}
	for _, file := range bundle.Output.Files {
		readPublicationFile(t, outDir, file.Path)
	}
}
