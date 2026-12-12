package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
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
	report, err := Reconcile(plan, []Observation{observation}, target)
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
	if len(report.NotCompared) != 6 {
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

// Several saved observations can describe the same environment. The candidate
// IDs are the union, named once, and the report says which files it read while
// refusing to attribute an ID to one file.
func TestReconcileMergesSeveralObservations(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	cloudformationRaw := exampleFile(t, "existing", "cloudformation", "legacy.template.json")
	stateRaw := exampleFile(t, "existing", "terraform", "state.json")
	cloudformation, err := importCloudFormation(cloudformationRaw)
	if err != nil {
		t.Fatal(err)
	}
	cloudformation.Source = SourcePin{Path: "existing/cloudformation/legacy.template.json", SHA256: digestBytes(cloudformationRaw)}
	state, err := importTerraformState(stateRaw)
	if err != nil {
		t.Fatal(err)
	}
	state.Source = SourcePin{Path: "existing/terraform/state.json", SHA256: digestBytes(stateRaw)}
	report, err := Reconcile(plan, []Observation{cloudformation, state}, "aws")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.ObservationSources) != 2 {
		t.Fatalf("report names %d observation sources, want 2: %#v", len(report.ObservationSources), report.ObservationSources)
	}
	wantCandidates := map[string][]string{
		"order_entry.attachments": {"LegacyBucket", "aws_s3_bucket.legacy_assets"},
		"order_entry.sales":       {"LegacyDb", "aws_db_instance.legacy_db"},
		"order_entry.web":         {"LegacyService", "module.legacy_app.aws_ecs_service.legacy_web"},
		"order_entry.batch":       {"LegacyService", "module.legacy_app.aws_ecs_service.legacy_web"},
	}
	for _, row := range report.Rows {
		want := wantCandidates[row.Placement]
		if len(row.Candidates) != len(want) {
			t.Fatalf("%s candidates = %v, want %v", row.Placement, row.Candidates, want)
		}
		for i := range want {
			if row.Candidates[i] != want[i] {
				t.Fatalf("%s candidates = %v, want %v", row.Placement, row.Candidates, want)
			}
		}
	}
	wantUnmapped := []string{"LegacyCache", "LegacyFunction", "LegacyQueue", "aws_lambda_function.legacy_batch"}
	if len(report.UnmappedAssets) != len(wantUnmapped) {
		t.Fatalf("unmapped = %v, want %v", report.UnmappedAssets, wantUnmapped)
	}
	if strings.Contains(strings.Join(report.NotCompared, ","), "candidate-asset-to-observation-provenance") == false {
		t.Fatalf("report does not say provenance is not compared: %v", report.NotCompared)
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
	report, err := Reconcile(plan, []Observation{observation}, "aws")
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

// The CLI accepts the repeatable -observation flag, so a takeover can compare
// one plan with several saved sources in one read-only run.
func TestRunReconcileAcceptsSeveralObservationFlags(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	dir := t.TempDir()
	planPath := filepath.Join(dir, "plan.json")
	rawPlan, err := canonicalJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeText(planPath, string(rawPlan)); err != nil {
		t.Fatal(err)
	}
	cloudformation := exampleFile(t, "existing", "cloudformation", "legacy.template.json")
	state := exampleFile(t, "existing", "terraform", "state.json")
	for name, raw := range map[string][]byte{"cfn": cloudformation, "state": state} {
		observation, err := map[string]func([]byte) (Observation, error){
			"cfn":   importCloudFormation,
			"state": importTerraformState,
		}[name](raw)
		if err != nil {
			t.Fatal(err)
		}
		observation.Source = SourcePin{Path: name, SHA256: digestBytes(raw)}
		encoded, err := canonicalJSON(observation)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeText(filepath.Join(dir, name+".json"), string(encoded)); err != nil {
			t.Fatal(err)
		}
	}
	envelope := runReconcile([]string{
		"-plan", planPath,
		"-observation", filepath.Join(dir, "cfn.json"),
		"-observation", filepath.Join(dir, "state.json"),
		"-target", "aws",
	})
	if !envelope.OK {
		t.Fatalf("reconcile with two observations was refused: %#v", envelope.Error)
	}
	result, ok := envelope.Result.(reconcileResult)
	if !ok {
		t.Fatalf("reconcile result is %T", envelope.Result)
	}
	if len(result.Report.ObservationSources) != 2 {
		t.Fatalf("report sources = %d, want 2", len(result.Report.ObservationSources))
	}
	if len(result.Report.Rows) != 4 {
		t.Fatalf("report rows = %d, want 4", len(result.Report.Rows))
	}
}

func TestReconcileRefusesUnknownTargetAndService(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	var observation Observation
	observation.Schema = ObservationSchema
	if _, err := Reconcile(plan, []Observation{observation}, "azure"); err == nil {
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
	_, err := Reconcile(busy, []Observation{observation}, "aws")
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

// The same category-only comparison works for the GCP plan target: the
// observation's categories are target-independent, so the Terraform state's
// object/relational/compute assets become candidates here too.
func TestReconcileAgainstGCPPlanAndTerraformState(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	report := reconcileFixture(t, plan, "terraform-state", "existing/terraform/state.json", "gcp")
	if report.Target != "gcp" || report.PlanFingerprint == "" || len(report.Rows) != 4 {
		t.Fatalf("report identity: %#v", report)
	}
	byPlacement := map[string]ReconcileRow{}
	for _, row := range report.Rows {
		byPlacement[row.Placement] = row
	}
	want := map[string]string{
		"order_entry.attachments": "aws_s3_bucket.legacy_assets",
		"order_entry.sales":       "aws_db_instance.legacy_db",
		"order_entry.web":         "module.legacy_app.aws_ecs_service.legacy_web",
	}
	for placement, candidate := range want {
		row, ok := byPlacement[placement]
		if !ok || row.State != ReconcileCandidate || len(row.Candidates) != 1 || row.Candidates[0] != candidate {
			t.Fatalf("%s row: %#v, want candidate %s", placement, row, candidate)
		}
	}
	if len(report.UnmappedAssets) != 1 || report.UnmappedAssets[0] != "aws_lambda_function.legacy_batch" {
		t.Fatalf("unmapped assets = %v", report.UnmappedAssets)
	}
}

// The on-prem inventory observation has compute and relational roles and no
// object category: attachments stay absent, batch/web are candidates.
func TestReconcileAgainstOnPremPlanAndInventory(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	report := reconcileFixture(t, plan, "onprem-inventory", "existing/onprem/inventory.yaml", "onprem")
	if report.Target != "onprem" || len(report.Rows) != 4 {
		t.Fatalf("report identity: %#v", report)
	}
	byPlacement := map[string]ReconcileRow{}
	for _, row := range report.Rows {
		byPlacement[row.Placement] = row
	}
	if row := byPlacement["order_entry.attachments"]; row.State != ReconcileAbsent {
		t.Fatalf("attachments row: %#v, want absent", row)
	}
	for _, placement := range []string{"order_entry.batch", "order_entry.web"} {
		if row := byPlacement[placement]; row.State != ReconcileCandidate || len(row.Candidates) != 1 || row.Candidates[0] != "legacy-web-1" {
			t.Fatalf("%s row: %#v, want candidate legacy-web-1", placement, row)
		}
	}
	if row := byPlacement["order_entry.sales"]; row.State != ReconcileCandidate || len(row.Candidates) != 1 || row.Candidates[0] != "legacy-db-1" {
		t.Fatalf("sales row: %#v, want candidate legacy-db-1", row)
	}
	if len(report.UnmappedAssets) != 1 || report.UnmappedAssets[0] != "legacy-appliance-1" {
		t.Fatalf("unmapped assets = %v", report.UnmappedAssets)
	}
}

func TestReconcilePreservesSameLocalIDInDifferentCategories(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	read := func(path, source string) Observation {
		t.Helper()
		raw := []byte(source)
		observation, err := importCloudFormation(raw)
		if err != nil {
			t.Fatal(err)
		}
		observation.Source = SourcePin{Path: path, SHA256: digestBytes(raw)}
		return observation
	}
	first := read("a", `{"Resources":{"Shared":{"Type":"AWS::S3::Bucket"}}}`)
	second := read("b", `{"Resources":{"Shared":{"Type":"AWS::RDS::DBInstance"}}}`)
	if first.Source.SHA256 == second.Source.SHA256 {
		t.Fatal("expected distinct source pins")
	}
	var previous string
	for _, observations := range [][]Observation{{first, second}, {second, first}} {
		report, err := Reconcile(plan, observations, "aws")
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, row := range report.Rows {
			if row.Category == "object" || row.Category == "relational" {
				if row.State != ReconcileCandidate || len(row.Candidates) != 1 || row.Candidates[0] != "Shared" {
					t.Fatalf("category candidate lost: %#v", row)
				}
				seen[row.Category] = true
			}
		}
		if !seen["object"] || !seen["relational"] {
			t.Fatal("expected both categories")
		}
		raw, err := canonicalJSON(report)
		if err != nil {
			t.Fatal(err)
		}
		if previous != "" && previous != string(raw) {
			t.Fatal("reversing observations changed the report")
		}
		previous = string(raw)
	}
}
