package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/schematosemantic"
)

// The `db-introspect -semantic` answer is judged here against a database this
// test builds itself, so the expectation is written from the DDL rather than
// from a recorded response.
func TestDBIntrospectSemanticCarriesCoverageAndProvenance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reverse-engineering.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, statement := range []string{
		`CREATE TABLE customers (
			customer_id INTEGER NOT NULL PRIMARY KEY,
			name TEXT NOT NULL
		)`,
		`CREATE TABLE orders (
			order_id INTEGER NOT NULL PRIMARY KEY,
			customer_id INTEGER NOT NULL REFERENCES customers(customer_id),
			status TEXT,
			total REAL
		)`,
	} {
		if _, err := conn.Exec(statement); err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	var out bytes.Buffer
	if err := runDBIntrospectSemantic(t.Context(), "sqlite", path, &out, false); err != nil {
		t.Fatalf("db-introspect -semantic: %v", err)
	}

	var response struct {
		SchemaVersion       string `json:"schemaVersion"`
		SnapshotFingerprint string `json:"snapshotFingerprint"`
		Provider            string `json:"provider"`
		Effect              string `json:"effect"`
		Provenance          struct {
			Source             string `json:"source"`
			ContentFingerprint string `json:"contentFingerprint"`
		} `json:"provenance"`
		Namespace struct {
			ID   string `json:"id"`
			Data []struct {
				Symbol     string `json:"symbol"`
				Attributes []struct {
					Symbol string `json:"symbol"`
				} `json:"attributes"`
			} `json:"data"`
		} `json:"namespace"`
		Coverage struct {
			Database        string `json:"database"`
			Status          string `json:"status"`
			TablesObserved  int    `json:"tablesObserved"`
			ColumnsObserved int    `json:"columnsObserved"`
			Gaps            []struct {
				Kind   string `json:"kind"`
				Object string `json:"object"`
				Reason string `json:"reason"`
			} `json:"gaps"`
			ColumnTypes []struct {
				Table        string `json:"table"`
				Column       string `json:"column"`
				PhysicalType string `json:"physicalType"`
				Storage      string `json:"storage"`
				RoundTrips   bool   `json:"roundTrips"`
			} `json:"columnTypes"`
			NotCarried []string `json:"notCarried"`
		} `json:"coverage"`
		ProvenanceBoundary struct {
			Observed    []string `json:"observed"`
			Inferred    []string `json:"inferred"`
			NotObserved []string `json:"notObserved"`
		} `json:"provenanceBoundary"`
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}

	if response.SchemaVersion != "tei.cli.db-introspect-semantic/v0" {
		t.Fatalf("schemaVersion=%q", response.SchemaVersion)
	}
	if response.Provider != "sqlite" {
		t.Fatalf("provider=%q", response.Provider)
	}
	if response.Effect == "" || !strings.Contains(response.Effect, "not accepted meaning") {
		t.Fatalf("effect=%q does not say the model is not accepted meaning", response.Effect)
	}
	if response.SnapshotFingerprint == "" {
		t.Fatal("the answer is not bound to the snapshot it was read from")
	}

	// Observed from the DDL: two tables, six columns. SQLite introspection
	// reports the provider definition as the database identity, so the
	// expectation is that name rather than the file path.
	if response.Coverage.Database != "sqlite" {
		t.Fatalf("coverage database=%q", response.Coverage.Database)
	}
	if response.Coverage.TablesObserved != 2 {
		t.Fatalf("tablesObserved=%d, want 2", response.Coverage.TablesObserved)
	}
	if response.Coverage.ColumnsObserved != 6 {
		t.Fatalf("columnsObserved=%d, want 6 (customers 2 + orders 4)", response.Coverage.ColumnsObserved)
	}

	// The candidate model carries both tables.
	if len(response.Namespace.Data) != 2 {
		t.Fatalf("data=%d", len(response.Namespace.Data))
	}
	symbols := map[string]bool{}
	for _, data := range response.Namespace.Data {
		symbols[data.Symbol] = true
	}
	for _, want := range []string{"customers", "orders"} {
		if !symbols[want] {
			t.Errorf("the candidate model has no %q: %v", want, symbols)
		}
	}

	// The report says what it does not answer, in the document itself.
	if len(response.Coverage.NotCarried) == 0 {
		t.Fatal("coverage does not state what it did not establish")
	}
	if len(response.ProvenanceBoundary.Observed) == 0 ||
		len(response.ProvenanceBoundary.Inferred) == 0 ||
		len(response.ProvenanceBoundary.NotObserved) == 0 {
		t.Fatalf("provenanceBoundary=%#v", response.ProvenanceBoundary)
	}

	// SQLite's REAL has no declared persistence storage type, so the report
	// must name it rather than call the column mapped.
	var sawReal bool
	for _, mapping := range response.Coverage.ColumnTypes {
		if mapping.Column == "total" {
			sawReal = true
			if mapping.RoundTrips {
				t.Fatalf("a REAL column claimed a verified storage round trip: %#v", mapping)
			}
		}
	}
	if !sawReal {
		t.Fatalf("the REAL column is missing from columnTypes: %#v", response.Coverage.ColumnTypes)
	}

	// SQLite's INTEGER maps to int64 and round-trips through the PostgreSQL
	// policy only if the provider's own policy produced it; for this provider
	// the round-trip question has no answer, and the report must not claim one.
	if response.Coverage.Status == string(schematosemantic.CoverageComplete) {
		t.Fatalf("status=complete although the column types could not all be mapped: %#v", response.Coverage)
	}
}

// A provider this binary does not introspect is refused before any connection
// attempt, so the semantic entry point keeps the same guard as the plain one.
func TestDBIntrospectSemanticRefusesUnknownProvider(t *testing.T) {
	var out bytes.Buffer
	err := runDBIntrospectSemantic(t.Context(), "not-a-provider", "anything", &out, false)
	if err == nil {
		t.Fatalf("an unknown provider was accepted: %s", out.String())
	}
	if !strings.Contains(err.Error(), "unsupported database provider") || !strings.Contains(err.Error(), "supported providers: postgres, sqlite") {
		t.Fatalf("err=%v, want unsupported database provider with registered alternatives", err)
	}
	if out.Len() != 0 {
		t.Fatalf("the command printed output before refusing: %s", out.String())
	}
}

// A database provider known to TEI but not registered for introspection is
// refused by both entry points rather than being attempted or listed as usable.
func TestDBIntrospectSemanticRefusesKnownProviderWithoutImplementation(t *testing.T) {
	var out bytes.Buffer
	err := runDBIntrospectSemantic(t.Context(), "oracle", "not-a-database", &out, false)
	if err == nil || err.Error() != `introspection is not implemented for provider "oracle"` {
		t.Fatalf("error=%v, want a known-but-unimplemented-provider refusal", err)
	}
	if out.Len() != 0 {
		t.Fatalf("the command printed output before refusing: %s", out.String())
	}
}

func TestDBIntrospectSemanticRequiresADSN(t *testing.T) {
	var out bytes.Buffer
	err := runDBIntrospectSemantic(t.Context(), "sqlite", "  ", &out, false)
	if err == nil {
		t.Fatal("an empty DSN was accepted")
	}
	if !strings.Contains(err.Error(), "DSN is required") {
		t.Fatalf("err=%v", err)
	}
}
