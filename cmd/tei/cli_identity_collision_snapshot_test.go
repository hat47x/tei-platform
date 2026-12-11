package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/schematosemantic"
)

// #8286 B1 through the CLI: one saved observation of a database whose schema
// names collide feeds both readers, and both still answer. The expectation comes
// from the PostgreSQL names the snapshot states (schema `a` table `b_c`, schema
// `a_b` table `c`), not from the reader's output.

// writeCollisionSnapshot writes the observation the review's counterexample
// describes, plus one non-colliding table, and returns the path.
func writeCollisionSnapshot(t *testing.T) string {
	t.Helper()
	body := `{
  "database": "sales_core",
  "capturedAt": "2026-12-11T00:00:00Z",
  "fingerprint": "collision-observation",
  "tables": [
    {"schema": "a", "name": "b_c", "kind": "table",
     "columns": [
       {"name": "id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "amount", "physicalType": "int8", "nullable": false, "ordinal": 2}
     ]},
    {"schema": "a_b", "name": "c", "kind": "table",
     "columns": [
       {"name": "id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ]},
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ],
     "primaryKey": ["customer_id"]}
  ]
}`
	path := filepath.Join(t.TempDir(), "collision-observed.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeCollisionWorkspace writes a Workspace declaring sales_core.
func writeCollisionWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: collision_probe\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
	writeWorkspaceFile(t, root, "semantic/sales/customers.tei", `namespace sales

data Customers {
    candidate-key CustomerKey {
        field sales.customers.customer_id
    }
    attribute customerId type std.integer
    attribute customerName type std.text
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/database.tei", `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`)
	return root
}

// TestTheSavedObservationReadersNameTheCollisionAndKeepTheRest is acceptance
// items 1 and 2 for the two saved-snapshot readers: db-introspect -semantic
// still answers, the candidate for the non-colliding table survives, the
// colliding pair is named with a reason, and the provenance is the saved
// snapshot's own.
func TestTheSavedObservationReadersNameTheCollisionAndKeepTheRest(t *testing.T) {
	observed := writeCollisionSnapshot(t)

	var out bytes.Buffer
	if err := runDBIntrospectSnapshot(observed, &out, true, false); err != nil {
		t.Fatalf("a saved observation with a colliding pair must still be readable: %v", err)
	}
	var introspected struct {
		Provenance struct {
			Source string `json:"source"`
		} `json:"provenance"`
		Namespace struct {
			Data []struct {
				ID         string `json:"id"`
				Attributes []struct {
					Symbol string `json:"symbol"`
				} `json:"attributes"`
			} `json:"data"`
		} `json:"namespace"`
		Diagnostics []struct {
			Code    string `json:"code"`
			Table   string `json:"table"`
			Message string `json:"message"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(out.Bytes(), &introspected); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	// Item 2: a saved observation must not claim to have been read live.
	if introspected.Provenance.Source != schematosemantic.SavedSnapshotSource {
		t.Fatalf("provenance=%q, want %q", introspected.Provenance.Source, schematosemantic.SavedSnapshotSource)
	}

	// Only the non-colliding table keeps a candidate, and it carries its own
	// columns. The expectation names the table and the columns; it does not read
	// them from the reader.
	if len(introspected.Namespace.Data) != 1 {
		t.Fatalf("candidates=%d, want 1 (public.customers)", len(introspected.Namespace.Data))
	}
	candidate := introspected.Namespace.Data[0]
	if candidate.ID != "public_customers" {
		t.Fatalf("candidate id=%q, want public_customers", candidate.ID)
	}
	columns := map[string]bool{}
	for _, attribute := range candidate.Attributes {
		columns[attribute.Symbol] = true
	}
	if !columns["customer_id"] || !columns["customer_name"] || columns["amount"] {
		t.Fatalf("candidate columns=%v, want customer_id and customer_name only", columns)
	}

	// The colliding pair is named with a reason, both physical names in one message.
	named := map[string]string{}
	for _, diagnostic := range introspected.Diagnostics {
		if diagnostic.Code == schematosemantic.CandidateDataIDCollides {
			named[diagnostic.Table] = diagnostic.Message
		}
	}
	if _, ok := named["a.b_c"]; !ok {
		t.Fatalf("a.b_c is not named: %v", named)
	}
	if _, ok := named["a_b.c"]; !ok {
		t.Fatalf("a_b.c is not named: %v", named)
	}
	if !strings.Contains(named["a.b_c"], "a.b_c") || !strings.Contains(named["a.b_c"], "a_b.c") {
		t.Fatalf("the reason does not name both physical tables: %q", named["a.b_c"])
	}

	// -semantic-source renders the same partial candidate model: the source must
	// not carry a Data for the refused pair, because a rendered Data whose columns
	// belong to another table would be a declaration the product would accept
	// without the collision ever being visible.
	var source bytes.Buffer
	if err := runDBIntrospectSnapshot(observed, &source, true, true); err != nil {
		t.Fatalf("render the same saved observation as source: %v", err)
	}
	if !strings.Contains(source.String(), "public.customers") && !strings.Contains(source.String(), "customers") {
		t.Fatalf("the rendered source does not carry the non-colliding table:\n%s", source.String())
	}
	if strings.Contains(source.String(), "b_c") {
		t.Fatalf("the rendered source carries a refused table:\n%s", source.String())
	}
}

// TestThePlanAndCandidateReadTheSameCollision is the plan-side half: the plan
// keeps both colliding tables as rows (they were observed), refuses their
// candidates, and the model-candidate aspect reads the same refusal. It also
// pins the observation kind on this entry.
func TestThePlanAndCandidateReadTheSameCollision(t *testing.T) {
	root := writeCollisionWorkspace(t)
	observed := writeCollisionSnapshot(t)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", string(adoptionAspectModel), "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result struct {
			Provenance struct {
				Source string `json:"source"`
			} `json:"provenance"`
			Tables []adoption.TableCandidate `json:"tables"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.Result.Provenance.Source != schematosemantic.SavedSnapshotSource {
		t.Fatalf("provenance=%q, want %q", envelope.Result.Provenance.Source, schematosemantic.SavedSnapshotSource)
	}
	rows := map[string]adoption.TableCandidate{}
	for _, row := range envelope.Result.Tables {
		rows[row.Table] = row
	}
	if len(rows) != 3 {
		t.Fatalf("rows=%d, want 3", len(rows))
	}
	for _, table := range []string{"a.b_c", "a_b.c"} {
		row := rows[table]
		if row.Data != nil {
			t.Fatalf("%s received a candidate model", table)
		}
		found := false
		for _, diagnostic := range row.Diagnostics {
			if diagnostic == schematosemantic.CandidateDataIDCollides {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s diagnostics=%v, want %q", table, row.Diagnostics, schematosemantic.CandidateDataIDCollides)
		}
	}
	customers := rows["public.customers"]
	if customers.Data == nil {
		t.Fatalf("public.customers lost its candidate: reasons=%v", customers.Reasons)
	}
}
