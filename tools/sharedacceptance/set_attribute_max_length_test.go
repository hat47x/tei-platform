package sharedacceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/realization"
	"tei/internal/workspace"
)

const maxLengthAttributeID = "studio.inspection_response.snapshot_fingerprint"

func maxLengthWorkspace(t *testing.T, cell string) (string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "studio-scratch")
	writeFile(t, filepath.Join(root, "tei.workspace.yaml"),
		"workspace: studio_reader\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n")
	source := "# Model\n\nThe number 3 in prose must survive.\n\n" +
		"<!-- tei: data InspectionResponse in studio -->\n" +
		"| attribute | type | max-length |\n" +
		"| --- | --- | --- |\n" +
		"| schemaVersion | std.text | 3 |\n" +
		"| snapshotFingerprint | std.text | " + cell + " |\n"
	writeFile(t, filepath.Join(root, filepath.FromSlash(authoringRequiredFile)), source)
	return root, source
}

func maxLengthCandidate(t *testing.T, root string, value *int) []byte {
	return mustJSON(t, Candidate{
		Schema: candidateSchema, ID: "max-length-change",
		BaseModelRevision: revisionOfDir(t, root),
		Origin:            Origin{Kind: "studio", Actor: "test"},
		Intent:            "Change one max-length cell",
		Delta:             []Operation{{Op: opSetAttributeMaxLength, ID: maxLengthAttributeID, MaxLength: value}},
	})
}

// The width of the varchar column that realizes the attribute, as desired-schema
// would derive it from the reloaded meaning.
func derivedWidth(t *testing.T, root string) int {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	mappings := realization.WithSemanticVarcharWidths([]persistence.Mapping{{
		Columns: []persistence.ColumnMapping{{Attribute: core.CanonicalID(maxLengthAttributeID), Storage: persistence.StorageVarchar}},
	}}, realization.SemanticAttributeIndex(loaded.World))
	width := mappings[0].Columns[0].MaxLength
	if width == nil {
		t.Fatal("no width derived")
	}
	return *width
}

func TestSetAttributeMaxLengthPreviewAcceptAndReload(t *testing.T) {
	for _, tc := range []struct{ name, cell string }{{"declared", "3"}, {"undeclared", ""}} {
		t.Run(tc.name, func(t *testing.T) {
			root, source := maxLengthWorkspace(t, tc.cell)
			two := 2
			raw := maxLengthCandidate(t, root, &two)
			before := treeDigest(t, root)
			ev, err := evaluate(root, raw)
			if err != nil || !ev.preview.Acceptable {
				t.Fatalf("preview: err=%v diag=%+v", err, allDiagnostics(ev.preview))
			}
			assertTreeUnchanged(t, before, treeDigest(t, root))

			decision, err := accept(root, raw, acceptOptions{})
			if err != nil || decision.Decision != "accepted" || !decision.SourceChanged {
				t.Fatalf("accept: %+v %v", decision, err)
			}
			// An empty cell receives the number at its start, keeping its padding.
			written := "| snapshotFingerprint | std.text | 2 |"
			if tc.cell == "" {
				written = "| snapshotFingerprint | std.text |2  |"
			}
			want := strings.Replace(source, "| snapshotFingerprint | std.text | "+tc.cell+" |", written, 1)
			got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(authoringRequiredFile)))
			if err != nil || string(got) != want {
				t.Fatalf("unexpected Source: %v\n%s", err, got)
			}
			if width := derivedWidth(t, root); width != 2 {
				t.Fatalf("derived varchar width = %d, want 2", width)
			}
			stale, err := evaluate(root, raw)
			if err != nil || stale.preview.Acceptable || !hasCode(diagnosticCodes(stale.preview), "STALE_BASE_MODEL_REVISION") {
				t.Fatalf("stale candidate: err=%v diag=%v", err, diagnosticCodes(stale.preview))
			}
		})
	}
}

func TestSetAttributeMaxLengthFailsClosed(t *testing.T) {
	two, three, zero, negative := 2, 3, 0, -1
	for _, tc := range []struct {
		name  string
		value *int
		id    string
		code  string
	}{
		{"absent", nil, maxLengthAttributeID, "CANDIDATE_NORMALIZE"},
		{"zero", &zero, maxLengthAttributeID, "CANDIDATE_NORMALIZE"},
		{"negative", &negative, maxLengthAttributeID, "CANDIDATE_NORMALIZE"},
		{"unchanged", &three, maxLengthAttributeID, "ATTRIBUTE_MAX_LENGTH_UNCHANGED"},
		{"unknown attribute", &two, "studio.unknown", "ATTRIBUTE_NOT_FOUND"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := maxLengthWorkspace(t, "3")
			before := treeDigest(t, root)
			var c Candidate
			c.Schema, c.ID, c.BaseModelRevision = candidateSchema, "negative", revisionOfDir(t, root)
			c.Origin, c.Intent = Origin{Kind: "studio", Actor: "test"}, "negative case"
			c.Delta = []Operation{{Op: opSetAttributeMaxLength, ID: tc.id, MaxLength: tc.value}}
			ev, err := evaluate(root, mustJSON(t, c))
			if err != nil || ev.preview.Acceptable || !hasCode(diagnosticCodes(ev.preview), tc.code) {
				t.Fatalf("err=%v diag=%+v", err, allDiagnostics(ev.preview))
			}
			assertTreeUnchanged(t, before, treeDigest(t, root))
		})
	}
}

func TestSetAttributeMaxLengthRefusesMissingColumnAndNativeSource(t *testing.T) {
	root, _ := requiredAuthoringWorkspace(t)
	two := 2
	ev, err := evaluate(root, maxLengthCandidate(t, root, &two))
	if err != nil || ev.preview.Acceptable || !hasCode(diagnosticCodes(ev.preview), "ATTRIBUTE_MAX_LENGTH_ANCHOR_UNRESOLVED") {
		t.Fatalf("missing column: err=%v diag=%+v", err, allDiagnostics(ev.preview))
	}

	native := scratchWorkspace(t)
	before := treeDigest(t, native)
	var c Candidate
	c.Schema, c.ID, c.BaseModelRevision = candidateSchema, "native", revisionOfDir(t, native)
	c.Origin, c.Intent = Origin{Kind: "studio", Actor: "test"}, "native source"
	c.Delta = []Operation{{Op: opSetAttributeMaxLength, ID: "sales.order_line.order_line_id", MaxLength: &two}}
	ev, err = evaluate(native, mustJSON(t, c))
	if err != nil || ev.preview.Acceptable || !hasCode(diagnosticCodes(ev.preview), "ATTRIBUTE_SOURCE_FORMAT_UNSUPPORTED") {
		t.Fatalf("native: err=%v diag=%+v", err, allDiagnostics(ev.preview))
	}
	assertTreeUnchanged(t, before, treeDigest(t, native))
}

func TestSetAttributeMaxLengthRefusesTypeThatCannotHoldIt(t *testing.T) {
	two := 2
	for _, tc := range []struct{ name, typeRef, code string }{
		{"not text", "std.integer", "ATTRIBUTE_MAX_LENGTH_TYPE_NOT_TEXT"},
		// Three code points, one more than the new max-length.
		{"shorter than an allowed value", "studio.state", "ATTRIBUTE_MAX_LENGTH_BELOW_VALUE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, source := maxLengthWorkspace(t, "3")
			writeFile(t, filepath.Join(root, "semantic", "types.tei"),
				"namespace studio\n\ntype State from std.code values { \"ab\" \"完了済\" }\n")
			writeFile(t, filepath.Join(root, filepath.FromSlash(authoringRequiredFile)),
				strings.Replace(source, "| snapshotFingerprint | std.text |", "| snapshotFingerprint | "+tc.typeRef+" |", 1))
			before := treeDigest(t, root)
			ev, err := evaluate(root, maxLengthCandidate(t, root, &two))
			if err != nil || ev.preview.Acceptable || !hasCode(diagnosticCodes(ev.preview), tc.code) {
				t.Fatalf("err=%v diag=%+v", err, allDiagnostics(ev.preview))
			}
			assertTreeUnchanged(t, before, treeDigest(t, root))
		})
	}
}
