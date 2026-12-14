package operations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The projection's state and reason vocabularies are closed lists, but shipped
// Workspaces only exercise part of them: every shipped composition is usable and
// the shipped reasons are no-persistence and capability-without-effect. The
// tests below show which closed entries a real declaration set can still reach,
// so a reader of the design document knows which vocabulary is observed in
// practice and which needs a specific declaration shape.
//
// The expectations are written from the declarations each test adds, not from a
// run: a reference naming a Relation that does not exist reaches no Data, and a
// write-only database alias derives no list, so the composition keeps the write
// side and is partial rather than usable.

// relation-unresolved is reachable: a reference pattern that names a Relation
// the Workspace does not have is reported with that reason, and nothing else in
// the report moves.
func TestStandardRecipesRelationUnresolvedIsReachableView(t *testing.T) {
	const reference = "../../reference/workspace"

	before, err := StandardRecipesWorkspace(reference, "")
	if err != nil {
		t.Fatal(err)
	}

	copied := t.TempDir()
	if err := os.CopyFS(copied, os.DirFS(reference)); err != nil {
		t.Fatal(err)
	}
	// One declaration: a reference whose Relation does not exist. Everything
	// else about the Workspace is unchanged.
	const orphanReference = `pattern order_entry.orphan_reference reference {
    relation sales.order.missing_relation
    datasource sales
}
`
	if err := os.WriteFile(
		filepath.Join(copied, "applications", "order-entry", "patterns", "orphan-reference.tei"),
		[]byte(orphanReference), 0o644); err != nil {
		t.Fatal(err)
	}

	after, err := StandardRecipesWorkspace(copied, "")
	if err != nil {
		t.Fatal(err)
	}

	// The new declaration is the only new unreached entry, and its reason is the
	// one the rule states for a Relation it cannot resolve.
	var found bool
	for _, entry := range after.Unreached {
		if entry.Pattern != "order_entry.orphan_reference" {
			continue
		}
		found = true
		if entry.Reason != UnreachedRelationUnresolved {
			t.Fatalf("orphan_reference reason = %q, want %q", entry.Reason, UnreachedRelationUnresolved)
		}
		if entry.Subject != "sales.order.missing_relation" {
			t.Fatalf("orphan_reference subject = %q, want the named Relation", entry.Subject)
		}
	}
	if !found {
		t.Fatalf("the orphan reference is missing from unreached: %+v", after.Unreached)
	}
	if got, want := len(after.Unreached), len(before.Unreached)+1; got != want {
		t.Fatalf("unreached %d -> %d, want exactly the one new entry", len(before.Unreached), got)
	}
	// The compositions are untouched: the orphan declaration reached no Data.
	if after.Summary.Compositions != before.Summary.Compositions ||
		after.Summary.Usable != before.Summary.Usable {
		t.Fatalf("compositions moved: %+v -> %+v", before.Summary, after.Summary)
	}
}

// partial is reachable: a write-only database alias derives no list, so a Data
// mapped under it keeps only the write side and the composition is partial.
// Before this test, partial appeared only in a synthetic World fixture.
func TestStandardRecipesPartialIsReachableView(t *testing.T) {
	const reference = "../../reference/workspace"

	copied := t.TempDir()
	if err := os.CopyFS(copied, os.DirFS(reference)); err != nil {
		t.Fatal(err)
	}

	// One declaration: a persistence mapping for the Data the reference already
	// names, under the master_data database.
	mappingDir := filepath.Join(copied, "databases", "master-data", "persistence")
	if err := os.MkdirAll(mappingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const customerMapping = `persist master_data.customer {
    database master_data
    semantic customer.customer
    table public.customers

    column customer.customer.customer_id -> customer_id storage int64 required
    column customer.customer.name -> customer_name storage varchar optional

    primary-key customer.customer.customer_id
}
`
	if err := os.WriteFile(filepath.Join(mappingDir, "customer.tei"), []byte(customerMapping), 0o644); err != nil {
		t.Fatal(err)
	}

	// One mode change: the alias becomes write-only, so the read side derives no
	// list. The write side still derives create and update.
	appPath := filepath.Join(copied, "applications", "order-entry", "application.tei")
	body, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(body),
		"target master_data\n        access read",
		"target master_data\n        access write", 1)
	if changed == string(body) {
		t.Fatal("the write-only change did not apply; the fixture moved")
	}
	if err := os.WriteFile(appPath, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := StandardRecipesWorkspace(copied, "")
	if err != nil {
		t.Fatal(err)
	}

	// The customer.customer composition exists (the reference names it) and is
	// partial: the derived operations are the write side only.
	var customer *DataComposition
	for i := range report.Compositions {
		if report.Compositions[i].Application == "order_entry" && report.Compositions[i].Data == "customer.customer" {
			customer = &report.Compositions[i]
		}
	}
	if customer == nil {
		t.Fatalf("customer.customer is missing from %+v", report.Compositions)
	}
	if customer.State != CompositionPartial {
		t.Fatalf("customer.customer state = %q, want partial: the write-only alias derives no list",
			customer.State)
	}
	if strings.Contains(strings.Join(customer.Operations, ","), "list") {
		t.Fatalf("customer.customer operations = %v, want no list under a write-only alias", customer.Operations)
	}
	// The list the read side could not derive is reported as a gap, not dropped.
	var listGap bool
	for _, gap := range customer.Gaps {
		if gap.Kind != "list" || gap.Reason != "conflict" {
			continue
		}
		listGap = true
		if !strings.Contains(gap.Detail, "write-only") {
			t.Fatalf("list gap detail = %q, want the alias's write-only reason", gap.Detail)
		}
	}
	if !listGap {
		t.Fatalf("customer.customer gaps = %+v, want a list conflict gap", customer.Gaps)
	}
	// A partial composition still carries at least one derived operation: that
	// is the invariant behind blocked never appearing in a shipped Workspace.
	if len(customer.Operations) == 0 {
		t.Fatalf("customer.customer has no operations: the composition would be blocked")
	}
}

// Every shipped Workspace derives at least one operation for every composition.
// This is the invariant a reader needs in order to read "blocked" as
// unreachable-from-a-persistence-mapping: a composition exists because a
// mapping exists, and a mapping derives at least one side of the operation
// surface.
func TestStandardRecipesEveryShippedCompositionDerivesAnOperation(t *testing.T) {
	workspaces := []string{
		"../../reference/workspace",
		"../../examples/stock-ledger",
		"../../examples/shop-catalog",
		"../../examples/xtea-lowcode",
		"../../examples/regulation-governance",
	}
	for _, workspace := range workspaces {
		report, err := StandardRecipesWorkspace(workspace, "")
		if err != nil {
			t.Fatalf("%s: %v", workspace, err)
		}
		for _, composition := range report.Compositions {
			if len(composition.Operations) == 0 {
				t.Fatalf("%s: %s/%s composes zero operations (blocked)",
					workspace, composition.Application, composition.Data)
			}
			if composition.State == CompositionBlocked {
				t.Fatalf("%s: %s/%s is blocked", workspace, composition.Application, composition.Data)
			}
		}
	}
}
