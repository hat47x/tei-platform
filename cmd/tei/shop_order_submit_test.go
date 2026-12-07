package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// The public shop's order submission is the first write the shop example
// declares. The reference run answers what the declarations imply: the plan is
// ready, the effect is a create of the order, and the run commits the reference
// executor without claiming any persistence.
//
// The expectations are read off the declarations (the capability's outcomes and
// effect, the validations the application uses), not off the CLI output.
//
// The real database write is a separate later step through the effect-commit
// boundary; this test does not claim it.
func TestShopOrderSubmissionReferenceRun(t *testing.T) {
	workspace := filepath.Join("..", "..", "examples", "shop-catalog")

	// The Workspace must validate at the revision the run uses.
	if validated := validateShopWorkspace(t, workspace); validated.code != 0 {
		t.Fatalf("the shop Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// The command plan names the capability, its outcomes and its effect, and
	// says what is missing before the run.
	plan := shopView(t, workspace,
		"-pattern", "shop_catalog.submit_order",
		"-command", "shop.order.submit",
		"-format", "json")
	if plan.code != 0 {
		t.Fatalf("the command plan failed: code=%d stdout=%s stderr=%s", plan.code, plan.stdout, plan.stderr)
	}
	var planReport struct {
		OK     bool `json:"ok"`
		Result struct {
			Capability string `json:"capability"`
			Inputs     []struct {
				Name     string `json:"name"`
				Provided bool   `json:"provided"`
			} `json:"inputs"`
			Outcomes []struct {
				Name string `json:"name"`
			} `json:"outcomes"`
			Effect struct {
				Kind string `json:"kind"`
				Data string `json:"data"`
			} `json:"effect"`
			Ready bool `json:"ready"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(plan.stdout), &planReport); err != nil {
		t.Fatalf("invalid plan JSON: %v (%s)", err, plan.stdout)
	}
	if !planReport.OK {
		t.Fatalf("the plan did not succeed: %s", plan.stdout)
	}
	if planReport.Result.Capability != "shop.order.submit" {
		t.Fatalf("capability=%q", planReport.Result.Capability)
	}
	if planReport.Result.Effect.Kind != "create" || planReport.Result.Effect.Data != "shop.order" {
		t.Fatalf("effect=%+v, want create of shop.order", planReport.Result.Effect)
	}
	outcomes := map[string]bool{}
	for _, outcome := range planReport.Result.Outcomes {
		outcomes[outcome.Name] = true
	}
	if !outcomes["submitted"] || !outcomes["refused"] {
		t.Fatalf("outcomes=%v, want submitted and refused", outcomes)
	}
	if planReport.Result.Ready {
		t.Fatal("the plan is ready before the input is supplied")
	}

	// Supplying the order input makes the plan ready.
	supplied := shopView(t, workspace,
		"-pattern", "shop_catalog.submit_order",
		"-command", "shop.order.submit",
		"-input", "order=101",
		"-format", "json")
	if supplied.code != 0 {
		t.Fatalf("the supplied plan failed: code=%d stdout=%s stderr=%s", supplied.code, supplied.stdout, supplied.stderr)
	}
	var suppliedReport struct {
		OK     bool `json:"ok"`
		Result struct {
			Ready  bool `json:"ready"`
			Inputs []struct {
				Name     string `json:"name"`
				Provided bool   `json:"provided"`
			} `json:"inputs"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(supplied.stdout), &suppliedReport); err != nil {
		t.Fatalf("invalid supplied plan JSON: %v (%s)", err, supplied.stdout)
	}
	if !suppliedReport.Result.Ready {
		t.Fatalf("the plan is not ready after the input: %s", supplied.stdout)
	}
	for _, input := range suppliedReport.Result.Inputs {
		if input.Name == "order" && !input.Provided {
			t.Fatalf("the order input is not marked provided: %s", supplied.stdout)
		}
	}

	// The reference run commits the reference executor. It reports honestly
	// that nothing was persisted: the real database write is a later step
	// through the effect-commit boundary, and this run must not claim it.
	run := shopView(t, workspace,
		"-pattern", "shop_catalog.submit_order",
		"-command", "shop.order.submit",
		"-input", "order=101",
		"-execute",
		"-format", "json")
	if run.code != 0 {
		t.Fatalf("the reference run failed: code=%d stdout=%s stderr=%s", run.code, run.stdout, run.stderr)
	}
	var runReport struct {
		OK     bool `json:"ok"`
		Result struct {
			Mode              string `json:"mode"`
			Committed         bool   `json:"committed"`
			Persisted         bool   `json:"persisted"`
			Persistence       string `json:"persistence"`
			Durability        string `json:"durability"`
			AuthorizationMode string `json:"authorizationMode"`
			Effect            *struct {
				Kind string `json:"kind"`
				Data string `json:"data"`
			} `json:"effect"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(run.stdout), &runReport); err != nil {
		t.Fatalf("invalid run JSON: %v (%s)", err, run.stdout)
	}
	if !runReport.OK {
		t.Fatalf("the reference run did not succeed: %s", run.stdout)
	}
	r := runReport.Result
	if r.Mode != "reference" {
		t.Fatalf("mode=%q, want reference", r.Mode)
	}
	if !r.Committed {
		t.Fatal("the reference run does not report the executor commit")
	}
	// The run must not claim a database write it did not make.
	if r.Persisted {
		t.Fatal("the reference run claims persistence")
	}
	if r.Persistence != "not-applicable" || r.Durability != "none" {
		t.Fatalf("persistence=%q durability=%q, want not-applicable/none", r.Persistence, r.Durability)
	}
	if r.AuthorizationMode != "reference-allow-all" {
		t.Fatalf("authorizationMode=%q, want reference-allow-all", r.AuthorizationMode)
	}
	if r.Effect == nil || r.Effect.Kind != "create" || r.Effect.Data != "shop.order" {
		t.Fatalf("effect=%+v, want create of shop.order", r.Effect)
	}
}

// shopView runs the product CLI for the shop Workspace from the test's own
// directory, the way the other cmd/tei tests do, and returns its streams.
func shopView(t *testing.T, workspace string, args ...string) cliProcessStreams {
	t.Helper()
	binary := buildCLIForLifecycle(t)
	argv := []string{"view", "-workspace", workspace, "-application", "shop_catalog"}
	argv = append(argv, args...)
	return runCLIProcessWithStreams(t, binary, argv...)
}

// validateShopWorkspace validates the shop Workspace with the built CLI.
func validateShopWorkspace(t *testing.T, workspace string) cliProcessStreams {
	t.Helper()
	binary := buildCLIForLifecycle(t)
	return runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspace)
}
