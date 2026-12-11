package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildConsumer compiles this command so the tests run the real binary.
func buildConsumer(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "tei-adoption-plan-consumer.exe")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("build the consumer: %v\n%s", err, out)
	}
	return bin
}

// buildProducerCLI compiles the real `tei` binary, because the plan this
// consumer reads must come from the real producer: a hand-written envelope
// would let the consumer pass against a shape the product never writes.
func buildProducerCLI(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "tei.exe")
	out, err := exec.Command("go", "build", "-o", bin, "../../cmd/tei").CombinedOutput()
	if err != nil {
		t.Fatalf("build tei: %v\n%s", err, out)
	}
	return bin
}

// writeWorkspace writes a minimal Workspace whose one table is modelled, so the
// plan the producer writes has a followable handoff shape worth reading.
func writeWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, body string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: consumer_probe\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
	write("semantic/sales/customers.tei", `namespace sales

data Customers {
    candidate-key CustomerKey {
        field sales.customers.customer_id
    }
    attribute customerId type std.integer
    attribute customerName type std.text
}
`)
	write("databases/sales-core/database.tei", `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`)
	write("databases/sales-core/persistence/customers.tei", `persist sales_core.customers {
    database sales_core
    semantic sales.customers
    table public.customers

    column sales.customers.customer_id -> customer_id storage int64 required
    column sales.customers.customer_name -> customer_name storage varchar required

    primary-key sales.customers.customer_id
}
`)
	return root
}

// observedSnapshot writes the catalog the Workspace describes plus one table no
// mapping claims (a candidate-only table, whose handoff is the interesting one).
func observedSnapshot(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "observed.json")
	body := `{
  "database": "sales_core",
  "fingerprint": "consumer-probe-fp",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ],
     "primaryKey": ["customer_id"]},
    {"schema": "public", "name": "shipping_notes", "kind": "table",
     "columns": [{"name": "note_id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["note_id"]}
  ]
}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// producePlan runs the real CLI over the fixture and saves its stdout, which is
// exactly the artifact a caller stores and this consumer reads.
func producePlan(t *testing.T, cliPath string) string {
	t.Helper()
	workspace := writeWorkspace(t)
	observed := observedSnapshot(t)
	planPath := filepath.Join(t.TempDir(), "plan.json")
	cmd := exec.Command(cliPath, "adoption-plan", "-workspace", workspace, "-observed", observed)
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("run adoption-plan: %v", err)
	}
	if err := os.WriteFile(planPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return planPath
}

func runConsumer(t *testing.T, bin string, args ...string) (int, ConsumerReport, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	raw, _ := cmd.CombinedOutput()
	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	var report ConsumerReport
	_ = json.Unmarshal(raw, &report)
	return code, report, string(raw)
}

// TestTheConsumerReadsThePlanTheRealProducerWrites is the whole point of the
// increment: the artifact the real CLI writes is readable by a consumer as its
// own qualification, and the numbers it reads are the plan's numbers.
func TestTheConsumerReadsThePlanTheRealProducerWrites(t *testing.T) {
	bin := buildConsumer(t)
	cli := buildProducerCLI(t)
	planPath := producePlan(t, cli)

	code, report, raw := runConsumer(t, bin, "-plan", planPath)
	if code != 0 {
		t.Fatalf("consumer exit=%d\n%s", code, raw)
	}
	if !report.OK {
		t.Fatalf("consumer reported not ok: %s", raw)
	}
	if report.EnvelopeSchemaVersion != "tei.cli.adoption-plan/v0" || report.PlanSchemaVersion != "tei.adoption.plan/v0" {
		t.Fatalf("versions read: %+v", report)
	}
	if report.Database != "sales_core" {
		t.Fatalf("database=%q, want sales_core", report.Database)
	}
	// The fixture: customers is modelled, shipping_notes is candidate-only.
	if report.Totals.Tables != 2 || report.Totals.Modelled != 1 || report.Totals.CandidateOnly != 1 {
		t.Fatalf("totals read: %+v", report.Totals)
	}
	if len(report.Tables) != 2 {
		t.Fatalf("tables read=%d, want 2: %+v", len(report.Tables), report.Tables)
	}
	byTable := map[string]TableRead{}
	for _, row := range report.Tables {
		byTable[row.Table] = row
	}
	if got := byTable["public.customers"]; got.State != "modelled" || got.NextStep != "none" {
		t.Fatalf("public.customers read as %+v", got)
	}
	if got := byTable["public.shipping_notes"]; got.State != "candidate-only" || got.NextStep != "model-table" {
		t.Fatalf("public.shipping_notes read as %+v", got)
	}
	// The plan's own non-claims must survive the read: a consumer that dropped
	// them would make the plan look like a stronger statement than it is.
	if len(report.PlanAuthorityLimits) == 0 {
		t.Fatal("the consumer read no plan authorityLimits")
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatal("the consumer states no limits of its own")
	}
}

// TestTheConsumerSplitsFollowableHandoffsFromPrerequisiteOnes fixes that a
// handoff needing a step first is reported separately: a consumer that showed
// it as runnable would send the caller to a command that fails.
func TestTheConsumerSplitsFollowableHandoffsFromPrerequisiteOnes(t *testing.T) {
	bin := buildConsumer(t)
	cli := buildProducerCLI(t)
	planPath := producePlan(t, cli)

	code, report, raw := runConsumer(t, bin, "-plan", planPath)
	if code != 0 {
		t.Fatalf("consumer exit=%d\n%s", code, raw)
	}
	if len(report.Followable) == 0 {
		t.Fatal("no followable handoff was read from a plan with a candidate-only table")
	}
	// Every handoff placed in NeedsPrerequisite must name the prerequisite it
	// needs: the long form of the same claim.
	for _, handoff := range report.NeedsPrerequisite {
		if handoff.Prerequisite == "" {
			t.Fatalf("handoff %+v is in needsPrerequisite but names no prerequisite", handoff)
		}
	}
	// And the followable set must not contain one.
	for _, handoff := range report.Followable {
		if handoff.Prerequisite != "" {
			t.Fatalf("handoff %+v is followable but carries a prerequisite", handoff)
		}
		if strings.TrimSpace(handoff.Command) == "" {
			t.Fatalf("a followable handoff names no command: %+v", handoff)
		}
	}
}

// TestTheConsumerRefusesAFailedEnvelope keeps a failure from being read as an
// empty plan: an `ok:false` answer has no plan in it.
func TestTheConsumerRefusesAFailedEnvelope(t *testing.T) {
	bin := buildConsumer(t)
	path := filepath.Join(t.TempDir(), "failed.json")
	body := `{"schemaVersion":"tei.cli.adoption-plan/v0","ok":false,"error":{"code":"INVALID_ARGUMENT","message":"adoption-plan requires -workspace and -observed"}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, report, out := runConsumer(t, bin, "-plan", path)
	if code != 1 {
		t.Fatalf("a failed envelope was read as a plan: exit=%d\n%s", code, out)
	}
	if report.OK {
		t.Fatalf("consumer reported ok over a failed envelope: %+v", report)
	}
	if !strings.Contains(out, "ok=false") {
		t.Fatalf("the refusal does not name ok=false:\n%s", out)
	}
}

// TestTheConsumerRefusesAnUnknownPlanVersion keeps a future plan shape from
// being decoded as this one: an unrecognised version is a refusal.
func TestTheConsumerRefusesAnUnknownPlanVersion(t *testing.T) {
	bin := buildConsumer(t)
	path := filepath.Join(t.TempDir(), "future.json")
	body := `{"schemaVersion":"tei.cli.adoption-plan/v0","ok":true,"result":{"schemaVersion":"tei.adoption.plan/v9","database":"sales_core","tables":[],"totals":{"tables":0}}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, report, out := runConsumer(t, bin, "-plan", path)
	if code != 1 {
		t.Fatalf("an unknown plan version was accepted: exit=%d\n%s", code, out)
	}
	if report.OK {
		t.Fatalf("consumer reported ok over an unknown plan version: %+v", report)
	}
	if !strings.Contains(out, "tei.adoption.plan/v9") {
		t.Fatalf("the refusal does not name the version it saw:\n%s", out)
	}
}

// TestTheConsumerRequiresThePlanFlag fixes the argument rejection.
func TestTheConsumerRequiresThePlanFlag(t *testing.T) {
	bin := buildConsumer(t)
	code, _, out := runConsumer(t, bin)
	if code != 2 {
		t.Fatalf("missing -plan exited %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "-plan") {
		t.Fatalf("the rejection does not name -plan:\n%s", out)
	}
}
