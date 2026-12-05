package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"
	"tei/internal/reacandidate"
)

// analyzerEvidenceDocument builds a REA attempt document over the given graph
// nodes and directed edges.
//
// The document follows REA's output format, but no REA run produced it: the
// digests are test values and the analyzer itself did not run. What the tests
// exercise is everything around it — the real `tei three-element
// rea-candidates` that turns the document into a candidate set, and the real
// `tei adoption-plan` that reads that candidate set next to a real database
// catalog.
func analyzerEvidenceDocument(t *testing.T, nodes []map[string]any, edges []map[string]any) []byte {
	t.Helper()
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	document := map[string]any{
		"ok": true,
		"data": map[string]any{
			"operation":   "analyze_javascript_application",
			"evidence_id": "ev-legacy-1",
			"provider":    map[string]any{"id": "rea-javascript-application", "version": "6.8.0"},
			"subject":     map[string]any{"digest": map[string]any{"sha256": digest}},
			"normalized_result": map[string]any{
				"root_artifact_sha256": digest,
				"graph": map[string]any{
					"schema":   "JavaScriptApplicationGraph",
					"coverage": map[string]any{"status": "complete", "exhausted": true},
					"nodes":    nodes,
					"edges":    edges,
				},
				"semantic_graph": map[string]any{
					"unknowns": []any{},
					"coverage": map[string]any{"status": "complete", "exhausted": true},
				},
			},
		},
		"meta": map[string]any{"command": "analyze"},
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// reaEvidenceObservation builds one observation in REA's output format.
func reaEvidenceObservation(id, source string, line int) map[string]any {
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	return map[string]any{
		"observation_id": id,
		"evidence": map[string]any{
			"state":     "observed",
			"authority": "derived",
			"artifact":  map[string]any{"sha256": digest},
			"location": map[string]any{
				"available": true,
				"value": map[string]any{
					"kind":   "source-range",
					"source": source,
					"start":  map[string]any{"line": line, "column": 1},
					"end":    map[string]any{"line": line + 4, "column": 1},
				},
			},
			"coverage": map[string]any{"status": "complete", "exhausted": true},
		},
	}
}

// reaEvidenceNode builds one graph node in REA's output format.
func reaEvidenceNode(id string, observations ...map[string]any) map[string]any {
	return map[string]any{"node_id": id, "kind": "module", "observations": observations}
}

// reaEvidenceEdge builds one directed edge in REA's output format.
func reaEvidenceEdge(edgeID, from, to string) map[string]any {
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	return map[string]any{
		"edge_id":        edgeID,
		"source_node_id": from,
		"target_node_id": to,
		"relation":       "references",
		"evidence": map[string]any{
			"state":    "observed",
			"artifact": map[string]any{"sha256": digest},
			"location": map[string]any{"available": true, "value": map[string]any{
				"kind": "artifact-path", "path": "src/legacy/customers.js",
			}},
		},
	}
}

// TestAdoptionPlanExternalEvidenceAcceptsTheAnalyzerPipelineOutputOverARealDatabaseCatalog
// is the vertical the design doc asks for: the candidate set that the analyzer
// pipeline actually writes is read next to a real database catalog, and the
// attachment says per table which candidates name it.
//
// The database is a real SQLite file read through the same introspection
// `tei db-introspect` uses, so the table names come from SQLite's own
// catalog. The candidate set is written by the real `tei three-element
// rea-candidates`, so the file that crosses the boundary is the one the
// producer makes. What is still not established: an Owner decision, an
// acceptance, a write, or a migration — and the analyzer's own run, because
// the REA document here is written to the format rather than produced by REA.
func TestAdoptionPlanExternalEvidenceAcceptsTheAnalyzerPipelineOutputOverARealDatabaseCatalog(t *testing.T) {
	// The legacy system's own database.
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE order_lines (
			order_id INTEGER NOT NULL,
			line_no INTEGER NOT NULL,
			PRIMARY KEY (order_id, line_no)
		);
		CREATE TABLE shipping_notes (
			note_id INTEGER PRIMARY KEY,
			body TEXT
		);
	`); err != nil {
		t.Fatal(err)
	}

	// The real catalog, read the way `tei db-introspect` reads it.
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("legacy.dev"),
		Definition: core.MustCanonicalID("sales_core"),
		Provider:   environment.ProviderSQLite,
	}
	snapshot, err := provider.Introspect(context.Background(),
		sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, instance)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}
	snapshot.Database = "sales_core"
	observedPath := filepath.Join(t.TempDir(), "observed.json")
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(observedPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}

	// The analyzer pipeline writes the candidate set the adoption plan reads.
	evidencePath := filepath.Join(t.TempDir(), "analysis.json")
	evidence := analyzerEvidenceDocument(t, []map[string]any{
		reaEvidenceNode("main.customers", reaEvidenceObservation("obs-customers", "src/legacy/customers.js", 1)),
		// The same table observed twice: the attachment must report the
		// ambiguity instead of choosing one candidate.
		reaEvidenceNode("main.order_lines",
			reaEvidenceObservation("obs-lines-1", "src/legacy/order_lines.js", 10),
			reaEvidenceObservation("obs-lines-2", "src/legacy/archive/order_lines.js", 4)),
		// A table the database catalog does not have.
		reaEvidenceNode("main.ghost_table", reaEvidenceObservation("obs-ghost", "src/legacy/ghost_table.js", 7)),
	}, []map[string]any{
		reaEvidenceEdge("edge-customers-lines", "main.customers", "main.order_lines"),
	})
	if err := os.WriteFile(evidencePath, evidence, 0o644); err != nil {
		t.Fatal(err)
	}
	candidateSetPath := filepath.Join(t.TempDir(), "candidates.json")
	var producer bytes.Buffer
	code, err := runThreeElementCommand([]string{
		"rea-candidates", "-evidence", evidencePath, "-output", candidateSetPath,
	}, &producer)
	if err != nil || code != 0 {
		t.Fatalf("rea-candidates: code=%d err=%v body=%s", code, err, producer.String())
	}
	if _, err := os.Stat(candidateSetPath); err != nil {
		t.Fatalf("the producer did not write the candidate set: %v", err)
	}

	// The plan reads that file and attaches it to the observed tables.
	root := writeSQLiteAdoptionWorkspace(t)
	var out bytes.Buffer
	code, err = adoptionPlanJSON(&out, root, pathList{observedPath}, "", "external-evidence", candidateSetPath, 0)
	if err != nil || code != 0 {
		t.Fatalf("adoption-plan: code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		OK     bool                            `json:"ok"`
		Mode   string                          `json:"mode"`
		Result adoption.ExternalEvidenceReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if !envelope.OK || envelope.Mode != "external-evidence" {
		t.Fatalf("envelope ok=%v mode=%q: %s", envelope.OK, envelope.Mode, out.String())
	}
	report := envelope.Result

	// The expected rows, written by hand from the analyzer document above.
	type wantRow struct {
		table string
		state adoption.ExternalEvidenceState
		count int
	}
	wantRows := []wantRow{
		{"main.customers", adoption.ExternalEvidencePresent, 1},
		{"main.order_lines", adoption.ExternalEvidenceAmbiguous, 2},
		{"main.shipping_notes", adoption.ExternalEvidenceNone, 0},
	}
	if len(report.Tables) != len(wantRows) {
		t.Fatalf("tables=%d, want %d: %+v", len(report.Tables), len(wantRows), report.Tables)
	}
	for i, want := range wantRows {
		row := report.Tables[i]
		if row.Table != want.table {
			t.Fatalf("table[%d]=%q, want %q", i, row.Table, want.table)
		}
		if row.State != want.state {
			t.Fatalf("%s state=%q, want %q (reasons=%v)", row.Table, row.State, want.state, row.Reasons)
		}
		if len(row.Candidates) != want.count {
			t.Fatalf("%s candidates=%v, want %d", row.Table, row.Candidates, want.count)
		}
	}
	wantTotals := adoption.ExternalEvidenceTotals{Tables: 3, None: 1, Present: 1, Ambiguous: 1}
	if report.Totals != wantTotals {
		t.Fatalf("totals=%+v, want %+v", report.Totals, wantTotals)
	}

	// Every candidate that names no observed table is reported, and none is
	// dropped. The expectation is taken from the producer's own file, not from
	// the attachment: a candidate whose external identity is not an observed
	// table has to appear in `unmatched`.
	produced := readProducedCandidateSet(t, candidateSetPath)
	observedTables := map[string]bool{}
	for _, table := range snapshot.Tables {
		observedTables[table.QualifiedName()] = true
	}
	wantUnmatched := []string{}
	for _, candidate := range produced.Candidates {
		if !observedTables[candidate.Facts.ExternalIdentity] {
			wantUnmatched = append(wantUnmatched, candidate.CandidateID)
		}
	}
	sort.Strings(wantUnmatched)
	gotUnmatched := append([]string(nil), report.Unmatched...)
	sort.Strings(gotUnmatched)
	if len(wantUnmatched) == 0 {
		t.Fatal("the producer's candidates named no table outside the catalog; the expectation proves nothing")
	}
	if len(gotUnmatched) != len(wantUnmatched) {
		t.Fatalf("unmatched=%v, want %v", report.Unmatched, wantUnmatched)
	}
	for i := range wantUnmatched {
		if gotUnmatched[i] != wantUnmatched[i] {
			t.Fatalf("unmatched=%v, want %v", gotUnmatched, wantUnmatched)
		}
	}
	if report.CandidateSetFingerprint != produced.Fingerprint {
		t.Fatalf("candidateSetFingerprint=%q, want the producer's %q",
			report.CandidateSetFingerprint, produced.Fingerprint)
	}
}

// readProducedCandidateSet reads back the file the analyzer pipeline wrote, so
// the expectation is taken from the producer's own bytes.
func readProducedCandidateSet(t *testing.T, path string) reacandidate.CandidateSet {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var set reacandidate.CandidateSet
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatalf("the producer's file is not a candidate set: %v", err)
	}
	return set
}

// TestAdoptionPlanExternalEvidenceMatchesOnlyWhenTheAnalyzerNamesTheTable
// pins the reach of the matching rule, which is narrower than it looks.
//
// The attachment matches a candidate to an observed table when the candidate's
// external identity IS the table's name. A reverse analysis of a source tree
// names the code elements it saw, not the tables of a database, so its
// identities are something like "orders.Order". Such a run matches no table,
// and the report says so: every table is `none` and every candidate is
// `unmatched`.
//
// A correspondence between an analyzer element and a physical table — by source
// location, by declaration path, or by an explicit mapping — is NOT
// implemented. This test is the regression guard that the plan does not pretend
// it is, and it is why the design doc names that mechanism as the next step
// instead of claiming the attachment resolves elements.
func TestAdoptionPlanExternalEvidenceMatchesOnlyWhenTheAnalyzerNamesTheTable(t *testing.T) {
	// The same legacy database as the vertical test.
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE shipping_notes (
			note_id INTEGER PRIMARY KEY,
			body TEXT
		);
	`); err != nil {
		t.Fatal(err)
	}
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("legacy.dev"),
		Definition: core.MustCanonicalID("sales_core"),
		Provider:   environment.ProviderSQLite,
	}
	snapshot, err := provider.Introspect(context.Background(),
		sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, instance)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}
	snapshot.Database = "sales_core"
	observedPath := filepath.Join(t.TempDir(), "observed.json")
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(observedPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}

	// An analyzer that named the code elements it saw, which is what a reverse
	// analysis of a source tree reports.
	evidencePath := filepath.Join(t.TempDir(), "analysis.json")
	evidence := analyzerEvidenceDocument(t, []map[string]any{
		reaEvidenceNode("customers.Customer", reaEvidenceObservation("obs-customer", "src/legacy/customers.js", 1)),
		reaEvidenceNode("shipping.ShippingNote", reaEvidenceObservation("obs-note", "src/legacy/shipping.js", 3)),
	}, nil)
	if err := os.WriteFile(evidencePath, evidence, 0o644); err != nil {
		t.Fatal(err)
	}
	candidateSetPath := filepath.Join(t.TempDir(), "candidates.json")
	var producer bytes.Buffer
	code, err := runThreeElementCommand([]string{
		"rea-candidates", "-evidence", evidencePath, "-output", candidateSetPath,
	}, &producer)
	if err != nil || code != 0 {
		t.Fatalf("rea-candidates: code=%d err=%v body=%s", code, err, producer.String())
	}

	root := writeSQLiteAdoptionWorkspace(t)
	var out bytes.Buffer
	code, err = adoptionPlanJSON(&out, root, pathList{observedPath}, "", "external-evidence", candidateSetPath, 0)
	if err != nil || code != 0 {
		t.Fatalf("adoption-plan: code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result adoption.ExternalEvidenceReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	report := envelope.Result

	// No table has evidence, because no candidate names a table.
	for _, row := range report.Tables {
		if row.State != adoption.ExternalEvidenceNone {
			t.Fatalf("%s state=%q, want none: the candidates name code elements, not tables",
				row.Table, row.State)
		}
		if len(row.Candidates) != 0 {
			t.Fatalf("%s candidates=%v, want none", row.Table, row.Candidates)
		}
	}
	// And every candidate is reported as unmatched rather than dropped.
	produced := readProducedCandidateSet(t, candidateSetPath)
	if len(produced.Candidates) != len(report.Unmatched) {
		t.Fatalf("unmatched=%v, want one entry per produced candidate (%d)",
			report.Unmatched, len(produced.Candidates))
	}
	if len(report.Unmatched) == 0 {
		t.Fatal("the producer made no candidate; the expectation proves nothing")
	}
	wantTotals := adoption.ExternalEvidenceTotals{Tables: 2, None: 2}
	if report.Totals != wantTotals {
		t.Fatalf("totals=%+v, want %+v", report.Totals, wantTotals)
	}
}
