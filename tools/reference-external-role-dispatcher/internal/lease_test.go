package dispatch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func setupLeaseStore(t *testing.T) (*LeaseStore, string, func()) {
	t.Helper()
	path := t.TempDir() + "/lease.db"
	store, err := NewLeaseStore(path)
	if err != nil {
		t.Fatalf("NewLeaseStore: %v", err)
	}
	return store, path, func() { store.Close(); _ = os.Remove(path) }
}

func TestClaimAndRelease(t *testing.T) {
	store, _, cleanup := setupLeaseStore(t)
	defer cleanup()

	ctx := context.Background()
	claim, err := store.ClaimIssue(ctx, 1, "implementer", "m1", "dsh", "s1", 10*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue: %v", err)
	}
	if claim.IssueNumber != 1 {
		t.Errorf("ClaimIssue.IssueNumber = %d, want 1", claim.IssueNumber)
	}
	if claim.ModelID != "m1" {
		t.Errorf("ClaimIssue.ModelID = %s, want m1", claim.ModelID)
	}

	// Second claim should fail.
	_, err = store.ClaimIssue(ctx, 1, "implementer", "m2", "dsh", "s2", 10*time.Minute)
	if err != ErrAlreadyClaimed {
		t.Errorf("ClaimIssue second = %v, want ErrAlreadyClaimed", err)
	}

	// Release and re-claim.
	if err := store.Release(ctx, 1); err != nil {
		t.Fatalf("Release: %v", err)
	}
	claim2, err := store.ClaimIssue(ctx, 1, "implementer", "m2", "dsh", "s2", 10*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue after release: %v", err)
	}
	if claim2.ModelID != "m2" {
		t.Errorf("ClaimIssue after release.ModelID = %s, want m2", claim2.ModelID)
	}
}

func TestSweepExpired(t *testing.T) {
	store, _, cleanup := setupLeaseStore(t)
	defer cleanup()

	ctx := context.Background()
	_, err := store.ClaimIssue(ctx, 2, "implementer", "m1", "dsh", "s1", 1*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue: %v", err)
	}

	// Manually expire the claim.
	_, err = store.db.ExecContext(ctx, `UPDATE claims SET lease_expires = datetime('now', '-1 minute') WHERE issue_number = ?`, 2)
	if err != nil {
		t.Fatalf("expire claim: %v", err)
	}

	expired, err := store.SweepExpired(ctx)
	if err != nil {
		t.Fatalf("SweepExpired: %v", err)
	}
	if len(expired) != 1 {
		t.Fatalf("SweepExpired len = %d, want 1", len(expired))
	}
	if expired[0].IssueNumber != 2 {
		t.Errorf("SweepExpired[0].IssueNumber = %d, want 2", expired[0].IssueNumber)
	}
	if expired[0].State != "expired" {
		t.Errorf("SweepExpired[0].State = %s, want expired", expired[0].State)
	}
}

func TestHeartbeat(t *testing.T) {
	store, _, cleanup := setupLeaseStore(t)
	defer cleanup()

	ctx := context.Background()
	claim, err := store.ClaimIssue(ctx, 3, "implementer", "m1", "dsh", "s1", 10*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue: %v", err)
	}

	if err := store.Heartbeat(ctx, 3, 20*time.Minute); err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	got, err := store.GetClaim(ctx, 3)
	if err != nil {
		t.Fatalf("GetClaim: %v", err)
	}
	if got == nil {
		t.Fatal("GetClaim = nil, want claim")
	}
	if !got.LeaseExpires.After(claim.LeaseExpires) {
		t.Errorf("LeaseExpires not extended: got %v, want > %v", got.LeaseExpires, claim.LeaseExpires)
	}
}

func TestParallelClaim(t *testing.T) {
	store, _, cleanup := setupLeaseStore(t)
	defer cleanup()

	ctx := context.Background()
	type result struct {
		index int
		err   error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func(idx int) {
			_, err := store.ClaimIssue(ctx, 42, "implementer", "m1", "dsh", "", 10*time.Minute)
			results <- result{index: idx, err: err}
		}(i)
	}
	var successes int
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err == nil {
			successes++
		} else if r.err != ErrAlreadyClaimed {
			t.Errorf("unexpected error from worker %d: %v", r.index, r.err)
		}
	}
	if successes != 1 {
		t.Errorf("parallel claims succeeded = %d, want 1", successes)
	}
}

func TestExpiredLeaseRecovery(t *testing.T) {
	store, _, cleanup := setupLeaseStore(t)
	defer cleanup()

	ctx := context.Background()
	_, err := store.ClaimIssue(ctx, 7, "implementer", "m1", "dsh", "s1", 1*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue: %v", err)
	}

	// Expire the lease.
	_, err = store.db.ExecContext(ctx, `UPDATE claims SET lease_expires = datetime('now', '-1 minute') WHERE issue_number = ?`, 7)
	if err != nil {
		t.Fatalf("expire claim: %v", err)
	}

	// Sweep should mark it expired.
	expired, err := store.SweepExpired(ctx)
	if err != nil {
		t.Fatalf("SweepExpired: %v", err)
	}
	if len(expired) != 1 {
		t.Fatalf("SweepExpired len = %d, want 1", len(expired))
	}

	// After sweep, the issue should be reclaimable.
	claim, err := store.ClaimIssue(ctx, 7, "implementer", "m2", "dsh", "s2", 10*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue after sweep: %v", err)
	}
	if claim.ModelID != "m2" {
		t.Errorf("ClaimIssue after sweep.ModelID = %s, want m2", claim.ModelID)
	}
}

// RunClaimAsync in dry-run must not start a process and must not claim it did.
//
// Measured before the fix: DryRun=true, ProcessID=0, but Stdout said
// "[async] started <cli>" -- a false statement about a worker that never ran.
// The command is still built, because callers may want to see what WOULD run,
// so the guard that matters is on the start and on the wording.
func TestRunClaimAsyncDryRunSpawnsNothing(t *testing.T) {
	cfg := Config{
		Schema: Schema,
		Models: []Model{
			{ID: "worker", Harness: "step-code", Roles: []string{"implementer"},
				MaxConcurrent: 1, Enabled: true, Priority: 10},
		},
		Roles:  []RoleConfig{{Name: "implementer", ModelIDs: []string{"worker"}}},
		GitHub: GitHubConfig{Repo: "owner/repo", AllowedRepos: []string{"owner/repo"}},
		Harness: HarnessConfig{
			DefaultHarness: "step-code",
			// A CLI that cannot exist: if it were started, the test would see it.
			StepCode: StepCodeConfig{CLI: "tei-test-cli-that-does-not-exist", Profile: "p"},
		},
		Lease: LeaseConfig{DefaultTTL: "10m", DBPath: t.TempDir() + "/lease.db"},
	}
	store, err := NewLeaseStore(cfg.Lease.DBPath)
	if err != nil {
		t.Fatalf("NewLeaseStore: %v", err)
	}
	defer store.Close()

	gh := NewGitHubAdapter(cfg.GitHub.Repo, "gh", true) // dry-run
	d := NewDispatcher(cfg, store, gh, NewDSHAdapter("headless", "dsh", true, 5*time.Minute))

	ctx := context.Background()
	claim, err := store.ClaimIssue(ctx, 11, "implementer", "worker", "step-code", "", 10*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue: %v", err)
	}
	res, err := d.RunClaimAsync(ctx, claim, "do a thing")
	if err != nil {
		t.Fatalf("RunClaimAsync: %v", err)
	}
	if res == nil {
		t.Fatal("RunClaimAsync returned no result")
	}
	if res.ProcessID != 0 {
		t.Fatalf("ProcessID = %d, want 0: no process may start in dry-run", res.ProcessID)
	}
	if !res.DryRun {
		t.Fatal("DryRun = false, want true")
	}
	if strings.Contains(res.Stdout, "[async] started") {
		t.Fatalf("Stdout claims the worker started: %q", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "would start") {
		t.Fatalf("Stdout does not say what would happen: %q", res.Stdout)
	}
}

// The Step Code adapter's arguments must be ones the real CLI accepts.
//
// Measured with the installed CLI:
//
//	step --json --task "x"  -> Error: Unknown options: --json, --task
//	step --mode json -p "x" -> runs (JSON session output)
//
// The adapter built the first shape, so no invocation could ever reach the API.
// These assertions pin the accepted shape and forbid the rejected flags.
func TestStepCodeArgsMatchTheRealCLI(t *testing.T) {
	a := NewStepCodeAdapter(StepCodeConfig{CLI: "step", WorkDir: "/tmp/w", Plan: "p"}, time.Minute)
	got := a.stepArgs("do the thing", "step-3.7-flash")

	joined := strings.Join(got, " ")
	for _, forbidden := range []string{"--json", "--task", "--workdir", "--profile"} {
		for _, arg := range got {
			if arg == forbidden {
				t.Fatalf("argument %q is rejected by the real CLI: %v", forbidden, got)
			}
		}
		_ = joined
	}

	// The accepted flags, and the task last as a positional message.
	if got[0] != "--mode" || got[1] != "json" || got[2] != "-p" {
		t.Fatalf("args do not open with --mode json -p: %v", got)
	}
	if got[len(got)-1] != "do the thing" {
		t.Fatalf("the task is not the last positional argument: %v", got)
	}
	var sawModel, sawCwd bool
	for i, arg := range got {
		switch arg {
		case "--model":
			sawModel = i+1 < len(got) && got[i+1] == "step-3.7-flash"
		case "--cwd":
			sawCwd = i+1 < len(got) && got[i+1] == "/tmp/w"
		}
	}
	if !sawModel {
		t.Fatalf("--model with its value missing: %v", got)
	}
	if !sawCwd {
		t.Fatalf("--cwd with its value missing: %v", got)
	}

	// Without a workdir, no --cwd is emitted.
	bare := NewStepCodeAdapter(StepCodeConfig{CLI: "step"}, time.Minute)
	for _, arg := range bare.stepArgs("t", "") {
		if arg == "--cwd" || arg == "--model" {
			t.Fatalf("unset options were emitted anyway: %v", bare.stepArgs("t", ""))
		}
	}
}

// RequestPRReview must record the head SHA it was given.
//
// The claim's head SHA column was written only as "" (an empty value) and
// GithubAdapter.GetHeadSHA had no caller, so the field carried nothing while the
// PR head was dropped on the floor. A fake gh CLI makes the real path runnable:
// CreatePR shells out to it, and NewGitHubAdapter accepts any CLI path.
func TestRequestPRReviewRecordsTheHeadSHA(t *testing.T) {
	dir := t.TempDir()
	// A gh that reports a PR URL and accepts any review request.
	var fake string
	if runtime.GOOS == "windows" {
		// A batch file is the executable form on Windows; a extensionless shell
		// script is not runnable there.
		fake = filepath.Join(dir, "gh.cmd")
		script := "@echo off\r\n" +
			"if \"%1\"==\"pr\" (echo https://github.com/owner/repo/pull/42 & exit /b 0)\r\n" +
			"exit /b 0\r\n"
		if err := os.WriteFile(fake, []byte(script), 0o644); err != nil {
			t.Fatalf("write fake gh: %v", err)
		}
	} else {
		fake = filepath.Join(dir, "gh")
		script := "#!/bin/sh\n" +
			"case \"$1\" in\n" +
			"  pr) echo \"https://github.com/owner/repo/pull/42\" ;;\n" +
			"esac\n" +
			"exit 0\n"
		if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
			t.Fatalf("write fake gh: %v", err)
		}
	}

	cfg := Config{
		Schema: Schema,
		Models: []Model{
			{ID: "worker", Harness: "dsh", Roles: []string{"implementer"},
				MaxConcurrent: 1, Enabled: true, Priority: 10},
		},
		Roles:   []RoleConfig{{Name: "implementer", ModelIDs: []string{"worker"}}},
		GitHub:  GitHubConfig{Repo: "owner/repo", AllowedRepos: []string{"owner/repo"}},
		Harness: HarnessConfig{DefaultHarness: "dsh"},
		Lease:   LeaseConfig{DefaultTTL: "10m", DBPath: dir + "/lease.db"},
	}
	store, err := NewLeaseStore(cfg.Lease.DBPath)
	if err != nil {
		t.Fatalf("NewLeaseStore: %v", err)
	}
	defer store.Close()

	// dryRun=false so CreatePR shells out to the fake.
	gh := NewGitHubAdapter(cfg.GitHub.Repo, fake, false)
	d := NewDispatcher(cfg, store, gh, NewDSHAdapter("headless", "dsh", true, time.Minute))

	ctx := context.Background()
	claim, err := store.ClaimIssue(ctx, 31, "implementer", "worker", "dsh", "", 10*time.Minute)
	if err != nil {
		t.Fatalf("ClaimIssue: %v", err)
	}
	if _, err := d.RequestPRReview(ctx, claim, "title", "body", "feature-branch", "main", "reviewer"); err != nil {
		t.Fatalf("RequestPRReview: %v", err)
	}
	after, err := store.GetClaim(ctx, 31)
	if err != nil {
		t.Fatalf("GetClaim: %v", err)
	}
	if after.HeadSHA != "feature-branch" {
		t.Fatalf("HeadSHA = %q, want feature-branch", after.HeadSHA)
	}
	if after.PRNumber == nil || *after.PRNumber != 42 {
		t.Fatalf("PRNumber = %v, want 42", after.PRNumber)
	}
}

// The DSH adapter's arguments must be ones the real CLI accepts.
//
// Measured:
//
//	dsh --profile headless --json --task "x"       -> unknown option '--task'
//	dsh --profile headless --json --model foo "x"  -> unknown option '--model'
//	dsh --profile headless --json "x"              -> runs, emits JSON events
//
// The adapter built the first shape, and DSH is the harness that ships enabled in
// config.example.json, so the default worker could not start at all.
func TestDSHArgsMatchTheRealCLI(t *testing.T) {
	a := NewDSHAdapter("headless", "dsh", true, time.Minute)
	got := a.dshArgs("do the thing")

	for _, arg := range got {
		if arg == "--task" || arg == "--model" {
			t.Fatalf("argument %q is rejected by the real CLI: %v", arg, got)
		}
	}
	if len(got) < 3 || got[0] != "--profile" || got[1] != "headless" || got[2] != "--json" {
		t.Fatalf("args do not open with --profile <name> --json: %v", got)
	}
	if got[len(got)-1] != "do the thing" {
		t.Fatalf("the task is not the last positional argument: %v", got)
	}
	// No model flag may be invented: the profile chooses the model.
	for _, arg := range got {
		if arg == "--model" {
			t.Fatal("--model is not a dsh option")
		}
	}
}

// The async path must build the same accepted arguments as the sync path.
//
// buildAsyncCommand is a second place that constructs CLI arguments. It kept
// "--json --task" for step and "--task --model" for dsh after those were fixed
// in stepArgs/dshArgs -- both measured as rejected by the real CLIs. This pins
// that the async path delegates, so the accepted shape cannot diverge again.
func TestAsyncCommandUsesTheAcceptedFlags(t *testing.T) {
	cfg := Config{
		Schema: Schema,
		GitHub: GitHubConfig{Repo: "owner/repo", AllowedRepos: []string{"owner/repo"}},
		Harness: HarnessConfig{
			DefaultHarness: "dsh",
			StepCode:       StepCodeConfig{CLI: "step", Plan: "p"},
			DSH:            DSHConfig{CLI: "dsh", Profile: "headless"},
		},
	}

	for _, harness := range []string{"step-code", "dsh"} {
		claim := &Claim{Harness: harness, ModelID: "m", IssueNumber: 1}
		cmd := buildAsyncCommand(cfg, claim, "do the thing")
		if cmd == nil {
			t.Fatalf("%s: buildAsyncCommand returned nil", harness)
		}
		for _, arg := range cmd.Args {
			// --task is rejected by both CLIs. --json is the wrong spelling for
			// step (which takes --mode json). --model is fine for step but not
			// for dsh, whose profile chooses the model.
			bad := arg == "--task" ||
				(arg == "--json" && harness == "step-code") ||
				(arg == "--model" && harness == "dsh")
			if bad {
				t.Fatalf("%s: argument %q is rejected by the real CLI: %v",
					harness, arg, cmd.Args)
			}
		}
		if cmd.Args[len(cmd.Args)-1] != "do the thing" {
			t.Fatalf("%s: the task is not the last positional argument: %v",
				harness, cmd.Args)
		}
	}
}

// EscalateClaim must hand an ACTIVE claim to the diagnostician in one
// transaction, and refuse when nothing is actively claimed.
//
// The Release-then-Claim pair it replaced left a moment where a concurrent
// claimer could take the issue between the two calls (flagged in #7184's
// NOT RUN). The atomic rewrite leaves no released row to race through.
func TestEscalateClaimRewritesAnActiveClaim(t *testing.T) {
	store, _, cleanup := setupLeaseStore(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := store.ClaimIssue(ctx, 77, "implementer", "worker", "dsh", "", 10*time.Minute); err != nil {
		t.Fatalf("ClaimIssue: %v", err)
	}
	// Seed attempt-specific metadata the way RequestPRReview would, so the
	// handover's reset is actually exercised: with empty fields this test
	// passes even if the reset is removed.
	if err := store.UpdatePR(ctx, 77, 42); err != nil {
		t.Fatalf("UpdatePR: %v", err)
	}
	if err := store.UpdateHeadSHA(ctx, 77, "feature-branch"); err != nil {
		t.Fatalf("UpdateHeadSHA: %v", err)
	}

	got, err := store.EscalateClaim(ctx, 77, "implementer", "worker", "diagnostician", "doctor", "dsh", 10*time.Minute)
	if err != nil {
		t.Fatalf("EscalateClaim on an active claim: %v", err)
	}
	if got.Role != "diagnostician" || got.ModelID != "doctor" {
		t.Fatalf("escalated claim = %s/%s, want diagnostician/doctor", got.Role, got.ModelID)
	}
	after, err := store.GetClaim(ctx, 77)
	if err != nil {
		t.Fatalf("GetClaim: %v", err)
	}
	if after.State != "working" {
		t.Fatalf("state after escalation = %q, want working", after.State)
	}
	if after.Role != "diagnostician" {
		t.Fatalf("stored role = %q, want diagnostician", after.Role)
	}
	// The failing worker's PR metadata must not survive onto the
	// diagnostician's claim: it belongs to the attempt that failed.
	if after.PRNumber != nil {
		t.Fatalf("PRNumber = %d on the diagnostician's claim, want cleared", *after.PRNumber)
	}
	if after.HeadSHA != "" {
		t.Fatalf("HeadSHA = %q on the diagnostician's claim, want cleared", after.HeadSHA)
	}

	// EscalateClaim refuses when nothing is actively claimed: Release the
	// claim first, then the rewrite must fail instead of resurrecting it.
	if err := store.Release(ctx, 77); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := store.EscalateClaim(ctx, 77, "implementer", "worker", "diagnostician", "doctor", "dsh", 10*time.Minute); !errors.Is(err, ErrNoActiveClaim) {
		t.Fatalf("EscalateClaim without an active claim: err = %v, want ErrNoActiveClaim", err)
	}
}

// The handover must match the FAILING worker's lease. If that lease was swept
// and another worker already reclaimed the issue, an escalation that matches by
// issue alone would overwrite the replacement's lease (found by codex review of
// the atomic-handover commit). Matching role+model makes this rewrite 0 rows,
// and the caller sees ErrNoActiveClaim instead of a stolen lease.
func TestEscalateClaimDoesNotStealAReplacementLease(t *testing.T) {
	store, _, cleanup := setupLeaseStore(t)
	defer cleanup()

	ctx := context.Background()
	// The failing worker claimed with a short TTL, its lease expired and was
	// swept (row deleted as terminal), and a replacement (different model) then
	// reclaimed the same issue.
	if _, err := store.ClaimIssue(ctx, 88, "implementer", "worker", "dsh", "", time.Second); err != nil {
		t.Fatalf("ClaimIssue original: %v", err)
	}
	time.Sleep(3 * time.Second)
	if _, err := store.SweepExpired(ctx); err != nil {
		t.Fatalf("SweepExpired: %v", err)
	}
	if _, err := store.ClaimIssue(ctx, 88, "implementer", "replacement", "dsh", "", 10*time.Minute); err != nil {
		t.Fatalf("ClaimIssue replacement: %v", err)
	}

	// The stale escalation targets the ORIGINAL worker's identity.
	_, err := store.EscalateClaim(ctx, 88, "implementer", "worker", "diagnostician", "doctor", "dsh", 10*time.Minute)
	if !errors.Is(err, ErrNoActiveClaim) {
		t.Fatalf("EscalateClaim against a replaced lease: err = %v, want ErrNoActiveClaim", err)
	}
	// The replacement's lease is intact.
	after, err := store.GetClaim(ctx, 88)
	if err != nil {
		t.Fatalf("GetClaim: %v", err)
	}
	if after.ModelID != "replacement" {
		t.Fatalf("the replacement's lease was overwritten: model = %q, want replacement", after.ModelID)
	}
	if after.State != "working" {
		t.Fatalf("the replacement's lease state = %q, want working", after.State)
	}
}
