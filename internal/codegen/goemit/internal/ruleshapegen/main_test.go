package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const definition = "../../../../../reference/tei-rule-shape/definition"

func TestRunRejectsMissingSelectionBeforeReplacingArtifacts(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(definition)); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	manifest := filepath.Join(out, "manifest.json")
	if err := run(root, out, "ruleshape", manifest); err != nil {
		t.Fatal(err)
	}
	ruleFile := filepath.Join(out, "relation_id_is_not_stated_presence.go")
	original := make(map[string]string)
	for _, path := range []string{ruleFile, manifest} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		original[path] = string(raw)
	}

	selection := filepath.Join(root, "tei.workspace.yaml")
	raw, err := os.ReadFile(selection)
	if err != nil {
		t.Fatal(err)
	}
	const entry = "  - operator: tei.rule_shape.not_stated\n    use: tei.presence.is-absent\n"
	normalized := strings.ReplaceAll(string(raw), "\r\n", "\n")
	mutated := strings.Replace(normalized, entry, "", 1)
	if normalized == mutated {
		t.Fatal("fixture does not contain the selection")
	}
	if err := os.WriteFile(selection, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}
	err = run(root, out, "ruleshape", manifest)
	if err == nil || !strings.Contains(err.Error(), "tei.positive_validation.relation_id_is_not_stated") {
		t.Fatalf("expected the omitted rule to be reported, got %v", err)
	}
	for path, want := range original {
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != want {
			t.Fatalf("failed generation changed %s: %v", path, err)
		}
	}
}

// The manifest names every file written and the digest of its bytes; a stale
// Go file left by a removed rule is deleted, and a file that is not Go is kept.
func TestRunWritesTheManifestOfWhatItWrote(t *testing.T) {
	out := t.TempDir()
	for name, body := range map[string]string{"stale_presence.go": "package ruleshape\n", "notes.txt": "kept\n"} {
		if err := os.WriteFile(filepath.Join(out, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(t.TempDir(), "manifest.json")
	if err := run(definition, out, "ruleshape", manifest); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Schema  string            `json:"schema"`
		Package string            `json:"package"`
		Files   map[string]string `json:"files"`
	}
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != "tei.reference.rule-shape-generation/v0" || got.Package != "ruleshape" {
		t.Fatalf("manifest header = %+v", got)
	}
	// The three rules of the definition, the rule list and the standard parts.
	want := []string{
		"attribute_id_is_stated_presence.go", "decimal.go", "presence_read.go", "presence_rules.go",
		"relation_id_is_not_stated_presence.go", "result.go", "rule_id_is_stated_presence.go",
	}
	if len(got.Files) != len(want) {
		t.Fatalf("manifest files = %v, want %v", got.Files, want)
	}
	for _, name := range want {
		body, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		if got.Files[name] != "sha256:"+hex.EncodeToString(sum[:]) {
			t.Fatalf("%s: manifest digest %s does not match the file", name, got.Files[name])
		}
	}
	if _, err := os.Stat(filepath.Join(out, "stale_presence.go")); !os.IsNotExist(err) {
		t.Fatal("a Go file the definition no longer generates was left behind")
	}
	if _, err := os.Stat(filepath.Join(out, "notes.txt")); err != nil {
		t.Fatal("a file that is not Go was removed")
	}
}

func TestRunRefusesWithoutWorkspaceOrOutput(t *testing.T) {
	if err := run("", t.TempDir(), "ruleshape", ""); err == nil {
		t.Fatal("no -workspace was accepted")
	}
	if err := run(definition, "", "ruleshape", ""); err == nil {
		t.Fatal("no -out was accepted")
	}
}
