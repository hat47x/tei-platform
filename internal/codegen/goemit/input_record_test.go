package goemit_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/record"
	"tei/internal/semantic"
)

// pinnedRule is the one rule these tests lower. Its Go names are fixed by the
// attribute name, so the expectations below are typed in from that name, not
// read back from Emit.
func pinnedRule() goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        "sales.order_line.quantity_positive",
			Kind:      semantic.ValidationPositive,
			Attribute: "sales.order_line.quantity",
		},
		AttributeType: "std.decimal",
	}
}

func emitted(t *testing.T) goemit.Output {
	t.Helper()
	out := goemit.Emit(goemit.Input{PackageName: "main", Rules: []goemit.Rule{pinnedRule()}})
	if err := out.Err(); err != nil {
		t.Fatalf("Emit: %v", err)
	}
	return out
}

// inputRecordFor builds a complete observation of the pinned rule. The digests
// are of typed-in text, so nothing here is read back from the code under test.
func inputRecordFor(t *testing.T, out goemit.Output) record.InputRecord {
	t.Helper()
	source := out.File(out.Trace[0].File)
	if source == nil {
		t.Fatal("trace names a file Emit did not emit")
	}
	r, err := record.NewInputRecord(record.InputRecord{
		Schema:         record.InputRecordSchema,
		Generator:      record.GeneratorPin{ID: "goemit", Version: "1.0.0", SourceDigest: record.Fingerprint([]byte("goemit source"))},
		Workspace:      record.WorkspacePin{Path: "tei.workspace.yaml", SHA256: record.Fingerprint([]byte("manifest"))},
		SourceRevision: record.Fingerprint([]byte("managed sources")),
		Rule: record.SourcePin{
			Subject:      record.SubjectPin{Kind: "semantic-validation", ID: string(out.Trace[0].Element)},
			ArtifactPath: "semantic/sales/order-line-rules.tei.md",
			Range: record.SourceRange{
				Start: record.SourcePosition{Offset: 10, Line: 2, Column: 1},
				End:   record.SourcePosition{Offset: 60, Line: 2, Column: 51},
			},
			Role:   "definition",
			Digest: record.Fingerprint(source),
		},
		Target: record.TargetPin{Language: "go", Package: "main"},
	})
	if err != nil {
		t.Fatalf("build input record: %v", err)
	}
	return r
}

// The manifest of a generation names the input record it was written from, so
// a reader that holds both can recompute the link.
func TestManifestForNamesTheInputRecord(t *testing.T) {
	out := emitted(t)
	r := inputRecordFor(t, out)
	manifest, err := out.ManifestFor(r, goemit.Writer)
	if err != nil {
		t.Fatalf("ManifestFor: %v", err)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("manifest naming a record: %v", err)
	}
	want, err := r.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Input != want {
		t.Fatalf("manifest input %q, want %q", manifest.Input, want)
	}
	// The digest the record reports covers the same bytes the manifest names.
	digest, err := r.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if digest != "sha256:"+manifest.Input {
		t.Fatalf("record digest %s does not cover manifest input %s", digest, manifest.Input)
	}
	// The members are the emitted files, unchanged: attaching a record must
	// not alter what was generated.
	plain := out.Manifest(goemit.Writer)
	if len(manifest.Files) != len(plain.Files) {
		t.Fatalf("manifest members %d, plain %d", len(manifest.Files), len(plain.Files))
	}
	for i, file := range manifest.Files {
		if file != plain.Files[i] {
			t.Fatalf("member %d differs: %+v vs %+v", i, file, plain.Files[i])
		}
	}
}

// Two generations of the same rule from the same inputs must give the same
// manifest input; a changed record must give a different one.
func TestManifestForTracksTheRecord(t *testing.T) {
	out := emitted(t)
	first := inputRecordFor(t, out)
	a, err := out.ManifestFor(first, goemit.Writer)
	if err != nil {
		t.Fatal(err)
	}
	again := inputRecordFor(t, out)
	b, err := out.ManifestFor(again, goemit.Writer)
	if err != nil {
		t.Fatal(err)
	}
	if a.Input != b.Input {
		t.Fatalf("the same observation gave different manifest inputs: %s vs %s", a.Input, b.Input)
	}
	changed := inputRecordFor(t, out)
	changed.Commit = strings.Repeat("c", 40)
	c, err := out.ManifestFor(changed, goemit.Writer)
	if err != nil {
		t.Fatal(err)
	}
	if a.Input == c.Input {
		t.Fatal("a changed observation gave the same manifest input")
	}
}

// A record that describes another design element must not be attached to this
// generation: the manifest would then claim the files came from that rule.
func TestManifestForRefusesAnotherRule(t *testing.T) {
	out := emitted(t)
	r := inputRecordFor(t, out)
	r.Rule.Subject.ID = "sales.order_line.bonus_quantity_positive"
	if _, err := out.ManifestFor(r, goemit.Writer); err == nil {
		t.Fatal("a record naming another rule was accepted")
	}
}

func TestManifestForRefusesATraceWithoutItsGeneratedSymbol(t *testing.T) {
	out := emitted(t)
	r := inputRecordFor(t, out)
	out.Trace[0].Check = "MissingGeneratedCheck"
	if _, err := out.ManifestFor(r, goemit.Writer); err == nil {
		t.Fatal("a record was attached to a manifest that does not contain the traced check")
	}
}

// A record naming a package the files do not declare must be refused, or the
// manifest would name a target the output was not written for.
func TestManifestForRefusesAnotherTarget(t *testing.T) {
	out := emitted(t)
	for _, pkg := range []string{"rules", "other"} {
		t.Run(pkg, func(t *testing.T) {
			r := inputRecordFor(t, out)
			r.Target.Package = pkg
			if _, err := out.ManifestFor(r, goemit.Writer); err == nil {
				t.Fatalf("a record naming package %q was accepted", pkg)
			}
		})
	}
}

// A record that does not validate has no digest, so it cannot name a manifest.
func TestManifestForRefusesAnInvalidRecord(t *testing.T) {
	out := emitted(t)
	r := inputRecordFor(t, out)
	r.Schema = ""
	if _, err := out.ManifestFor(r, goemit.Writer); err == nil {
		t.Fatal("a record without a schema was accepted")
	}
}

// An output that traces no rule cannot name an input record: the double
// would not describe a generation.
func TestManifestForNeedsATracedRule(t *testing.T) {
	empty := goemit.Output{}
	if _, err := empty.ManifestFor(record.InputRecord{}, goemit.Writer); err == nil {
		t.Fatal("an empty output accepted an input record")
	}
}
