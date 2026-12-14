package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceindex"
)

func runSourceStatus(t *testing.T, argv ...string) (cliResultEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runSourceStatusCommand(argv, &out)
	if err != nil {
		t.Fatalf("argv=%v: %v", argv, err)
	}
	if out.Len() == 0 {
		t.Fatalf("argv=%v: no envelope on stdout", argv)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("argv=%v: not JSON: %v (%s)", argv, err, out.String())
	}
	return envelope, code
}

func sourceStatusReportOf(t *testing.T, envelope cliResultEnvelope) sourceStatusReport {
	t.Helper()
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatal(err)
	}
	var report sourceStatusReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	return report
}

// sourceStatusWorkspace writes a Workspace with the caller's files. The
// manifest and languages are the minimum the loader needs.
func sourceStatusWorkspace(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"tei.workspace.yaml": "workspace: " + name + "\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
	}
	for path, content := range files {
		all[path] = content
	}
	for path, content := range all {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const sourceStatusSettingsDocument = "# 設定の表\n\n" +
	"<!-- tei: settings sales.tax_rate -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| standard | std.decimal | yes | 0.10 |\n"

const sourceStatusExtraDocument = "# 追加の設定\n\n" +
	"<!-- tei: settings sales.extra -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| note | std.text | no | x |\n"

// recordSourceIndex captures the current Source Index the way a consumer would
// hold it: the envelope `tei source-index` writes. It uses the production read
// path so the test does not invent the recorded format.
func recordSourceIndex(t *testing.T, root string) string {
	t.Helper()
	view, mode, err := buildSourceIndexInspection(root, "", "")
	if err != nil {
		t.Fatalf("capture source index: %v", err)
	}
	envelope := cliResultEnvelope{
		SchemaVersion: "tei.cli.source-index/v0",
		OK:            true,
		Mode:          mode,
		Result:        view,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "recorded-source-index.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// recordSourceIndexWithoutIdentity captures the result object with its
// Workspace identity removed, to exercise the "belonging was not established"
// branch.
func recordSourceIndexWithoutIdentity(t *testing.T, root string) string {
	t.Helper()
	view, _, err := buildSourceIndexInspection(root, "", "")
	if err != nil {
		t.Fatalf("capture source index: %v", err)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Artifacts []sourceindex.Artifact `json:"artifacts"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "recorded-index.json")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A snapshot captured from the same Workspace it is compared with is current.
func TestSourceStatusOfAnUnchangedWorkspaceIsCurrent(t *testing.T) {
	root := sourceStatusWorkspace(t, "source_status", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	recorded := recordSourceIndex(t, root)
	envelope, code := runSourceStatus(t, "-workspace", root, "-recorded", recorded)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.source-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.source-status/v0", envelope.SchemaVersion)
	}
	report := sourceStatusReportOf(t, envelope)
	if report.Status != "current" || len(report.Drifts) != 0 {
		t.Fatalf("status=%q drifts=%+v, want current with no difference", report.Status, report.Drifts)
	}
	if !report.Workspace.Checked || !report.Workspace.Matched {
		t.Fatalf("workspace=%+v, want a matched identity", report.Workspace)
	}
	if report.Recorded.ModelRevision == "" || report.Recorded.ModelRevision != report.Current.ModelRevision {
		t.Fatalf("revisions=%q/%q, want equal non-empty revisions", report.Recorded.ModelRevision, report.Current.ModelRevision)
	}
	if len(report.Remediation.Candidates) != 0 || len(report.Remediation.NotDerived) != 0 {
		t.Fatalf("remediation=%+v, want none", report.Remediation)
	}
}

// A changed Source byte is one content movement by path, with one refresh
// candidate.
func TestSourceStatusReportsAChangedSource(t *testing.T) {
	root := sourceStatusWorkspace(t, "source_status", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	recorded := recordSourceIndex(t, root)
	// Change one byte in the Source; the document stays valid.
	changed := strings.Replace(sourceStatusSettingsDocument, "0.10", "0.11", 1)
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "settings.tei.md"), []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	envelope, code := runSourceStatus(t, "-workspace", root, "-recorded", recorded)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := sourceStatusReportOf(t, envelope)
	if report.Status != "stale" {
		t.Fatalf("status=%q, want stale", report.Status)
	}
	if len(report.Drifts) != 1 {
		t.Fatalf("drifts=%+v, want the one changed Source", report.Drifts)
	}
	drift := report.Drifts[0]
	if drift.Kind != sourceStatusContentMoved || drift.Path != "semantic/sales/settings.tei.md" {
		t.Fatalf("drift=%+v, want source-content-moved for the settings document", drift)
	}
	if drift.RecordedFingerprint == "" || drift.CurrentFingerprint == "" || drift.RecordedFingerprint == drift.CurrentFingerprint {
		t.Fatalf("drift=%+v, want both fingerprints named", drift)
	}
	if len(report.Remediation.Candidates) != 1 || report.Remediation.Candidates[0].Kind != "refresh-recorded-source-index" {
		t.Fatalf("candidates=%+v, want one refresh candidate", report.Remediation.Candidates)
	}
}

// A Source added after the snapshot is named as added, and a Source removed
// after the snapshot is named as removed.
func TestSourceStatusNamesAddedAndRemovedSources(t *testing.T) {
	extraPath := "semantic/sales/extra.tei.md"
	// Added: capture a Workspace without the extra document, then add it.
	root := sourceStatusWorkspace(t, "source_status", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	recorded := recordSourceIndex(t, root)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(extraPath)), []byte(sourceStatusExtraDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	envelope, code := runSourceStatus(t, "-workspace", root, "-recorded", recorded)
	if code != 0 || !envelope.OK {
		t.Fatalf("added: code=%d envelope=%+v", code, envelope)
	}
	report := sourceStatusReportOf(t, envelope)
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != sourceStatusSourceAdded || report.Drifts[0].Path != extraPath {
		t.Fatalf("added: drifts=%+v, want source-added for %s", report.Drifts, extraPath)
	}

	// Removed: capture a Workspace with the extra document, then remove it.
	root = sourceStatusWorkspace(t, "source_status", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
		extraPath:                        sourceStatusExtraDocument,
	})
	recorded = recordSourceIndex(t, root)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(extraPath))); err != nil {
		t.Fatal(err)
	}
	envelope, code = runSourceStatus(t, "-workspace", root, "-recorded", recorded)
	if code != 0 || !envelope.OK {
		t.Fatalf("removed: code=%d envelope=%+v", code, envelope)
	}
	report = sourceStatusReportOf(t, envelope)
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != sourceStatusSourceRemoved || report.Drifts[0].Path != extraPath {
		t.Fatalf("removed: drifts=%+v, want source-removed for %s", report.Drifts, extraPath)
	}
}

// A snapshot of another Workspace is not compared file by file; the mismatch is
// named and no action about this Workspace's Sources is derived.
func TestSourceStatusRefusesToCompareAnotherWorkspace(t *testing.T) {
	recordedRoot := sourceStatusWorkspace(t, "other_workspace", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	currentRoot := sourceStatusWorkspace(t, "this_workspace", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	recorded := recordSourceIndex(t, recordedRoot)
	envelope, code := runSourceStatus(t, "-workspace", currentRoot, "-recorded", recorded)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := sourceStatusReportOf(t, envelope)
	if report.Status != "stale" {
		t.Fatalf("status=%q, want stale", report.Status)
	}
	if len(report.Drifts) != 1 || report.Drifts[0].Kind != sourceStatusWorkspaceMoved {
		t.Fatalf("drifts=%+v, want exactly the workspace mismatch", report.Drifts)
	}
	if report.Workspace.Matched {
		t.Fatal("the report matched two different Workspaces")
	}
	if report.Workspace.Recorded.Name != "other_workspace" || report.Workspace.Current.Name != "this_workspace" {
		t.Fatalf("workspace=%+v, want both names", report.Workspace)
	}
	if len(report.Remediation.Candidates) != 0 || len(report.Remediation.NotDerived) != 1 {
		t.Fatalf("remediation=%+v, want one underived mismatch and no candidate", report.Remediation)
	}
}

// A recorded result object without a Workspace identity is compared by file, and
// the read says the belonging was not established.
func TestSourceStatusComparesASnapshotWithoutIdentity(t *testing.T) {
	root := sourceStatusWorkspace(t, "source_status", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	recorded := recordSourceIndexWithoutIdentity(t, root)
	envelope, code := runSourceStatus(t, "-workspace", root, "-recorded", recorded)
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	report := sourceStatusReportOf(t, envelope)
	if report.Status != "current" || len(report.Drifts) != 0 {
		t.Fatalf("status=%q drifts=%+v, want current", report.Status, report.Drifts)
	}
	if report.Workspace.Checked {
		t.Fatal("the report claims a Workspace identity it did not have")
	}
	found := false
	for _, unchecked := range report.Unchecked {
		if strings.Contains(unchecked, "no Workspace identity") {
			found = true
		}
	}
	if !found {
		t.Fatalf("unchecked=%v, want the unestablished belonging named", report.Unchecked)
	}
}

// A subject view is not a whole index, and a snapshot that is not a Source Index
// is refused.
func TestSourceStatusRejectsSnapshotsThatAreNotIndexes(t *testing.T) {
	root := sourceStatusWorkspace(t, "source_status", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	cases := map[string]string{
		"subject-mode": `{"schemaVersion":"tei.cli.source-index/v0","ok":true,"mode":"subject","result":{"artifacts":[],"references":[]}}`,
		"array":        `[]`,
		"null":         `null`,
		"two-docs":     `{"artifacts":[]} {"artifacts":[]}`,
		"bad-path":     `{"artifacts":[{"path":"../escape.tei.md","format":"tei.md","fingerprint":"sha256:x"}]}`,
		"not-an-index": `{"hello":"world"}`,
	}
	for name, body := range cases {
		path := filepath.Join(t.TempDir(), "recorded.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		envelope, code := runSourceStatus(t, "-workspace", root, "-recorded", path)
		if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("%s: code=%d envelope=%+v, want INVALID_ARGUMENT", name, code, envelope)
		}
	}
}

// Missing flags are argument failures; the snapshot and Workspace are never
// inferred from one another.
func TestSourceStatusRequiresItsFlags(t *testing.T) {
	root := sourceStatusWorkspace(t, "source_status", map[string]string{
		"semantic/sales/settings.tei.md": sourceStatusSettingsDocument,
	})
	envelope, code := runSourceStatus(t, "-workspace", root)
	if code != 2 || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("code=%d envelope=%+v, want INVALID_ARGUMENT", code, envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-recorded") {
		t.Fatalf("message=%q does not name the missing snapshot", envelope.Error.Message)
	}
}

// The help lists the command's own flags and what the read cannot establish.
func TestSourceStatusHelpNamesItsFlagsAndLimits(t *testing.T) {
	var out bytes.Buffer
	code, err := runSourceStatusCommand([]string{"-h"}, &out)
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if code != 0 {
		t.Fatalf("code=%d, want 0", code)
	}
	help := out.String()
	for _, want := range []string{"-workspace", "-recorded", "re-index", "consumer"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help=%q does not mention %q", help, want)
		}
	}
}

// The discovery catalogue advertises the same schema version and flags the
// command answers with.
func TestSourceStatusIsAdvertisedWithItsSignature(t *testing.T) {
	record := catalogRecord(t, "source-status")
	if record.SchemaVersion != "tei.cli.source-status/v0" {
		t.Fatalf("schemaVersion=%q, want tei.cli.source-status/v0", record.SchemaVersion)
	}
	if !sameStrings(sortedFlagNames(record.RequiredFlags), []string{"recorded", "workspace"}) {
		t.Fatalf("requiredFlags=%v, want recorded, workspace", record.RequiredFlags)
	}
	if len(record.OptionalFlags) != 0 {
		t.Fatalf("optionalFlags=%v, want none", record.OptionalFlags)
	}
}
