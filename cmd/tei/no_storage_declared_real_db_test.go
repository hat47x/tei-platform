package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QualifyHeaderDetailCoverage has a reason `persistence mapping %s does not say
// how %s is stored`: either the mapping has no Relation Storage entry for the
// relation, or the entry has no components. The synthetic test decides it by
// calling the qualifier directly. This test measures whether the product reaches
// it, and it does not — but the two ways of writing "nothing stored" stop at
// different stages, so both are measured:
//
//   - an entry with no components is a parse error:
//     `relation-storage requires at least one component`;
//   - no entry at all is accepted by validate (`ok`), but the read fails at
//     execution with VIEW_EXECUTION_FAILED, because the relation cannot be read
//     through storage that does not describe it.
//
// The second case needs the mapping's `index` line removed as well: with storage
// gone, the index names an attribute the mapping no longer maps, and validate
// reports PERSISTENCE_INDEX_UNMAPPED_ATTRIBUTE instead — measured, and the reason
// the helper removes it.
//
// Recording both spellings keeps a later reader from assuming one covers the
// other: the parser rejects one and the execution rejects the other.

// noOverlapEmptyStorageWorkspace gives the mapping a Relation Storage entry with
// its components removed.
func noOverlapEmptyStorageWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	path := filepath.Join(root, "databases", "sales-core", "relation-storage", "order-line.tei")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const component = "    component sales.order.order_id -> order_id storage int64 required\n"
	if strings.Count(string(source), component) != 1 {
		t.Fatalf("unexpected relation storage: %s", source)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(source), component, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// noOverlapNoStorageWorkspace removes the Relation Storage declaration and the
// mapping's index line, so nothing in the Workspace says how the relation is
// stored while validate still accepts it.
func noOverlapNoStorageWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	storagePath := filepath.Join(root, "databases", "sales-core", "relation-storage", "order-line.tei")
	if err := os.Remove(storagePath); err != nil {
		t.Fatalf("cannot remove %s: %v", storagePath, err)
	}
	mappingPath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	mapping, err := os.ReadFile(mappingPath)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(mapping), "\n") {
		if strings.Contains(line, "index order_lines_order_idx") {
			continue
		}
		kept = append(kept, line)
	}
	if err := os.WriteFile(mappingPath, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAStorageEntryWithNoComponentsIsRefusedAtParse fixes the first spelling.
func TestAStorageEntryWithNoComponentsIsRefusedAtParse(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapEmptyStorageWorkspace(t)
	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root)
	if validated.code == 0 {
		t.Fatalf("the Workspace with an empty storage entry validated: %s", validated.stdout)
	}
	if !strings.Contains(validated.stdout+validated.stderr, "requires at least one component") {
		t.Fatalf("the empty entry was refused for another reason:\n%s%s",
			validated.stdout, validated.stderr)
	}
}

// TestAMissingStorageDeclarationIsUnestablished fixes the second spelling, which
// the first probe of this test mis-forecast: the read is **not** stopped at
// execution. With no storage declaration the Workspace validates, the Query
// still runs, and the coverage qualifier reports `does not say how ... is
// stored`, so the read is partial.
//
// The earlier forecast came from running the CLI by hand, where the environment
// lacked the resources a read needs and every read failed at execution. Going
// through noOverlapFixture (which supplies them) showed the qualifier is reached.
func TestAMissingStorageDeclarationIsUnestablished(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapNoStorageWorkspace(t)
	// Nothing says how the relation is stored, and validate accepts that.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace without a storage declaration did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1200")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	read := report.Result
	// The qualifier is reached and names the missing storage as the reason.
	if read.Coverage != "unestablished" {
		t.Fatalf("coverage=%q, want unestablished: nothing says how the relation is stored", read.Coverage)
	}
	if !strings.Contains(got.stdout, "does not say how") {
		t.Fatalf("the reason does not name the missing storage:\n%s", got.stdout)
	}
	// The rows were read from the table the mapping names, so a rule that needs
	// them still answers: the overlap is seen and refutes the no-overlap rule.
	if answer := read.PerRelation[noOverlapRuleID]; answer != "not-satisfied" {
		t.Fatalf("%s=%q, want not-satisfied: the rows were read and their periods share April",
			noOverlapRuleID, answer)
	}

	// The generated application reads the same rows through the same declared
	// SQL, so it must report the same word. Before the coverage word travelled
	// to the generated reader, it could only say `partial`, which claims a part
	// of the relation was read while nothing said how the relation is stored.
	application := buildNoOverlapApplication(t, root,
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
		noOverlapRuleID)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	body := fetchRelationAnswers(t, server, "1200")
	if body.Coverage != "unestablished" {
		t.Fatalf("generated coverage=%q, want unestablished (the view reports %q)", body.Coverage, read.Coverage)
	}
	if !strings.Contains(body.Why, "does not say how") {
		t.Fatalf("the generated reason does not name the missing storage: %q", body.Why)
	}
	if body.Answers[noOverlapRuleID] != "not-satisfied" {
		t.Fatalf("generated %s=%q, want not-satisfied: the same rows were read",
			noOverlapRuleID, body.Answers[noOverlapRuleID])
	}
	page := server.get(t, "/?order_id=1200")
	if !strings.Contains(page, "coverage: unestablished") {
		t.Fatalf("the generated screen does not state the unestablished coverage:\n%s", page)
	}
}
