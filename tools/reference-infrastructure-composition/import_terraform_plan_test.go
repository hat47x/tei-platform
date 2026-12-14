package main

import (
	"reflect"
	"strings"
	"testing"
)

// The expected assets are the planned managed resources; the planned actions are
// named but never become assets, because an intent has not happened.
func TestImportTerraformPlanReadsPlannedValuesAndActions(t *testing.T) {
	raw := exampleFile(t, "existing", "terraform", "plan.json")
	observation, err := importTerraformPlan(raw)
	if err != nil {
		t.Fatalf("import the Terraform plan: %v", err)
	}
	if observation.Schema != ObservationSchema || observation.Format != "terraform-plan" {
		t.Fatalf("observation identity: %#v", observation)
	}
	if len(observation.Assets) != 3 {
		t.Fatalf("plan was read as %d assets, want 3: %#v", len(observation.Assets), observation.Assets)
	}
	categories := map[string]string{}
	for _, asset := range observation.Assets {
		categories[asset.ID] = asset.Category
	}
	for id, category := range map[string]string{
		"aws_s3_bucket.legacy_assets":                  "object",
		"aws_db_instance.legacy_db":                    "relational",
		"module.legacy_app.aws_ecs_service.legacy_web": "compute",
	} {
		if categories[id] != category {
			t.Fatalf("%s category = %q, want %q", id, categories[id], category)
		}
	}
	codes := map[string]int{}
	for _, unresolved := range observation.Unresolved {
		codes[unresolved.Code]++
	}
	for code, want := range map[string]int{
		"IMPORT_STATE_DATA_SOURCE_NOT_ASSET":  1,
		"IMPORT_PLAN_ACTION_NOT_COMPARED":     2,
		"IMPORT_PLAN_NO_CHANGE":               1,
		"IMPORT_PLAN_ATTRIBUTES_NOT_COMPARED": 1,
	} {
		if codes[code] != want {
			t.Fatalf("unresolved %s = %d, want %d: %#v", code, codes[code], want, observation.Unresolved)
		}
	}
	for _, unresolved := range observation.Unresolved {
		if unresolved.Code == "IMPORT_PLAN_ACTION_NOT_COMPARED" {
			if !strings.Contains(unresolved.Reason, "planned action") {
				t.Fatalf("action reason does not name the action: %#v", unresolved)
			}
		}
	}
}

func TestImportTerraformPlanRefusalsAndDeterminism(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"planned_values":`),
		[]byte(`{"format_version":"1.0","planned_values":{}}`),
	} {
		if _, err := importTerraformPlan(raw); err == nil {
			t.Fatalf("an unreadable plan was accepted: %s", raw)
		} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "IMPORT_PLAN_UNREADABLE" {
			t.Fatalf("refusal = %#v", err)
		}
	}
	raw := exampleFile(t, "existing", "terraform", "plan.json")
	first, err := importTerraformPlan(raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := importTerraformPlan(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("two imports of the same plan differ")
	}
}

func TestReconcileAgainstTerraformPlan(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	report := reconcileFixture(t, plan, "terraform-plan", "existing/terraform/plan.json", "aws")
	if len(report.Rows) != 4 {
		t.Fatalf("report has %d rows, want 4", len(report.Rows))
	}
	for _, row := range report.Rows {
		if row.State != ReconcileCandidate {
			t.Fatalf("%s row = %#v, want candidate", row.Placement, row)
		}
	}
}
