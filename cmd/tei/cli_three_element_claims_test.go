package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The `claims` subcommand is the CLI face of threeelement.CheckClaims. These
// expectations write the scope documents and the expected verdict by hand.

// writeClaimScope writes one actor's declared scope and returns its path.
func writeClaimScope(t *testing.T, dir, name string, scope threeelement.EditScope) string {
	t.Helper()
	raw, err := json.MarshalIndent(scope, "", "  ")
	if err != nil {
		t.Fatalf("marshal scope: %v", err)
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write scope: %v", err)
	}
	return path
}

// runClaims runs the subcommand and decodes its result.
func runClaims(t *testing.T, args ...string) threeelement.ClaimReport {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(append([]string{"claims"}, args...), &out)
	if err != nil {
		t.Fatalf("claims %v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("claims %v exited %d: %s", args, exit, out.String())
	}
	var envelope struct {
		SchemaVersion string                   `json:"schemaVersion"`
		OK            bool                     `json:"ok"`
		OKScope       string                   `json:"okScope"`
		Result        threeelement.ClaimReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("claims produced invalid JSON: %v", err)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.claims/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if !envelope.OK || envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("ok/okScope = %v/%q", envelope.OK, envelope.OKScope)
	}
	return envelope.Result
}

// Different identities are clear, and the CLI names the actors it read.
func TestClaimsCommandReportsClearScopes(t *testing.T) {
	dir := t.TempDir()
	human := writeClaimScope(t, dir, "human", threeelement.EditScope{
		Actor:  "human-a",
		Role:   "implementer",
		Claims: []threeelement.Claim{{Category: threeelement.DiffCategoryData, ID: "order", Change: threeelement.DiffKindChanged}},
	})
	ai := writeClaimScope(t, dir, "ai", threeelement.EditScope{
		Actor:  "ai-b",
		Claims: []threeelement.Claim{{Category: threeelement.DiffCategoryFunction, ID: "submit", Change: threeelement.DiffKindChanged}},
	})

	report := runClaims(t, "-scope", human, "-scope", ai)
	if report.Status != threeelement.ClaimStatusClear {
		t.Fatalf("status = %q, want clear: %+v", report.Status, report.Conflicts)
	}
	if len(report.Actors) != 2 {
		t.Fatalf("actors = %v, want two", report.Actors)
	}
}

// One identity claimed by two actors is reported with both intents.
func TestClaimsCommandReportsAnOverlap(t *testing.T) {
	dir := t.TempDir()
	human := writeClaimScope(t, dir, "human", threeelement.EditScope{
		Actor:  "human-a",
		Claims: []threeelement.Claim{{Category: threeelement.DiffCategoryData, ID: "order", Change: threeelement.DiffKindRemoved}},
	})
	ai := writeClaimScope(t, dir, "ai", threeelement.EditScope{
		Actor:  "ai-b",
		Claims: []threeelement.Claim{{Category: threeelement.DiffCategoryData, ID: "order", Change: threeelement.DiffKindChanged}},
	})

	report := runClaims(t, "-scope", human, "-scope", ai)
	if report.Status != threeelement.ClaimStatusContended {
		t.Fatalf("status = %q, want contended", report.Status)
	}
	if report.OverlappedIdentities != 1 {
		t.Fatalf("overlappedIdentities = %d, want 1", report.OverlappedIdentities)
	}
	if len(report.Conflicts) != 1 || report.Conflicts[0].Kind != threeelement.ClaimConflictSameIdentity {
		t.Fatalf("conflicts = %+v, want one same-identity conflict", report.Conflicts)
	}
	if len(report.Conflicts[0].Changes) != 2 {
		t.Fatalf("changes = %v, want one per actor", report.Conflicts[0].Changes)
	}
}

// With a merge, an identity left in conflict is reported as not writable.
func TestClaimsCommandReportsUnresolvedIdentities(t *testing.T) {
	dir := t.TempDir()
	merge := threeelement.MergeResult{
		SchemaVersion: "tei.three-element.merge/v0",
		Status:        threeelement.MergeStatusConflicted,
		Conflicts: []threeelement.MergeConflict{{
			Category: threeelement.DiffCategoryData, ID: "order", Kind: threeelement.MergeConflictModifyModify,
		}},
	}
	mergePath := filepath.Join(dir, "merge.json")
	raw, err := json.MarshalIndent(merge, "", "  ")
	if err != nil {
		t.Fatalf("marshal merge: %v", err)
	}
	if err := os.WriteFile(mergePath, raw, 0o644); err != nil {
		t.Fatalf("write merge: %v", err)
	}
	scope := writeClaimScope(t, dir, "human", threeelement.EditScope{
		Actor:  "human-a",
		Claims: []threeelement.Claim{{Category: threeelement.DiffCategoryData, ID: "order", Change: threeelement.DiffKindChanged}},
	})

	report := runClaims(t, "-scope", scope, "-merge", mergePath)
	if report.ConflictedClaims != 1 {
		t.Fatalf("conflictedClaims = %d, want 1: %+v", report.ConflictedClaims, report.Conflicts)
	}
	if report.Status != threeelement.ClaimStatusContended {
		t.Fatalf("status = %q, want contended", report.Status)
	}
}

// Omitting -scope is an argument failure, not a clear report.
func TestClaimsCommandRequiresAScope(t *testing.T) {
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"claims"}, &out)
	if err != nil {
		t.Fatalf("claims: %v", err)
	}
	if exit != 2 {
		t.Fatalf("claims without -scope exited %d, want 2", exit)
	}
	if !bytes.Contains(out.Bytes(), []byte("INVALID_ARGUMENT")) {
		t.Fatalf("claims without -scope did not name INVALID_ARGUMENT: %s", out.String())
	}
}
