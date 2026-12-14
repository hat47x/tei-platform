package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/schematosemantic"
)

// #8286 B1 against a real PostgreSQL catalogue. The unit tests build the
// snapshot by hand; this one proves the names that collide are the names a real
// introspection reports, so the fix is written against the database rather than
// against a fixture the test chose.
//
// The database is confirmed disposable before any DDL, exactly as the other
// real-PostgreSQL suites in this package are: the schema names below would
// otherwise be created inside a database somebody else is using.

// collisionSchema and collisionSecondSchema are two legal PostgreSQL names whose
// qualified spellings collide after the candidate naming rule: both derive
// tei_b1_collision_case.
const (
	collisionSchema       = "tei_b1"
	collisionSecondSchema = "tei_b1_collision"
	collisionThirdSchema  = "tei_b1_collision_case"
	collisionDatabaseName = "tei_three_element_e2e"
)

func TestTheCollisionIsRefusedFromARealPostgresCatalog(t *testing.T) {
	dsn := os.Getenv("TEI_ADOPTION_EXAMPLE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADOPTION_EXAMPLE_PG_DSN unset")
	}
	if os.Getenv("TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED") != collisionDatabaseName {
		t.Fatalf("refusing to create the collision fixture without the explicit disposable "+
			"database confirmation (want TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED=%s)", collisionDatabaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != collisionDatabaseName {
		t.Fatalf("connected to %q, want %q", actual, collisionDatabaseName)
	}

	// The fixture is the review's counterexample in real PostgreSQL: schema
	// tei_b1 holds collision_case, schema tei_b1_collision holds case, and the
	// candidate naming rule derives tei_b1_collision_case for both. The second
	// table's d_e also collides with the third table's e.
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + collisionSchema + " CASCADE",
		"DROP SCHEMA IF EXISTS " + collisionSecondSchema + " CASCADE",
		"DROP SCHEMA IF EXISTS " + collisionThirdSchema + " CASCADE",
		"CREATE SCHEMA " + collisionSchema,
		"CREATE SCHEMA " + collisionSecondSchema,
		"CREATE SCHEMA " + collisionThirdSchema,
		"CREATE TABLE " + collisionSchema + ".collision_case (id bigint PRIMARY KEY, amount bigint NOT NULL)",
		"CREATE TABLE " + collisionSecondSchema + ".case (id bigint PRIMARY KEY, customer_name text NOT NULL, d_e bigint NOT NULL)",
		"CREATE TABLE " + collisionThirdSchema + ".d (e bigint PRIMARY KEY)",
		"CREATE TABLE " + collisionSchema + ".customers (customer_id bigint PRIMARY KEY, customer_name text NOT NULL)",
		"CREATE TABLE " + collisionSchema + ".orders (order_id bigint PRIMARY KEY, case_id bigint NOT NULL REFERENCES " + collisionSecondSchema + ".case (id), d_id bigint NOT NULL REFERENCES " + collisionThirdSchema + ".d (e), customer_id bigint NOT NULL REFERENCES " + collisionSchema + ".customers (customer_id))",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the collision fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range []string{
			"DROP SCHEMA IF EXISTS " + collisionSchema + " CASCADE",
			"DROP SCHEMA IF EXISTS " + collisionSecondSchema + " CASCADE",
			"DROP SCHEMA IF EXISTS " + collisionThirdSchema + " CASCADE",
		} {
			if _, err := db.ExecContext(context.Background(), statement); err != nil {
				t.Logf("could not drop the collision fixture: %v", err)
			}
		}
	})

	// The observation is the real catalogue read: the colliding names come from
	// PostgreSQL, not from the test.
	snapshot, err := introspectPostgresAs(ctx, dsn, "sales_core")
	if err != nil {
		t.Fatalf("introspect the real catalogue: %v", err)
	}
	present := map[string]bool{}
	for _, table := range snapshot.Tables {
		present[table.QualifiedName()] = true
	}
	for _, want := range []string{
		collisionSchema + ".collision_case",
		collisionSecondSchema + ".case",
		collisionThirdSchema + ".d",
		collisionSchema + ".customers",
		collisionSchema + ".orders",
	} {
		if !present[want] {
			t.Fatalf("the real catalogue read did not report %s; tables=%v", want, present)
		}
	}

	// The live entry names the live read, and it still answers: an identity
	// collision is not a reason to refuse the whole database.
	var live bytes.Buffer
	if err := runDBIntrospect(ctx, "postgres", dsn, &live, true, false); err != nil {
		t.Fatalf("the live semantic read must answer for a real database with colliding identities: %v", err)
	}
	var liveResult struct {
		Provenance struct {
			Source string `json:"source"`
		} `json:"provenance"`
	}
	if err := json.Unmarshal(live.Bytes(), &liveResult); err != nil {
		t.Fatalf("the live read is not JSON: %v", err)
	}
	if liveResult.Provenance.Source != "live-introspection" {
		t.Fatalf("live provenance=%q, want live-introspection", liveResult.Provenance.Source)
	}

	// The saved entry reads the same observation, names the saved snapshot, and
	// refuses all three collision participants.
	snapshotPath := filepath.Join(t.TempDir(), "observed.json")
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("encode the observation: %v", err)
	}
	if err := os.WriteFile(snapshotPath, raw, 0o644); err != nil {
		t.Fatalf("write the observation: %v", err)
	}

	var saved bytes.Buffer
	if err := runDBIntrospectSnapshot(snapshotPath, &saved, true, false); err != nil {
		t.Fatalf("the saved semantic read must answer: %v", err)
	}
	var savedResult struct {
		Provenance struct {
			Source             string `json:"source"`
			ContentFingerprint string `json:"contentFingerprint"`
		} `json:"provenance"`
		Namespace struct {
			Data []struct {
				ID        string `json:"id"`
				Relations []struct {
					Target string `json:"target"`
					Keys   []struct {
						SourceAttribute string `json:"sourceAttribute"`
						TargetAttribute string `json:"targetAttribute"`
					} `json:"keys"`
				} `json:"relations"`
				Attributes []struct {
					ID     string `json:"id"`
					Symbol string `json:"symbol"`
				} `json:"attributes"`
			} `json:"data"`
		} `json:"namespace"`
		Diagnostics []struct {
			Code    string `json:"code"`
			Table   string `json:"table"`
			Column  string `json:"column"`
			Message string `json:"message"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(saved.Bytes(), &savedResult); err != nil {
		t.Fatalf("the saved read is not JSON: %v\n%s", err, saved.String())
	}
	if savedResult.Provenance.Source != schematosemantic.SavedSnapshotSource {
		t.Fatalf("saved provenance=%q, want %q", savedResult.Provenance.Source, schematosemantic.SavedSnapshotSource)
	}

	// Independent expectation: exactly the two non-colliding tables keep a
	// candidate (the shared database may hold other tables, so the check is by
	// name, not by count).
	kept := map[string][]string{}
	for _, data := range savedResult.Namespace.Data {
		if data.ID == "tei_b1_orders" {
			if len(data.Relations) != 1 {
				t.Fatalf("orders must keep only its customer relation: %+v", data.Relations)
			}
			rel := data.Relations[0]
			if rel.Target != "tei_b1_customers" || len(rel.Keys) != 1 ||
				rel.Keys[0].SourceAttribute != "tei_b1_orders_customer_id" ||
				rel.Keys[0].TargetAttribute != "tei_b1_customers_customer_id" {
				t.Fatalf("orders customer relation = %+v", rel)
			}
			found := false
			for _, attr := range data.Attributes {
				if attr.Symbol == "customer_id" && attr.ID == "tei_b1_orders_customer_id" {
					found = true
				}
			}
			if !found {
				t.Fatal("orders lost the customer_id attribute")
			}
		}
		columns := make([]string, 0, len(data.Attributes))
		for _, attribute := range data.Attributes {
			columns = append(columns, attribute.Symbol)
		}
		kept[data.ID] = columns
	}
	if _, ok := kept["tei_b1_customers"]; !ok {
		t.Fatalf("the non-colliding tei_b1.customers lost its candidate; kept=%v", kept)
	}
	if _, ok := kept["tei_b1_orders"]; !ok {
		t.Fatalf("the non-colliding tei_b1.orders lost its candidate; kept=%v", kept)
	}
	if columns, ok := kept["tei_b1_collision_case"]; ok {
		t.Fatalf("the colliding identity was kept with columns %v; one table's candidate would answer for the other", columns)
	}
	if _, ok := kept["tei_b1_collision_case_d"]; ok {
		t.Fatal("the attribute-only collision participant was projected")
	}
	if columns := kept["tei_b1_customers"]; !containsAll(columns, "customer_id", "customer_name") {
		t.Fatalf("tei_b1.customers columns=%v, want customer_id and customer_name", columns)
	}

	// Both physical names are in the reason, from a real catalogue read.
	named := map[string]string{}
	for _, diagnostic := range savedResult.Diagnostics {
		if diagnostic.Code == schematosemantic.CandidateDataIDCollides {
			named[diagnostic.Table] = diagnostic.Message
		}
	}
	for _, want := range []string{collisionSchema + ".collision_case", collisionSecondSchema + ".case"} {
		message, ok := named[want]
		if !ok {
			t.Fatalf("%s is not named as colliding: %v", want, named)
		}
		if !strings.Contains(message, collisionSchema+".collision_case") || !strings.Contains(message, collisionSecondSchema+".case") {
			t.Fatalf("the reason does not name both physical tables: %q", message)
		}
	}

	// A Data-refused table can still collide by attribute with another table.
	attributeRefusals := map[string]string{}
	targetRefusals := map[string]int{}
	for _, d := range savedResult.Diagnostics {
		if d.Code == schematosemantic.CandidateAttributeIDCollides && (d.Column == "d_e" || d.Column == "e") {
			attributeRefusals[d.Table] = d.Message
		}
		if d.Code == schematosemantic.RelationTargetNotProjected && d.Table == collisionSchema+".orders" {
			if strings.Contains(d.Message, " references "+collisionSchema+".customers,") {
				t.Fatalf("the unaffected customer FK was refused: %s", d.Message)
			}
			for _, target := range []string{collisionSecondSchema + ".case", collisionThirdSchema + ".d"} {
				if strings.Contains(d.Message, " references "+target+", which was not projected:") {
					targetRefusals[target]++
				}
			}
		}
	}
	for _, target := range []string{collisionSecondSchema + ".case", collisionThirdSchema + ".d"} {
		if !strings.Contains(attributeRefusals[target], collisionSecondSchema+".case") ||
			!strings.Contains(attributeRefusals[target], collisionThirdSchema+".d") ||
			targetRefusals[target] != 1 {
			t.Fatalf("missing attribute or FK refusal for %s: %v / %v", target, attributeRefusals, targetRefusals)
		}
	}

	// The adoption reader consumes the very same saved catalogue, not a
	// second hand-built observation.
	var plan bytes.Buffer
	code, err := adoptionPlanJSON(&plan, writeCollisionWorkspace(t), pathList{snapshotPath}, "", string(adoptionAspectModel), "", 0)
	if err != nil || code != 0 {
		t.Fatalf("adoption plan: code=%d err=%v body=%s", code, err, plan.String())
	}
	var envelope struct {
		Result struct {
			Tables     []adoption.TableCandidate  `json:"tables"`
			Provenance schematosemantic.Provenance `json:"provenance"`
		} `json:"result"`
	}
	if err := json.Unmarshal(plan.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Result.Provenance.Source != schematosemantic.SavedSnapshotSource ||
		savedResult.Provenance.ContentFingerprint == "" ||
		envelope.Result.Provenance.ContentFingerprint != savedResult.Provenance.ContentFingerprint {
		t.Fatalf("adoption must describe the same saved observation: %+v vs %+v", envelope.Result.Provenance, savedResult.Provenance)
	}
	rows := map[string]adoption.TableCandidate{}
	for _, row := range envelope.Result.Tables {
		rows[row.Table] = row
	}
	for _, target := range []string{collisionSchema + ".collision_case", collisionSecondSchema + ".case", collisionThirdSchema + ".d"} {
		row, found := rows[target]
		if !found || row.Data != nil || row.CandidateData != "" || len(row.Diagnostics) == 0 || len(row.Reasons) == 0 {
			t.Fatalf("adoption must retain the observation without a candidate for %s: %+v", target, row)
		}
	}
	for _, target := range []string{collisionSchema + ".customers", collisionSchema + ".orders"} {
		row, found := rows[target]
		if !found || row.Data == nil {
			t.Fatalf("adoption lost the unrelated candidate for %s: %+v", target, row)
		}
	}

	orders := rows[collisionSchema+".orders"].Data
	if len(orders.Relations) != 1 || orders.Relations[0].Target != "tei_b1_customers" ||
		len(orders.Relations[0].Keys) != 1 ||
		orders.Relations[0].Keys[0].SourceAttribute != "tei_b1_orders_customer_id" ||
		orders.Relations[0].Keys[0].TargetAttribute != "tei_b1_customers_customer_id" {
		t.Fatalf("adoption must preserve the same customer relation: %+v", orders.Relations)
	}

	// A foreign key into the refused table is reported rather than emitted: the
	// rendered source must not declare a relation to a candidate that is absent.
	if columns, ok := kept["tei_b1_orders"]; ok && len(columns) == 0 {
		t.Fatalf("tei_b1.orders has no columns: %v", kept)
	}
	var source bytes.Buffer
	if err := runDBIntrospectSnapshot(snapshotPath, &source, true, true); err != nil {
		t.Fatalf("render the saved observation: %v", err)
	}
	if strings.Contains(source.String(), collisionSecondSchema+".case") {
		t.Fatalf("the rendered source carries a refused table:\n%s", source.String())
	}
}
