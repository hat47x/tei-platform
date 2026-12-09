package main

import (
	"encoding/json"
	"testing"
)

func reconcileFixture(t *testing.T, plan Plan, format, path, target string) ReconcileReport {
	t.Helper()
	raw := exampleFile(t, path)
	importer, err := FindImporter(format)
	if err != nil {
		t.Fatal(err)
	}
	observation, err := importer.Read(raw)
	if err != nil {
		t.Fatalf("import %s: %v", path, err)
	}
	observation.Source = SourcePin{Path: path, SHA256: digestBytes(raw)}
	report, err := Reconcile(plan, observation, target)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	return report
}

// The expected rows are written by hand from the example sheet and the legacy
// template: one row per placement, matching by category only.
func TestReconcileCandidateRowsAgainstLegacyCloudFormation(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	report := reconcileFixture(t, plan, "cloudformation", "existing/cloudformation/legacy.template.json", "aws")
	if report.Schema != reconcileSchema || report.Target != "aws" || report.PlanFingerprint == "" {
		t.Fatalf("report identity: %#v", report)
	}
	if len(report.Rows) != 4 {
		t.Fatalf("report has %d rows, want 4: %#v", len(report.Rows), report.Rows)
	}
	byPlacement := map[string]ReconcileRow{}
	for _, row := range report.Rows {
		byPlacement[row.Placement] = row
	}
	for placement, wantCategory := range map[string]string{
		"order_entry.attachments": "object",
		"order_entry.batch":       "compute",
		"order_entry.sales":       "relational",
		"order_entry.web":         "compute",
	} {
		row, ok := byPlacement[placement]
		if !ok {
			t.Fatalf("no row for %q", placement)
		}
		if row.Category != wantCategory {
			t.Fatalf("%s category = %q, want %q", placement, row.Category, wantCategory)
		}
		if row.State != ReconcileCandidate {
			t.Fatalf("%s state = %q, want candidate", placement, row.State)
		}
		if len(row.Candidates) == 0 {
			t.Fatalf("%s has no candidate", placement)
		}
	}
	if got := byPlacement["order_entry.attachments"].Candidates; len(got) != 1 || got[0] != "LegacyBucket" {
		t.Fatalf("attachments candidates = %v, want LegacyBucket", got)
	}
	if got := byPlacement["order_entry.sales"].Candidates; len(got) != 1 || got[0] != "LegacyDb" {
		t.Fatalf("sales candidates = %v, want LegacyDb", got)
	}
	// The cache asset and the two unmapped resources are listed, not dropped.
	wantUnmapped := []string{"LegacyCache", "LegacyFunction", "LegacyQueue"}
	if len(report.UnmappedAssets) != len(wantUnmapped) {
		t.Fatalf("unmapped assets = %v, want %v", report.UnmappedAssets, wantUnmapped)
	}
	for i, want := range wantUnmapped {
		if report.UnmappedAssets[i] != want {
			t.Fatalf("unmapped assets = %v, want %v", report.UnmappedAssets, wantUnmapped)
		}
	}
	if len(report.NotCompared) != 5 {
		t.Fatalf("the report does not repeat what it cannot compare: %#v", report.NotCompared)
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatal("the report carries no authority limit")
	}
}

// A Terraform state observation is compared with the same plan the
// CloudFormation observation was compared with: matching stays by category, and
// the data source is not a candidate.
func TestReconcileCandidateRowsAgainstTerraformState(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	report := reconcileFixture(t, plan, "terraform-state", "existing/terraform/state.json", "aws")
	if len(report.Rows) != 4 {
		t.Fatalf("report has %d rows, want 4", len(report.Rows))
	}
	byPlacement := map[string]ReconcileRow{}
	for _, row := range report.Rows {
		byPlacement[row.Placement] = row
	}
	if got := byPlacement["order_entry.attachments"].Candidates; len(got) != 1 || got[0] != "aws_s3_bucket.legacy_assets" {
		t.Fatalf("attachments candidates = %v", got)
	}
	if got := byPlacement["order_entry.sales"].Candidates; len(got) != 1 || got[0] != "aws_db_instance.legacy_db" {
		t.Fatalf("sales candidates = %v", got)
	}
	if got := byPlacement["order_entry.web"].Candidates; len(got) != 1 || got[0] != "module.legacy_app.aws_ecs_service.legacy_web" {
		t.Fatalf("web candidates = %v", got)
	}
	if len(report.UnmappedAssets) != 1 || report.UnmappedAssets[0] != "aws_lambda_function.legacy_batch" {
		t.Fatalf("unmapped assets = %v, want the unmapped lambda only", report.UnmappedAssets)
	}
}

func TestReconcileReportsAbsentWhenTheObservationHasNoCategory(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	var observation Observation
	observation.Schema = ObservationSchema
	observation.Format = "cloudformation"
	observation.Assets = []Asset{
		{ID: "Bucket", Type: "AWS::S3::Bucket", Category: "object", Origin: "AWS::S3::Bucket"},
		{ID: "Queue", Type: "AWS::SQS::Queue", Category: "", Origin: "AWS::SQS::Queue"},
	}
	observation.Unresolved = []Unresolved{
		{Code: "IMPORT_RESOURCE_TYPE_NOT_MAPPED", Subject: "Queue", Reason: "resource type AWS::SQS::Queue is not mapped"},
	}
	observation.AuthorityLimits = AuthorityLimits
	report, err := Reconcile(plan, observation, "aws")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range report.Rows {
		switch row.Category {
		case "object":
			if row.State != ReconcileCandidate {
				t.Fatalf("object row = %#v", row)
			}
		case "compute", "relational":
			if row.State != ReconcileAbsent {
				t.Fatalf("%s row = %#v, want absent", row.Category, row)
			}
		}
	}
	if len(report.UnmappedAssets) != 1 || report.UnmappedAssets[0] != "Queue" {
		t.Fatalf("unmapped assets = %v, want Queue", report.UnmappedAssets)
	}
}

func TestReconcileRefusesUnknownTargetAndService(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	var observation Observation
	observation.Schema = ObservationSchema
	if _, err := Reconcile(plan, observation, "azure"); err == nil {
		t.Fatal("an unknown target was reconciled")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "TARGET_NOT_IN_PLAN" {
		t.Fatalf("refusal = %#v", err)
	}
	// A placement whose service has no category table entry is refused rather
	// than compared to a guessed category.
	busy := plan
	busy.Targets = append([]TargetVerdict{}, plan.Targets...)
	for i := range busy.Targets {
		busy.Targets[i].Placements = append([]Placement{}, busy.Targets[i].Placements...)
		if len(busy.Targets[i].Placements) > 0 {
			busy.Targets[i].Placements[0].Service = "unknown-service"
		}
	}
	_, err := Reconcile(busy, observation, "aws")
	refusal, ok := err.(*Refusal)
	if !ok || refusal.Code != "RECONCILE_CATEGORY_NOT_DECLARED" {
		t.Fatalf("refusal = %#v", err)
	}
}

// A protocol host can compose, import and reconcile without a file in between.
func TestServeReconcileUsesOneRequest(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	planRaw, err := canonicalJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	legacy := exampleFile(t, "existing", "cloudformation", "legacy.template.json")
	observation, err := importCloudFormation(legacy)
	if err != nil {
		t.Fatal(err)
	}
	observationRaw, err := canonicalJSON(observation)
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]any{
		"op": "reconcile", "plan": json.RawMessage(planRaw),
		"observation": json.RawMessage(observationRaw), "target": "aws",
	})
	if err != nil {
		t.Fatal(err)
	}
	response := handleServeLine(request)
	if !response.OK {
		t.Fatalf("reconcile was refused: %#v", response.Error)
	}
	report, ok := response.Result.(ReconcileReport)
	if !ok {
		t.Fatalf("reconcile result is %T", response.Result)
	}
	if len(report.Rows) != 4 {
		t.Fatalf("protocol report has %d rows, want 4", len(report.Rows))
	}
}
