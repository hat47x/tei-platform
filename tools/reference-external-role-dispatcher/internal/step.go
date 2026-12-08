package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// StepCodeAdapter provides a thin wrapper around Step Code CLI.
type StepCodeAdapter struct {
	cli           string
	defaultDryRun bool
	taskTimeout   time.Duration
	profile       string
	plan          string
	workDir       string
	dryRun        bool
}

// NewStepCodeAdapter constructs a Step Code adapter.
func NewStepCodeAdapter(cfg StepCodeConfig, taskTimeout time.Duration) *StepCodeAdapter {
	if cfg.CLI == "" {
		cfg.CLI = "step"
	}
	return &StepCodeAdapter{
		cli:           cfg.CLI,
		defaultDryRun: cfg.DefaultDryRun,
		taskTimeout:   taskTimeout,
		profile:       cfg.Profile,
		plan:          cfg.Plan,
		workDir:       cfg.WorkDir,
		dryRun:        cfg.DefaultDryRun,
	}
}

// SetDryRun overrides dry-run mode.
func (a *StepCodeAdapter) SetDryRun(v bool) {
	a.dryRun = v
}

// Execute runs a task via Step Code CLI and returns a common RunResult view.
func (a *StepCodeAdapter) Execute(ctx context.Context, task string, modelID string) (*RunResult, error) {
	stepResult, err := a.executeStep(ctx, task, modelID)
	if err != nil {
		return nil, err
	}
	return &stepResult.RunResult, nil
}

// IsAvailable reports whether the Step Code CLI is reachable.
func (a *StepCodeAdapter) IsAvailable(ctx context.Context) bool {
	if a.dryRun {
		return true
	}
	cmd := exec.CommandContext(ctx, a.cli, "--version")
	if err := cmd.Run(); err != nil {
		return false
	}
	return true
}

// MarshalRunResult encodes a StepExecuteResult to JSON for logging/evidence.
func MarshalStepExecuteResult(r *StepExecuteResult) ([]byte, error) {
	return json.Marshal(r)
}

// StepExecuteResult contains Step Code specific execution metadata.
type StepExecuteResult struct {
	RunResult
	CLI         string `json:"cli"`
	CLIVersion  string `json:"cliVersion,omitempty"`
	WorkDir     string `json:"workDir,omitempty"`
	Profile     string `json:"profile,omitempty"`
	Plan        string `json:"plan,omitempty"`
	ProcessID   int    `json:"processId,omitempty"`
	ExecutionID string `json:"executionId,omitempty"`
	StartTime   string `json:"startTime,omitempty"`
	EndTime     string `json:"endTime,omitempty"`
}

func (a *StepCodeAdapter) executeStep(ctx context.Context, task string, modelID string) (*StepExecuteResult, error) {
	result := &StepExecuteResult{
		RunResult: RunResult{
			Harness:   "step-code",
			ModelID:   modelID,
			DryRun:    a.dryRun,
			SessionID: newSessionID(),
		},
		CLI:       a.cli,
		WorkDir:   a.workDir,
		Profile:   a.profile,
		Plan:      a.plan,
		StartTime: time.Now().Format(time.RFC3339),
	}
	result.EndTime = result.StartTime

	if a.dryRun {
		result.Stdout = fmt.Sprintf("[dry-run] step task for model %q: %s", modelID, task)
		if strings.Contains(strings.ToLower(task), "fail") {
			result.ExitCode = 1
			result.ErrorMessage = "simulated failure"
			return result, nil
		}
		result.ExitCode = 0
		return result, nil
	}

	args := a.stepArgs(task, modelID)

	cmd := exec.CommandContext(ctx, a.cli, args...)
	out, err := cmd.CombinedOutput()
	result.Stdout = string(out)
	if cmd.Process != nil {
		result.ProcessID = cmd.Process.Pid
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
			result.ErrorMessage = exitErr.String()
			return result, nil
		}
		result.ErrorMessage = err.Error()
		return result, fmt.Errorf("execute step task: %w", err)
	}
	result.ExitCode = 0
	version, _ := a.version(ctx)
	result.CLIVersion = version
	return result, nil
}

func (a *StepCodeAdapter) version(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, a.cli, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// stepArgs builds the Step Code CLI arguments for one task.
//
// The base CLI accepts: --mode json, --model, --cwd, -p, and the task as a
// POSITIONAL message. It has no --json, --task, --workdir or --profile; an
// earlier version built exactly those and every invocation died with
// "Unknown options: --json, --task" before reaching the API. --plan exists only
// when an extension registers it, so it is passed only when configured, and
// --profile has no CLI equivalent: it stays recorded in the result but cannot be
// sent.
func (a *StepCodeAdapter) stepArgs(task, modelID string) []string {
	args := []string{"--mode", "json", "-p"}
	if modelID != "" {
		args = append(args, "--model", modelID)
	}
	if a.workDir != "" {
		args = append(args, "--cwd", a.workDir)
	}
	if a.plan != "" {
		args = append(args, "--plan")
	}
	return append(args, task)
}
