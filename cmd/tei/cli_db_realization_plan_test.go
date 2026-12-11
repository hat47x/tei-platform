package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestDBRealizationPlanCommandWritesTheReadOnlySurface checks the CLI entry
// end to end: a Workspace with one callable realization and no Contract
// signature is loaded, planned, and written to -out. The plan must name the
// missing contract rather than silently dropping the candidate.
func TestDBRealizationPlanCommandWritesTheReadOnlySurface(t *testing.T) {
	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), `database master_data {
    kind relational
    ownership external-observed
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id.tei"), `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer"
    input id -> customer_id
    result {
        column CUSTOMER_ID -> customer.customer.customer_id
    }
}
`)

	outPath := filepath.Join(root, "plan.json")
	if err := runDBRealizationPlanCommand(root, "", "", "", nil, outPath); err != nil {
		t.Fatalf("db-realization-plan failed: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the projection file was not written: %v", err)
	}
	var surface struct {
		SchemaVersion string `json:"schemaVersion"`
		Effect        string `json:"effect"`
		Plans         []struct {
			Status     string `json:"status"`
			Reasons    []string
			Selected   any `json:"selected"`
			Candidates []struct {
				Form    string `json:"form"`
				Status  string `json:"status"`
				Reasons []string
			} `json:"candidates"`
		} `json:"plans"`
		Declarations struct {
			SQLRealizations      int `json:"sqlRealizations"`
			CallableRealizations int `json:"callableRealizations"`
		} `json:"declarations"`
		AuthorityLimits []string `json:"authorityLimits"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the projection is not valid JSON: %v", err)
	}
	if surface.SchemaVersion != "tei.operations.db-realization-plan/v0" || surface.Effect != "read-only" {
		t.Fatalf("the projection header changed: %#v", surface)
	}
	if surface.Declarations.CallableRealizations != 1 || surface.Declarations.SQLRealizations != 0 {
		t.Fatalf("declaration counts changed: %#v", surface.Declarations)
	}
	if len(surface.Plans) != 1 {
		t.Fatalf("expected one plan, got %d: %#v", len(surface.Plans), surface.Plans)
	}
	plan := surface.Plans[0]
	if plan.Selected != nil {
		t.Fatalf("a plan without a Contract signature selected a realization: %#v", plan.Selected)
	}
	if plan.Status != "contract-not-found" {
		t.Fatalf("a plan without a Contract signature must say contract-not-found, got %s", plan.Status)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].Form != "stored-procedure" {
		t.Fatalf("the declared callable is not reported: %#v", plan.Candidates)
	}
	if len(plan.Candidates[0].Reasons) == 0 {
		t.Fatalf("the rejected callable carries no reason: %#v", plan.Candidates[0])
	}
	if len(surface.AuthorityLimits) == 0 {
		t.Fatalf("the projection states no authority limits")
	}
}

func TestDBRealizationPlanCommandRequiresAWorkspace(t *testing.T) {
	if err := runDBRealizationPlanCommand("", "", "", "", nil, ""); err == nil {
		t.Fatalf("db-realization-plan accepted a missing -workspace")
	}
}

func writeDBRealizationFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("could not create the fixture directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("could not write %s: %v", path, err)
	}
}
