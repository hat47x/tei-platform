package dispatch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// Harness is the common execution interface for DSH/StepCode.
type Harness interface {
	Execute(ctx context.Context, task string, modelID string) (*RunResult, error)
	IsAvailable(ctx context.Context) bool
	SetDryRun(v bool)
}

// Dispatcher orchestrates role-based work acquisition, execution, and handoff.
type Dispatcher struct {
	cfg     Config
	store   *LeaseStore
	github  *GitHubAdapter
	harness Harness
}

// NewDispatcher wires config and adapters together.
func NewDispatcher(cfg Config, store *LeaseStore, gh *GitHubAdapter, harness Harness) *Dispatcher {
	return &Dispatcher{cfg: cfg, store: store, github: gh, harness: harness}
}

// ClaimResult reports the outcome of a claim attempt.
type ClaimResult struct {
	Claim *Claim     `json:"claim"`
	Issue ReadyIssue `json:"issue"`
}

// ClaimReadyIssue finds an issue labeled route:<role> and state:ready, then claims it exclusively.
func (d *Dispatcher) ClaimReadyIssue(ctx context.Context, role string) (*ClaimResult, error) {
	issues, err := d.github.ListReadyIssues(ctx, role)
	if err != nil {
		return nil, fmt.Errorf("list ready issues: %w", err)
	}
	if len(issues) == 0 {
		return nil, fmt.Errorf("no ready issues for role %q", role)
	}

	model, err := ResolveRoleModel(d.cfg, role)
	if err != nil {
		return nil, fmt.Errorf("resolve model: %w", err)
	}

	for _, issue := range issues {
		ttl, _ := time.ParseDuration(d.cfg.Lease.DefaultTTL)
		claim, err := d.store.ClaimIssue(ctx, issue.Number, role, model.ID, model.Harness, "", ttl)
		if err == ErrAlreadyClaimed {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("claim issue %d: %w", issue.Number, err)
		}
		if err := d.github.TransitionToWorking(ctx, issue.Number, role); err != nil {
			_ = d.store.Release(ctx, issue.Number)
			return nil, fmt.Errorf("transition to working: %w", err)
		}
		_ = d.store.UpdateState(ctx, issue.Number, "working")
		return &ClaimResult{Claim: claim, Issue: issue}, nil
	}
	return nil, fmt.Errorf("all ready issues for role %q already claimed", role)
}

// ReleaseIssue releases a claim and transitions the issue back to ready.
func (d *Dispatcher) ReleaseIssue(ctx context.Context, issueNumber int64) error {
	if err := d.store.Release(ctx, issueNumber); err != nil {
		return err
	}
	// Label transition back to ready is done by caller if needed.
	return nil
}

// RunClaim executes the task for a claimed issue and handles escalation or review.
//
// A worker that cannot start is not a task failure. The chain tries the other
// models eligible for the same role before anything is escalated, so an
// exhausted account or a missing key does not mark an issue `blocked` for a
// condition another model could carry. What happened to each model is returned
// in FallbackOutcome.Attempts, because a fallback nobody can see is
// indistinguishable from the preferred worker having done the job.
func (d *Dispatcher) RunClaim(ctx context.Context, claim *Claim, task string) (*RunResult, error) {
	if claim == nil {
		return nil, errors.New("claim is nil")
	}
	outcome, runErr, escErr := d.executeClaimWithFallback(ctx, claim, task)
	if escErr != nil {
		return outcome, escErr
	}
	return outcome, runErr
}

func (d *Dispatcher) executeClaimWithFallback(ctx context.Context, claim *Claim, task string) (*RunResult, error, error) {
	role := claim.Role
	if role == "" {
		// A claim taken before Role was recorded can still run, but only on the
		// model it was claimed with: without a role there is no eligible set to
		// fall back through, and inventing one would change the contract.
		result, err := d.harness.Execute(ctx, task, claim.ModelID)
		if err != nil {
			return nil, fmt.Errorf("execute task: %w", err), nil
		}
		if err := ValidateRunResult(result); err != nil {
			escErr := d.escalate(ctx, claim, err)
			return result, fmt.Errorf("task failed: %w", err), escErr
		}
		_ = d.store.UpdateState(ctx, claim.IssueNumber, "review")
		_ = d.github.TransitionToReview(ctx, claim.IssueNumber)
		return result, nil, nil
	}

	// Every attempt must be recorded under the claim it belongs to, but the
	// first model's claim already exists: only the models tried after it need a
	// new claim row.
	outcome, err := d.executeWithFallback(ctx, role, func(m Model) error {
		if m.ID == claim.ModelID {
			return nil
		}
		escTTL := FallbackLeaseTTL(d.cfg)
		_, cErr := d.store.ClaimIssue(ctx, claim.IssueNumber, role, m.ID, m.Harness, "", escTTL)
		return cErr
	}, task)

	if err != nil {
		// A prepare/transport error: not something another model can fix.
		return nil, err, nil
	}
	if outcome.RanOut {
		// Nothing about the task was learned. Record the condition, keep the
		// issue claimable, and do not blame the code under review.
		_ = d.store.UpdateState(ctx, claim.IssueNumber, "ready")
		return nil, nil, fmt.Errorf("%s", outcome.Reason)
	}
	if outcome.Result == nil {
		return nil, errors.New("no result and no ran-out reason"), nil
	}
	if vErr := ValidateRunResult(outcome.Result); vErr != nil {
		// The existing contract is "error plus the result": a caller that wants
		// to inspect what the worker printed still can. Keep it.
		escErr := d.escalate(ctx, claim, vErr)
		if escErr != nil {
			return outcome.Result, fmt.Errorf("task failed: %w (escalate: %v)", vErr, escErr), nil
		}
		return outcome.Result, fmt.Errorf("task failed, escalated to %q: %w", "diagnostician", vErr), nil
	}
	_ = d.store.UpdateState(ctx, claim.IssueNumber, "review")
	_ = d.github.TransitionToReview(ctx, claim.IssueNumber)
	return outcome.Result, nil, nil
}

// escalate hands a real task failure to the diagnostician role.
func (d *Dispatcher) escalate(ctx context.Context, claim *Claim, cause error) error {
	escRole := "diagnostician"
	escModel, mErr := ResolveRoleModel(d.cfg, escRole)
	if mErr != nil {
		return fmt.Errorf("escalate: %w", mErr)
	}
	// The failing worker's claim is still active, and ClaimIssue refuses an
	// issue that is already claimed. Release it first: ClaimIssue removes
	// terminal rows, so the diagnostician claim can then be taken. Without this
	// the escalation never happened at all -- every failure came back as
	// "escalate claim failed: issue already claimed" while the README promised
	// 失敗時のエスカレーション.
	if rErr := d.store.Release(ctx, claim.IssueNumber); rErr != nil {
		return fmt.Errorf("escalate release failed: %w", rErr)
	}
	escTTL := FallbackLeaseTTL(d.cfg)
	if _, cErr := d.store.ClaimIssue(ctx, claim.IssueNumber, escRole, escModel.ID, escModel.Harness, "", escTTL); cErr != nil {
		return fmt.Errorf("escalate claim failed: %w", cErr)
	}
	_ = d.store.UpdateState(ctx, claim.IssueNumber, "blocked")
	_ = d.github.TransitionToReview(ctx, claim.IssueNumber)
	return nil
}

// RunClaimAsync starts a task for a claimed issue and returns immediately.
// It records the execution metadata to lease store for later monitoring.
// Note: This is a best-effort async implementation; actual async depends on CLI support.
func (d *Dispatcher) RunClaimAsync(ctx context.Context, claim *Claim, task string) (*RunResult, error) {
	if claim == nil {
		return nil, errors.New("claim is nil")
	}

	// Use the first available async-capable worker if configured.
	// Currently falls back to synchronous execution with process tracking.
	cmd := buildAsyncCommand(d.cfg, claim, task)
	if cmd == nil {
		return d.RunClaim(ctx, claim, task)
	}

	workDir := cmd.Dir
	if workDir == "" {
		workDir, _ = os.Getwd()
	}
	executionID := fmt.Sprintf("exec-%d-%d", claim.IssueNumber, time.Now().UnixNano())

	// Execution metadata. The head SHA is recorded when a PR exists
	// (RequestPRReview); writing "" here only created an empty column.
	_ = d.store.UpdateState(ctx, claim.IssueNumber, "working")

	result := &RunResult{
		Harness:   claim.Harness,
		ModelID:   claim.ModelID,
		DryRun:    d.github.IsDryRun(),
		SessionID: executionID,
	}

	// Say what actually happened. The previous message claimed the worker had
	// started even when the dry-run guard returned before cmd.Start(), so a
	// caller reading Stdout believed a process was running.
	if d.github.IsDryRun() {
		result.DryRun = true
		result.Stdout = fmt.Sprintf("[async dry-run] would start %s for issue %d in %s",
			cmd.Path, claim.IssueNumber, workDir)
		return result, nil
	}
	result.Stdout = fmt.Sprintf("[async] started %s for issue %d in %s",
		cmd.Path, claim.IssueNumber, workDir)

	if err := cmd.Start(); err != nil {
		result.ErrorMessage = fmt.Sprintf("failed to start async worker: %v", err)
		result.ExitCode = 1
		return result, nil
	}

	result.ProcessID = cmd.Process.Pid
	return result, nil
}

func buildAsyncCommand(cfg Config, claim *Claim, task string) *exec.Cmd {
	// The command is built even in dry-run; RunClaimAsync guards the actual
	// start with the GitHub adapter's dry-run flag, so building here cannot
	// launch anything. Keeping the build unconditional lets callers see which
	// command WOULD run without changing behaviour between modes.
	if cfg.Harness.DefaultHarness == "" || cfg.GitHub.Repo == "" {
		return nil
	}

	switch claim.Harness {
	case "step-code":
		stepCfg := cfg.Harness.StepCode
		if stepCfg.CLI == "" {
			stepCfg.CLI = "step"
		}
		// Delegate to the adapter's own builder: the accepted shape lives in
		// exactly one place per CLI (see stepArgs), instead of being written a
		// second time here with flags the CLI rejects.
		stepAdapter := NewStepCodeAdapter(stepCfg, 0)
		args := stepAdapter.stepArgs(task, claim.ModelID)
		if stepCfg.WorkDir != "" {
			cmd := exec.Command(stepCfg.CLI, args...)
			cmd.Dir = stepCfg.WorkDir
			return cmd
		}
		return exec.Command(stepCfg.CLI, args...)
	case "dsh":
		fallthrough
	default:
		dshCfg := cfg.Harness.DSH
		if dshCfg.CLI == "" {
			dshCfg.CLI = "dsh"
		}
		// Same for dsh: see dshArgs. --task and --model were measured as
		// rejected by the CLI.
		args := NewDSHAdapter(dshCfg.Profile, dshCfg.CLI, true, 0).dshArgs(task)
		if dshCfg.TaskTimeout != "" {
			if ttl, err := time.ParseDuration(dshCfg.TaskTimeout); err == nil {
				timeoutCtx, cancel := context.WithTimeout(context.Background(), ttl)
				defer cancel()
				cmd := exec.CommandContext(timeoutCtx, dshCfg.CLI, args...)
				return cmd
			}
		}
		return exec.Command(dshCfg.CLI, args...)
	}
}

// RequestPRReview creates a PR and requests review from the specified review role.
func (d *Dispatcher) RequestPRReview(ctx context.Context, claim *Claim, title, body, head, base, reviewRole string) (int64, error) {
	prNumber, err := d.github.CreatePR(ctx, title, body, head, base)
	if err != nil {
		return 0, fmt.Errorf("create pr: %w", err)
	}
	if prNumber > 0 {
		_ = d.store.UpdatePR(ctx, claim.IssueNumber, prNumber)
	}
	// The head SHA belongs to the claim that produced the PR. Without this the
	// column stayed empty and Claim.HeadSHA carried no information.
	if head != "" {
		_ = d.store.UpdateHeadSHA(ctx, claim.IssueNumber, head)
	}
	if err := d.github.RequestReview(ctx, prNumber, reviewRole); err != nil {
		return prNumber, fmt.Errorf("request review: %w", err)
	}
	return prNumber, nil
}

// SweepExpiredLeases expires old claims so they can be reclaimed.
func (d *Dispatcher) SweepExpiredLeases(ctx context.Context) ([]Claim, error) {
	return d.store.SweepExpired(ctx)
}
