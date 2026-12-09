package main

import (
	"os"
	"path/filepath"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("testdata", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return raw
}

func composeFixture(t *testing.T, name string) Plan {
	t.Helper()
	raw := readFixture(t, name)
	plan, err := Compose(raw, SourcePin{Path: name, SHA256: digestBytes(raw)})
	if err != nil {
		t.Fatalf("compose %s: %v", name, err)
	}
	return plan
}

func targetVerdict(t *testing.T, plan Plan, target string) TargetVerdict {
	t.Helper()
	for _, tv := range plan.Targets {
		if tv.Target == target {
			return tv
		}
	}
	t.Fatalf("plan has no verdict for target %q", target)
	return TargetVerdict{}
}

func qualityVerdict(t *testing.T, tv TargetVerdict, id string) QualityVerdict {
	t.Helper()
	for _, q := range tv.Qualities {
		if q.ID == id {
			return q
		}
	}
	t.Fatalf("target %s has no requirement verdict %q", tv.Target, id)
	return QualityVerdict{}
}

func placementVerdict(t *testing.T, tv TargetVerdict, id string) Placement {
	t.Helper()
	for _, p := range tv.Placements {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("target %s has no placement %q", tv.Target, id)
	return Placement{}
}

// The expected values below are written by hand from the sheets, not read out
// of the implementation: the service names are the profile table's entries and
// the verdicts are derived from the statements in the sheet.
func TestComposeOrderEntrySheet(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	if plan.Schema != PlanSchema || plan.ID != "order_entry" {
		t.Fatalf("plan identity: %#v", plan)
	}
	if len(plan.Targets) != 3 {
		t.Fatalf("plan evaluates %d targets, want the 3 required ones", len(plan.Targets))
	}
	if plan.Source.SHA256 == "" || len(plan.Source.SHA256) != len("sha256:")+64 {
		t.Fatalf("source pin is not a sha256: %#v", plan.Source)
	}

	aws := targetVerdict(t, plan, "aws")
	if aws.Verdict != VerdictSatisfied {
		t.Fatalf("aws verdict = %s, want satisfied: %#v", aws.Verdict, aws.Qualities)
	}
	if q := qualityVerdict(t, aws, "availability"); q.Verdict != VerdictSatisfied || q.Mechanism != "multi-availability-zone" || q.Measured {
		t.Fatalf("aws availability verdict: %#v", q)
	}
	if q := qualityVerdict(t, aws, "throughput"); q.Verdict != VerdictSatisfied || q.Basis != "profile-declared-assumption" {
		t.Fatalf("aws throughput verdict: %#v", q)
	}
	if p := placementVerdict(t, aws, "order_entry.web"); p.Service != "ecs-fargate-service" || p.Instances != 2 {
		t.Fatalf("aws service placement: %#v", p)
	}
	if p := placementVerdict(t, aws, "order_entry.sales"); p.Service != "rds-postgres" {
		t.Fatalf("aws relational placement: %#v", p)
	}
	if p := placementVerdict(t, aws, "order_entry.attachments"); p.Service != "s3-bucket" {
		t.Fatalf("aws object placement: %#v", p)
	}

	gcp := targetVerdict(t, plan, "gcp")
	if gcp.Verdict != VerdictSatisfied {
		t.Fatalf("gcp verdict = %s, want satisfied", gcp.Verdict)
	}
	if p := placementVerdict(t, gcp, "order_entry.web"); p.Service != "cloud-run-service" {
		t.Fatalf("gcp service placement: %#v", p)
	}

	onprem := targetVerdict(t, plan, "onprem")
	if onprem.Verdict != VerdictUnresolved {
		t.Fatalf("onprem verdict = %s, want unresolved (availability and secret mechanisms are not declared)", onprem.Verdict)
	}
	if q := qualityVerdict(t, onprem, "availability"); q.Verdict != VerdictUnresolved || q.Reason == "" {
		t.Fatalf("onprem availability verdict: %#v", q)
	}
	if q := qualityVerdict(t, onprem, "secret-storage"); q.Verdict != VerdictUnresolved {
		t.Fatalf("onprem secret verdict: %#v", q)
	}
	if q := qualityVerdict(t, onprem, "residency"); q.Verdict != VerdictSatisfied {
		t.Fatalf("onprem residency verdict: %#v", q)
	}
	if p := placementVerdict(t, onprem, "order_entry.sales"); p.Service != "self-managed-postgres" {
		t.Fatalf("onprem relational placement: %#v", p)
	}
}

func TestComposeStrictSheetSeparatesUnsatisfiedFromUnresolved(t *testing.T) {
	plan := composeFixture(t, "strict.sheet.json")
	aws := targetVerdict(t, plan, "aws")
	if aws.Verdict != VerdictSatisfied {
		t.Fatalf("aws = %s, want satisfied at the declared 99.99%% tier", aws.Verdict)
	}
	gcp := targetVerdict(t, plan, "gcp")
	if gcp.Verdict != VerdictUnsatisfied {
		t.Fatalf("gcp = %s, want unsatisfied at the declared 99.95%% tier", gcp.Verdict)
	}
	if q := qualityVerdict(t, gcp, "availability"); q.Verdict != VerdictUnsatisfied || q.Reason == "" {
		t.Fatalf("gcp availability verdict: %#v", q)
	}
}

// The expected values below are hand-written from the sheet and the profile
// table: the managed targets declare both mechanisms, the on-prem profile
// declares neither and needs an external component named by the sheet.
func TestComposeObservabilityAndAuditCategories(t *testing.T) {
	plan := composeFixture(t, "observability.sheet.json")
	if len(plan.Targets) != 3 {
		t.Fatalf("plan evaluates %d targets, want 3", len(plan.Targets))
	}
	for _, target := range []string{"aws", "gcp"} {
		tv := targetVerdict(t, plan, target)
		if tv.Verdict != VerdictSatisfied {
			t.Fatalf("%s = %s, want satisfied", target, tv.Verdict)
		}
		for _, id := range []string{"observability", "audit-retention"} {
			q := qualityVerdict(t, tv, id)
			if q.Verdict != VerdictSatisfied || q.Mechanism == "" || q.Measured {
				t.Fatalf("%s %s verdict: %#v", target, id, q)
			}
		}
	}
	onprem := targetVerdict(t, plan, "onprem")
	if onprem.Verdict != VerdictUnresolved {
		t.Fatalf("onprem = %s, want unresolved", onprem.Verdict)
	}
	for _, id := range []string{"observability", "audit-retention"} {
		q := qualityVerdict(t, onprem, id)
		if q.Verdict != VerdictUnresolved || q.Mechanism == "" || q.Reason == "" {
			t.Fatalf("onprem %s verdict: %#v", id, q)
		}
	}
}

// The backup requirement is categorical: the profile either declares a
// mechanism or needs an external system the sheet does not name.
func TestComposeBackupCategory(t *testing.T) {
	plan := composeFixture(t, "backup.sheet.json")
	for _, target := range []string{"aws", "gcp"} {
		tv := targetVerdict(t, plan, target)
		q := qualityVerdict(t, tv, "backup")
		if q.Verdict != VerdictSatisfied || q.Mechanism != "managed-backup" || q.Measured {
			t.Fatalf("%s backup verdict: %#v", target, q)
		}
	}
	onprem := targetVerdict(t, plan, "onprem")
	q := qualityVerdict(t, onprem, "backup")
	if q.Verdict != VerdictUnresolved || q.Mechanism != "external-backup-required" || q.Reason == "" {
		t.Fatalf("onprem backup verdict: %#v", q)
	}
	if onprem.Verdict != VerdictUnresolved {
		t.Fatalf("onprem overall = %s, want unresolved", onprem.Verdict)
	}
}

// The full-coverage sheet exercises every component kind and every store kind
// the profiles declare, so a generator cannot pass only for the order-entry
// subset.
func TestComposeFullCoverageSheet(t *testing.T) {
	plan := composeFixture(t, "full-coverage.sheet.json")
	if len(plan.Targets) != 3 {
		t.Fatalf("plan evaluates %d targets, want 3", len(plan.Targets))
	}
	wantPlacements := map[string]map[string]string{
		"aws": map[string]string{
			"cov.web":       "ecs-fargate-service",
			"cov.worker":    "ecs-fargate-worker",
			"cov.scheduler": "eventbridge-scheduler",
			"cov.db":        "rds-postgres",
			"cov.objects":   "s3-bucket",
			"cov.cache":     "elasticache-redis",
		},
		"gcp": map[string]string{
			"cov.web":       "cloud-run-service",
			"cov.worker":    "cloud-run-job",
			"cov.scheduler": "cloud-scheduler-job",
			"cov.db":        "cloud-sql-postgres",
			"cov.objects":   "gcs-bucket",
			"cov.cache":     "memorystore-redis",
		},
		"onprem": map[string]string{
			"cov.web":       "systemd-service",
			"cov.worker":    "systemd-worker",
			"cov.scheduler": "systemd-timer",
			"cov.db":        "self-managed-postgres",
			"cov.objects":   "filesystem-volume",
			"cov.cache":     "self-managed-redis",
		},
	}
	for target, want := range wantPlacements {
		tv := targetVerdict(t, plan, target)
		if len(tv.Placements) != len(want) {
			t.Fatalf("%s has %d placements, want %d", target, len(tv.Placements), len(want))
		}
		for id, service := range want {
			if got := placementVerdict(t, tv, id).Service; got != service {
				t.Fatalf("%s %s = %q, want %q", target, id, got, service)
			}
		}
		// The full-coverage sheet asks for availability; onprem declares no
		// availability mechanism, so its overall verdict stays unresolved.
		if target != "onprem" && tv.Verdict != VerdictSatisfied {
			t.Fatalf("%s overall = %s, want satisfied", target, tv.Verdict)
		}
		if target == "onprem" && tv.Verdict != VerdictUnresolved {
			t.Fatalf("onprem overall = %s, want unresolved", tv.Verdict)
		}
	}
}

// Latency is a numeric comparison against the profile's declared assumption,
// and security-compliance is a declared mechanism. The on-prem profile declares
// a lower latency budget than the sheet asks for and needs an external key
// management system, so its overall verdict is unsatisfied.
func TestComposeLatencyAndSecurityCategories(t *testing.T) {
	plan := composeFixture(t, "latency.sheet.json")
	aws := targetVerdict(t, plan, "aws")
	if q := qualityVerdict(t, aws, "latency"); q.Verdict != VerdictSatisfied || q.Basis != "profile-declared-assumption" || q.Measured {
		t.Fatalf("aws latency verdict: %#v", q)
	}
	if q := qualityVerdict(t, aws, "security"); q.Verdict != VerdictSatisfied || q.Mechanism != "managed-encryption-at-rest" {
		t.Fatalf("aws security verdict: %#v", q)
	}
	gcp := targetVerdict(t, plan, "gcp")
	if q := qualityVerdict(t, gcp, "latency"); q.Verdict != VerdictSatisfied {
		t.Fatalf("gcp latency verdict: %#v", q)
	}
	onprem := targetVerdict(t, plan, "onprem")
	if q := qualityVerdict(t, onprem, "latency"); q.Verdict != VerdictUnsatisfied || q.Reason == "" {
		t.Fatalf("onprem latency verdict: %#v", q)
	}
	if q := qualityVerdict(t, onprem, "security"); q.Verdict != VerdictUnresolved || q.Mechanism != "external-key-management-required" {
		t.Fatalf("onprem security verdict: %#v", q)
	}
	if onprem.Verdict != VerdictUnsatisfied {
		t.Fatalf("onprem overall = %s, want unsatisfied", onprem.Verdict)
	}
}

// Capacity is a numeric comparison against the profile's declared per-service
// instance ceiling. The on-prem profile declares a lower ceiling than the sheet
// asks for, so its overall verdict is unsatisfied.
func TestComposeCapacityCategory(t *testing.T) {
	plan := composeFixture(t, "capacity.sheet.json")
	for _, target := range []string{"aws", "gcp"} {
		quality := qualityVerdict(t, targetVerdict(t, plan, target), "capacity")
		if quality.Verdict != VerdictSatisfied || quality.Basis != "profile-declared-assumption" ||
			quality.Mechanism != "per-service-instance-assumption" || quality.Measured {
			t.Fatalf("%s capacity verdict: %#v", target, quality)
		}
	}
	onprem := targetVerdict(t, plan, "onprem")
	if quality := qualityVerdict(t, onprem, "capacity"); quality.Verdict != VerdictUnsatisfied || quality.Reason == "" {
		t.Fatalf("onprem capacity verdict: %#v", quality)
	}
	if onprem.Verdict != VerdictUnsatisfied {
		t.Fatalf("onprem overall = %s, want unsatisfied", onprem.Verdict)
	}
}

// The plan summary is a count of the same answers the targets carry: it must
// equal a walk of Targets, and the order-entry sheet's counts are pinned by hand.
func TestComposePlanSummary(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	want := PlanSummary{Targets: 3, Satisfied: 10, Unsatisfied: 0, Unsupported: 0, Unresolved: 2}
	if plan.Summary != want {
		t.Fatalf("summary = %#v, want %#v", plan.Summary, want)
	}
	derived := summarizePlan(plan)
	if derived != plan.Summary {
		t.Fatalf("summary is not derived from the targets: %#v vs %#v", plan.Summary, derived)
	}
}

// Cost tier is a structured comparison: the profile's declared billing model
// (aws/gcp usage-based, onprem capital) against the requirement's preferredTier.
func TestComposeCostTierCategory(t *testing.T) {
	plan := composeFixture(t, "cost.sheet.json")
	for _, target := range []string{"aws", "gcp"} {
		quality := qualityVerdict(t, targetVerdict(t, plan, target), "cost")
		if quality.Verdict != VerdictSatisfied || quality.Basis != "profile-declared-billing-model" ||
			quality.Mechanism != "declared-billing-model" || quality.Measured {
			t.Fatalf("%s cost verdict: %#v", target, quality)
		}
	}
	onprem := targetVerdict(t, plan, "onprem")
	if quality := qualityVerdict(t, onprem, "cost"); quality.Verdict != VerdictUnsatisfied || quality.Reason == "" {
		t.Fatalf("onprem cost verdict: %#v", quality)
	}
	if onprem.Verdict != VerdictUnsatisfied {
		t.Fatalf("onprem overall = %s, want unsatisfied", onprem.Verdict)
	}
}

// A prose statement alone is not parsed into a tier: without preferredTier the
// answer stays unresolved rather than guessed.
func TestComposeCostTierWithoutPreferredTierIsUnresolved(t *testing.T) {
	plan := composeFixture(t, "cost-unspecified.sheet.json")
	for _, target := range plan.Targets {
		quality := qualityVerdict(t, target, "cost")
		if quality.Verdict != VerdictUnresolved || quality.Reason == "" {
			t.Fatalf("%s cost verdict: %#v", target.Target, quality)
		}
	}
}

func TestComposeCostTierValidation(t *testing.T) {
	cases := []struct {
		name  string
		sheet string
		code  string
	}{
		{
			name:  "unknown tier",
			sheet: `{"schema":"tei.infrastructure.nfr-sheet/v0","id":"x","components":[{"id":"a","kind":"service"}],"requirements":[{"id":"c","category":"cost-tier","statement":"free","preferredTier":"free"}],"requiredTargets":["aws"]}`,
			code:  "SHEET_COST_TIER_UNKNOWN",
		},
		{
			name:  "tier outside cost",
			sheet: `{"schema":"tei.infrastructure.nfr-sheet/v0","id":"x","components":[{"id":"a","kind":"service"}],"requirements":[{"id":"c","category":"latency","statement":"p95 10 ms","preferredTier":"usage-based"}],"requiredTargets":["aws"]}`,
			code:  "SHEET_PREFERRED_TIER_NOT_COST",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := []byte(c.sheet)
			_, err := Compose(raw, SourcePin{Path: c.name, SHA256: digestBytes(raw)})
			refusal, ok := err.(*Refusal)
			if !ok || refusal.Code != c.code {
				t.Fatalf("refusal = %#v, want %s", err, c.code)
			}
		})
	}
}

func TestComposeRefusesUnknownRequirementCategory(t *testing.T) {
	raw := readFixture(t, "unknown-category.sheet.json")
	_, err := Compose(raw, SourcePin{Path: "unknown-category.sheet.json"})
	if err == nil {
		t.Fatal("an unknown requirement category was accepted")
	}
	refusal, ok := err.(*Refusal)
	if !ok || refusal.Code != "SHEET_REQUIREMENT_CATEGORY_UNKNOWN" {
		t.Fatalf("refusal = %#v", err)
	}
}

func TestComposeRefusesWhenNoTargetIsRequired(t *testing.T) {
	raw := readFixture(t, "order-entry.sheet.json")
	sheet, err := ParseSheet(raw)
	if err != nil {
		t.Fatal(err)
	}
	sheet.RequiredTargets = nil
	if err := ValidateSheet(sheet); err == nil {
		t.Fatal("a sheet without a required target was accepted; the tool would have to choose a target")
	}
}

func TestPlanFingerprintIsStableAcrossPaths(t *testing.T) {
	raw := readFixture(t, "order-entry.sheet.json")
	first, err := Compose(raw, SourcePin{Path: "a/order-entry.sheet.json", SHA256: digestBytes(raw)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Compose(raw, SourcePin{Path: "b/order-entry.sheet.json", SHA256: digestBytes(raw)})
	if err != nil {
		t.Fatal(err)
	}
	fp1, err := PlanFingerprint(first)
	if err != nil {
		t.Fatal(err)
	}
	fp2, err := PlanFingerprint(second)
	if err != nil {
		t.Fatal(err)
	}
	if fp1 != fp2 {
		t.Fatalf("the same sheet in another path produced a different plan fingerprint: %s vs %s", fp1, fp2)
	}
	if first.Source.Path == second.Source.Path {
		t.Fatal("the plan did not keep the path it was read from")
	}
}
