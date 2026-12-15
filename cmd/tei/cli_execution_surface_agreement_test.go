package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// agreementWorkspace declares one capability with a declared effect and a
// remote binding, a run-plan naming it, and the persistence a derived
// operation needs. Both the operation contract and the plan answer are
// projections of these same declarations, so they must agree about the class,
// the effect mode and the binding entry.
func agreementWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	databaseDir := filepath.Join(root, "databases", "sales_core")
	for _, dir := range []string{
		filepath.Join(root, "semantic", "sales"),
		databaseDir,
		filepath.Join(databaseDir, "persistence"),
		filepath.Join(databaseDir, "contracts"),
		filepath.Join(root, "applications", "app", "patterns"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(root, "tei.workspace.yaml"): "workspace: execution_agreement\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n  - applications\n",
		filepath.Join(root, "semantic", "sales", "customer.tei"): `namespace sales

data Customer {
    attribute customer_id type std.identifier
    attribute name type std.text

    candidate-key identity {
        field sales.customer.customer_id
    }
}

capability sales.customer.register {
    input customer sales.customer
    outcome created sales.customer
    outcome duplicate sales.customer
    effect create sales.customer
}

run-plan customer_plan {
    operation sales.customer.register
    key sales.customer.customer_id
    resume checkpoint
    output sales.customer
    autonomy attended
}
`,
		filepath.Join(databaseDir, "database.tei"): `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`,
		filepath.Join(databaseDir, "contracts", "customer.tei"): `contract sales_core.customer v1.0 {
    read sales.customer
    write sales.customer.name
}
`,
		filepath.Join(databaseDir, "persistence", "customer.tei"): `persist sales_core.customer {
    database sales_core
    semantic sales.customer
    table public.customers

    column sales.customer.customer_id -> customer_id storage varchar required
    column sales.customer.name -> name storage text required
}
`,
		filepath.Join(root, "applications", "app", "application.tei"): `application app {
    uses semantic sales

    database sales {
        target sales_core
        access read-write
        requires {
            contract sales_core.customer ^1
        }
    }
}
`,
		filepath.Join(root, "applications", "app", "patterns", "register.tei"): `pattern app.customer_register command {
    capability sales.customer.register
    interaction {
        command sales.customer.register {
            input customer sales.customer.customer_id
            bind http-api {
                route "/customers"
                method post
                body json
            }
        }
    }
}
`,
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// executionFace is the part of the operation contract this test compares.
type executionFace struct {
	Class  string `json:"class"`
	Effect struct {
		Mode string `json:"mode"`
	} `json:"effect"`
	Delegation struct {
		Mode   string `json:"mode"`
		Entry  string `json:"entry"`
		Route  string `json:"route"`
		Method string `json:"method"`
	} `json:"delegation"`
	Retry struct {
		Policy   string `json:"policy"`
		Attempts string `json:"attempts"`
	} `json:"retry"`
}

// TestTheContractAndThePlanAnswerTheSameExecutionFacts fixes that the two
// read projections of one declaration cannot disagree: the operation contract's
// execution face and the run-plan's delegation material are derived from the
// same declarations by the same functions, so the class, the effect mode, the
// binding entry and the retry split must be identical.
//
// The comparison runs both shipped command paths, not only package helpers, so
// a divergence introduced in either command is caught.
func TestTheContractAndThePlanAnswerTheSameExecutionFacts(t *testing.T) {
	root := agreementWorkspace(t)
	const application = "app"
	const operation = "app.create.sales.customer"

	contractPath := filepath.Join(t.TempDir(), "contract.json")
	if err := runOperationContractCommand(root, application, operation, contractPath); err != nil {
		t.Fatalf("tei operation-contract: %v", err)
	}
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Execution *executionFace `json:"execution"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("contract is not JSON: %v", err)
	}
	if contract.Execution == nil {
		t.Fatal("the operation contract carries no execution face")
	}

	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:   root,
		Plan:        "customer_plan",
		Inputs:      []string{"customer_id=C1"},
		Application: application,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	steps := delegationOf(t, envelope)
	if len(steps) != 1 {
		t.Fatalf("delegation=%+v, want one step", steps)
	}
	step := steps[0]

	// The same declarations, so the same answers.
	if step["class"] != contract.Execution.Class {
		t.Fatalf("class: plan answer %q, contract %q; two projections of one declaration disagree",
			step["class"], contract.Execution.Class)
	}
	if step["entry"] != contract.Execution.Delegation.Entry {
		t.Fatalf("binding entry: plan answer %q, contract %q",
			step["entry"], contract.Execution.Delegation.Entry)
	}
	if contract.Execution.Effect.Mode != "declared" {
		t.Fatalf("effect mode=%q, want declared", contract.Execution.Effect.Mode)
	}
	// A declared data effect is exactly why this work may not be delegated to
	// an environment that answers only an admission.
	if step["eligible"] != false {
		t.Fatalf("a step with a declared effect was reported delegable: %+v", step)
	}
	// The remote binding means a resume is looked up in the external
	// vocabulary, and the contract names the same binding it came from.
	if contract.Execution.Delegation.Mode != "declared" {
		t.Fatalf("delegation mode=%q, want declared", contract.Execution.Delegation.Mode)
	}
	lookup, ok := step["lookup"].(map[string]any)
	if !ok {
		t.Fatalf("a delegated step carries no lookup contract: %+v", step)
	}
	if lookup["kind"] != "external-call-lookup" {
		t.Fatalf("lookup=%+v", lookup)
	}
	// The retry split is the same in both projections.
	if contract.Execution.Retry.Policy != "boundary-classified" || contract.Execution.Retry.Attempts != "not-declared" {
		t.Fatalf("retry=%+v, want the owner split", contract.Execution.Retry)
	}

}
