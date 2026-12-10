package etlbatchslice_test

// The Batch's meaning is declared in the Workspace's existing DSL (a run plan
// over capability-backed steps), and the slice binds to that declaration when
// it is present: the run record carries the plan's ID and revision, a changed
// declaration changes the run's meaning revision, and a declaration that does
// not describe the implemented steps is refused before any read. A Workspace
// that declares no plan keeps the fixed contract and says so in Unchecked —
// the absence is recorded, not invented.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/runlog"
	"tei/internal/workspace"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// copyExampleWorkspace copies the example workspace into a temporary directory
// so a test can change the declaration without touching the repository.
func copyExampleWorkspace(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(workspaceRoot)); err != nil {
		t.Fatalf("copy the workspace: %v", err)
	}
	return dst
}

// runAtWorkspace runs the slice against the given workspace root.
func runAtWorkspace(t *testing.T, root string) (etlbatchslice.Response, error) {
	return runAtWorkspaceWithReadOptions(t, root, etlbatchslice.ReadOptions{})
}

// runAtWorkspaceWithReadOptions is runAtWorkspace with the caller's read
// options, so a test can record a partial run (the journal status that keeps a
// checkpoint resumable).
func runAtWorkspaceWithReadOptions(t *testing.T, root string, opts etlbatchslice.ReadOptions) (etlbatchslice.Response, error) {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load Workspace: %v", err)
	}
	return etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   root,
		Input:       fixedInput(t),
		Rates:       fixedRates(t),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      t.TempDir(),
		ReadOptions: opts,
	}, sampleIdentity())
}

// The positive: the example declares the Batch, the run completes, and the
// record names the declaration it was bound to.
func TestTheRunBindsToTheDeclaredBatchPlan(t *testing.T) {
	response, err := runAtWorkspace(t, workspaceRoot)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !response.Complete() {
		t.Fatalf("verdict=%s, want complete", response.Record.Verdict)
	}
	if response.Record.DeclaredPlanID != etlbatchslice.DeclaredBatchPlanID {
		t.Fatalf("declaredPlanId=%q, want %q", response.Record.DeclaredPlanID, etlbatchslice.DeclaredBatchPlanID)
	}
	if response.Record.DeclaredPlanRevision == "" {
		t.Fatal("the record carries no declared plan revision")
	}
	for _, entry := range response.Record.Unchecked {
		if strings.HasPrefix(entry, "batch-declaration:absent") {
			t.Fatalf("the declared run reported its declaration as absent: %v", response.Record.Unchecked)
		}
	}
}

// A Workspace that declares no plan keeps the fixed contract, and the record
// names the absence instead of pretending a declaration was checked.
func TestAWorkspaceWithoutADeclarationKeepsTheFixedContract(t *testing.T) {
	root := copyExampleWorkspace(t)
	if err := os.Remove(filepath.Join(root, "semantic", "etl", "batch.tei")); err != nil {
		t.Fatal(err)
	}
	response, err := runAtWorkspace(t, root)
	if err != nil {
		t.Fatalf("run without a declaration: %v", err)
	}
	if !response.Complete() {
		t.Fatalf("verdict=%s, want complete", response.Record.Verdict)
	}
	if response.Record.DeclaredPlanID != "" || response.Record.DeclaredPlanRevision != "" {
		t.Fatalf("the record claims a declaration that does not exist: %+v", response.Record)
	}
	found := false
	for _, entry := range response.Record.Unchecked {
		if entry == "batch-declaration:absent" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unchecked=%v does not name the absent declaration", response.Record.Unchecked)
	}
}

// A declaration whose operation order differs from the implemented steps is
// refused before the read, naming the position and both operations.
func TestADeclarationWithADifferentOperationOrderIsRefused(t *testing.T) {
	root := copyExampleWorkspace(t)
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Swap the first two operations so the order no longer matches.
	edited := strings.Replace(string(raw),
		"    operation etl.filter_orders\n    operation etl.convert_to_jpy\n",
		"    operation etl.convert_to_jpy\n    operation etl.filter_orders\n", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the operations the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runAtWorkspace(t, root); err == nil {
		t.Fatal("a declaration with a different operation order was accepted")
	} else if !strings.Contains(err.Error(), "operation") || !strings.Contains(err.Error(), "etl.filter_orders") {
		t.Fatalf("the refusal does not name the step: %v", err)
	}
}

// A declaration that declares resume none does not forbid a fresh run: the
// strategy is about continuing, not about starting. The record names that
// resuming this run would not be permitted.
func TestADeclarationThatForbidsResumeStillAllowsAFreshRun(t *testing.T) {
	root := copyExampleWorkspace(t)
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "    resume checkpoint", "    resume none", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the resume strategy the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	response, err := runAtWorkspace(t, root)
	if err != nil {
		t.Fatalf("a fresh run under resume none was refused: %v", err)
	}
	if !response.Complete() {
		t.Fatalf("verdict=%s, want complete", response.Record.Verdict)
	}
	named := false
	for _, entry := range response.Record.Unchecked {
		if entry == "batch-declaration:resume-not-declared" {
			named = true
		}
	}
	if !named {
		t.Fatalf("unchecked=%v does not name the resume strategy the declaration forbids", response.Record.Unchecked)
	}
}

// The -resume entry under a declaration that says resume none is refused before
// any run decision: the declaration does not permit continuing.
func TestResumeUnderAResumeNoneDeclarationIsRefused(t *testing.T) {
	root := copyExampleWorkspace(t)
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "    resume checkpoint", "    resume none", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the resume strategy the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:     root,
		Input:         fixedInput(t),
		Rates:         fixedRates(t),
		RateOptions:   etlbatchslice.DefaultRateOptions(),
		OutDir:        t.TempDir(),
		Resume:        true,
		ResumeJournal: filepath.Join(t.TempDir(), "run-journal.jsonl"),
	}, sampleIdentity())
	if err == nil {
		t.Fatal("the -resume entry was accepted under a resume none declaration")
	}
	if !strings.Contains(err.Error(), "resume") {
		t.Fatalf("the refusal does not name the resume strategy: %v", err)
	}
}

// Changing the declaration changes the run's meaning revision: the revision
// the resume decision compares the plan half against is the declaration the
// attempt was bound to, not only the Data it read.
func TestADeclaredPlanChangeChangesTheMeaningRevision(t *testing.T) {
	root := copyExampleWorkspace(t)
	first, err := runAtWorkspace(t, root)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if first.Record.MeaningRevision == "" {
		t.Fatal("the first run recorded no meaning revision")
	}
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// A declaration-only change (a new autonomy value) that does not alter the
	// steps: the run would otherwise be identical, and only the plan revision
	// distinguishes the two.
	edited := strings.Replace(string(raw), "    autonomy attended", "    autonomy unattended", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the autonomy field the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := runAtWorkspace(t, root)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if second.Record.DeclaredPlanRevision == first.Record.DeclaredPlanRevision {
		t.Fatal("the declared plan revision did not change when the declaration changed")
	}
	if second.Record.MeaningRevision == first.Record.MeaningRevision {
		t.Fatal("the meaning revision did not change when the declaration changed")
	}
}

// The resume decision compares the plan half against the declaration: a
// checkpoint recorded under the old declaration is refused when the new
// attempt reads the changed one.
func TestTheResumeDecisionRefusesAChangedDeclaredPlan(t *testing.T) {
	root := copyExampleWorkspace(t)
	partial := etlbatchslice.ReadOptions{TruncateAtRow: 3}
	first, err := runAtWorkspaceWithReadOptions(t, root, partial)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	journal := filepath.Join(t.TempDir(), "run-journal.jsonl")
	if err := etlbatchslice.AppendJournal(journal, first.Record); err != nil {
		t.Fatalf("append the journal: %v", err)
	}
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "    autonomy attended", "    autonomy unattended", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the autonomy field the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := runAtWorkspaceWithReadOptions(t, root, partial)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	decision, err := etlbatchslice.DecideResumeFromJournal(runlog.File{Path: journal}, first.Record.RunKey, etlbatchslice.ResumeRequest{
		Class:   etlbatchslice.ClassPureConversion,
		Version: etlbatchslice.Version{Plan: second.Record.MeaningRevision, Source: second.Record.SourceRevision},
	})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%s, want refuse: the declaration changed", decision.Action)
	}
	failed := false
	for _, condition := range decision.FailedConditions {
		if condition == etlbatchslice.ConditionPlanRevision {
			failed = true
		}
	}
	if !failed {
		t.Fatalf("failedConditions=%v does not name the plan revision", decision.FailedConditions)
	}
}

// A declaration whose business key differs from the implemented one is
// refused: the slice identifies rows by the OrderRow candidate key, so a
// different key would describe a different grain under the same plan name.
func TestADeclarationWithADifferentKeyIsRefused(t *testing.T) {
	root := copyExampleWorkspace(t)
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "    key etl.order_row.order_id", "    key etl.order_row.customer", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the key the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runAtWorkspace(t, root); err == nil {
		t.Fatal("a declaration with a different business key was accepted")
	} else if !strings.Contains(err.Error(), "key") || !strings.Contains(err.Error(), "etl.order_row.order_id") {
		t.Fatalf("the refusal does not name the implemented key: %v", err)
	}
}

// A declaration that adds an output the slice does not publish is refused:
// the output set must match exactly, and the refusal names the extras.
func TestADeclarationWithAnExtraOutputIsRefused(t *testing.T) {
	root := copyExampleWorkspace(t)
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "    resume checkpoint\n    output etl.order_summary", "    resume checkpoint\n    output etl.order_summary\n    output etl.rate_row", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the output the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err := runAtWorkspace(t, root)
	if err == nil {
		t.Fatalf("a declaration with an extra output was accepted (declaredPlanId=%q, unchecked=%v)", resp.Record.DeclaredPlanID, resp.Record.Unchecked)
	} else if !strings.Contains(err.Error(), "outputs") || !strings.Contains(err.Error(), "etl.rate_row") {
		t.Fatalf("the refusal does not name the extra output: %v", err)
	}
}

// The declaration check is the run's first diagnostic: a mismatched
// declaration is refused even when the input data would also have been
// refused (here, a non-positive rate). The refusal names the declaration,
// not the rate.
func TestADeclarationMismatchIsTheFirstDiagnostic(t *testing.T) {
	root := copyExampleWorkspace(t)
	path := filepath.Join(root, "semantic", "etl", "batch.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Swap two operations so the declaration is wrong.
	edited := strings.Replace(string(raw),
		"    operation etl.filter_orders\n    operation etl.convert_to_jpy\n",
		"    operation etl.convert_to_jpy\n    operation etl.filter_orders\n", 1)
	if edited == string(raw) {
		t.Fatal("the declaration did not contain the operations the test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	// And make the conversion table invalid too (a zero rate the gate
	// would refuse).
	rates := strings.Replace(string(fixedRates(t)), "\t1.0", "\t0", 1)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = etlbatchslice.Run(loaded.World, loaded.Identity().Manifest.SHA256, etlbatchslice.Request{
		Workspace:   root,
		Input:       fixedInput(t),
		Rates:       []byte(rates),
		RateOptions: etlbatchslice.DefaultRateOptions(),
		OutDir:      t.TempDir(),
	}, sampleIdentity())
	if err == nil {
		t.Fatal("the run was accepted despite a wrong declaration")
	}
	if !strings.Contains(err.Error(), "operation") {
		t.Fatalf("the first diagnostic is not the declaration mismatch: %v", err)
	}
	if strings.Contains(err.Error(), "rate") {
		t.Fatalf("the rate error came before the declaration error: %v", err)
	}
}
