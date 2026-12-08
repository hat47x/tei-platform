package main

import (
	"context"
	"errors"
	"testing"
	"time"

	dispatch "tei/tools/reference-external-role-dispatcher/internal"
)

func TestClaimRunEscalateReview(t *testing.T) {
	cfg := dispatch.Config{
		Schema: dispatch.Schema,
		Models: []dispatch.Model{
			{ID: "worker", Harness: "dsh", Roles: []string{"implementer"}, MaxConcurrent: 1, Enabled: true, Priority: 10, CostTier: "low"},
			{ID: "doctor", Harness: "dsh", Roles: []string{"diagnostician"}, MaxConcurrent: 1, Enabled: true, Priority: 20, CostTier: "medium"},
		},
		Roles: []dispatch.RoleConfig{
			{Name: "implementer", ModelIDs: []string{"worker"}},
			{Name: "diagnostician", ModelIDs: []string{"doctor"}},
		},
		GitHub: dispatch.GitHubConfig{
			Repo:         "owner/repo",
			AllowedRepos: []string{"owner/repo"},
			ReadyState:   "ready",
			WorkingState: "working",
			ReviewState:  "review",
			BlockedState: "blocked",
		},
		Harness: dispatch.HarnessConfig{
			DefaultHarness: "dsh",
			DSH:            dispatch.DSHConfig{Profile: "headless", CLI: "dsh", DefaultDryRun: true, TaskTimeout: "5m"},
		},
		Lease: dispatch.LeaseConfig{DefaultTTL: "10m", DBPath: t.TempDir() + "/lease.db"},
	}

	store, err := dispatch.NewLeaseStore(cfg.Lease.DBPath)
	if err != nil {
		t.Fatalf("NewLeaseStore: %v", err)
	}
	defer store.Close()

	gh := dispatch.NewGitHubAdapter(cfg.GitHub.Repo, "gh", true)
	harness := dispatch.NewDSHAdapter(cfg.Harness.DSH.Profile, cfg.Harness.DSH.CLI, cfg.Harness.DSH.DefaultDryRun, 5*time.Minute)
	d := dispatch.NewDispatcher(cfg, store, gh, harness)

	ctx := context.Background()

	// Claim a ready issue for implementer.
	res, err := d.ClaimReadyIssue(ctx, "implementer")
	if err != nil {
		t.Fatalf("ClaimReadyIssue: %v", err)
	}
	if res.Claim.Role != "implementer" {
		t.Errorf("ClaimReadyIssue role = %s, want implementer", res.Claim.Role)
	}
	if res.Claim.ModelID != "worker" {
		t.Errorf("ClaimReadyIssue model = %s, want worker", res.Claim.ModelID)
	}

	// Run with failing task -> should escalate to diagnostician.
	result, err := d.RunClaim(ctx, res.Claim, "fail task")
	if err == nil {
		t.Fatalf("RunClaim expected error for failing task")
	}
	if result == nil {
		t.Fatalf("RunClaim result is nil")
	}
	if result.DryRun != true {
		t.Errorf("RunClaim dryRun = %v, want true", result.DryRun)
	}

	// "should escalate to diagnostician" must be verified, not just asserted by
	// the comment: escalate() claims a lease for that role and marks the issue
	// blocked. Both are observable through the store, so check them.
	diagnosticians, listErr := store.ListActive(ctx, "diagnostician")
	if listErr != nil {
		t.Fatalf("ListActive diagnostician: %v", listErr)
	}
	escalated := false
	for _, c := range diagnosticians {
		if c.IssueNumber == res.Claim.IssueNumber {
			escalated = true
			if c.ModelID != "doctor" {
				t.Errorf("escalated to model %q, want doctor", c.ModelID)
			}
		}
	}
	if !escalated {
		t.Fatalf("no diagnostician lease for issue %d; escalation did not happen",
			res.Claim.IssueNumber)
	}
	after, getErr := store.GetClaim(ctx, res.Claim.IssueNumber)
	if getErr != nil {
		t.Fatalf("GetClaim after escalation: %v", getErr)
	}
	if after.State != "blocked" {
		t.Errorf("state after escalation = %q, want blocked", after.State)
	}

	// Request review (dry-run, should not error).
	prNumber, err := d.RequestPRReview(ctx, res.Claim, "title", "body", "head", "main", "reviewer")
	if err != nil {
		t.Fatalf("RequestPRReview: %v", err)
	}
	if prNumber != -1 {
		t.Errorf("RequestPRReview prNumber = %d, want -1 (dry-run)", prNumber)
	}
}

func TestResolveRoleModelSwap(t *testing.T) {
	cfg := dispatch.Config{
		Schema: dispatch.Schema,
		Models: []dispatch.Model{
			{ID: "m1", Harness: "dsh", Roles: []string{"implementer"}, MaxConcurrent: 1, Enabled: true, Priority: 10, CostTier: "low"},
			{ID: "m2", Harness: "dsh", Roles: []string{"implementer"}, MaxConcurrent: 1, Enabled: false, Priority: 5, CostTier: "low"},
		},
		Roles: []dispatch.RoleConfig{
			{Name: "implementer", ModelIDs: []string{"m1", "m2"}},
		},
		GitHub: dispatch.GitHubConfig{Repo: "owner/repo", AllowedRepos: []string{"owner/repo"}},
	}

	m, err := dispatch.ResolveRoleModel(cfg, "implementer")
	if err != nil {
		t.Fatalf("ResolveRoleModel: %v", err)
	}
	if m.ID != "m1" {
		t.Errorf("ResolveRoleModel = %s, want m1", m.ID)
	}

	// Disable m1, should fallback to m2? No, m2 is disabled too, so should error.
	cfg.Models[0].Enabled = false
	_, err = dispatch.ResolveRoleModel(cfg, "implementer")
	if err == nil {
		t.Fatalf("ResolveRoleModel expected error when all models disabled")
	}
}

func TestRequestReviewRejection(t *testing.T) {
	cfg := dispatch.Config{
		Schema: dispatch.Schema,
		Models: []dispatch.Model{
			{ID: "worker", Harness: "dsh", Roles: []string{"implementer"}, MaxConcurrent: 1, Enabled: true, Priority: 10, CostTier: "low"},
		},
		Roles: []dispatch.RoleConfig{
			{Name: "implementer", ModelIDs: []string{"worker"}},
		},
		GitHub: dispatch.GitHubConfig{
			Repo:         "owner/repo",
			AllowedRepos: []string{"owner/repo"},
			ReadyState:   "ready",
			WorkingState: "working",
			ReviewState:  "review",
			BlockedState: "blocked",
		},
		Harness: dispatch.HarnessConfig{
			DefaultHarness: "dsh",
			DSH:            dispatch.DSHConfig{Profile: "headless", CLI: "dsh", DefaultDryRun: true, TaskTimeout: "5m"},
		},
		Lease: dispatch.LeaseConfig{DefaultTTL: "10m", DBPath: t.TempDir() + "/lease.db"},
	}

	store, err := dispatch.NewLeaseStore(cfg.Lease.DBPath)
	if err != nil {
		t.Fatalf("NewLeaseStore: %v", err)
	}
	defer store.Close()

	gh := dispatch.NewGitHubAdapter(cfg.GitHub.Repo, "gh", true)
	gh.ForceRequestReviewError = errors.New("simulated review rejection")
	harness := dispatch.NewDSHAdapter(cfg.Harness.DSH.Profile, cfg.Harness.DSH.CLI, cfg.Harness.DSH.DefaultDryRun, 5*time.Minute)
	d := dispatch.NewDispatcher(cfg, store, gh, harness)

	ctx := context.Background()
	res, err := d.ClaimReadyIssue(ctx, "implementer")
	if err != nil {
		t.Fatalf("ClaimReadyIssue: %v", err)
	}

	prNumber, err := d.RequestPRReview(ctx, res.Claim, "title", "body", "head", "main", "reviewer")
	if err == nil {
		t.Fatalf("RequestPRReview expected error for review rejection")
	}
	if prNumber != -1 {
		t.Errorf("RequestPRReview prNumber = %d, want -1 on failure", prNumber)
	}
}

// The `model` command must report the harness that claim/run would actually use.
//
// The flag is declared and documented as an override, and buildHarness applies it
// for claim/run; printing only the model's own harness made it silently
// ineffective for the one command an operator uses to learn which harness will
// execute the task. Both cases are pinned so a regression fails here rather than
// surprising an operator later.
func TestModelReportsTheHarnessOverride(t *testing.T) {
	model := &dispatch.Model{ID: "worker", Harness: "dsh", Priority: 10}
	cfg := dispatch.Config{
		Schema:  dispatch.Schema,
		Models:  []dispatch.Model{*model},
		Harness: dispatch.HarnessConfig{DefaultHarness: "dsh"},
	}

	// With the override, the report names the override.
	got := modelReport("implementer", model, cfg, "step-code")
	if got["harness"] != "step-code" {
		t.Fatalf("harness = %v, want step-code (the override)", got["harness"])
	}
	// The model's own harness stays visible so the two cannot be confused.
	if got["modelHarness"] != "dsh" {
		t.Fatalf("modelHarness = %v, want dsh", got["modelHarness"])
	}
	if got["model"] != "worker" {
		t.Fatalf("model = %v, want worker", got["model"])
	}

	// Without an override, the config default is reported.
	plain := modelReport("implementer", model, cfg, "")
	if plain["harness"] != "dsh" {
		t.Fatalf("harness = %v, want the config default dsh", plain["harness"])
	}
}

// harnessForRun must normalise exactly as buildHarness does, so the report and
// the runner can never disagree (review P2 on the first harness fix): the
// "step" alias reports as "step-code", and an empty override with an empty
// default falls back to "dsh", not to the model's own harness.
func TestHarnessForRunNormalisesLikeBuildHarness(t *testing.T) {
	model := &dispatch.Model{ID: "worker", Harness: "dsh", Priority: 10}
	cfg := dispatch.Config{
		Schema:  dispatch.Schema,
		Models:  []dispatch.Model{*model},
		Harness: dispatch.HarnessConfig{DefaultHarness: ""},
	}

	// An accepted alias resolves to the canonical adapter name: the Step Code
	// adapter reports itself as "step-code" (step.go), so model and run must
	// agree. Unknown values stay verbatim for the runner to reject.
	if got := harnessForRun(cfg, "step"); got != "step-code" {
		t.Fatalf("harnessForRun(step) = %q, want the canonical step-code", got)
	}
	if got := harnessForRun(cfg, "mystery"); got != "mystery" {
		t.Fatalf("harnessForRun(mystery) = %q, want the raw value back", got)
	}
	// Explicit overrides are deliberately case-sensitive and unpadded: a value
	// the runner would reject must reach that rejection, not be normalised
	// away by the report (review P2 on the alias resolution).
	if got := harnessForRun(cfg, " STEP "); got != " STEP " {
		t.Fatalf("harnessForRun(' STEP ') = %q, want verbatim (the runner rejects it)", got)
	}
	if got := harnessForRun(cfg, "Step"); got != "Step" {
		t.Fatalf("harnessForRun(Step) = %q, want verbatim (case-sensitive contract)", got)
	}
	// An empty override falls back to the configured default, then to DSH --
	// never to the model's own harness.
	if got := harnessForRun(cfg, ""); got != "dsh" {
		t.Fatalf("harnessForRun(empty) = %q, want dsh (buildHarness's fallback)", got)
	}
	withDefault := dispatch.Config{
		Schema:  dispatch.Schema,
		Models:  []dispatch.Model{*model},
		Harness: dispatch.HarnessConfig{DefaultHarness: "step-code"},
	}
	if got := harnessForRun(withDefault, ""); got != "step-code" {
		t.Fatalf("harnessForRun(default step-code) = %q, want step-code", got)
	}
}
