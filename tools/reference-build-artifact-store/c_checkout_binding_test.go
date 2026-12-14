package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/targetgen"
)

// productCCheckoutBinding is a reference record for locating a retained
// checkout base. The generation manifest stays independently immutable.
type productCCheckoutBinding struct {
	Schema       string `json:"schema"`
	Generation   string `json:"generation"`
	BundleDigest string `json:"bundleDigest"`
}

func TestProductCCheckoutRequiresTheRecordedCommit(t *testing.T) {
	origin := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, raw)
		}
		return strings.TrimSpace(string(raw))
	}
	git(origin, "init", "-q")
	git(origin, "config", "core.autocrlf", "false")
	fixture := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "date")
	if err := os.CopyFS(origin, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join("semantic", "rules.tei")
	expectedSource, err := os.ReadFile(filepath.Join(origin, source))
	if err != nil {
		t.Fatal(err)
	}
	git(origin, "add", "--all")
	commit := func(message string) string {
		t.Helper()
		git(origin, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
			"-c", "commit.gpgsign=false", "commit", "-qm", message, "--allow-empty")
		return git(origin, "rev-parse", "HEAD")
	}
	store, err := openLocalArtifactStore(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	put := func(raw []byte) string {
		t.Helper()
		receipt, err := store.PutBytes(raw)
		if err != nil {
			t.Fatal(err)
		}
		return receipt.Digest
	}
	bundle := func() string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "base.bundle")
		git(origin, "bundle", "create", path, "HEAD")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return put(raw)
	}
	putJSON := func(value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return put(raw)
	}
	generate := func(expectedCommit string) (string, string) {
		t.Helper()
		app, err := targetgen.GenerateC(targetgen.Options{Root: origin, ObserveCheckout: true})
		if err != nil {
			t.Fatal(err)
		}
		if app.Input.Commit != expectedCommit {
			t.Fatalf("unexpected observed commit: %s", app.Input.Commit)
		}
		output := filepath.Join(t.TempDir(), "publication")
		outcome, err := app.PublishOptions(output, targetgen.CPublishOptions{SourceInventory: true, Atomic: true})
		if err != nil {
			t.Fatal(err)
		}
		anchor, inputDigest := outcome.ManifestDigest, "sha256:"+outcome.Manifest.Input
		keepCGenerationBlob(t, store, filepath.Join(output, publish.ManifestName), anchor)
		keepCGenerationBlob(t, store, filepath.Join(output, publish.InputRecordName), inputDigest)
		keepCGenerationBlob(t, store, filepath.Join(origin, app.Input.Workspace.Path), app.Input.Workspace.SHA256)
		for _, member := range outcome.Manifest.Files {
			raw := keepCGenerationBlob(t, store, filepath.Join(output, member.Path), "sha256:"+member.SHA256)
			if member.Path == productCInventoryName {
				var inventory productCInventory
				if err := json.Unmarshal(raw, &inventory); err != nil {
					t.Fatal(err)
				}
				for _, source := range inventory.SourceArtifacts {
					keepCGenerationBlob(t, store, filepath.Join(origin, source.Path), source.Fingerprint)
				}
			}
		}
		return anchor, inputDigest
	}

	wanted := commit("recorded base")
	wantedBundle := bundle()
	generation, generatedInput := generate(wanted)
	if err := os.WriteFile(filepath.Join(origin, source), append(bytes.Clone(expectedSource), '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	sharedGeneration, _ := generate(wanted)
	if err := os.WriteFile(filepath.Join(origin, source), expectedSource, 0o600); err != nil {
		t.Fatal(err)
	}
	other := commit("different commit with exactly the same tree")
	otherBundle := bundle()
	otherGeneration, _ := generate(other)
	if wanted == other || git(origin, "rev-parse", wanted+"^{tree}") != git(origin, "rev-parse", other+"^{tree}") {
		t.Fatal("fixture needs distinct Git commits with identical trees")
	}

	bind := func(manifest, base string) string {
		return putJSON(productCCheckoutBinding{"tei.reference.c-checkout-binding/v0", manifest, base})
	}
	expired := productCGenerationRoot{manifest: generation, checkoutBinding: bind(generation, wantedBundle)}
	shared := productCGenerationRoot{manifest: sharedGeneration, checkoutBinding: bind(sharedGeneration, wantedBundle)}
	independent := productCGenerationRoot{manifest: otherGeneration, checkoutBinding: bind(otherGeneration, otherBundle)}
	t.Run("only the final reference releases the bundle", func(t *testing.T) {
		want := []string{generation, generatedInput, expired.checkoutBinding}
		slices.Sort(want)
		got, err := productCRetentionCandidates(store, expired, independent, shared)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("shared bundle: candidates=%v want=%v err=%v", got, want, err)
		}
		want = append(want, wantedBundle)
		slices.Sort(want)
		got, err = productCRetentionCandidates(store, expired, independent)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("unshared bundle: candidates=%v want=%v err=%v", got, want, err)
		}
	})
	t.Run("a new retained generation invalidates the earlier preview", func(t *testing.T) {
		preview := productCRetentionView{revision: "retention/1", retained: []productCGenerationRoot{independent}}
		candidates, err := productCRetentionCandidates(store, expired, preview.retained...)
		if err != nil || !slices.Contains(candidates, wantedBundle) {
			t.Fatalf("expected the bundle in the original comparison: candidates=%v err=%v", candidates, err)
		}
		if err := checkProductCRetentionView(preview, preview); err != nil {
			t.Fatal(err)
		}
		current := productCRetentionView{revision: "retention/2", retained: []productCGenerationRoot{independent, shared}}
		if err := checkProductCRetentionView(preview, current); err == nil {
			t.Fatal("the earlier comparison was accepted after a retaining generation was added")
		}
		candidates, err = productCRetentionCandidates(store, expired, current.retained...)
		if err != nil || slices.Contains(candidates, wantedBundle) {
			t.Fatalf("fresh comparison did not protect the newly shared bundle: candidates=%v err=%v", candidates, err)
		}
		if err := checkProductCRetentionView(preview, productCRetentionView{revision: current.revision, retained: preview.retained}); err == nil {
			t.Fatal("a new revision reused the earlier calculation for the same list")
		}
		current.revision = preview.revision
		if err := checkProductCRetentionView(preview, current); err == nil {
			t.Fatal("changed roots with a reused revision were accepted")
		}
	})
	t.Run("missing retained bundle stops the comparison", func(t *testing.T) {
		missing := productCGenerationRoot{manifest: sharedGeneration,
			checkoutBinding: bind(sharedGeneration, record.Fingerprint([]byte("unavailable")))}
		got, err := productCRetentionCandidates(store, expired, independent, missing)
		if got != nil || !errors.Is(err, errArtifactNotFound) {
			t.Fatalf("missing bundle: candidates=%v err=%v", got, err)
		}
	})
	for _, tc := range []struct {
		name, anchor, wantError string
	}{
		{"exact", bind(generation, wantedBundle), ""},
		{"other commit with the same tree", bind(generation, otherBundle), "bundled HEAD differs from the recorded commit"},
		{"other generation", bind(otherGeneration, wantedBundle), "checkout binding names another generation"},
		{"missing bundle", bind(generation, record.Fingerprint([]byte("unavailable"))), "get bundled checkout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			git(dir, "init", "-q")
			git(dir, "config", "core.autocrlf", "false")
			err := materializeProductCCheckout(store, tc.anchor, generation, dir)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("checkout returned %v, want %q", err, tc.wantError)
				}
				if _, err := os.Lstat(filepath.Join(dir, source)); !os.IsNotExist(err) {
					t.Fatalf("refused checkout materialized a source file: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if head := git(dir, "rev-parse", "HEAD"); head != wanted {
				t.Fatalf("restored HEAD %s, want %s", head, wanted)
			}
			raw, err := os.ReadFile(filepath.Join(dir, source))
			if err != nil || !bytes.Equal(raw, expectedSource) {
				t.Fatalf("restored source = %q, err=%v", raw, err)
			}
		})
	}
}

func materializeProductCCheckout(store localArtifactStore, bindingDigest, generation, dir string) error {
	raw, _, err := store.GetBytes(bindingDigest)
	if err != nil {
		return err
	}
	binding, err := decodeProductCCheckoutBinding(raw, generation)
	if err != nil {
		return err
	}
	raw, _, err = store.GetBytes(generation)
	if err != nil {
		return err
	}
	var manifest record.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	if err := manifest.Validate(); err != nil {
		return err
	}
	raw, _, err = store.GetBytes("sha256:" + manifest.Input)
	if err != nil {
		return err
	}
	var input record.InputRecord
	if err := json.Unmarshal(raw, &input); err != nil {
		return err
	}
	if err := input.Validate(); err != nil {
		return err
	}
	if input.Commit == "" {
		return fmt.Errorf("generation did not record a Git commit")
	}

	raw, _, err = store.GetBytes(binding.BundleDigest)
	if err != nil {
		return fmt.Errorf("get bundled checkout: %w", err)
	}
	path := filepath.Join(dir, ".git", "replay.bundle")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return err
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		raw, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %v: %w\n%s", args, err, raw)
		}
		return strings.TrimSpace(string(raw)), nil
	}
	if _, err := run("bundle", "verify", path); err != nil {
		return err
	}
	if _, err := run("fetch", "-q", "--no-tags", path, "HEAD"); err != nil {
		return err
	}
	commit, err := run("rev-parse", "FETCH_HEAD^{commit}")
	if err != nil {
		return err
	}
	if commit != input.Commit {
		return fmt.Errorf("bundled HEAD differs from the recorded commit")
	}
	_, err = run("checkout", "-q", "--detach", commit)
	return err
}

func decodeProductCCheckoutBinding(raw []byte, generation string) (productCCheckoutBinding, error) {
	var binding productCCheckoutBinding
	if err := json.Unmarshal(raw, &binding); err != nil {
		return binding, err
	}
	if binding.Schema != "tei.reference.c-checkout-binding/v0" || binding.Generation != generation {
		return binding, fmt.Errorf("checkout binding names another generation or has an unsupported schema")
	}
	return binding, nil
}
