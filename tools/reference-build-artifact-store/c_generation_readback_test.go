package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Read just the fields a consumer of the C receipt needs. The consumer
// does not call the generator, workspace loader, or Source Index.
type cGenerationReceipt struct {
	Schema          string
	Outcome         string
	Files           map[string]string
	WorkspaceOrigin struct {
		SourceRevision string
		Workspace      struct {
			Path   string
			SHA256 string
		}
		SourceArtifacts []struct {
			Path        string
			Fingerprint string
		}
	}
}

func TestCGenerationReadbackSurvivesRepublication(t *testing.T) {
	root := t.TempDir()
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "cgen")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "./tools/reference-rule-c-generator")
	build.Dir = repo
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build C reference CLI: %v\n%s", err, output)
	}

	workspace := filepath.Join(root, "workspace")
	fixture := filepath.Join(repo, "internal", "codegen", "workspaceinput", "testdata", "c", "date")
	if err := os.CopyFS(workspace, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	storeRoot := filepath.Join(root, "store")
	if err := os.Mkdir(storeRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := openLocalArtifactStore(storeRoot, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(root, "published")
	receiptPath := filepath.Join(outputDir, "receipt.json")
	publishAndKeep := func() string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(binary, "-workspace", workspace, "-workspace-origin",
			"-out", outputDir, "-artifact-out", receiptPath)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("publish C reference bundle: %v\n%s", err, stderr.String())
		}
		var report struct{ ArtifactDigest string }
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		raw := keepCGenerationBlob(t, store, receiptPath, report.ArtifactDigest)
		var receipt cGenerationReceipt
		if err := json.Unmarshal(raw, &receipt); err != nil {
			t.Fatal(err)
		}
		origin := receipt.WorkspaceOrigin
		if receipt.Schema != "tei.reference.rule-c-generation/v1" || receipt.Outcome != "generated" ||
			len(receipt.Files) != 2 || len(origin.SourceArtifacts) != 2 {
			t.Fatalf("unexpected C reference generation: %+v", receipt)
		}
		for path, digest := range receipt.Files {
			keepCGenerationBlob(t, store, filepath.Join(outputDir, filepath.FromSlash(path)), digest)
		}
		keepCGenerationBlob(t, store, filepath.Join(workspace, filepath.FromSlash(origin.Workspace.Path)), origin.Workspace.SHA256)
		for _, artifact := range origin.SourceArtifacts {
			keepCGenerationBlob(t, store, filepath.Join(workspace, filepath.FromSlash(artifact.Path)), artifact.Fingerprint)
		}
		return report.ArtifactDigest
	}

	beforeDigest := publishAndKeep()
	declaration := filepath.Join(workspace, "semantic", "rules.tei")
	beforeSource, err := os.ReadFile(declaration)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(declaration, append(bytes.Clone(beforeSource), '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	afterDigest := publishAndKeep()

	// Set both mutable locations aside before opening the independent reader.
	for _, location := range []string{workspace, outputDir} {
		if err := os.Rename(location, location+"-moved"); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := openLocalArtifactStore(storeRoot, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	before, err := readStoredCGeneration(reopened, beforeDigest)
	if err != nil {
		t.Fatalf("read original generation: %v", err)
	}
	after, err := readStoredCGeneration(reopened, afterDigest)
	if err != nil {
		t.Fatalf("read replacement generation: %v", err)
	}
	if beforeDigest == afterDigest || !maps.Equal(before.Files, after.Files) ||
		before.WorkspaceOrigin.SourceRevision == after.WorkspaceOrigin.SourceRevision {
		t.Fatal("expected distinct Source revisions with the same C files")
	}

	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(beforeSource))
	_, stored, err := reopened.GetBytes(digest)
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(storeRoot, filepath.FromSlash(stored.Locator))
	held := filepath.Join(root, "held-source")
	if err := os.Rename(original, held); err != nil {
		t.Fatal(err)
	}
	if _, err := readStoredCGeneration(reopened, beforeDigest); !errors.Is(err, errArtifactNotFound) {
		t.Fatalf("missing historical Source: %v", err)
	}
	if _, err := readStoredCGeneration(reopened, afterDigest); err != nil {
		t.Fatalf("replacement depends on the missing historical bytes: %v", err)
	}

	if err := os.WriteFile(original, []byte("incorrect bytes under the historical digest"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readStoredCGeneration(reopened, beforeDigest); !errors.Is(err, errArtifactCorrupt) {
		t.Fatalf("corrupt historical Source: %v", err)
	}
}

func keepCGenerationBlob(t *testing.T, store localArtifactStore, file, expected string) []byte {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if digest := fmt.Sprintf("sha256:%x", sha256.Sum256(raw)); digest != expected {
		t.Fatalf("%s: got %s, expected %s", file, digest, expected)
	}
	if _, err := store.PutBytes(raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func readStoredCGeneration(store localArtifactStore, expectedReceipt string) (cGenerationReceipt, error) {
	var receipt cGenerationReceipt
	raw, _, err := store.GetBytes(expectedReceipt)
	if err != nil {
		return receipt, err
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		return receipt, err
	}
	for path, digest := range receipt.Files {
		if _, _, err := store.GetBytes(digest); err != nil {
			return receipt, fmt.Errorf("output %s: %w", path, err)
		}
	}
	origin := receipt.WorkspaceOrigin
	if _, _, err := store.GetBytes(origin.Workspace.SHA256); err != nil {
		return receipt, fmt.Errorf("Workspace manifest: %w", err)
	}
	hash := sha256.New()
	for _, artifact := range origin.SourceArtifacts {
		if _, _, err := store.GetBytes(artifact.Fingerprint); err != nil {
			return receipt, fmt.Errorf("Source %s: %w", artifact.Path, err)
		}
		fmt.Fprintf(hash, "%s\x00%s\n", artifact.Path, artifact.Fingerprint)
	}
	if revision := fmt.Sprintf("sha256:%x", hash.Sum(nil)); revision != origin.SourceRevision {
		return receipt, fmt.Errorf("Source revision: got %s, expected %s", revision, origin.SourceRevision)
	}
	return receipt, nil
}
