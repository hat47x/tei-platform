package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
)

func TestTargetCommandCSourceInventoryPublication(t *testing.T) {
	root := t.TempDir()
	workspaceDir := filepath.Join(root, "workspace")
	fixture := filepath.Join("..", "..", "internal", "codegen", "workspaceinput", "testdata", "c", "date")
	if err := os.CopyFS(workspaceDir, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	run := func(dir string, flags ...string) (int, string) {
		t.Helper()
		args := append([]string{"-workspace", workspaceDir, "-no-checkout", "-out", dir}, flags...)
		var stdout strings.Builder
		code, err := runTargetCommand(args, &stdout)
		if err != nil {
			t.Fatal(err)
		}
		return code, stdout.String()
	}
	requireC := func(dir string, flags ...string) targetResult {
		t.Helper()
		args := append([]string{"-target", "c"}, flags...)
		code, result := run(dir, args...)
		if code != 0 {
			t.Fatalf("exit=%d, result=%s", code, result)
		}
		var envelope struct{ Result targetResult }
		if err := json.Unmarshal([]byte(result), &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Result
	}

	defaultDir := filepath.Join(root, "default")
	normalDir := filepath.Join(root, "normal")
	optedDir := filepath.Join(root, "opted")
	if result := requireC(defaultDir); result.ManifestDigest != "" {
		t.Fatalf("default result reported a manifest digest: %s", result.ManifestDigest)
	}
	for _, publishCase := range []struct {
		dir   string
		flags []string
	}{
		{normalDir, []string{"-source-inventory"}},
		{optedDir, []string{"-source-inventory", "-atomic"}},
	} {
		result := requireC(publishCase.dir, publishCase.flags...)
		manifest := readGenerationFile(t, publishCase.dir, publish.ManifestName)
		if want := fmt.Sprintf("sha256:%x", sha256.Sum256(manifest)); result.ManifestDigest != want {
			t.Fatalf("manifest digest = %q, want %q", result.ManifestDigest, want)
		}
	}
	legacy, _, exists, err := publish.ReadPrevious(defaultDir)
	if err != nil || !exists {
		t.Fatalf("read default generation: exists=%t err=%v", exists, err)
	}
	extended, input, exists, err := publish.ReadPrevious(optedDir)
	if err != nil || !exists {
		t.Fatalf("existing reader could not read the extended publication: exists=%t err=%v", exists, err)
	}
	without := readGenerationFile(t, defaultDir, "input-record.json")
	with := readGenerationFile(t, optedDir, "input-record.json")
	if !bytes.Equal(without, with) || legacy.Input != extended.Input {
		t.Fatal("publishing the inventory changed the bytes of the input record")
	}
	digests := func(dir string) map[string]string {
		m := map[string]string{}
		for _, path := range []string{"tei_rules.c", "tei_rules.h"} {
			m[path] = fmt.Sprintf("%x", sha256.Sum256(readGenerationFile(t, dir, path)))
		}
		return m
	}
	if !maps.Equal(digests(defaultDir), digests(optedDir)) {
		t.Fatal("the inventory changed the generated C")
	}

	const name = "source-inventory.json"
	raw := readGenerationFile(t, optedDir, name)
	manifestHash := fmt.Sprintf("%x", sha256.Sum256(raw))
	found := false
	for _, member := range extended.Files {
		if member.Path == name {
			found = member.SHA256 == manifestHash
		}
	}
	if !found || len(extended.Files) != len(legacy.Files)+1 {
		t.Fatalf("unexpected published members: %+v", extended.Files)
	}
	ordinary := requireC(normalDir)
	retired, _, exists, err := publish.ReadPrevious(normalDir)
	if err != nil || !exists || !slices.Equal(retired.Files, legacy.Files) {
		t.Fatalf("new ordinary manifest still names the retired inventory: exists=%t manifest=%+v err=%v", exists, retired, err)
	}
	if !slices.Equal(ordinary.Diff.Removed, []string{name}) {
		t.Fatalf("removed members = %v, want %s", ordinary.Diff.Removed, name)
	}
	if !bytes.Equal(readGenerationFile(t, normalDir, name), raw) {
		t.Fatal("ordinary publication did not preserve the retired file")
	}

	var inventory struct {
		Schema          string
		SourceRevision  string
		SourceArtifacts []struct{ Path, Fingerprint string }
	}
	if err := json.Unmarshal(raw, &inventory); err != nil {
		t.Fatal(err)
	}
	paths := []string{"semantic/movement.tei.md", "semantic/rules.tei"}
	if inventory.Schema != "tei.codegen.source-inventory/draft.1" || len(inventory.SourceArtifacts) != len(paths) {
		t.Fatalf("invalid source inventory: %+v", inventory)
	}
	hash := sha256.New()
	for i, path := range paths {
		source := readGenerationFile(t, workspaceDir, filepath.FromSlash(path))
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256(source))
		item := inventory.SourceArtifacts[i]
		if item.Path != path || item.Fingerprint != digest {
			t.Fatalf("inventory member %+v, want %s %s", item, path, digest)
		}
		fmt.Fprintf(hash, "%s\x00%s\n", path, digest)
	}
	if revision := fmt.Sprintf("sha256:%x", hash.Sum(nil)); revision != inventory.SourceRevision || revision != input.SourceRevision {
		t.Fatalf("Source revision %s does not match inventory %s and input record %s", revision, inventory.SourceRevision, input.SourceRevision)
	}

	existingPath := filepath.Join(optedDir, name)
	if err := os.WriteFile(existingPath, []byte("modified inventory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, result := run(optedDir, "-target", "c", "-atomic"); code != 1 || !strings.Contains(result, name) {
		t.Fatalf("a changed tracked inventory should refuse replacement: exit=%d result=%s", code, result)
	}
	if !bytes.Equal(readGenerationFile(t, optedDir, name), []byte("modified inventory")) {
		t.Fatal("refused publication changed the existing inventory")
	}
	if err := os.WriteFile(existingPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	requireC(optedDir, "-atomic")
	if _, err := os.Stat(existingPath); !os.IsNotExist(err) {
		t.Fatalf("the next generation should omit the inventory: %v", err)
	}
	if code, result := run(filepath.Join(root, "wrong-target"), "-source-inventory"); code != 2 || !strings.Contains(result, "requires -target c") {
		t.Fatalf("Go should refuse the C inventory flag: exit=%d result=%s", code, result)
	}
}

func readGenerationFile(t *testing.T, dir, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
