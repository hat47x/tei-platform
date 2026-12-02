package record_test

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tei/internal/codegen/record"
)

func sorted(values []string) []string {
	sort.Strings(values)
	return values
}

// digestOf returns the "sha256:<hex>" digest of text. The tests use it to
// build distinct, checkable inputs; no expectation below is a digest the code
// under test computed.
func digestOf(text string) string { return record.Fingerprint([]byte(text)) }

// TestEachSchemaIsDraft2020WithItsID and TestSchemasMatchTheGoTypes above now
// cover the input record through recordTypes. Nothing here repeats them.

// A caller who writes the record reads back exactly the bytes that were
// digested, so the Manifest's Input names the record it was written beside.
func TestInputRecordDigestCoversItsBytes(t *testing.T) {
	r := validInputRecord()
	raw, err := r.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := r.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if want := record.Fingerprint(raw); digest != want {
		t.Fatalf("Digest() = %s, want %s", digest, want)
	}
	bare, err := r.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	if want := record.DigestHex(raw); bare != want {
		t.Fatalf("ManifestInput() = %s, want %s", bare, want)
	}
	// A manifest that names this record validates, and names the same bytes.
	manifest := record.NewManifest(bare, []record.FileContent{{Path: "a.go", Content: []byte("package a\n")}}, "goemit", "")
	if err := manifest.Validate(); err != nil {
		t.Fatalf("manifest naming the input record: %v", err)
	}
	if manifest.Input != bare {
		t.Fatalf("manifest input %q, want %q", manifest.Input, bare)
	}
}

// An observation made outside a checkout records no commit and no changes:
// without a tree there is nothing whose changes could have been listed, and
// the record must not let a reader believe a clean tree was observed.
func TestInputRecordOutsideACheckout(t *testing.T) {
	r := validInputRecord()
	r.Commit = ""
	r.Changes = []record.ChangedFile{}
	accepted, err := record.NewInputRecord(r)
	if err != nil {
		t.Fatalf("an observation outside a checkout was refused: %v", err)
	}
	raw, err := accepted.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"commit"`) {
		t.Fatalf("a record without a commit names one: %s", raw)
	}
	r.Changes = []record.ChangedFile{{Path: "a.go", State: record.ChangeModified, SHA256: digestOf("a")}}
	if err := r.Validate(); err == nil {
		t.Fatal("a record with changes but no commit was accepted")
	}
}

// Two observations of the same inputs must give the same bytes whatever order
// the caller listed the changes in. Otherwise the digest of an unchanged
// generation would change with the order `git status` happened to report.
func TestInputRecordOrderDoesNotChangeItsBytes(t *testing.T) {
	forward := validInputRecord()
	reversed := validInputRecord()
	reversed.Changes = []record.ChangedFile{forward.Changes[1], forward.Changes[0]}
	reversed.ExternalInputs = []record.ExternalInput{forward.ExternalInputs[1], forward.ExternalInputs[0]}

	a, err := record.NewInputRecord(forward)
	if err != nil {
		t.Fatal(err)
	}
	b, err := record.NewInputRecord(reversed)
	if err != nil {
		t.Fatal(err)
	}
	first, err := a.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("order changed the record\n a %s\n b %s", first, second)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("order changed the record: %+v vs %+v", a, b)
	}
}

// A different observation must give a different digest: otherwise a record
// that says nothing new would pass as evidence that the inputs were the same.
func TestInputRecordDigestSeparatesObservations(t *testing.T) {
	base := validInputRecord()
	baseBytes, err := base.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func(*record.InputRecord){
		"commit":          func(r *record.InputRecord) { r.Commit = strings.Repeat("b", 40) },
		"source revision": func(r *record.InputRecord) { r.SourceRevision = digestOf("another revision") },
		"rule digest":     func(r *record.InputRecord) { r.Rule.Digest = digestOf("another rule") },
		"rule range":      func(r *record.InputRecord) { r.Rule.Range.Start.Offset = 7 },
		"target package":  func(r *record.InputRecord) { r.Target.Package = "other" },
		"lock":            func(r *record.InputRecord) { r.Lock = digestOf("a lock") },
		"change state": func(r *record.InputRecord) {
			r.Changes[0].State = record.ChangeDeleted
			r.Changes[0].SHA256 = ""
		},
		"change digest":  func(r *record.InputRecord) { r.Changes[0].SHA256 = digestOf("changed bytes") },
		"external input": func(r *record.InputRecord) { r.ExternalInputs[0].Digest = digestOf("another pin") },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			changed := validInputRecord()
			mutate(&changed)
			raw, err := changed.Bytes()
			if err != nil {
				t.Fatalf("%s: the changed record does not validate: %v", name, err)
			}
			if string(raw) == string(baseBytes) {
				t.Fatalf("%s: the changed observation gave the same bytes", name)
			}
		})
	}
}

// Every rule the schema states is enforced by Validate, so a caller needs no
// JSON Schema library. Each case below breaks exactly one rule. A case marked
// repairable is one NewInputRecord fixes by sorting or by turning a nil list
// into an empty one; those are the only repairs it makes, and Validate still
// refuses the record as written.
func TestBadInputRecordsAreRejected(t *testing.T) {
	for _, tc := range []struct {
		why        string
		repairable bool
		mutate     func(*record.InputRecord)
	}{
		{"no schema", false, func(r *record.InputRecord) { r.Schema = "" }},
		{"another schema", false, func(r *record.InputRecord) { r.Schema = record.ManifestSchema }},
		{"no generator", false, func(r *record.InputRecord) { r.Generator.ID = "" }},
		{"generator version not numeric", false, func(r *record.InputRecord) { r.Generator.Version = "1.0" }},
		{"generator digest bare", false, func(r *record.InputRecord) {
			r.Generator.SourceDigest = strings.TrimPrefix(r.Generator.SourceDigest, "sha256:")
		}},
		{"upper-case digest", false, func(r *record.InputRecord) { r.Workspace.SHA256 = "SHA256:" + strings.Repeat("A", 64) }},
		{"short digest", false, func(r *record.InputRecord) { r.SourceRevision = "sha256:abc" }},
		{"no manifest path", false, func(r *record.InputRecord) { r.Workspace.Path = "" }},
		{"no subject kind", false, func(r *record.InputRecord) { r.Rule.Subject.Kind = "" }},
		{"no subject ID", false, func(r *record.InputRecord) { r.Rule.Subject.ID = "" }},
		{"no artifact path", false, func(r *record.InputRecord) { r.Rule.ArtifactPath = "" }},
		{"upper-case role", false, func(r *record.InputRecord) { r.Rule.Role = "Definition" }},
		{"empty range", false, func(r *record.InputRecord) { r.Rule.Range.End = r.Rule.Range.Start }},
		{"reversed range", false, func(r *record.InputRecord) { r.Rule.Range.End.Offset = 1 }},
		{"zero line", false, func(r *record.InputRecord) { r.Rule.Range.Start.Line = 0 }},
		{"negative offset", false, func(r *record.InputRecord) { r.Rule.Range.Start.Offset = -1 }},
		{"target language upper-case", false, func(r *record.InputRecord) { r.Target.Language = "Go" }},
		{"target package blank", false, func(r *record.InputRecord) { r.Target.Package = "_" }},
		{"target package not a name", false, func(r *record.InputRecord) { r.Target.Package = "a-b" }},
		{"short commit", false, func(r *record.InputRecord) { r.Commit = "abc123" }},
		{"upper-case commit", false, func(r *record.InputRecord) { r.Commit = strings.Repeat("A", 40) }},
		{"changes without a commit", false, func(r *record.InputRecord) { r.Commit = "" }},
		{"changes nil", true, func(r *record.InputRecord) { r.Changes = nil }},
		{"external inputs nil", true, func(r *record.InputRecord) { r.ExternalInputs = nil }},
		{"changes unsorted", true, func(r *record.InputRecord) { r.Changes[0], r.Changes[1] = r.Changes[1], r.Changes[0] }},
		{"change repeated", false, func(r *record.InputRecord) { r.Changes[1].Path = r.Changes[0].Path }},
		{"change without path", false, func(r *record.InputRecord) { r.Changes[0].Path = "" }},
		{"unknown change state", false, func(r *record.InputRecord) { r.Changes[0].State = "renamed" }},
		{"deleted path with digest", false, func(r *record.InputRecord) {
			r.Changes[0].State = record.ChangeDeleted
			r.Changes[0].SHA256 = digestOf("bytes")
		}},
		{"added path without digest", false, func(r *record.InputRecord) { r.Changes[0].SHA256 = "" }},
		{"external inputs unsorted", true, func(r *record.InputRecord) {
			r.ExternalInputs[0], r.ExternalInputs[1] = r.ExternalInputs[1], r.ExternalInputs[0]
		}},
		{"external input without ID", false, func(r *record.InputRecord) { r.ExternalInputs[0].ID = "" }},
		{"external input bad digest", false, func(r *record.InputRecord) { r.ExternalInputs[0].Digest = "not-a-digest" }},
	} {
		t.Run(tc.why, func(t *testing.T) {
			r := validInputRecord()
			tc.mutate(&r)
			if err := r.Validate(); err == nil {
				t.Fatalf("%s was accepted: %+v", tc.why, r)
			}
			if _, err := r.Bytes(); err == nil {
				t.Fatalf("%s produced bytes despite failing Validate", tc.why)
			}
			repaired, err := record.NewInputRecord(r)
			switch {
			case tc.repairable && err != nil:
				t.Fatalf("%s: NewInputRecord did not repair a case it is meant to: %v", tc.why, err)
			case !tc.repairable && err == nil:
				t.Fatalf("%s was accepted by NewInputRecord", tc.why)
			case tc.repairable:
				// The repair is order or an empty list, never a changed value.
				if len(repaired.Changes) != len(r.Changes) || len(repaired.ExternalInputs) != len(r.ExternalInputs) {
					t.Fatalf("%s: the repair dropped a member: %+v", tc.why, repaired)
				}
				if err := repaired.Validate(); err != nil {
					t.Fatalf("%s: the repaired record still fails Validate: %v", tc.why, err)
				}
			}
		})
	}
}

// The record carries no acceptance state. A field named like one would let a
// reader mistake the record for a decision, so the JSON form is pinned here:
// adding one fails until this list is changed on purpose.
func TestInputRecordCarriesNoAcceptance(t *testing.T) {
	raw, err := validInputRecord().Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"changes", "commit", "externalInputs", "generator", "lock",
		"rule", "schema", "sourceRevision", "target", "workspace",
	}
	var got []string
	for name := range fields {
		got = append(got, name)
	}
	if !reflect.DeepEqual(sorted(got), want) {
		t.Fatalf("record fields %v, want %v", sorted(got), want)
	}
}

// An unknown field in a stored record is an error, not something to drop: a
// reader that silently discarded it would report a digest of bytes it did not
// understand.
func TestInputRecordRefusesUnknownFields(t *testing.T) {
	raw, err := validInputRecord().Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	fields["accepted"] = json.RawMessage(`true`)
	changed, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(changed)))
	decoder.DisallowUnknownFields()
	var r record.InputRecord
	if err := decoder.Decode(&r); err == nil {
		t.Fatalf("an acceptance field was read as part of the record: %+v", r)
	}
}

// validInputRecord is one hand-written observation. Its digests are typed in,
// not computed by the code under test.
func validInputRecord() record.InputRecord {
	return record.InputRecord{
		Schema:         record.InputRecordSchema,
		Generator:      record.GeneratorPin{ID: "goemit", Version: "1.0.0", SourceDigest: digestOf("generator source")},
		Lock:           digestOf("lock bytes"),
		Workspace:      record.WorkspacePin{Path: "tei.workspace.yaml", SHA256: digestOf("manifest bytes")},
		SourceRevision: digestOf("managed source set"),
		Rule: record.SourcePin{
			Subject:      record.SubjectPin{Kind: "semantic-validation", ID: "sales.order_line.quantity_positive"},
			ArtifactPath: "semantic/sales/order-line-rules.tei.md",
			Range: record.SourceRange{
				Start: record.SourcePosition{Offset: 120, Line: 6, Column: 3},
				End:   record.SourcePosition{Offset: 160, Line: 6, Column: 43},
			},
			Role:   "definition",
			Digest: digestOf("rule artifact bytes"),
		},
		Target: record.TargetPin{Language: "go", Package: "main"},
		Commit: strings.Repeat("a", 40),
		Changes: []record.ChangedFile{
			{Path: "semantic/sales/order-line-rules.tei.md", State: record.ChangeModified, SHA256: digestOf("rule artifact bytes")},
			{Path: "semantic/sales/removed.tei", State: record.ChangeDeleted},
		},
		ExternalInputs: []record.ExternalInput{
			{ID: "go-target", Version: "1.0.0", Digest: digestOf("go target contract")},
			{ID: "plugin-lock", Digest: digestOf("lock bytes")},
		},
	}
}
