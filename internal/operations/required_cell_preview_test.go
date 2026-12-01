package operations

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

const requiredPreviewDataID = "studio.inspection_response"
const requiredPreviewAttrID = "studio.inspection_response.snapshot_fingerprint"
const requiredPreviewPath = "semantic/inspection-response.tei.md"

func requiredPreviewWorkspace(t *testing.T) (string, []byte) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "semantic"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "workspace: studio_preview\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	source := []byte("# 編集対象ではない no\r\n\r\n" +
		"<!-- tei: data InspectionResponse in studio -->\r\n" +
		"| attribute | type | required | display |\r\n" +
		"| --- | --- | --- | --- |\r\n" +
		"| schemaVersion | std.text | yes | Schema |\r\n" +
		"| snapshotFingerprint | std.text | no | Snapshot |\r\n")
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(requiredPreviewPath)), source, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, source
}

func TestRequiredCellPreviewUsesOneIndexedLoad(t *testing.T) {
	root, before := requiredPreviewWorkspace(t)
	subject := sourceindex.Subject{Kind: "semantic-data", ID: requiredPreviewDataID}
	read, err := ReadWorkspaceSubject(root, subject)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, requiredPreviewAttrID, read.Inspection.SnapshotFingerprint, true)
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != requiredPreviewPath || p.AttributeID != requiredPreviewAttrID ||
		p.ModelRevision != read.ModelRevision || p.Inspection.SnapshotFingerprint != read.Inspection.SnapshotFingerprint {
		t.Fatalf("plan not bound to the requested observation: %+v", p)
	}
	// Expected position and bytes are derived from a literal fixture row,
	// not from the planner's returned position or resulting Source.
	row := "| snapshotFingerprint | std.text | no | Snapshot |"
	offset := bytes.Index(before, []byte(row)) + len("| snapshotFingerprint | std.text | ")
	want := bytes.Replace(before, []byte(row), []byte("| snapshotFingerprint | std.text | yes | Snapshot |"), 1)
	if p.Plan.Start != offset || p.Plan.End != offset+2 ||
		p.Plan.Before != "no" || p.Plan.After != "yes" ||
		p.Plan.BeforeFingerprint != sourceindex.Fingerprint(before) ||
		p.Plan.AfterFingerprint != sourceindex.Fingerprint(want) ||
		!bytes.Equal(p.Plan.ResultBytes(), want) {
		t.Fatal("plan differs from the independent Source expectation")
	}
	actual, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(requiredPreviewPath)))
	if err != nil || !bytes.Equal(actual, before) {
		t.Fatalf("read-only preview changed Source: %v", err)
	}
}

func TestRequiredCellPreviewRejectsStaleLocationAndBytes(t *testing.T) {
	for _, mode := range []string{"move", "prose"} {
		t.Run(mode, func(t *testing.T) {
			root, before := requiredPreviewWorkspace(t)
			subject := sourceindex.Subject{Kind: "semantic-data", ID: requiredPreviewDataID}
			initial, err := InspectSubject(root, subject)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, filepath.FromSlash(requiredPreviewPath))
			currentPath := requiredPreviewPath
			if mode == "move" {
				currentPath = "semantic/moved.tei.md"
				if err := os.Rename(path, filepath.Join(root, filepath.FromSlash(currentPath))); err != nil {
					t.Fatal(err)
				}
			} else {
				before = []byte(strings.Replace(string(before), "編集対象ではない", "変更された説明文", 1))
				if err := os.WriteFile(path, before, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, err = PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, requiredPreviewAttrID, initial.SnapshotFingerprint, true)
			inspectionCode(t, err, InspectionStaleSnapshot)
			current, err := InspectSubject(root, subject)
			if err != nil {
				t.Fatal(err)
			}
			if current.WorldFingerprint != initial.WorldFingerprint {
				t.Fatal("fixture should preserve the Canonical World")
			}
			p, err := PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, requiredPreviewAttrID, current.SnapshotFingerprint, true)
			if err != nil || p.Path != currentPath || p.Plan.BeforeFingerprint != sourceindex.Fingerprint(before) {
				t.Fatalf("fresh observation failed: %v, %+v", err, p)
			}
			for _, attr := range []string{requiredPreviewDataID + ".unknown", requiredPreviewDataID + ".schema_version"} {
				if _, err := PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, attr, current.SnapshotFingerprint, true); err == nil {
					t.Fatalf("missing or unchanged attribute %q was planned", attr)
				}
			}
			if _, err := PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, requiredPreviewAttrID, "", true); err == nil {
				t.Fatal("missing expected snapshot accepted")
			}
		})
	}
}

func TestRequiredCellPreviewIndependentRoundTrip(t *testing.T) {
	root, before := requiredPreviewWorkspace(t)
	subject := sourceindex.Subject{Kind: "semantic-data", ID: requiredPreviewDataID}
	initial, err := InspectSubject(root, subject)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, requiredPreviewAttrID, initial.SnapshotFingerprint, true)
	if err != nil {
		t.Fatal(err)
	}
	// Independent byte oracle for the literal Japanese/CRLF fixture.
	want := bytes.Replace(before, []byte("| snapshotFingerprint | std.text | no | Snapshot |"), []byte("| snapshotFingerprint | std.text | yes | Snapshot |"), 1)
	if len(before) != 249 || p.Plan.Start != 232 || p.Plan.End != 234 ||
		!bytes.Equal(p.Plan.ResultBytes(), want) {
		t.Fatal("unexpected forward edit")
	}
	// Build the semantic expectation from the original parsed Data, changing
	// exactly one named attribute, independently of the returned edit plan.
	readData := func() semantic.Data {
		t.Helper()
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := inspectCanonical(loaded.World, subject)
		if err != nil {
			t.Fatal(err)
		}
		var data semantic.Data
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	originalData := readData()
	expectedData := readData()
	matches := 0
	for i := range expectedData.Attributes {
		if string(expectedData.Attributes[i].ID) == requiredPreviewAttrID {
			if expectedData.Attributes[i].Required {
				t.Fatal("fixture must start with an optional attribute")
			}
			expectedData.Attributes[i].Required = true
			matches++
		}
	}
	if matches != 1 {
		t.Fatal("fixture must contain exactly one target attribute")
	}
	// Only the isolated test workspace is written. This is not Accept.
	path := filepath.Join(root, filepath.FromSlash(requiredPreviewPath))
	if err := os.WriteFile(path, want, 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := InspectSubject(root, subject)
	if err != nil {
		t.Fatal(err)
	}
	if actual := readData(); !reflect.DeepEqual(actual, expectedData) {
		t.Fatalf("unexpected Data change: got %+v, want %+v", actual, expectedData)
	}
	if changed.WorldFingerprint == initial.WorldFingerprint {
		t.Fatal("required change did not change the World")
	}
	_, err = PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, requiredPreviewAttrID, initial.SnapshotFingerprint, false)
	inspectionCode(t, err, InspectionStaleSnapshot)
	reverse, err := PlanRequiredCellAtSnapshot(root, requiredPreviewDataID, requiredPreviewAttrID, changed.SnapshotFingerprint, false)
	if err != nil {
		t.Fatal(err)
	}
	if reverse.Plan.Start != 232 || reverse.Plan.End != 235 ||
		reverse.Plan.Before != "yes" || reverse.Plan.After != "no" ||
		!bytes.Equal(reverse.Plan.ResultBytes(), before) {
		t.Fatal("unexpected reverse edit")
	}
	if err := os.WriteFile(path, reverse.Plan.ResultBytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	restored, err := InspectSubject(root, subject)
	if err != nil {
		t.Fatal(err)
	}
	if actual := readData(); !reflect.DeepEqual(actual, originalData) {
		t.Fatal("restored Source did not restore the original Data")
	}
	if restored.WorldFingerprint != initial.WorldFingerprint {
		t.Fatal("restored Source did not restore the World")
	}
}
