package inputrecord_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/inputrecord"
	"tei/internal/codegen/record"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// The fixture is the product Workspace the Markdown Rule reader selects. The
// test copies it so an edit made here never reaches the checked-in bytes.
func fixtureWorkspace(t *testing.T) (root string, loaded workspace.Result) {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	fixture := filepath.Join(repoRoot, "internal", "workspace", "testdata", "tei-md-rule")
	root = t.TempDir()
	err := filepath.Walk(fixture, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(fixture, path)
		if err != nil || rel == "." {
			return err
		}
		target := filepath.Join(root, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = workspace.Load(root)
	if err != nil {
		t.Fatalf("load the product fixture: %v", err)
	}
	return root, loaded
}

const fixtureRuleID = "sales.order_line.quantity_positive"

func options() inputrecord.Options {
	return inputrecord.Options{
		Generator: record.GeneratorPin{ID: "goemit", Version: "1.0.0", SourceDigest: record.Fingerprint([]byte("generator source"))},
		Target:    record.TargetPin{Language: "go", Package: "main"},
		Lock:      record.Fingerprint([]byte("lock bytes")),
		Commit:    strings.Repeat("a", 40),
		Changes: []record.ChangedFile{
			{Path: "semantic/sales/order-line-rules.tei.md", State: record.ChangeModified, SHA256: record.Fingerprint([]byte("rule bytes"))},
		},
		ExternalInputs: []record.ExternalInput{
			{ID: "plugin-lock", Digest: record.Fingerprint([]byte("lock bytes"))},
		},
	}
}

// The record describes the Load it was given, not a later read of the same
// directory: the values come out of the same-load Source Index, so they name
// the bytes the design element was lowered from.
func TestFromLoadDescribesTheSameLoad(t *testing.T) {
	root, loaded := fixtureWorkspace(t)
	opts := options()
	opts.Root, opts.Rule = root, fixtureRuleID
	r, err := inputrecord.FromLoad(loaded, opts)
	if err != nil {
		t.Fatalf("FromLoad: %v", err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("the record does not validate: %v", err)
	}

	// The manifest identity is the one the Load reported, not a re-read.
	manifest := loaded.ManifestIdentity()
	if r.Workspace.Path != manifest.Path || r.Workspace.SHA256 != manifest.SHA256 {
		t.Fatalf("workspace %+v, want %+v", r.Workspace, record.WorkspacePin{Path: manifest.Path, SHA256: manifest.SHA256})
	}

	// The rule is the selected definition: its kind and ID, its Markdown
	// artifact, and a range that really spells the ID in that artifact.
	const artifactPath = "semantic/sales/order-line-rules.tei.md"
	if r.Rule.Subject != (record.SubjectPin{Kind: "semantic-validation", ID: fixtureRuleID}) ||
		r.Rule.ArtifactPath != artifactPath ||
		r.Rule.Role != "definition" {
		t.Fatalf("rule %+v", r.Rule)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(artifactPath)))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw[r.Rule.Range.Start.Offset:r.Rule.Range.End.Offset]); got != fixtureRuleID {
		t.Fatalf("recorded range spells %q, want %q", got, fixtureRuleID)
	}
	if r.Rule.Digest != record.Fingerprint(raw) {
		t.Fatalf("rule digest %q does not cover the artifact bytes", r.Rule.Digest)
	}

	// The source revision is the managed Source revision of the same Load.
	if !strings.HasPrefix(r.SourceRevision, "sha256:") {
		t.Fatalf("source revision %q", r.SourceRevision)
	}
	if r.Generator != opts.Generator || r.Target != opts.Target || r.Lock != opts.Lock || r.Commit != opts.Commit {
		t.Fatalf("pass-through fields changed: %+v", r)
	}
	if !reflect.DeepEqual(r.Changes, opts.Changes) || !reflect.DeepEqual(r.ExternalInputs, opts.ExternalInputs) {
		t.Fatalf("lists changed: %+v", r)
	}
}

// A decision table that names the rule after `derives` is a usage of it, not a
// second definition (#2482).
func TestFromLoadPinsTheDefinitionOfARuleADecisionTableNames(t *testing.T) {
	root := filepath.Join("..", "..", "..", "examples", "regulation-governance")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	opts := options()
	opts.Root, opts.Rule = root, "governance.exception.approved_on_is_stated"
	r, err := inputrecord.FromLoad(loaded, opts)
	if err != nil {
		t.Fatal(err)
	}
	if r.Rule.Role != "definition" || r.Rule.ArtifactPath != "semantic/governance/governance-rules.tei.md" {
		t.Fatalf("rule %+v, want its definition", r.Rule)
	}
}

// Editing the artifact after the Load must not change the record of that
// Load. If it did, the record would name bytes the generation never saw.
func TestFromLoadIsNotALaterRead(t *testing.T) {
	root, loaded := fixtureWorkspace(t)
	opts := options()
	opts.Root, opts.Rule = root, fixtureRuleID
	before, err := inputrecord.FromLoad(loaded, opts)
	if err != nil {
		t.Fatal(err)
	}
	observed, err := inputrecord.ObserveRules(loaded, root, []string{fixtureRuleID})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"order-line-rules.tei.md", "order.tei"} {
		artifact := filepath.Join(root, "semantic", "sales", name)
		raw, err := os.ReadFile(artifact)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(artifact, append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	later, err := inputrecord.ObserveRules(loaded, root, []string{fixtureRuleID})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(observed.SourceArtifacts, later.SourceArtifacts) {
		t.Fatalf("later edits changed the inventory of the original Load: before=%+v after=%+v",
			observed.SourceArtifacts, later.SourceArtifacts)
	}
	after, err := inputrecord.FromLoad(loaded, opts)
	if err != nil {
		t.Fatalf("the same Load was refused after an unrelated edit: %v", err)
	}
	beforeBytes, err := before.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	afterBytes, err := after.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(beforeBytes) != string(afterBytes) {
		t.Fatalf("a later edit changed the record of an earlier Load\n before %s\n after %s", beforeBytes, afterBytes)
	}
}

// The record must name the lowered rule. Lowering another rule and recording
// this one must be refused by the manifest, so the pair cannot drift apart.
func TestRecordAndOutputNameTheSameRule(t *testing.T) {
	root, loaded := fixtureWorkspace(t)
	opts := options()
	opts.Root, opts.Rule = root, fixtureRuleID
	r, err := inputrecord.FromLoad(loaded, opts)
	if err != nil {
		t.Fatal(err)
	}
	out := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules: []goemit.Rule{{
			Validation:    semantic.Validation{ID: fixtureRuleID, Kind: semantic.ValidationPositive, Attribute: "sales.order_line.quantity"},
			AttributeType: "std.decimal",
		}},
	})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	manifest, err := out.ManifestFor(r, goemit.Writer)
	if err != nil {
		t.Fatalf("the record did not attach to the output it describes: %v", err)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatal(err)
	}
	want, err := r.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Input != want {
		t.Fatalf("manifest input %q, want %q", manifest.Input, want)
	}
	if err := manifest.Verify(func(path string) ([]byte, error) { return out.File(path), nil }); err != nil {
		t.Fatalf("the manifest does not verify against the emitted files: %v", err)
	}
}

// Each refusal names an input the record could not observe honestly.
func TestFromLoadRefusals(t *testing.T) {
	root, loaded := fixtureWorkspace(t)
	base := options()
	base.Root, base.Rule = root, fixtureRuleID
	if _, err := inputrecord.FromLoad(loaded, base); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	for _, tc := range []struct {
		why    string
		mutate func(*inputrecord.Options)
	}{
		{"no root", func(o *inputrecord.Options) { o.Root = "" }},
		{"no rule", func(o *inputrecord.Options) { o.Rule = "" }},
		{"unknown rule", func(o *inputrecord.Options) { o.Rule = "sales.order_line.does_not_exist" }},
		{"unknown kind", func(o *inputrecord.Options) { o.Kind = "semantic-function" }},
		{"no generator", func(o *inputrecord.Options) { o.Generator = record.GeneratorPin{} }},
		{"no target package", func(o *inputrecord.Options) { o.Target.Package = "" }},
		{"changes without a commit", func(o *inputrecord.Options) { o.Commit = "" }},
	} {
		t.Run(tc.why, func(t *testing.T) {
			opts := base
			tc.mutate(&opts)
			if _, err := inputrecord.FromLoad(loaded, opts); err == nil {
				t.Fatalf("%s was accepted", tc.why)
			}
		})
	}
}
