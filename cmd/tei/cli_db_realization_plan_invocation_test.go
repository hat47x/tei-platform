package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestDBRealizationPlanCommandRendersTheCallableInvocation checks the second
// slice through the same CLI entry: a Workspace that declares the Contract
// signature and a PostgreSQL database function is planned and its invocation is
// rendered. The rendered text is expected from the rendering rule (quoted
// identifiers, named arguments, placeholders) and from the declaration order,
// not from the command's output.
func TestDBRealizationPlanCommandRendersTheCallableInvocation(t *testing.T) {
	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), `database master_data {
    kind relational
    ownership external-observed
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "customer.tei"), `contract master_data.customer v1.0 {
    query find_by_id {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id.tei"), `contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    function postgres "customer_api.find_customer"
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
		Plans []struct {
			Status     string `json:"status"`
			Candidates []struct {
				Form       string `json:"form"`
				Status     string `json:"status"`
				Invocation *struct {
					SchemaVersion string   `json:"schemaVersion"`
					Effect        string   `json:"effect"`
					Provider      string   `json:"provider"`
					Object        string   `json:"object"`
					ArgumentOrder []string `json:"argumentOrder"`
					CallText      string   `json:"callText"`
					Limits        []string `json:"limits"`
					Reasons       []string `json:"reasons"`
				} `json:"invocation"`
			} `json:"candidates"`
		} `json:"plans"`
		AuthorityLimits []string `json:"authorityLimits"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the projection is not valid JSON: %v", err)
	}
	if len(surface.Plans) != 1 || len(surface.Plans[0].Candidates) != 1 {
		t.Fatalf("expected one plan with one callable candidate: %#v", surface.Plans)
	}
	plan := surface.Plans[0]
	if plan.Status != "declared-only" {
		t.Fatalf("a declared-only callable must not be selected, got %s", plan.Status)
	}
	candidate := plan.Candidates[0]
	if candidate.Form != "database-function" || candidate.Status != "declared-not-executable" {
		t.Fatalf("the callable candidate changed: %#v", candidate)
	}
	invocation := candidate.Invocation
	if invocation == nil {
		t.Fatalf("the callable candidate carries no invocation rendering")
	}
	if invocation.SchemaVersion != "tei.dbcallexpr/v0" || invocation.Effect != "read-only-rendering" {
		t.Fatalf("the invocation envelope changed: %#v", invocation)
	}
	wantCallText := `SELECT * FROM "customer_api"."find_customer"("customer_id" => :customer_id)`
	if invocation.CallText != wantCallText {
		t.Fatalf("rendered call text changed:\n got: %s\nwant: %s", invocation.CallText, wantCallText)
	}
	if invocation.Object != "customer_api.find_customer" || len(invocation.ArgumentOrder) != 1 || invocation.ArgumentOrder[0] != "customer_id" {
		t.Fatalf("object or argument order changed: %#v", invocation)
	}
	if len(invocation.Limits) == 0 {
		t.Fatalf("the rendering states no limits")
	}
	var renderingIsNotExecution bool
	for _, limit := range surface.AuthorityLimits {
		if limit == "rendering-the-call-text-is-not-executing-it" {
			renderingIsNotExecution = true
		}
	}
	if !renderingIsNotExecution {
		t.Fatalf("the plan does not state that rendering is not execution: %#v", surface.AuthorityLimits)
	}
}
