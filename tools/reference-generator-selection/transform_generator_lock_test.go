package generatorselection

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/record"
	"tei/internal/plugin"
)

func TestLockedTransformBindsGeneratorVersionAndWrittenFiles(t *testing.T) {
	paths := validationTestPaths(t)
	workspaceRoot, ruleRaw := copySelectedRuleWorkspace(t, "quantity")
	paths.workspace = workspaceRoot
	paths.contract = selectedRuleContract(t, workspaceRoot, "quantity")
	rulePath := "semantic/sales/order-line-rules.tei.md"
	root := t.TempDir()
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(name string, raw []byte) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	sourceA := read(filepath.Join(paths.generators, generatorSources["go-positive"]))
	sourceB := append(bytes.Clone(sourceA), '\n')
	sourcePathA := write("a.json", sourceA)
	sourcePathB := write("b.json", sourceB)
	const id = "sample.positive"
	identity, err := ObserveGoTarget(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	targetJSON, err := json.Marshal(identity)
	if err != nil {
		t.Fatal(err)
	}
	targetDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(targetJSON))
	contractRaw := read(paths.contract)
	const authoringBinding = `{"languageId":"tei.rule-authoring","contractVersion":"v0","implementationId":"tei.builtin.rule-authoring-markdown"}`
	// The lock is written in the canonical form of plugin.LockSHA256 (Lock
	// fields in declaration order, no whitespace), so the SHA-256 of these
	// bytes is the expected recorded lockDigest.
	lock := func(name, version string, source []byte) []byte {
		t.Helper()
		raw := []byte(fmt.Sprintf(
			`{"formatVersion":4,"environments":[],"generators":[{"id":%q,"version":%q,"sourceDigest":"sha256:%x"}],"generationInputs":[{"kind":"authoring","id":"tei.rule-authoring","version":"v0","digest":"sha256:%x"},{"kind":"target-contract","id":"sales.order_line.quantity_positive","version":"1","digest":"sha256:%x"},{"kind":"go-target","id":"go","version":%q,"digest":%q}]}`,
			id, version, sha256.Sum256(source), sha256.Sum256([]byte(authoringBinding)), sha256.Sum256(contractRaw), identity.GoVersion, targetDigest))
		write(name, raw)
		return raw
	}
	lockA := lock("lock-a.json", "1.0.0", sourceA)
	lockB := lock("lock-b.json", "2.0.0", sourceB)
	run := func(name, version, lockName, sourcePath string) (CandidateManifest, string, error) {
		t.Helper()
		out := filepath.Join(root, name)
		candidate, err := GenerateFromTransformSource(TransformGeneratorOptions{
			ID: name, WorkspaceDir: paths.workspace, ContractPath: paths.contract,
			GeneratorSourcePath: sourcePath, OutDir: out,
			LockedGenerator: &LockedTransformGenerator{
				Identity: plugin.Identity{ID: id, Version: version},
				LockPath: filepath.Join(root, lockName),
			},
		})
		return candidate, out, err
	}
	for _, test := range []struct {
		name, version, source, wantError string
	}{
		{"wrong-version", "2.0.0", sourcePathA, "not in the lock"},
		{"changed-source", "1.0.0", sourcePathB, "digest differs from the lock"},
		{"unparseable-source", "1.0.0", write("invalid.json", []byte("not a transform")), "digest differs from the lock"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, out, err := run(test.name, test.version, "lock-a.json", test.source)
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("got %v, want %q", err, test.wantError)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("rejected generation left a candidate directory: %v", err)
			}
		})
	}

	for _, test := range []struct {
		name, path, replacement, wantError string
	}{
		{"changed-contract", paths.contract, string(contractRaw) + "\n", "target-contract input"},
		{"changed-authoring", filepath.Join(workspaceRoot, "tei.workspace.yaml"), "", "authoring input"},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := read(test.path)
			replacement := test.replacement
			if replacement == "" {
				replacement = strings.Replace(string(original), "tei.rule-authoring/v0", "tei.authoring/v1", 1)
				if string(original) == replacement {
					t.Fatal("authoring selection fixture did not change")
				}
			}
			if err := os.WriteFile(test.path, []byte(replacement), 0600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.WriteFile(test.path, original, 0600); err != nil {
					t.Error(err)
				}
			})
			_, out, err := run(test.name, "1.0.0", "lock-a.json", sourcePathA)
			if !plugin.IsLockMismatch(err) || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("got %v, want a lock mismatch for %q", err, test.wantError)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("rejected generation left a candidate directory: %v", err)
			}
		})
	}

	check := func(name, version, lockName, path string, source, lockRaw []byte) (record.Manifest, []byte) {
		t.Helper()
		candidate, out, err := run(name, version, lockName, path)
		if err != nil {
			t.Fatal(err)
		}
		if err := VerifyTransformCandidate(out, paths.workspace, paths.contract); err != nil {
			t.Fatalf("candidate does not re-evaluate: %v", err)
		}
		input := read(filepath.Join(out, "input-record.json"))
		var saved transformInputRecord
		if err := json.Unmarshal(input, &saved); err != nil {
			t.Fatal(err)
		}
		start, end := saved.Rule.Range.Start.Offset, saved.Rule.Range.End.Offset
		if saved.Rule.ArtifactPath != rulePath || saved.Rule.Subject.ID != validationPositiveID ||
			start < 0 || end > len(ruleRaw) || start >= end || string(ruleRaw[start:end]) != validationPositiveID ||
			saved.RuleDigest != fmt.Sprintf("sha256:%x", sha256.Sum256(ruleRaw)) {
			t.Fatalf("input record does not identify the selected rule in the original Markdown: %+v", saved.Rule)
		}
		sourceDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(source))
		if saved.Generator.Identity != (plugin.Identity{ID: id, Version: version}) ||
			saved.Generator.SourceDigest != sourceDigest ||
			saved.LockDigest != fmt.Sprintf("sha256:%x", sha256.Sum256(lockRaw)) ||
			saved.TargetContract.Kind != plugin.GenerationInputTargetContract ||
			saved.TargetContract.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256(contractRaw)) ||
			saved.AuthoringPin.Kind != plugin.GenerationInputAuthoring ||
			saved.AuthoringPin.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(authoringBinding))) ||
			saved.Authoring.ImplementationID != "tei.builtin.rule-authoring-markdown" ||
			saved.InputDigest != fmt.Sprintf("sha256:%x", sha256.Sum256(read(filepath.Join(out, transformInputFile)))) ||
			candidate.Generation == nil || candidate.Generation.PromptDigest != sourceDigest {
			t.Fatalf("input record does not identify the evaluated bytes and selected version: %+v", saved)
		}
		target := read(filepath.Join(out, "main.go"))
		var manifest record.Manifest
		if err := json.Unmarshal(read(filepath.Join(out, "codegen-manifest.json")), &manifest); err != nil {
			t.Fatal(err)
		}
		if err := manifest.Validate(); err != nil {
			t.Fatal(err)
		}
		want := record.ManifestFile{Path: "main.go", SHA256: fmt.Sprintf("%x", sha256.Sum256(target)), Writer: id + "@" + version}
		if manifest.Input != fmt.Sprintf("%x", sha256.Sum256(input)) ||
			len(manifest.Files) != 1 || manifest.Files[0] != want {
			t.Fatalf("manifest does not match the input record and generated file: %+v", manifest)
		}
		return manifest, target
	}
	first, firstGo := check("version-one", "1.0.0", "lock-a.json", sourcePathA, sourceA, lockA)
	// The plugin-lock envelope that `tei plugin-lock` writes is accepted as
	// the same lock: the recorded digest is still that of the bare lockA.
	write("lock-a-envelope.json", []byte(`{"schemaVersion":"tei.cli.plugin-lock/v0","ok":true,"result":`+string(lockA)+`}`))
	if wrapped, _ := check("version-one-envelope", "1.0.0", "lock-a-envelope.json", sourcePathA, sourceA, lockA); wrapped.Input != first.Input {
		t.Fatal("the plugin-lock envelope changed the input record")
	}
	second, secondGo := check("version-two", "2.0.0", "lock-b.json", sourcePathB, sourceB, lockB)
	if !bytes.Equal(firstGo, secondGo) || first.Files[0].SHA256 != second.Files[0].SHA256 {
		t.Fatal("formatting-only Generator Source change altered the generated Go")
	}
	if first.Input == second.Input {
		t.Fatal("different locked generator versions produced the same input record digest")
	}
	movedPath := "semantic/sales/moved-rules.tei.md"
	if err := os.Rename(filepath.Join(workspaceRoot, rulePath), filepath.Join(workspaceRoot, movedPath)); err != nil {
		t.Fatal(err)
	}
	rulePath = movedPath
	moved, movedGo := check("moved-rule", "2.0.0", "lock-b.json", sourcePathB, sourceB, lockB)
	if !bytes.Equal(secondGo, movedGo) || second.Files[0] != moved.Files[0] || second.Input == moved.Input {
		t.Fatal("moving identical Markdown must change the input digest and preserve the generated Go")
	}

	candidateDir := filepath.Join(root, "moved-rule")
	locked, err := BuildLockedTransformTarget(t.Context(), candidateDir, filepath.Join(root, "lock-b.json"))
	if err != nil {
		t.Fatal(err)
	}
	if locked.InputDigest != "sha256:"+moved.Input || locked.SourceDigest != "sha256:"+moved.Files[0].SHA256 ||
		locked.Target.Kind != plugin.GenerationInputGoTarget || locked.Target.ID != "go" ||
		locked.Target.Version != identity.GoVersion || locked.Target.Digest != targetDigest ||
		locked.BinaryDigest != fmt.Sprintf("sha256:%x", sha256.Sum256(locked.Binary)) {
		t.Fatalf("build evidence does not identify the generation and consumed target: %+v", locked.Target)
	}
	binary := candidateBinaryPath(filepath.Join(root, "locked-rule"))
	if err := os.WriteFile(binary, locked.Binary, 0700); err != nil {
		t.Fatal(err)
	}
	selectedRuleRun(t, binary, map[string]any{"quantity": "1"}, "satisfied", "")
	selectedRuleRun(t, binary, map[string]any{"quantity": "0"}, "not-satisfied", "")

	badLock := bytes.Replace(lockB, []byte(targetDigest), []byte("sha256:"+strings.Repeat("0", 64)), 1)
	badLockPath := write("different-go.json", badLock)
	_, wrongTargetDir, err := run("wrong-go-target", "2.0.0", "different-go.json", sourcePathB)
	if err != nil {
		t.Fatal(err)
	}
	if rejected, err := BuildLockedTransformTarget(t.Context(), wrongTargetDir, badLockPath); !plugin.IsLockMismatch(err) || len(rejected.Binary) != 0 {
		t.Fatalf("unapproved target produced a binary: %v", err)
	}

	if err := os.WriteFile(filepath.Join(candidateDir, "main.go"), append(bytes.Clone(movedGo), '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if rejected, err := BuildLockedTransformTarget(t.Context(), candidateDir, filepath.Join(root, "lock-b.json")); err == nil ||
		!strings.Contains(err.Error(), "main.go differs") || len(rejected.Binary) != 0 {
		t.Fatalf("modified source was not refused: %v", err)
	}
}

func TestTransformDirectoryStagesAllFilesBeforePublish(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "output")
	files := []transformOutputFile{{"main.go", []byte("generated source")}, {"candidate.json", []byte("manifest")}}
	broken := []transformOutputFile{files[0], {"main.go/manifest.json", files[1].content}}
	if err := writeTransformDirectory(out, broken); err == nil {
		t.Fatal("second write should fail")
	}
	assertEntries := func(dir string, want int) {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != want {
			t.Fatalf("entries of %s: %v, %v; want %d", dir, entries, err, want)
		}
	}
	assertEntries(parent, 0)
	if err := writeTransformDirectory(out, files); err != nil {
		t.Fatal(err)
	}
	if err := writeTransformDirectory(out, []transformOutputFile{{"main.go", []byte("replacement")}}); err == nil {
		t.Fatal("existing generation must be preserved")
	}
	assertEntries(parent, 1)
	assertEntries(out, len(files))
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(out, file.name))
		if err != nil || !bytes.Equal(content, file.content) {
			t.Fatalf("%s changed: %s, %v", file.name, content, err)
		}
	}
}

func TestSelectionIgnoresStagedTransformDirectory(t *testing.T) {
	paths := validationTestPaths(t)
	root := t.TempDir()
	staged, err := os.MkdirTemp(root, transformStagingPrefix+"*")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staged, "candidate.json"), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}

	const candidate = "go-positive"
	generateValidationCandidate(t, paths, candidate, filepath.Join(root, candidate))
	receipt, err := Select(t.Context(), paths.workspace, paths.contract, paths.fixtures, root)
	if err != nil || !receipt.Passed || len(receipt.Candidates) != 1 || receipt.Candidates[0].ID != candidate {
		t.Fatalf("only the completed output should enter selection: %+v, %v", receipt, err)
	}
	if err := writeTransformDirectory(filepath.Join(root, transformStagingPrefix+"reserved"), nil); err == nil {
		t.Fatal("generation accepted a final directory that selection would ignore")
	}
}
