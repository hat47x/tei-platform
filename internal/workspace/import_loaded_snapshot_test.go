package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

// A selected provider Namespace has a concrete parsed-byte witness from its
// ORIGINAL nested Load. The witness stays unchanged after the physical files
// move or change; a fresh navigation observation is a separate operation.
func TestImportedParsedLoadSnapshotRetainsSameLoadBytesWithoutReread(t *testing.T) {
	consumer, provider := importedEvidenceFixturePair(t)
	manifestPath := filepath.Join(provider, "tei.workspace.yaml")
	parsedPath := filepath.Join(provider, "semantic/os/process.tei")
	secondPath := filepath.Join(provider, "semantic/os/thread.tei")
	unrelatedPath := filepath.Join(provider, "semantic/unrelated.tei")
	writeImportedEvidenceFixture(t, secondPath, "namespace os\n\ntype ThreadId from std.identifier\n")
	writeImportedEvidenceFixture(t, unrelatedPath, "namespace unrelated\n\ntype SecretId from std.identifier\n")

	manifestBefore, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	parsedBefore, err := os.ReadFile(parsedPath)
	if err != nil {
		t.Fatal(err)
	}
	secondBefore, err := os.ReadFile(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Imports) != 1 {
		t.Fatalf("expected one imported Namespace: %+v", loaded.Imports)
	}
	// A non-exported byte slice in a public Result can still be printed by
	// fmt's ordinary structural formatter. The NEW provider witness must not
	// appear in a generic Result log just because a Semantic Import succeeded.
	formatted := fmt.Sprintf("%+v", loaded)
	for _, raw := range [][]byte{manifestBefore, parsedBefore, secondBefore} {
		if strings.Contains(formatted, fmt.Sprint(raw)) {
			t.Fatal("formatted Result contains a raw Provider Source or Manifest byte sequence")
		}
	}
	evidence, read, err := importedParsedLoadSnapshot(loaded, "os")
	if err != nil {
		t.Fatal(err)
	}
	// Source/Manifest paths and fingerprints are potentially sensitive.
	// No new public accessor may disclose even their metadata merely because
	// a Semantic Namespace Import was permitted. The prior ResolvedImport
	// contract remains intact, but the private same-Load evidence is absent.
	encoded, err := json.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	for _, privatePart := range []string{
		"semantic/os/process.tei",
		"semantic/os/thread.tei",
		"semantic/unrelated.tei",
		"workspace: provider",
		"FullInputClosure",
		"ParsedSources",
		evidence.Manifest.SHA256,
	} {
		if bytes.Contains(encoded, []byte(privatePart)) {
			t.Fatalf("public Result serialized private provider evidence %q", privatePart)
		}
	}
	for _, artifact := range evidence.ParsedSources {
		if bytes.Contains(encoded, []byte(artifact.Fingerprint)) {
			t.Fatalf("public Result serialized private source fingerprint for %q", artifact.Path)
		}
	}
	if loaded.Imports[0].Path != "../provider" {
		t.Fatal("existing public ResolvedImport projection unexpectedly changed")
	}
	if evidence.Alias != "os" || evidence.ProviderPath != "../provider" ||
		evidence.Namespace != "os" || evidence.SemanticDigest != loaded.Imports[0].SemanticDigest ||
		evidence.Manifest.Path != "tei.workspace.yaml" ||
		evidence.Manifest.SHA256 != sourceindex.Fingerprint(manifestBefore) ||
		evidence.FullInputClosure {
		t.Fatalf("same-Load witness has incorrect scope or falsely claims full closure: %+v", evidence)
	}
	expectedArtifacts := []sourceindex.Artifact{}
	for _, example := range []struct {
		path string
		raw  []byte
	}{
		{"semantic/os/process.tei", parsedBefore},
		{"semantic/os/thread.tei", secondBefore},
	} {
		artifact, err := sourceindex.NewArtifact(example.path, example.raw)
		if err != nil {
			t.Fatal(err)
		}
		expectedArtifacts = append(expectedArtifacts, artifact)
	}
	if !reflect.DeepEqual(evidence.ParsedSources, expectedArtifacts) {
		t.Fatalf("selected Namespace's source membership differs: got=%+v want=%+v", evidence.ParsedSources, expectedArtifacts)
	}
	assertRead := func(path string, want []byte) {
		t.Helper()
		got, err := read(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("captured Source %q differs from original Load: read=%q err=%v", path, got, err)
		}
		// A caller cannot modify the read-only evidence through returned bytes.
		got[0] ^= 0xff
		again, err := read(path)
		if err != nil || !bytes.Equal(again, want) {
			t.Fatalf("read-only evidence was modified by consumer at %q: %v", path, err)
		}
	}
	assertRead("tei.workspace.yaml", manifestBefore)
	assertRead("semantic/os/process.tei", parsedBefore)
	assertRead("semantic/os/thread.tei", secondBefore)
	for _, denied := range []string{"semantic/unrelated.tei", "../provider/semantic/os/process.tei", "semantic/os/missing.tei"} {
		if _, err := read(denied); err == nil {
			t.Fatalf("outside selected Namespace source %q was exposed", denied)
		}
	}
	if _, fn, err := importedParsedLoadSnapshot(loaded, "unrelated"); err == nil || fn != nil {
		t.Fatal("unimported Namespace must not expose provider Source")
	}
	if _, err := BuildSourceIndexFromLoad(consumer, loaded); !errors.Is(err, ErrImportsNotBound) {
		t.Fatalf("partial imported witness must not lift strict closure refusal: %v", err)
	}

	// Change both provider source and manifest AFTER the consumer Load. The
	// old read-only witness must stay tied to its original in-memory bytes.
	parsedAfter := append(append([]byte(nil), parsedBefore...), '\n')
	manifestAfter := append(append([]byte(nil), manifestBefore...), '\n')
	writeImportedEvidenceFixture(t, parsedPath, string(parsedAfter))
	writeImportedEvidenceFixture(t, manifestPath, string(manifestAfter))
	assertRead("tei.workspace.yaml", manifestBefore)
	assertRead("semantic/os/process.tei", parsedBefore)

	reloaded, err := Load(consumer)
	if err != nil {
		t.Fatal(err)
	}
	newEvidence, newRead, err := importedParsedLoadSnapshot(reloaded, "os")
	if err != nil {
		t.Fatal(err)
	}
	if newEvidence.SemanticDigest != evidence.SemanticDigest ||
		newEvidence.Manifest.SHA256 == evidence.Manifest.SHA256 ||
		newEvidence.FullInputClosure {
		t.Fatalf("raw changes incorrectly altered meaning or qualified complete closure: old=%+v new=%+v", evidence, newEvidence)
	}
	got, err := newRead("semantic/os/process.tei")
	if err != nil || !bytes.Equal(got, parsedAfter) {
		t.Fatalf("new Load did not capture changed provider raw Source: %v", err)
	}
	got, err = newRead("tei.workspace.yaml")
	if err != nil || !bytes.Equal(got, manifestAfter) {
		t.Fatalf("new Load did not capture changed provider Manifest: %v", err)
	}

	// A forged public ResolvedImport cannot reuse a private same-Load witness.
	forged := loaded
	forged.Imports = append([]ResolvedImport(nil), loaded.Imports...)
	forged.Imports[0].SemanticDigest = "sha256:" + string(bytes.Repeat([]byte{'0'}, 64))
	if _, _, err := importedParsedLoadSnapshot(forged, "os"); err == nil {
		t.Fatal("forged import digest must be rejected")
	}
}

func writeImportedEvidenceFixture(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func importedEvidenceFixturePair(t *testing.T) (consumer, provider string) {
	t.Helper()
	base := t.TempDir()
	consumer, provider = filepath.Join(base, "consumer"), filepath.Join(base, "provider")
	writeImportedEvidenceFixture(t, filepath.Join(provider, "tei.workspace.yaml"),
		"workspace: provider\nformatVersion: 1\nsources:\n  - semantic\n")
	writeImportedEvidenceFixture(t, filepath.Join(provider, "semantic/os/process.tei"),
		"namespace os\n\ntype ProcessId from std.identifier\n\ndata Process {\n    attribute id type os.process_id\n}\n")
	writeImportedEvidenceFixture(t, filepath.Join(consumer, "tei.workspace.yaml"),
		"workspace: consumer\nformatVersion: 1\nsources:\n  - semantic\nimports:\n  - alias: os\n    path: ../provider\n    namespace: os\n")
	writeImportedEvidenceFixture(t, filepath.Join(consumer, "semantic/watch.tei"),
		"namespace monitoring\n\ndata Watch {\n    attribute process type os.process_id\n}\n")
	return consumer, provider
}

func TestSelectedImportSnapshotDoesNotCoverTheProviderLoad(t *testing.T) {
	consumer, provider := importedEvidenceFixturePair(t)
	root := filepath.Dir(provider)
	leaf := filepath.Join(root, "leaf")
	writeImportedEvidenceFixture(t, filepath.Join(leaf, "tei.workspace.yaml"),
		"workspace: leaf\nformatVersion: 1\nsources:\n  - semantic\n")
	leafSource := filepath.Join(leaf, "semantic/shared.tei")
	const leafOriginal = "namespace shared\n\ntype SharedId from std.identifier\n"
	writeImportedEvidenceFixture(t, leafSource, leafOriginal)
	writeImportedEvidenceFixture(t, filepath.Join(provider, "tei.workspace.yaml"),
		"workspace: provider\nformatVersion: 1\nsources:\n  - semantic\nimports:\n  - alias: shared\n    path: ../leaf\n    namespace: shared\n")
	unrelated := filepath.Join(provider, "semantic/unrelated.tei")
	writeImportedEvidenceFixture(t, unrelated, "namespace unrelated\n\ntype ExtraId from std.identifier\n")
	const managedPath = "semantic/notes.txt"
	const managedBytes = "notes enumerated under the provider's Source root\n"
	writeImportedEvidenceFixture(t, filepath.Join(provider, managedPath), managedBytes)

	type observedLoad struct {
		manifest ManifestIdentity
		parsed   map[string]string
		managed  map[string]string
		imports  []ResolvedImport
	}
	loadObserved := func() (Result, map[string]observedLoad, error) {
		t.Helper()
		trace := make(map[string]observedLoad)
		result, err := loadWithStackHooks(consumer, map[string]bool{}, loadHooks{
			afterLoad: func(result Result) {
				name := filepath.Base(result.sourceSnapshotRoot)
				if _, exists := trace[name]; exists {
					t.Fatalf("the fixture loaded %s more than once", name)
				}
				observed := observedLoad{manifest: result.ManifestIdentity(), imports: result.Imports,
					parsed: make(map[string]string), managed: make(map[string]string)}
				for path, raw := range result.sourceSnapshot {
					observed.parsed[path] = sourceindex.Fingerprint(raw)
				}
				for path, raw := range result.sourceManagedExtra {
					observed.managed[path] = sourceindex.Fingerprint(raw)
				}
				trace[name] = observed
			},
		})
		return result, trace, err
	}
	loaded, trace, err := loadObserved()
	if err != nil {
		t.Fatal(err)
	}
	if len(trace) != 3 || trace["provider"].managed[managedPath] != sourceindex.Fingerprint([]byte(managedBytes)) ||
		trace["provider"].parsed[managedPath] != "" ||
		trace["leaf"].parsed["semantic/shared.tei"] != sourceindex.Fingerprint([]byte(leafOriginal)) {
		t.Fatalf("incomplete Load observations for the fixture: %+v", trace)
	}
	if imports := trace["provider"].imports; len(imports) != 1 || imports[0].Path != "../leaf" {
		t.Fatalf("the actual provider Load did not resolve the transitive import: %+v", imports)
	}
	evidence, read, err := importedParsedLoadSnapshot(loaded, "os")
	if err != nil {
		t.Fatal(err)
	}
	if evidence.FullInputClosure || len(evidence.ParsedSources) != 1 ||
		evidence.ParsedSources[0].Path != "semantic/os/process.tei" {
		t.Fatalf("unexpected selected import scope: %+v", evidence)
	}

	replay := t.TempDir()
	replayConsumer := filepath.Join(replay, "consumer")
	if err := os.CopyFS(replayConsumer, os.DirFS(consumer)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{evidence.Manifest.Path, evidence.ParsedSources[0].Path} {
		raw, err := read(path)
		if err != nil {
			t.Fatal(err)
		}
		writeImportedEvidenceFixture(t, filepath.Join(replay, "provider", filepath.FromSlash(path)), string(raw))
	}
	if _, err := Load(replayConsumer); err == nil || !strings.Contains(err.Error(), `import "shared"`) {
		t.Fatalf("the selected import bytes cannot restore a missing transitive provider: %v", err)
	}
	if err := os.CopyFS(filepath.Join(replay, "leaf"), os.DirFS(leaf)); err != nil {
		t.Fatal(err)
	}
	replayed, err := Load(replayConsumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(replayed.Imports) != 1 || replayed.Imports[0].SemanticDigest != evidence.SemanticDigest {
		t.Fatalf("the replay selected a different Namespace: %+v", replayed.Imports)
	}

	t.Run("different transitive bytes leave the selected witness unchanged", func(t *testing.T) {
		leafChanged := []byte(leafOriginal + "\n")
		writeImportedEvidenceFixture(t, leafSource, string(leafChanged))
		updated, updatedTrace, err := loadObserved()
		if err != nil {
			t.Fatal(err)
		}
		updatedEvidence, _, err := importedParsedLoadSnapshot(updated, "os")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(evidence, updatedEvidence) || !reflect.DeepEqual(loaded.World, updated.World) {
			t.Fatalf("transitive whitespace changed the selected evidence or consumer World: %+v", updatedEvidence)
		}
		if !reflect.DeepEqual(trace["provider"], updatedTrace["provider"]) ||
			trace["leaf"].manifest != updatedTrace["leaf"].manifest ||
			updatedTrace["leaf"].parsed["semantic/shared.tei"] != sourceindex.Fingerprint(leafChanged) {
			t.Fatalf("Load-time observations did not isolate the transitive raw change: %+v", updatedTrace)
		}
		original, err := os.ReadFile(filepath.Join(replay, "leaf", "semantic/shared.tei"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(original, []byte(leafOriginal)) ||
			sourceindex.Fingerprint(original) == sourceindex.Fingerprint(leafChanged) {
			t.Fatal("the test must compare two different versions of the transitive Source")
		}
	})

	// The omitted, unselected file also participates in the full provider
	// load. Selected-source fingerprints would miss a failure caused by it.
	writeImportedEvidenceFixture(t, unrelated, "namespace unrelated\n\ntype\n")
	if _, err := Load(consumer); err == nil || !strings.Contains(err.Error(), "unrelated.tei") {
		t.Fatalf("the original provider load did not detect its malformed unselected source: %v", err)
	}
	if _, err := Load(replayConsumer); err != nil {
		t.Fatalf("the selected-only replay should still lack that failing input: %v", err)
	}
}

func TestOneWorkspaceLoadCanObserveTwoVersionsOfTheSameProvider(t *testing.T) {
	consumer, provider := importedEvidenceFixturePair(t)
	writeImportedEvidenceFixture(t, filepath.Join(consumer, "tei.workspace.yaml"),
		"workspace: consumer\nformatVersion: 1\nsources:\n  - semantic\nimports:\n  - alias: os\n    path: ../provider\n    namespace: os\n  - alias: tools\n    path: ../provider\n    namespace: tools\n")
	writeImportedEvidenceFixture(t, filepath.Join(provider, "semantic/tools.tei"),
		"namespace tools\n\ntype ToolId from std.identifier\n")
	notes := filepath.Join(provider, "semantic", "notes.txt")
	const original = "provider note version A\n"
	const changed = "provider note version B\n"

	type providerInputs struct {
		Manifest ManifestIdentity
		Parsed   map[string]string
		Managed  map[string]string
	}
	observe := func(editBetweenLoads bool, load func(string, loadHooks) (Result, error)) (Result, []providerInputs, error) {
		t.Helper()
		writeImportedEvidenceFixture(t, notes, original)
		var observations []providerInputs
		loaded, err := load(consumer, loadHooks{
			afterLoad: func(result Result) {
				if filepath.Base(result.sourceSnapshotRoot) != "provider" {
					return
				}
				inputs := providerInputs{Manifest: result.ManifestIdentity(),
					Parsed: make(map[string]string), Managed: make(map[string]string)}
				for path, raw := range result.sourceSnapshot {
					inputs.Parsed[path] = sourceindex.Fingerprint(raw)
				}
				for path, raw := range result.sourceManagedExtra {
					inputs.Managed[path] = sourceindex.Fingerprint(raw)
				}
				observations = append(observations, inputs)
				if editBetweenLoads && len(observations) == 1 {
					writeImportedEvidenceFixture(t, notes, changed)
				}
			},
		})
		if err != nil {
			return loaded, observations, err
		}
		if len(observations) != 2 || len(loaded.Imports) != 2 {
			t.Fatalf("expected two actual provider loads: reads=%d imports=%+v", len(observations), loaded.Imports)
		}
		if loaded.Imports[0].Alias != "os" || loaded.Imports[1].Alias != "tools" ||
			loaded.Imports[0].Path != "../provider" || loaded.Imports[1].Path != "../provider" {
			t.Fatalf("both aliases must select the same provider: %+v", loaded.Imports)
		}
		return loaded, observations, nil
	}
	versionOf := func(inputs providerInputs) string {
		t.Helper()
		raw, err := json.Marshal(inputs)
		if err != nil {
			t.Fatal(err)
		}
		return sourceindex.Fingerprint(raw)
	}
	ordinaryLoad := func(root string, hooks loadHooks) (Result, error) {
		return loadWithStackHooks(root, make(map[string]bool), hooks)
	}
	baseline, stable, err := observe(false, ordinaryLoad)
	if err != nil {
		t.Fatal(err)
	}
	mixed, changedBetweenReads, err := observe(true, ordinaryLoad)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(baseline.World, mixed.World) || !reflect.DeepEqual(baseline.Imports, mixed.Imports) {
		t.Fatal("the change to a managed note must leave both imported meanings unchanged")
	}
	for _, alias := range []string{"os", "tools"} {
		before, _, err := importedParsedLoadSnapshot(baseline, alias)
		if err != nil {
			t.Fatal(err)
		}
		after, _, err := importedParsedLoadSnapshot(mixed, alias)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("selected parsed witness for %q changed: %v", alias, err)
		}
	}
	const notePath = "semantic/notes.txt"
	if changedBetweenReads[0].Managed[notePath] != sourceindex.Fingerprint([]byte(original)) ||
		changedBetweenReads[1].Managed[notePath] != sourceindex.Fingerprint([]byte(changed)) {
		t.Fatal("per-Load observations must retain the two actual byte versions")
	}
	stableVersion := versionOf(stable[0])
	if stableVersion != versionOf(stable[1]) || stableVersion != versionOf(changedBetweenReads[0]) ||
		stableVersion == versionOf(changedBetweenReads[1]) {
		t.Fatal("provider input identity must allow reuse for equal snapshots and detect mixed versions")
	}

	stableGeneration, _, err := observe(false, loadForGeneration)
	if err != nil || !reflect.DeepEqual(stableGeneration.World, baseline.World) {
		t.Fatalf("generation should load the stable provider inputs: %v", err)
	}
	if _, err := BuildSourceIndexFromLoad(consumer, stableGeneration); !errors.Is(err, ErrImportsNotBound) {
		t.Fatalf("stable provider reads must still require external input binding: %v", err)
	}
	rejected, reads, err := observe(true, loadForGeneration)
	if !errors.Is(err, ErrGenerationInputVersionChanged) || len(reads) != 2 || len(rejected.Imports) != 0 {
		t.Fatalf("generation accepted mixed provider inputs: reads=%d imports=%v err=%v", len(reads), rejected.Imports, err)
	}
}

func TestGenerationVersionMismatchDoesNotReportNestedProviderDetails(t *testing.T) {
	consumer, provider := importedEvidenceFixturePair(t)
	root := filepath.Dir(provider)
	middle := filepath.Join(root, "private-middle")
	leaf := filepath.Join(root, "private-leaf")
	writeImportedEvidenceFixture(t, filepath.Join(provider, "tei.workspace.yaml"),
		"workspace: provider\nformatVersion: 1\nsources:\n  - semantic\nimports:\n  - alias: private_edge\n    path: ../private-middle\n    namespace: middle\n")
	writeImportedEvidenceFixture(t, filepath.Join(middle, "tei.workspace.yaml"),
		"workspace: middle\nformatVersion: 1\nsources:\n  - semantic\nimports:\n  - alias: first\n    path: ../private-leaf\n    namespace: first\n  - alias: second\n    path: ../private-leaf\n    namespace: second\n")
	writeImportedEvidenceFixture(t, filepath.Join(middle, "semantic/middle.tei"),
		"namespace middle\n\ntype MiddleId from std.identifier\n")
	writeImportedEvidenceFixture(t, filepath.Join(leaf, "tei.workspace.yaml"),
		"workspace: leaf\nformatVersion: 1\nsources:\n  - semantic\n")
	writeImportedEvidenceFixture(t, filepath.Join(leaf, "semantic/first.tei"),
		"namespace first\n\ntype FirstId from std.identifier\n")
	writeImportedEvidenceFixture(t, filepath.Join(leaf, "semantic/second.tei"),
		"namespace second\n\ntype SecondId from std.identifier\n")
	notes := filepath.Join(leaf, "semantic/notes.txt")
	writeImportedEvidenceFixture(t, notes, "original\n")
	reads := 0
	_, err := loadForGeneration(consumer, loadHooks{
		afterLoad: func(loaded Result) {
			if filepath.Base(loaded.sourceSnapshotRoot) != "private-leaf" {
				return
			}
			reads++
			if reads == 1 {
				writeImportedEvidenceFixture(t, notes, "changed\n")
			}
		},
	})
	if reads != 2 || !errors.Is(err, ErrGenerationInputVersionChanged) {
		t.Fatalf("expected mixed inputs from the nested provider: reads=%d err=%v", reads, err)
	}
	if err != ErrGenerationInputVersionChanged {
		t.Fatalf("reported context from inside an imported provider: %v", err)
	}
}

func TestCaptureImportedParsedLoadRedactsPrivatePaths(t *testing.T) {
	const canary = "secret-private-provider-source-canary"
	rawManifest := []byte("workspace: provider\nformatVersion: 1\nsources:\n  - semantic\n")
	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "missing-parser-byte", path: "semantic/" + canary + ".tei"},
		{name: "invalid-relative-path", path: "../" + canary + ".tei"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Construct a private malformed provider result without opening the
			// provider's filesystem; external diagnostics must not echo its path.
			provider := Result{
				semanticFilesByNamespace: map[string][]string{"os": {tc.path}},
				sourceSnapshot:           make(map[string][]byte),
				sourceManifest: ManifestIdentity{
					Path:   "tei.workspace.yaml",
					SHA256: sourceindex.Fingerprint(rawManifest),
				},
				sourceManifestBytes: &manifestReadBytes{content: append([]byte(nil), rawManifest...)},
			}
			_, err := captureImportedParsedLoad(
				WorkspaceImport{Alias: "os", Namespace: "os", Path: "../provider"},
				"sha256:independent-test-only", provider,
			)
			if err == nil {
				t.Fatal("invalid provider read evidence was accepted")
			}
			if strings.Contains(err.Error(), canary) {
				t.Fatalf("provider-private Source path leaked in rejection: %v", err)
			}
		})
	}
}
