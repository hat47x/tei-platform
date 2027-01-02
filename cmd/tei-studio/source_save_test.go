package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/failure"
	"tei/internal/inspectoradapter"
	"tei/internal/operations"
	"tei/internal/studiohost"
	"tei/tools/sharedacceptance"
)

// The expected Source is written here by hand from the committed Studio
// definition, not derived from the planner: exactly one row changes.
const (
	definitionDir   = "../../reference/tei-studio-workbench/definition"
	studioDataID    = "studio.inspection_response"
	snapshotAttrID  = "studio.inspection_response.snapshot_fingerprint"
	definitionPath  = "semantic/studio/inspection-response.tei.md"
	rowBefore       = "| snapshotFingerprint | std.text | no | Snapshot |"
	rowAfter        = "| snapshotFingerprint | std.text | yes | Snapshot |"
	grantIssuer     = "operator:test"
	otherSourcePath = "semantic/studio/session.tei.md"
	otherSource     = "# Session\n\n<!-- tei: data StudioSession in studio -->\n| attribute | type | required | display |\n| --- | --- | --- | --- |\n| sessionId | std.text | yes | Session  |\n"
	notesPath       = "NOTES.md"
	notes           = "Outside every source root; exact bytes, CRLF kept.\r\n"
)

// copyDefinition copies the committed Studio definition into a fresh
// Workspace and adds one unrelated file whose bytes must survive.
func copyDefinition(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(definitionDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(definitionDir, path)
		target := filepath.Join(root, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(otherSourcePath)), []byte(otherSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, notesPath), []byte(notes), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeGrant(t *testing.T, workspace string, mutate func(*sourceWriteGrant)) string {
	t.Helper()
	g := sourceWriteGrant{Schema: sourceWriteGrantSchema, IssuedBy: grantIssuer, Writer: studioWriterID,
		Workspace: workspace, Sources: []string{definitionPath}}
	if mutate != nil {
		mutate(&g)
	}
	raw, _ := json.Marshal(g)
	path := filepath.Join(t.TempDir(), "grant.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type saveFixture struct {
	roots  []string
	bridge *StudioBridge
	before map[string][]byte
}

func newSaveFixture(t *testing.T, roots []string, grantPath string) *saveFixture {
	t.Helper()
	host, err := newStudioHost(roots)
	if err != nil {
		t.Fatal(err)
	}
	save, err := newStudioSourceSave(host, grantPath, host.TrustedRoots())
	if err != nil {
		t.Fatal(err)
	}
	f := &saveFixture{roots: roots, bridge: &StudioBridge{host: host, save: save}, before: map[string][]byte{}}
	for _, root := range roots {
		for _, rel := range []string{"tei.workspace.yaml", definitionPath, otherSourcePath, notesPath} {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			f.before[root+"|"+rel] = raw
		}
	}
	return f
}

func (f *saveFixture) snapshot(t *testing.T, workspaceID string) string {
	t.Helper()
	got := f.bridge.InspectSubject(workspaceID, "semantic-data", studioDataID)
	if !got.OK || got.Value == nil {
		t.Fatalf("inspect: %+v", got.Failure)
	}
	return got.Value.SnapshotFingerprint
}

// unchanged asserts that every file of root still has its original bytes.
func (f *saveFixture) unchanged(t *testing.T, root string) {
	t.Helper()
	for key, want := range f.before {
		r, rel, _ := strings.Cut(key, "|")
		if r != root {
			continue
		}
		got, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if string(got) != string(want) {
			t.Fatalf("%s changed although nothing may be written", rel)
		}
	}
}

func mustPlan(t *testing.T, f *saveFixture, workspaceID string) RequiredCellChange {
	t.Helper()
	plan := f.bridge.PlanRequiredCellChange(workspaceID, studioDataID, snapshotAttrID, f.snapshot(t, workspaceID), true)
	if !plan.OK || plan.Value == nil {
		t.Fatalf("plan: %+v", plan.Failure)
	}
	return *plan.Value
}

func failureCode(f *studiohost.Failure) string {
	if f == nil {
		return ""
	}
	return f.Code
}

func TestStudioSavesOneRequiredCellThroughSharedAcceptance(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	if plan.SourcePath != definitionPath || plan.Before != "no" || plan.After != "yes" ||
		!plan.Acceptable || plan.WriterGrant != "granted" ||
		plan.ProviderID != inspectoradapter.LocalInspectorProviderID ||
		plan.ReviewFingerprint == "" || plan.CandidateFingerprint == "" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	f.unchanged(t, root) // Plan and Review never write.

	got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if !got.OK || got.Value == nil || got.Value.State != "accepted" || got.Value.Saved == nil {
		t.Fatalf("accept: %+v %+v", got.Value, got.Failure)
	}
	wantSource := strings.Replace(string(f.before[root+"|"+definitionPath]), rowBefore, rowAfter, 1)
	if strings.Count(string(f.before[root+"|"+definitionPath]), rowBefore) != 1 {
		t.Fatal("fixture must hold the old row exactly once")
	}
	gotSource, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(definitionPath)))
	if string(gotSource) != wantSource {
		t.Fatalf("saved Source is not the one-row change:\n%s", gotSource)
	}
	sum := sha256.Sum256(gotSource)
	saved := got.Value.Saved
	if saved.SourcePath != definitionPath || !saved.Required ||
		!strings.HasSuffix(saved.SourceFingerprint, hex.EncodeToString(sum[:])) ||
		saved.SnapshotFingerprint == "" || saved.SnapshotFingerprint == plan.SnapshotFingerprint {
		t.Fatalf("saved revision does not describe the bytes on disk: %+v", saved)
	}
	// Untouched files keep their exact bytes, including a CRLF line.
	for _, rel := range []string{"tei.workspace.yaml", otherSourcePath, notesPath} {
		raw, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if string(raw) != string(f.before[root+"|"+rel]) {
			t.Fatalf("%s changed", rel)
		}
	}
	// The ledger the CLI reads records the same Decision.
	record, found, err := sharedacceptance.LookupDecision(root, plan.CandidateFingerprint)
	if err != nil || !found || record.Path != got.Value.DecisionRecord {
		t.Fatalf("decision ledger: %v %v %+v", err, found, record)
	}
	// An independent fresh Inspect agrees with the saved snapshot.
	if fresh := f.snapshot(t, "workspace-1"); fresh != saved.SnapshotFingerprint {
		t.Fatalf("fresh snapshot %s, saved %s", fresh, saved.SnapshotFingerprint)
	}

	// A second Accept of the same candidate writes nothing again.
	again := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if again.OK || failureCode(again.Failure) != codeAlreadyAccepted || again.Value == nil ||
		again.Value.Saved.SourceFingerprint != saved.SourceFingerprint {
		t.Fatalf("second Accept: %+v %+v", again.Value, again.Failure)
	}
	after, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(definitionPath)))
	if string(after) != wantSource {
		t.Fatal("second Accept changed the Source")
	}
}

// A capability that names the Data adds usages to the Source index. They are not
// further definitions, so the written change must not be answered as unknown.
func TestStudioSavesACellOfADataThatACapabilityNames(t *testing.T) {
	root := copyDefinition(t)
	if err := os.WriteFile(filepath.Join(root, "semantic", "studio", "archive.tei"),
		[]byte("namespace studio\n\ncapability studio.archive {\n    input response studio.inspection_response\n    output studio.inspection_response\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	raw, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(definitionPath)))
	if !strings.Contains(string(raw), rowAfter) {
		t.Fatalf("the change was not written: %+v", got.Failure)
	}
	if !got.OK || got.Value == nil || got.Value.Saved == nil || got.Value.Saved.SourcePath != definitionPath {
		t.Fatalf("a written change was not answered as saved: %+v %+v", got.Value, got.Failure)
	}
}

func TestStudioRefusesAStaleSnapshot(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	old := f.snapshot(t, "workspace-1")
	// Another Source changes the World; the old observation is stale.
	extra := filepath.Join(root, "semantic", "studio", "extra.tei.md")
	if err := os.WriteFile(extra, []byte("# Extra\n\n<!-- tei: data Extra in studio -->\n| attribute | type | required | display |\n| --- | --- | --- | --- |\n| note | std.text | no | Note |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := f.bridge.PlanRequiredCellChange("workspace-1", studioDataID, snapshotAttrID, old, true)
	if got.OK || failureCode(got.Failure) != operations.InspectionStaleSnapshot {
		t.Fatalf("stale plan: %+v", got.Failure)
	}
	f.unchanged(t, root)
}

func TestStudioRefusesSameContentOtherWorkspace(t *testing.T) {
	a, b := copyDefinition(t), copyDefinition(t)
	f := newSaveFixture(t, []string{a, b}, writeGrant(t, a, nil))
	plan := mustPlan(t, f, "workspace-1")
	if f.snapshot(t, "workspace-1") != f.snapshot(t, "workspace-2") {
		t.Fatal("fixture: identical Workspaces should share a snapshot fingerprint")
	}
	got := f.bridge.AcceptRequiredCellChange("workspace-2", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if got.OK || failureCode(got.Failure) != codeCandidateUnknown {
		t.Fatalf("cross-Workspace Accept: %+v", got.Failure)
	}
	f.unchanged(t, a)
	f.unchanged(t, b)
	// A plan of workspace-2 is refused by the grant, which names workspace-1.
	planB := mustPlan(t, f, "workspace-2")
	if planB.WriterGrant != codeWriterGrantOtherRoot {
		t.Fatalf("grant for workspace-1 must not cover workspace-2: %s", planB.WriterGrant)
	}
	gotB := f.bridge.AcceptRequiredCellChange("workspace-2", planB.CandidateFingerprint, planB.ReviewFingerprint)
	if gotB.OK || failureCode(gotB.Failure) != codeWriterGrantOtherRoot {
		t.Fatalf("workspace-2 Accept: %+v", gotB.Failure)
	}
	f.unchanged(t, b)
}

func TestStudioRefusesDataAndAttributeMismatch(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	snap := f.snapshot(t, "workspace-1")
	for _, tc := range []struct{ data, attr string }{
		{"studio.other_response", snapshotAttrID},
		{studioDataID, "studio.inspection_response.absent"},
		{studioDataID, "studio.other_response.snapshot_fingerprint"},
		{" " + studioDataID, snapshotAttrID},
	} {
		got := f.bridge.PlanRequiredCellChange("workspace-1", tc.data, tc.attr, snap, true)
		if got.OK || got.Failure == nil {
			t.Fatalf("%s/%s was planned", tc.data, tc.attr)
		}
	}
	f.unchanged(t, root)
}

func TestStudioRefusesWithoutAnApplicableWriterGrant(t *testing.T) {
	cases := []struct {
		name   string
		grant  func(t *testing.T, root string) string
		revoke bool
		want   string
	}{
		{"not configured", func(*testing.T, string) string { return "" }, false, codeWriteNotConfigured},
		{"other source", func(t *testing.T, root string) string {
			return writeGrant(t, root, func(g *sourceWriteGrant) { g.Sources = []string{otherSourcePath} })
		}, false, codeWriterGrantAbsent},
		{"self issued", func(t *testing.T, root string) string {
			return writeGrant(t, root, func(g *sourceWriteGrant) { g.IssuedBy = studioWriterID })
		}, false, codeWriterGrantSelf},
		{"other writer", func(t *testing.T, root string) string {
			return writeGrant(t, root, func(g *sourceWriteGrant) { g.Writer = "another-tool" })
		}, false, codeWriterGrantAbsent},
		{"revoked after review", func(t *testing.T, root string) string { return writeGrant(t, root, nil) }, true, codeWriterGrantInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := copyDefinition(t)
			grant := tc.grant(t, root)
			f := newSaveFixture(t, []string{root}, grant)
			plan := mustPlan(t, f, "workspace-1")
			if tc.revoke {
				if err := os.Remove(grant); err != nil {
					t.Fatal(err)
				}
			}
			got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
			if got.OK || failureCode(got.Failure) != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, got.Failure)
			}
			f.unchanged(t, root)
		})
	}
}

func TestStudioRefusesAGrantStoredInsideAWorkspace(t *testing.T) {
	root := copyDefinition(t)
	inside := filepath.Join(root, "grant.json")
	raw, _ := json.Marshal(sourceWriteGrant{Schema: sourceWriteGrantSchema, IssuedBy: grantIssuer,
		Workspace: root, Sources: []string{definitionPath}})
	if err := os.WriteFile(inside, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	host, err := newStudioHost([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newStudioSourceSave(host, inside, host.TrustedRoots()); err == nil {
		t.Fatal("a grant inside the Workspace was accepted")
	}
}

func TestStudioRefusesSourceChangedAfterReview(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	path := filepath.Join(root, filepath.FromSlash(definitionPath))
	raw, _ := os.ReadFile(path)
	edited := strings.Replace(string(raw), "| Schema |", "| Schema version |", 1)
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if got.OK || failureCode(got.Failure) != codeSourceChanged {
		t.Fatalf("Accept after a Source change: %+v", got.Failure)
	}
	now, _ := os.ReadFile(path)
	if string(now) != edited {
		t.Fatal("the other writer's change was overwritten")
	}
	// The spent candidate cannot be retried as is.
	retry := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if retry.OK || failureCode(retry.Failure) != codeCandidateUnknown {
		t.Fatalf("retry of a spent candidate: %+v", retry.Failure)
	}
}

// A replan that fails before the write is a known refusal, not an unknown
// outcome: the candidate is gone, so no lookup could ever settle it (#4583).
func TestStudioSaysNothingWasWrittenWhenTheReplanFails(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	acceptCandidate = func(string, []byte, string) (sharedacceptance.Decision, error) {
		t.Error("acceptCandidate ran although the replan failed")
		return sharedacceptance.Decision{}, nil
	}
	t.Cleanup(func() { acceptCandidate = sharedacceptance.Accept })
	manifest := filepath.Join(root, "tei.workspace.yaml")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if got.OK || got.Failure == nil || got.Failure.EffectUnknown || got.Failure.Retryable != string(failure.NotRetryable) {
		t.Fatalf("Accept while the Workspace does not load: %+v", got.Failure)
	}
	if err := os.WriteFile(manifest, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	f.unchanged(t, root)
	// The refusal may never reach the renderer. It then asks, and must be told
	// that nothing was recorded; the same candidate is still not accepted again.
	look := f.bridge.LookupRequiredCellChange("workspace-1", plan.CandidateFingerprint)
	if !look.OK || look.Value == nil || look.Value.State != "not-recorded" {
		t.Fatalf("Lookup after a refusal: %+v", look)
	}
	again := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if again.OK || failureCode(again.Failure) != codeCandidateUnknown {
		t.Fatalf("retry of a refused candidate: %+v", again.Failure)
	}
	// A new Review of the same content is possible once it loads again, and the
	// refused Accept arriving late is not taken for the new one.
	next := mustPlan(t, f, "workspace-1")
	late := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if late.OK || failureCode(late.Failure) != codeReviewMismatch {
		t.Fatalf("late Accept of the refused Review: %+v", late)
	}
	f.unchanged(t, root)
	acceptCandidate = sharedacceptance.Accept
	if got := f.bridge.AcceptRequiredCellChange("workspace-1", next.CandidateFingerprint, next.ReviewFingerprint); !got.OK {
		t.Fatalf("Accept of the new Review: %+v", got.Failure)
	}
	// The late one still learns nothing about the new Review's outcome.
	late = f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if late.OK || late.Value != nil || failureCode(late.Failure) != codeReviewMismatch {
		t.Fatalf("late Accept after the new one was accepted: %+v", late)
	}
}

// A restarted Studio reviews the same content to the same fingerprints; the
// arguments shown before the restart must not accept it (#4583).
func TestStudioRefusesAnAcceptShownBeforeARestart(t *testing.T) {
	root := copyDefinition(t)
	grant := writeGrant(t, root, nil)
	old := mustPlan(t, newSaveFixture(t, []string{root}, grant), "workspace-1")
	f := newSaveFixture(t, []string{root}, grant)
	next := mustPlan(t, f, "workspace-1")
	if next.CandidateFingerprint != old.CandidateFingerprint {
		t.Fatalf("the same content got another candidate: %s / %s", old.CandidateFingerprint, next.CandidateFingerprint)
	}
	got := f.bridge.AcceptRequiredCellChange("workspace-1", old.CandidateFingerprint, old.ReviewFingerprint)
	if got.OK || failureCode(got.Failure) != codeReviewMismatch {
		t.Fatalf("Accept with arguments from before the restart: %+v", got)
	}
	f.unchanged(t, root)
}

func TestStudioRefusesAReviewFingerprintItDidNotShow(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, "sha256:"+strings.Repeat("0", 64))
	if got.OK || failureCode(got.Failure) != codeReviewMismatch {
		t.Fatalf("foreign review fingerprint: %+v", got.Failure)
	}
	f.unchanged(t, root)
}

func TestStudioRefusesAbsentUnsupportedOrChangedProvider(t *testing.T) {
	root := copyDefinition(t)
	grant := writeGrant(t, root, nil)

	// Absent: a Host without a selected Provider.
	plain, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	absent := &StudioBridge{host: plain}
	snap := absent.InspectSubject("workspace-1", "semantic-data", studioDataID).Value.SnapshotFingerprint
	if got := absent.PlanRequiredCellChange("workspace-1", studioDataID, snapshotAttrID, snap, true); got.OK ||
		failureCode(got.Failure) != studiohost.RequiredCellProviderAbsent {
		t.Fatalf("absent Provider: %+v", got.Failure)
	}

	// Unsupported: the selected member offers no plan.
	inventory := inspectoradapter.ReferenceInventory()
	inventory[0].PlanRequiredCell = nil
	unsupported := bridgeSelecting(t, root, grant, inventory[0].ID, inventory)
	if got := unsupported.PlanRequiredCellChange("workspace-1", studioDataID, snapshotAttrID, snap, true); got.OK ||
		failureCode(got.Failure) != studiohost.RequiredCellProviderUnsupported {
		t.Fatalf("unsupported Provider: %+v", got.Failure)
	}

	// Changed: reviewed with Provider A, the Host now selects Provider B.
	alternate := inspectoradapter.ReferenceInventory()[0]
	alternate.ID = "tei.test.inspector.alternate"
	both := append(inspectoradapter.ReferenceInventory(), alternate)
	a := bridgeSelecting(t, root, grant, inspectoradapter.LocalInspectorProviderID, both)
	plan := a.PlanRequiredCellChange("workspace-1", studioDataID, snapshotAttrID, snap, true)
	if !plan.OK {
		t.Fatalf("plan with A: %+v", plan.Failure)
	}
	b := bridgeSelecting(t, root, grant, alternate.ID, both)
	a.save.host = b.host
	got := a.AcceptRequiredCellChange("workspace-1", plan.Value.CandidateFingerprint, plan.Value.ReviewFingerprint)
	if got.OK || failureCode(got.Failure) != codeProviderChanged {
		t.Fatalf("changed Provider: %+v", got.Failure)
	}
	raw, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(definitionPath)))
	if !strings.Contains(string(raw), rowBefore) {
		t.Fatal("a refused Accept changed the Source")
	}
}

func bridgeSelecting(t *testing.T, root, grant, providerID string, inventory []inspectoradapter.LocalProvider) *StudioBridge {
	t.Helper()
	inspector, err := inspectoradapter.NewLocalInspectorHostSelecting(providerID, inventory)
	if err != nil {
		t.Fatal(err)
	}
	host, err := newStudioHostWithInspector([]string{root}, inspector)
	if err != nil {
		t.Fatal(err)
	}
	save, err := newStudioSourceSave(host, grant, host.TrustedRoots())
	if err != nil {
		t.Fatal(err)
	}
	return &StudioBridge{host: host, save: save}
}

func TestStudioDoesNotResendWhenTheAcceptOutcomeIsUnknown(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	calls := 0
	acceptCandidate = func(root string, candidate []byte, review string) (sharedacceptance.Decision, error) {
		calls++
		// The write lands, but the reply is lost.
		if _, err := sharedacceptance.Accept(root, candidate, review); err != nil {
			t.Fatal(err)
		}
		return sharedacceptance.Decision{}, errors.New("reply lost")
	}
	t.Cleanup(func() { acceptCandidate = sharedacceptance.Accept })

	got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if got.OK || failureCode(got.Failure) != codeOutcomeUnknown || !got.Failure.EffectUnknown {
		t.Fatalf("unknown outcome: %+v", got.Failure)
	}
	again := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if again.OK || failureCode(again.Failure) != codeOutcomeUnknown || calls != 1 {
		t.Fatalf("an unknown outcome was resent (%d calls): %+v", calls, again.Failure)
	}
	look := f.bridge.LookupRequiredCellChange("workspace-1", plan.CandidateFingerprint)
	if !look.OK || look.Value.State != "accepted" || look.Value.Saved == nil || !look.Value.Saved.Required {
		t.Fatalf("lookup: %+v %+v", look.Value, look.Failure)
	}
	after := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if failureCode(after.Failure) != codeAlreadyAccepted || calls != 1 {
		t.Fatalf("after lookup: %+v", after.Failure)
	}
}

func TestStudioLookupSaysNotRecordedBeforeAnyAccept(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	look := f.bridge.LookupRequiredCellChange("workspace-1", plan.CandidateFingerprint)
	if !look.OK || look.Value.State != "not-recorded" {
		t.Fatalf("lookup before Accept: %+v %+v", look.Value, look.Failure)
	}
	f.unchanged(t, root)
}

// "not recorded" while an Accept is still running would read as "not saved".
func TestStudioLookupDuringAnAcceptIsUnknown(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	var during RequiredCellAcceptanceResponse
	acceptCandidate = func(root string, candidate []byte, review string) (sharedacceptance.Decision, error) {
		during = f.bridge.LookupRequiredCellChange("workspace-1", plan.CandidateFingerprint)
		return sharedacceptance.Accept(root, candidate, review)
	}
	t.Cleanup(func() { acceptCandidate = sharedacceptance.Accept })
	f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if during.OK || during.Failure == nil || !during.Failure.EffectUnknown {
		t.Fatalf("lookup during Accept: %+v %+v", during.Value, during.Failure)
	}
}

// No Decision record does not settle an Accept that was started: the Source may
// still hold a write that was not restored or not recorded.
func TestStudioKeepsAnUnknownOutcomeWithoutADecisionRecord(t *testing.T) {
	for name, accept := range map[string]func() (sharedacceptance.Decision, error){
		"reply lost": func() (sharedacceptance.Decision, error) {
			return sharedacceptance.Decision{}, errors.New("reply lost")
		},
		"rollback incomplete": func() (sharedacceptance.Decision, error) {
			return sharedacceptance.Decision{Decision: "refused", SourceChanged: true}, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := copyDefinition(t)
			f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
			plan := mustPlan(t, f, "workspace-1")
			calls := 0
			acceptCandidate = func(string, []byte, string) (sharedacceptance.Decision, error) {
				calls++
				return accept()
			}
			t.Cleanup(func() { acceptCandidate = sharedacceptance.Accept })

			got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
			if got.OK || failureCode(got.Failure) != codeOutcomeUnknown || !got.Failure.EffectUnknown {
				t.Fatalf("accept: %+v", got.Failure)
			}
			look := f.bridge.LookupRequiredCellChange("workspace-1", plan.CandidateFingerprint)
			if look.OK || failureCode(look.Failure) != codeOutcomeUnknown || !look.Failure.EffectUnknown {
				t.Fatalf("lookup: %+v %+v", look.Value, look.Failure)
			}
			again := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
			if failureCode(again.Failure) != codeOutcomeUnknown || calls != 1 {
				t.Fatalf("resent (%d calls): %+v", calls, again.Failure)
			}
		})
	}
}

// The Source is accepted but its record could not be stored.
func TestStudioLookupKeepsAnAcceptedResultWithoutItsRecord(t *testing.T) {
	root := copyDefinition(t)
	f := newSaveFixture(t, []string{root}, writeGrant(t, root, nil))
	plan := mustPlan(t, f, "workspace-1")
	acceptCandidate = func(root string, candidate []byte, review string) (sharedacceptance.Decision, error) {
		decision, err := sharedacceptance.Accept(root, candidate, review)
		if err != nil {
			t.Fatal(err)
		}
		record, found, err := sharedacceptance.LookupDecision(root, plan.CandidateFingerprint)
		if err != nil || !found {
			t.Fatalf("record: %v %v", found, err)
		}
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(record.Path))); err != nil {
			t.Fatal(err)
		}
		decision.RecordPath = ""
		return decision, nil
	}
	t.Cleanup(func() { acceptCandidate = sharedacceptance.Accept })

	got := f.bridge.AcceptRequiredCellChange("workspace-1", plan.CandidateFingerprint, plan.ReviewFingerprint)
	if !got.OK {
		t.Fatalf("accept: %+v", got.Failure)
	}
	look := f.bridge.LookupRequiredCellChange("workspace-1", plan.CandidateFingerprint)
	if !look.OK || look.Value.State != "accepted" || look.Value.Saved == nil {
		t.Fatalf("lookup: %+v %+v", look.Value, look.Failure)
	}
}

// The grant is a file an operator writes by hand (the CI driver writes it as
// literal JSON), so its schema identifier is a contract: the exact v0 name is
// read, and a file naming any other version is refused rather than guessed at.
func TestStudioReadsTheHandWrittenGrantFormatOnly(t *testing.T) {
	root := copyDefinition(t)
	host, err := newStudioHost([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	for schema, accepted := range map[string]bool{
		"tei.studio.source-write-grant/v0": true,
		"tei.studio.source-write-grant/v1": false,
	} {
		raw, _ := json.Marshal(map[string]any{"schema": schema, "issuedBy": grantIssuer,
			"writer": "tei-studio", "workspace": root, "sources": []string{definitionPath}})
		path := filepath.Join(t.TempDir(), "grant.json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := newStudioSourceSave(host, path, host.TrustedRoots())
		if (err == nil) != accepted {
			t.Fatalf("schema %s: accepted=%v, want %v (%v)", schema, err == nil, accepted, err)
		}
	}
}
