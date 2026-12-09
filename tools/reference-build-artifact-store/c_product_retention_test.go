package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
)

const productCInventoryName = "source-inventory.json"

type productCInventory struct {
	Schema          string
	SourceRevision  string
	SourceArtifacts []struct{ Path, Fingerprint string }
}

type productCGenerationRoot struct {
	manifest        string
	checkoutBinding string
}

type productCRetentionView struct {
	revision string
	retained []productCGenerationRoot
}

// checkProductCRetentionView compares a preview's basis with a fresh view
// supplied by the retention owner. It is a read-only check, not an ownership
// decision or a transaction that permits deletion.
func checkProductCRetentionView(preview, current productCRetentionView) error {
	if preview.revision == "" || preview.revision != current.revision {
		return fmt.Errorf("retention view revision changed or is missing")
	}
	if !slices.Equal(preview.retained, current.retained) {
		return fmt.Errorf("retention roots changed without a new revision")
	}
	return nil
}

func TestProductCSharedBytesStayReachableWhenOneGenerationExpires(t *testing.T) {
	root := t.TempDir()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "tei")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "./cmd/tei")
	build.Dir = repo
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build product CLI: %v\n%s", err, output)
	}
	workspace := filepath.Join(root, "workspace")
	if err := os.CopyFS(workspace, os.DirFS(filepath.Join(repo, "internal/codegen/workspaceinput/testdata/c/date"))); err != nil {
		t.Fatal(err)
	}
	outputDir := filepath.Join(root, "publication")
	storeRoot := t.TempDir()
	store, err := openLocalArtifactStore(storeRoot, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	publishAndKeep := func() (anchor string, files map[string]string, inputDigest string) {
		t.Helper()
		cmd := exec.Command(binary, "target", "-target", "c", "-source-inventory", "-no-checkout",
			"-atomic", "-workspace", workspace, "-out", outputDir)
		raw, err := cmd.Output()
		if err != nil {
			t.Fatalf("publish C product: %v", err)
		}
		var report struct {
			Result struct{ ManifestDigest string }
		}
		if err := json.Unmarshal(raw, &report); err != nil {
			t.Fatal(err)
		}
		anchor = report.Result.ManifestDigest
		keepCGenerationBlob(t, store, filepath.Join(outputDir, publish.ManifestName), anchor)
		manifest, input, exists, err := publish.ReadPrevious(outputDir)
		if err != nil || !exists {
			t.Fatalf("read publication: exists=%t, err=%v", exists, err)
		}
		inputDigest = "sha256:" + manifest.Input
		keepCGenerationBlob(t, store, filepath.Join(outputDir, publish.InputRecordName), inputDigest)
		files = make(map[string]string, len(manifest.Files))
		for _, member := range manifest.Files {
			files[member.Path] = "sha256:" + member.SHA256
			raw := keepCGenerationBlob(t, store, filepath.Join(outputDir, filepath.FromSlash(member.Path)), files[member.Path])
			if member.Path == productCInventoryName {
				var inventory productCInventory
				if err := json.Unmarshal(raw, &inventory); err != nil {
					t.Fatal(err)
				}
				for _, source := range inventory.SourceArtifacts {
					keepCGenerationBlob(t, store, filepath.Join(workspace, filepath.FromSlash(source.Path)), source.Fingerprint)
				}
			}
		}
		keepCGenerationBlob(t, store, filepath.Join(workspace, filepath.FromSlash(input.Workspace.Path)), input.Workspace.SHA256)
		return anchor, files, inputDigest
	}

	expired, oldFiles, oldInput := publishAndKeep()
	source := filepath.Join(workspace, "semantic", "rules.tei")
	oldSource, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	newSource := append(bytes.Clone(oldSource), '\n')
	if err := os.WriteFile(source, newSource, 0o600); err != nil {
		t.Fatal(err)
	}
	retained, newFiles, _ := publishAndKeep()
	for _, path := range []string{"tei_rules.c", "tei_rules.h"} {
		if oldFiles[path] == "" || oldFiles[path] != newFiles[path] {
			t.Fatalf("expected an unchanged generated file %s", path)
		}
	}
	unrelated, err := store.PutBytes([]byte("separately owned artifact"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{workspace, outputDir} {
		if err := os.Rename(path, path+"-moved"); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := openLocalArtifactStore(storeRoot, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	expiredRoot := productCGenerationRoot{manifest: expired}
	retainedRoot := productCGenerationRoot{manifest: retained}
	candidates, err := productCRetentionCandidates(reopened, expiredRoot, retainedRoot)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{expired, oldInput, oldFiles[productCInventoryName], record.Fingerprint(oldSource)}
	slices.Sort(want)
	if !slices.Equal(candidates, want) {
		t.Fatalf("candidates = %v, want %v", candidates, want)
	}
	if _, _, err := reopened.GetBytes(unrelated.Digest); err != nil {
		t.Fatalf("read-only comparison changed an unrelated object's availability: %v", err)
	}
	for _, digest := range candidates {
		if _, _, err := reopened.GetBytes(digest); err != nil {
			t.Fatalf("read-only comparison changed a candidate object's availability: %v", err)
		}
	}
	t.Run("retained lock, external input and changed file are required", func(t *testing.T) {
		get := func(digest string) []byte {
			t.Helper()
			raw, _, err := reopened.GetBytes(digest)
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		put := func(raw []byte) string {
			t.Helper()
			saved, err := reopened.PutBytes(raw)
			if err != nil {
				t.Fatal(err)
			}
			return saved.Digest
		}
		var manifest record.Manifest
		if err := json.Unmarshal(get(retained), &manifest); err != nil {
			t.Fatal(err)
		}
		var input record.InputRecord
		if err := json.Unmarshal(get("sha256:"+manifest.Input), &input); err != nil {
			t.Fatal(err)
		}
		lock := []byte("example generator lock bytes")
		executable := []byte("example generator executable bytes")
		changed := []byte("example changed file outside the Source inventory")
		input.Lock = record.Fingerprint(lock)
		input.ExternalInputs = []record.ExternalInput{{ID: "generator-executable:tei/target-generator-c",
			Version: "1.0.0", Digest: record.Fingerprint(executable)}}
		input.Commit = "0123456789abcdef0123456789abcdef01234567"
		input.Changes = []record.ChangedFile{
			{Path: "notes.md", State: record.ChangeAdded, SHA256: record.Fingerprint(changed)},
			{Path: "old-notes.md", State: record.ChangeDeleted},
		}
		raw, err := input.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		put(raw)
		manifest.Input = record.DigestHex(raw)
		raw, err = json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		locked := put(raw)
		lockedRoot := productCGenerationRoot{manifest: locked}
		if got, err := productCRetentionCandidates(reopened, expiredRoot, lockedRoot); got != nil || !errors.Is(err, errArtifactNotFound) {
			t.Fatalf("missing lock should stop the comparison: candidates=%v, err=%v", got, err)
		}
		put(lock)
		if got, err := productCRetentionCandidates(reopened, expiredRoot, lockedRoot); got != nil || !errors.Is(err, errArtifactNotFound) {
			t.Fatalf("missing executable should stop the comparison: candidates=%v, err=%v", got, err)
		}
		put(executable)
		if got, err := productCRetentionCandidates(reopened, expiredRoot, lockedRoot); got != nil || !errors.Is(err, errArtifactNotFound) {
			t.Fatalf("missing changed file should stop the comparison: candidates=%v, err=%v", got, err)
		}
		put(changed)
		reached, err := readProductCGeneration(reopened, lockedRoot)
		if err != nil || !reached[input.Lock] || !reached[input.ExternalInputs[0].Digest] || !reached[input.Changes[0].SHA256] {
			t.Fatalf("locked generation must reach the lock, executable and changed file: %v", err)
		}
	})

	_, sourceReceipt, err := reopened.GetBytes(record.Fingerprint(newSource))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(storeRoot, filepath.FromSlash(sourceReceipt.Locator)), filepath.Join(root, "held")); err != nil {
		t.Fatal(err)
	}
	if got, err := productCRetentionCandidates(reopened, expiredRoot, retainedRoot); got != nil || !errors.Is(err, errArtifactNotFound) {
		t.Fatalf("incomplete retained generation returned candidates=%v, err=%v", got, err)
	}
}

// These readers exercise the proposed reachability rule in a test. They only
// read digests and do not enumerate or delete objects from the Store.
func productCRetentionCandidates(store localArtifactStore, expired productCGenerationRoot, retained ...productCGenerationRoot) ([]string, error) {
	protected := make(map[string]bool)
	for _, root := range retained {
		reached, err := readProductCGeneration(store, root)
		if err != nil {
			return nil, fmt.Errorf("retained generation: %w", err)
		}
		for digest := range reached {
			protected[digest] = true
		}
	}
	former, err := readProductCGeneration(store, expired)
	if err != nil {
		return nil, fmt.Errorf("expired generation: %w", err)
	}
	var candidates []string
	for digest := range former {
		if !protected[digest] {
			candidates = append(candidates, digest)
		}
	}
	slices.Sort(candidates)
	return candidates, nil
}

func readProductCGeneration(store localArtifactStore, root productCGenerationRoot) (map[string]bool, error) {
	reached := make(map[string]bool)
	read := func(digest string) ([]byte, error) {
		raw, _, err := store.GetBytes(digest)
		if err == nil {
			reached[digest] = true
		}
		return raw, err
	}
	raw, err := read(root.manifest)
	if err != nil {
		return nil, err
	}
	var manifest record.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	if err := manifest.Validate(); err != nil {
		return nil, err
	}
	raw, err = read("sha256:" + manifest.Input)
	if err != nil {
		return nil, err
	}
	var input record.InputRecord
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, err
	}
	if err := input.Validate(); err != nil {
		return nil, err
	}
	if root.checkoutBinding != "" {
		if input.Commit == "" {
			return nil, fmt.Errorf("checkout binding requires a recorded Git commit")
		}
		raw, err := read(root.checkoutBinding)
		if err != nil {
			return nil, fmt.Errorf("get checkout binding: %w", err)
		}
		binding, err := decodeProductCCheckoutBinding(raw, root.manifest)
		if err != nil {
			return nil, err
		}
		if _, err := read(binding.BundleDigest); err != nil {
			return nil, fmt.Errorf("get bundled checkout: %w", err)
		}
	}
	if _, err := read(input.Workspace.SHA256); err != nil {
		return nil, err
	}
	if input.Lock != "" {
		if _, err := read(input.Lock); err != nil {
			return nil, fmt.Errorf("generation lock: %w", err)
		}
	}
	for _, external := range input.ExternalInputs {
		if _, err := read(external.Digest); err != nil {
			return nil, fmt.Errorf("external input %s: %w", external.ID, err)
		}
	}
	for _, change := range input.Changes {
		if change.State == record.ChangeDeleted {
			continue
		}
		if _, err := read(change.SHA256); err != nil {
			return nil, fmt.Errorf("changed file %s: %w", change.Path, err)
		}
	}
	var inventory productCInventory
	for _, member := range manifest.Files {
		raw, err := read("sha256:" + member.SHA256)
		if err != nil {
			return nil, err
		}
		if member.Path == productCInventoryName {
			if err := json.Unmarshal(raw, &inventory); err != nil {
				return nil, err
			}
		}
	}
	if inventory.Schema != "tei.codegen.source-inventory/draft.1" {
		return nil, fmt.Errorf("unknown or missing Source inventory")
	}
	hash := sha256.New()
	for _, source := range inventory.SourceArtifacts {
		if _, err := read(source.Fingerprint); err != nil {
			return nil, err
		}
		fmt.Fprintf(hash, "%s\x00%s\n", source.Path, source.Fingerprint)
	}
	if revision := fmt.Sprintf("sha256:%x", hash.Sum(nil)); revision != inventory.SourceRevision || revision != input.SourceRevision {
		return nil, fmt.Errorf("Source inventory and input record disagree")
	}
	return reached, nil
}
