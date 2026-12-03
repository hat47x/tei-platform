package operations

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// The Accept step is the write half of the one-cell change. These expectations
// are written from the qualification the change asks for, not from the
// implementation: every check below must refuse a stale, moved, self-granted or
// concurrently changed Source, and a successful write must leave the Source
// meaning what the plan said.
func granted() RequiredCellWriterGrant {
	return RequiredCellWriterGrant{Observable: true, Granted: true, IssuedBy: "owner", Writer: "studio"}
}

func snapshotOf(t *testing.T, root string) string {
	t.Helper()
	subject := sourceindex.Subject{Kind: "semantic-data", ID: requiredPreviewDataID}
	read, err := ReadWorkspaceSubject(root, subject)
	if err != nil {
		t.Fatal(err)
	}
	return read.Inspection.SnapshotFingerprint
}

func TestRequiredCellAcceptWritesThePlannedBytes(t *testing.T) {
	root, before := requiredPreviewWorkspace(t)
	snapshot := snapshotOf(t, root)

	got := AcceptRequiredCell(root, requiredPreviewDataID, requiredPreviewAttrID, snapshot, true, granted())
	if got.Outcome != RequiredCellApplied {
		t.Fatalf("outcome=%s code=%s reason=%s", got.Outcome, got.Code, got.Reason)
	}
	// The expectation is the literal fixture row, not the plan's result.
	row := "| snapshotFingerprint | std.text | no | Snapshot |"
	want := bytes.Replace(before, []byte(row), []byte("| snapshotFingerprint | std.text | yes | Snapshot |"), 1)
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(requiredPreviewPath)))
	if err != nil || !bytes.Equal(content, want) {
		t.Fatalf("written Source differs from the independent expectation: %v", err)
	}
	if got.AfterFingerprint != sourceindex.Fingerprint(want) {
		t.Fatal("the reported fingerprint is not the written Source's fingerprint")
	}
	// A second Accept of the same change from the same observation must not
	// write again: the observation is stale now.
	second := AcceptRequiredCell(root, requiredPreviewDataID, requiredPreviewAttrID, snapshot, true, granted())
	if second.Outcome != RequiredCellRetryable || second.Code != InspectionStaleSnapshot {
		t.Fatalf("the stale observation was not refused: %+v", second)
	}
}

func TestRequiredCellAcceptRefusesWithoutAWriterGrant(t *testing.T) {
	root, before := requiredPreviewWorkspace(t)
	snapshot := snapshotOf(t, root)
	for name, grant := range map[string]RequiredCellWriterGrant{
		"unobservable": {Observable: false, Granted: true, IssuedBy: "owner", Writer: "studio"},
		"absent":       {Observable: true, Granted: false, IssuedBy: "owner", Writer: "studio"},
		"unattributed": {Observable: true, Granted: true, Writer: "studio"},
		"self-issued":  {Observable: true, Granted: true, IssuedBy: "studio", Writer: "studio"},
	} {
		t.Run(name, func(t *testing.T) {
			got := AcceptRequiredCell(root, requiredPreviewDataID, requiredPreviewAttrID, snapshot, true, grant)
			if got.Outcome == RequiredCellApplied {
				t.Fatal("a write happened without a usable grant")
			}
			content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(requiredPreviewPath)))
			if err != nil || !bytes.Equal(content, before) {
				t.Fatalf("Source changed although the grant was refused: %v", err)
			}
			if name == "unobservable" {
				// WRITER_GRANT_UNOBSERVABLE is the code that stops the change as
				// unsupported rather than pretending the write was authorised.
				if got.Outcome != RequiredCellUnsupported || got.Code != "WRITER_GRANT_UNOBSERVABLE" {
					t.Fatalf("an unobservable grant must stop as unsupported/WRITER_GRANT_UNOBSERVABLE, not %s/%s", got.Outcome, got.Code)
				}
			}
			if name != "unobservable" && got.Outcome != RequiredCellRefused {
				t.Fatalf("outcome=%s want refused", got.Outcome)
			}
		})
	}
}

// A change between the observation and the write is a detectable conflict. Who
// changed it is not observable, so the layer says only that the bytes differ.
func TestRequiredCellAcceptRefusesAByteConflict(t *testing.T) {
	root, before := requiredPreviewWorkspace(t)
	snapshot := snapshotOf(t, root)
	path := filepath.Join(root, filepath.FromSlash(requiredPreviewPath))
	// Another writer changes prose without changing the Canonical World.
	edited := bytes.Replace(before, []byte("編集対象ではない"), []byte("別の説明文"), 1)
	if err := os.WriteFile(path, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	got := AcceptRequiredCell(root, requiredPreviewDataID, requiredPreviewAttrID, snapshot, true, granted())
	// A prose change moves the Source Index, so either guard can be the one that
	// refuses: the stale-snapshot check (the observation is not this Workspace
	// any more) or the byte comparison (the plan read other bytes than the file
	// holds now). Both are detectable conflicts and neither writes.
	if got.Outcome != RequiredCellRetryable {
		t.Fatalf("a concurrent byte change was not refused as retryable: outcome=%s code=%s", got.Outcome, got.Code)
	}
	if got.Code != "REQUIRED_CELL_SOURCE_CONFLICT" && got.Code != InspectionStaleSnapshot {
		t.Fatalf("the conflict was not named: %s", got.Code)
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, edited) {
		t.Fatalf("the conflicting Source was overwritten: %v", err)
	}
}

// A moved Source is a different Source: the exact path the observation named no
// longer declares the Data.
func TestRequiredCellAcceptRefusesAMovedSource(t *testing.T) {
	root, _ := requiredPreviewWorkspace(t)
	snapshot := snapshotOf(t, root)
	original := filepath.Join(root, filepath.FromSlash(requiredPreviewPath))
	moved := filepath.Join(root, "semantic", "moved.tei.md")
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	got := AcceptRequiredCell(root, requiredPreviewDataID, requiredPreviewAttrID, snapshot, false, granted())
	if got.Outcome == RequiredCellApplied {
		t.Fatal("a moved Source was written")
	}
	if got.Outcome != RequiredCellRetryable && got.Outcome != RequiredCellRefused {
		t.Fatalf("unexpected outcome for a moved Source: %+v", got)
	}
	if _, err := os.Stat(original); !os.IsNotExist(err) {
		t.Fatal("the moved Source was recreated at the old path")
	}
}

// The same-name Source case: a second file declares the same Data, so the
// indexed definition is no longer the one cell the observation read.
func TestRequiredCellAcceptRefusesASameNameSecondSource(t *testing.T) {
	root, before := requiredPreviewWorkspace(t)
	snapshot := snapshotOf(t, root)
	second := filepath.Join(root, "semantic", "second.tei.md")
	content := strings.Replace(string(before), "| snapshotFingerprint | std.text | no | Snapshot |",
		"| snapshotFingerprint | std.text | yes | Snapshot |", 1)
	if err := os.WriteFile(second, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got := AcceptRequiredCell(root, requiredPreviewDataID, requiredPreviewAttrID, snapshot, true, granted())
	if got.Outcome == RequiredCellApplied {
		t.Fatal("a second Source declaring the same Data was written through")
	}
	written, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(requiredPreviewPath)))
	if err != nil || !bytes.Equal(written, before) {
		t.Fatalf("the observed Source changed although a second declaration exists: %v", err)
	}
}

// After the write, the Source must still load and state the planned value. The
// reload is part of the check, so a write whose bytes land but whose meaning
// does not is reported as an unknown effect, never as applied.
func TestRequiredCellAcceptReloadsTheWrittenSource(t *testing.T) {
	root, _ := requiredPreviewWorkspace(t)
	snapshot := snapshotOf(t, root)
	got := AcceptRequiredCell(root, requiredPreviewDataID, requiredPreviewAttrID, snapshot, true, granted())
	if got.Outcome != RequiredCellApplied {
		t.Fatalf("outcome=%s", got.Outcome)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !requiredAttributeIn(loaded, requiredPreviewDataID, requiredPreviewAttrID, true) {
		t.Fatal("the written Workspace does not state the planned required value")
	}
}

// A plan that cannot be made (here: the Data has no such attribute) is a
// refusal with its own code, and nothing is written.
func TestRequiredCellAcceptRefusesAnUnplannableChange(t *testing.T) {
	root, before := requiredPreviewWorkspace(t)
	snapshot := snapshotOf(t, root)
	got := AcceptRequiredCell(root, requiredPreviewDataID, "studio.inspection_response.no_such_attribute", snapshot, true, granted())
	if got.Outcome != RequiredCellRefused || got.Code != "REQUIRED_CELL_PLAN_REFUSED" {
		t.Fatalf("want REQUIRED_CELL_PLAN_REFUSED, got %+v", got)
	}
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(requiredPreviewPath)))
	if err != nil || !bytes.Equal(content, before) {
		t.Fatalf("Source changed although the plan was refused: %v", err)
	}
}
