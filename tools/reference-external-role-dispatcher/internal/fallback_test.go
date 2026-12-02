package dispatch

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeWorker answers Execute with a canned result per model, so the fallback
// rules can be checked without any real CLI, account, or network.
type fakeWorker struct {
	results map[string]*RunResult
	errs    map[string]error
	calls   []string
	dryRun  bool
}

func (f *fakeWorker) Execute(_ context.Context, _ string, modelID string) (*RunResult, error) {
	f.calls = append(f.calls, modelID)
	if err, ok := f.errs[modelID]; ok {
		return nil, err
	}
	if r, ok := f.results[modelID]; ok {
		return r, nil
	}
	return &RunResult{Harness: "fake", ModelID: modelID, ExitCode: 0}, nil
}

func (f *fakeWorker) IsAvailable(context.Context) bool { return true }
func (f *fakeWorker) SetDryRun(v bool)                 { f.dryRun = v }

func fallbackConfig() Config {
	return Config{
		Schema: Schema,
		Models: []Model{
			// Lower priority number = preferred.
			{ID: "preferred", Harness: "codex", Roles: []string{"reviewer"}, Enabled: true, Priority: 1},
			{ID: "second", Harness: "step-code", Roles: []string{"reviewer"}, Enabled: true, Priority: 2},
			{ID: "third", Harness: "claude-code", Roles: []string{"reviewer"}, Enabled: true, Priority: 3},
			{ID: "disabled", Harness: "codex", Roles: []string{"reviewer"}, Enabled: false, Priority: 0},
		},
		Roles: []RoleConfig{
			{Name: "reviewer", ModelIDs: []string{"disabled", "third", "preferred", "second"}},
		},
		// Validate requires a repo and an allow-list that contains it. The
		// fallback tests never contact GitHub, so the values only have to pass
		// validation.
		GitHub: GitHubConfig{
			Repo:         "owner/repo",
			AllowedRepos: []string{"owner/repo"},
		},
	}
}

func newFallbackDispatcher(t *testing.T, w *fakeWorker) *Dispatcher {
	t.Helper()
	cfg := fallbackConfig()
	if err := Validate(cfg); err != nil {
		t.Fatalf("fixture config invalid: %v", err)
	}
	return &Dispatcher{cfg: cfg, harness: w}
}

// The three real refusals measured on 2026-12-02 must all be recognised, or the
// fallback never triggers in the situation it was written for.
func TestWorkerUnavailableRecognisesTheObservedRefusals(t *testing.T) {
	cases := []struct {
		name   string
		result *RunResult
		reason string
	}{
		{
			name: "codex usage limit",
			result: &RunResult{ExitCode: 1, Stderr: "ERROR: You've hit your usage limit. Upgrade to Pro, visit " +
				"https://chatgpt.com/settings/usage to purchase more credits or try again at 12:41 PM."},
			reason: "usage-limit",
		},
		{
			name:   "step missing key",
			result: &RunResult{ExitCode: 1, Stderr: "No API key found for the selected model.\nUse /login to log into a provider via OAuth or API key."},
			reason: "missing-credentials",
		},
		{
			name:   "claude no credits",
			result: &RunResult{ExitCode: 1, Stderr: "API Error: 400 You have insufficient credits to make this request."},
			reason: "insufficient-credits",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, evidence := WorkerUnavailable(tc.result)
			if reason != tc.reason {
				t.Fatalf("reason = %q, want %q (evidence %q)", reason, tc.reason, evidence)
			}
			if evidence == "" {
				t.Fatal("a matched refusal must carry the evidence that matched")
			}
		})
	}
}

// An ordinary task failure must NOT be classified as an unavailable worker.
// Retrying a real defect on three models would report it three times and hide
// that it is the task that is wrong.
func TestWorkerUnavailableDoesNotClaimOrdinaryFailures(t *testing.T) {
	cases := map[string]*RunResult{
		"plain exit 1":        {ExitCode: 1, Stderr: "panic: runtime error"},
		"test failure":        {ExitCode: 1, Stdout: "--- FAIL: TestThing"},
		"empty":               {ExitCode: 1},
		"nil":                 nil,
		"success":             {ExitCode: 0, Stdout: "ok"},
		"a review finding":    {ExitCode: 0, Stderr: "the account has insufficient credits is a domain term here"},
		"a task about quotas": {ExitCode: 0, Stdout: "documented quota exceeded handling"},
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			if reason, _ := WorkerUnavailable(r); reason != "" {
				t.Fatalf("classified an ordinary result as unavailable: %q", reason)
			}
		})
	}
}

// --- regression: a task that RAN and failed must not look unavailable -------
// An independent review of the first version said the classifier could still
// fire on a task that executed and failed, if its output happened to contain
// the words. That was true while the patterns were unanchored. These cases pin
// the anchored behaviour and keep the remaining residue explicit.

func TestARealTaskFailureQuotingCreditsWordsIsNotUnavailable(t *testing.T) {
	cases := map[string]*RunResult{
		// A review reporting what the product prints to its own users.
		"review quotes the CLI": {
			ExitCode: 1,
			Stderr:   "BLOCKING: the caller prints\nYou've hit your usage limit.\nto every user.\nSee app.go:40.",
		},
		// A test failure whose assertion text names the phrase mid-line.
		"test assertion names it": {
			ExitCode: 1,
			Stderr:   "--- FAIL: TestBilling\n    billing_test.go:12: want error containing 'insufficient credits', got nil",
		},
		// A long build log that happens to end with a quoted refusal.
		"build log quotes it inline": {
			ExitCode: 1,
			Stdout:   "# step 4: the vendor SDK says: invalid api key handling is wrong\nexit 1",
		},
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			if reason, evidence := WorkerUnavailable(r); reason != "" {
				t.Fatalf("a real task failure was classified as unavailable: %q (%q)", reason, evidence)
			}
		})
	}
}

// The residue the reviewer's question leaves open: a task that copies the CLI's
// own refusal verbatim at the start of a line is still indistinguishable from
// that CLI refusing. This test documents the limit instead of pretending the
// classifier is complete. If the patterns get stricter, this case may start
// passing as "not unavailable"; that is an improvement, not a regression, so it
// asserts only that the attempt records evidence.
func TestTheKnownResidueIsRecordedInTheEvidence(t *testing.T) {
	r := &RunResult{ExitCode: 1, Stderr: "ERROR: You've hit your usage limit.\n"}
	reason, evidence := WorkerUnavailable(r)
	if reason == "" {
		t.Skip("classifier became stricter than the documented residue; remove this case")
	}
	if evidence == "" {
		t.Fatal("when the classifier fires it must record the text that matched")
	}
	if !strings.Contains(evidence, "usage limit") {
		t.Fatalf("evidence %q must contain the matched text so a reader can audit it", evidence)
	}
}

func TestResolveRoleModelsRanksAndSkipsDisabled(t *testing.T) {
	models, err := ResolveRoleModels(fallbackConfig(), "reviewer")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	var got []string
	for _, m := range models {
		got = append(got, m.ID)
	}
	want := []string{"preferred", "second", "third"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v (disabled model must be excluded)", got, want)
	}
	first, err := ResolveRoleModel(fallbackConfig(), "reviewer")
	if err != nil || first.ID != "preferred" {
		t.Fatalf("ResolveRoleModel = %v, %v; want preferred", first, err)
	}
}

func TestResolveRoleModelsUnknownRoleIsAnError(t *testing.T) {
	if _, err := ResolveRoleModels(fallbackConfig(), "nobody"); err == nil {
		t.Fatal("an unknown role must not resolve to a model")
	}
}

func TestFallbackSkipsAnUnavailableWorkerAndKeepsTheRole(t *testing.T) {
	w := &fakeWorker{results: map[string]*RunResult{
		"preferred": {ModelID: "preferred", ExitCode: 1, Stderr: "ERROR: You've hit your usage limit."},
		"second":    {ModelID: "second", ExitCode: 0, Stdout: "review complete"},
	}}
	d := newFallbackDispatcher(t, w)
	out, err := d.executeWithFallback(context.Background(), "reviewer", nil, "review this")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.RanOut {
		t.Fatal("one model succeeded; the chain must not report that it ran out")
	}
	if out.Result == nil || out.Result.ModelID != "second" {
		t.Fatalf("result = %+v, want the second model's success", out.Result)
	}
	if strings.Join(w.calls, ",") != "preferred,second" {
		t.Fatalf("calls = %v; the unavailable worker must be tried first, then the next", w.calls)
	}
	if len(out.Attempts) != 2 {
		t.Fatalf("attempts = %d, want 2 (one unavailable, one success)", len(out.Attempts))
	}
	if out.Attempts[0].Outcome != "unavailable" || out.Attempts[0].Reason != "usage-limit" {
		t.Fatalf("first attempt = %+v; it must record why it was skipped", out.Attempts[0])
	}
	if out.Attempts[1].Outcome != "succeeded" {
		t.Fatalf("second attempt = %+v; want succeeded", out.Attempts[1])
	}
}

func TestFallbackStopsOnATaskFailureAndDoesNotSpendAnotherWorker(t *testing.T) {
	w := &fakeWorker{results: map[string]*RunResult{
		"preferred": {ModelID: "preferred", ExitCode: 1, Stderr: "--- FAIL: TestReview"},
	}}
	d := newFallbackDispatcher(t, w)
	out, err := d.executeWithFallback(context.Background(), "reviewer", nil, "review this")
	// The chain itself ran: a task that executed and failed is a result, not a
	// chain error. What matters here is that no other model was spent.
	if err != nil {
		t.Fatalf("a task failure is a result, not a chain error: %v", err)
	}
	if strings.Join(w.calls, ",") != "preferred" {
		t.Fatalf("calls = %v; a real failure must not be retried on other models", w.calls)
	}
	if out.RanOut {
		t.Fatal("an ordinary failure is not 'every worker was unavailable'")
	}
	if out.Result == nil {
		t.Fatal("the failed result must be kept so the caller can escalate with it")
	}
	if out.Attempts[0].Outcome != "task-failed" {
		t.Fatalf("attempt = %+v, want task-failed", out.Attempts[0])
	}
}

// When every worker is unavailable the task never ran. That is a distinct
// outcome from "the task failed", and the caller must be able to say which.
func TestFallbackReportsRanOutWhenEveryWorkerIsUnavailable(t *testing.T) {
	w := &fakeWorker{results: map[string]*RunResult{
		"preferred": {ModelID: "preferred", ExitCode: 1, Stderr: "ERROR: You've hit your usage limit."},
		"second":    {ModelID: "second", ExitCode: 1, Stderr: "No API key found for the selected model."},
		"third":     {ModelID: "third", ExitCode: 1, Stderr: "API Error: 400 You have insufficient credits to make this request."},
	}}
	d := newFallbackDispatcher(t, w)
	out, err := d.executeWithFallback(context.Background(), "reviewer", nil, "review this")
	if err != nil {
		t.Fatalf("running out is not a caller error: %v", err)
	}
	if !out.RanOut {
		t.Fatal("RanOut must be true when no model could start")
	}
	if out.Result != nil {
		t.Fatal("RanOut must not carry a task result: nothing about the task was learned")
	}
	if len(out.Attempts) != 3 {
		t.Fatalf("attempts = %d, want 3", len(out.Attempts))
	}
	for _, want := range []string{"usage-limit", "missing-credentials", "insufficient-credits"} {
		if !strings.Contains(out.Reason, want) {
			t.Fatalf("reason %q must name %q so the repair is identifiable", out.Reason, want)
		}
	}
}

// An unrecognised non-zero exit must stop the chain: treating silence as
// "unavailable" would retry an unknown defect on every model.
func TestFallbackStopsOnAnUnrecognisedFailure(t *testing.T) {
	w := &fakeWorker{results: map[string]*RunResult{
		"preferred": {ModelID: "preferred", ExitCode: 2, Stderr: "segmentation fault"},
	}}
	d := newFallbackDispatcher(t, w)
	out, err := d.executeWithFallback(context.Background(), "reviewer", nil, "review this")
	if err != nil {
		t.Fatalf("an unrecognised failure is a result the caller must inspect: %v", err)
	}
	if strings.Join(w.calls, ",") != "preferred" {
		t.Fatalf("calls = %v; an unknown failure must not be retried", w.calls)
	}
	if out.Result == nil || out.Result.ExitCode != 2 {
		t.Fatalf("result = %+v; the unrecognised failure must be kept, not converted to 'unavailable'", out.Result)
	}
	if out.RanOut {
		t.Fatal("silence is not evidence that the worker was unavailable")
	}
	if out.Attempts[0].Outcome != "task-failed" {
		t.Fatalf("attempt = %+v; an unrecognised failure must be recorded as task-failed", out.Attempts[0])
	}
}

func TestFallbackPropagatesAPrepareError(t *testing.T) {
	w := &fakeWorker{}
	d := newFallbackDispatcher(t, w)
	boom := errors.New("lease already held")
	_, err := d.executeWithFallback(context.Background(), "reviewer", func(Model) error { return boom }, "review this")
	if err == nil || !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the prepare error", err)
	}
	if len(w.calls) != 0 {
		t.Fatalf("no model may be executed when the claim could not be prepared: %v", w.calls)
	}
}
