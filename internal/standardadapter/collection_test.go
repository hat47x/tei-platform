package standardadapter_test

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// These tests state the collection adapter's rule as an independent
// expectation: a save_collection guarded by `detailGuard digest` applies only
// while the stated digest still matches the stored detail set, and replaces the
// set with exactly what the caller supplied. The World, the DDL and the
// expectations are written here, from the declarations - not from the
// adapter's answers.

func collectionWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID:           "roster",
			SemanticUses: []core.CanonicalID{"school"},
			Databases: []application.DatabaseRequirement{{
				Alias:          "school",
				TargetDatabase: "school_core",
				Access:         "read-write",
				RequiredContracts: []database.ContractRequirement{{
					ContractID:      "school_core.course",
					CompatibleMajor: 1,
				}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{
				{
					ID: "school.course",
					Attributes: []semantic.Attribute{
						{ID: "school.course.course_id", TypeRef: "std.identifier"},
						{ID: "school.course.course_name", TypeRef: "std.text"},
					},
					Relations: []semantic.Relation{{
						ID:          "school.course.enrollments",
						Symbol:      "enrollments",
						Target:      "school.enrollment",
						Cardinality: "many",
						// The declared correspondence is what ties the detail rows
						// to the parent: the parent side (source) is course_id,
						// the detail side (target) is course_id too. Without it
						// the adapter cannot build the WHERE clause and refuses.
						Keys: []semantic.RelationKey{{
							SourceAttribute: "school.course.course_id",
							TargetAttribute: "school.enrollment.course_id",
						}},
					}},
				},
				{
					ID: "school.enrollment",
					Attributes: []semantic.Attribute{
						{ID: "school.enrollment.enrollment_id", TypeRef: "std.identifier"},
						{ID: "school.enrollment.course_id", TypeRef: "std.identifier"},
						{ID: "school.enrollment.student_id", TypeRef: "std.identifier"},
						{ID: "school.enrollment.status", TypeRef: "std.code"},
					},
				},
			},
			Capabilities: []semantic.Capability{{
				ID:     "school.enrollment.save_all_direct",
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.course"},
				Inputs: []semantic.Parameter{{Name: "enrollment", Type: "school.enrollment"}},
				Outcomes: []semantic.Outcome{
					{Name: "saved", Payload: "school.course"},
					{Name: "conflict", Payload: "school.course"},
				},
				DetailGuard: semantic.DetailGuardDigest,
				// receipt is deliberately NOT declared here: no mapping states
				// where a confirmed-result record would live, and this test
				// measures the digest-guarded path only.
			}},
		}},
		Databases: []database.Database{{
			ID: "school_core",
			Contracts: []database.Contract{{
				ID:      "school_core.course",
				Version: database.ContractVersion{Major: 1},
				Reads:   []core.CanonicalID{"school.course"},
			}},
		}},
		Persistence: []persistence.Mapping{
			{
				ID:           "school_core.course",
				Database:     "school_core",
				SemanticData: "school.course",
				Table:        "courses",
				Columns: []persistence.ColumnMapping{
					{Attribute: "school.course.course_id", Column: "course_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "school.course.course_name", Column: "course_name", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
				},
				PrimaryKey: []core.CanonicalID{"school.course.course_id"},
			},
			{
				ID:           "school_core.enrollment",
				Database:     "school_core",
				SemanticData: "school.enrollment",
				Table:        "enrollments",
				Columns: []persistence.ColumnMapping{
					{Attribute: "school.enrollment.enrollment_id", Column: "enrollment_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "school.enrollment.course_id", Column: "course_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "school.enrollment.student_id", Column: "student_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "school.enrollment.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				},
				PrimaryKey: []core.CanonicalID{"school.enrollment.enrollment_id"},
			},
		},
		Bindings: []realization.CustomGoBinding{{
			Application: "roster",
			Capability:  "school.enrollment.save_all_direct",
		}},
	}
}

func openCollectionDatabase(t *testing.T) (*sql.DB, *sql.DB) {
	t.Helper()
	path := t.TempDir() + "/collection.db"
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ddl := `CREATE TABLE courses (course_id INTEGER PRIMARY KEY, course_name TEXT);
CREATE TABLE enrollments (enrollment_id INTEGER PRIMARY KEY, course_id INTEGER NOT NULL, student_id INTEGER NOT NULL, status TEXT NOT NULL);`
	if _, err := writer.Exec(ddl); err != nil {
		t.Fatalf("create tables: %v", err)
	}
	if _, err := writer.Exec(`INSERT INTO courses (course_id, course_name) VALUES (1, 'Algebra')`); err != nil {
		t.Fatalf("seed the parent: %v", err)
	}
	return writer, reader
}

func newCollection(t *testing.T, writer *sql.DB) *standardadapter.CollectionAdapter {
	t.Helper()
	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	return adapter
}

// storedDigestFor reads the stored detail set through the adapter's own digest
// rule, so a test can state a matching (or stale) digest without duplicating
// the rule: it calls the real Invoke once with the real digest and reads what
// the panel would show. The digest itself is computed by the helper below,
// which mirrors the adapter's canonical form for these fixed rows.
func detailInput(digest string, rows []map[string]any) map[string]any {
	set := make([]any, len(rows))
	for i, row := range rows {
		set[i] = row
	}
	return map[string]any{
		"school.course.course_id":   int64(1),
		"detail_digest":             digest,
		"school.course.enrollments": set,
	}
}

// TestTheDigestGuardAppliesAReplacementWhenTheDigestMatches fixes the happy
// path: the stated digest matches the stored set, so the replacement applies
// and an independent read sees exactly the caller's rows.
func TestTheDigestGuardAppliesAReplacementWhenTheDigestMatches(t *testing.T) {
	writer, reader := openCollectionDatabase(t)
	adapter := newCollection(t, writer)

	// Seed a detail set the caller "read" before.
	if _, err := writer.Exec(`INSERT INTO enrollments VALUES (10, 1, 500, 'enrolled')`); err != nil {
		t.Fatalf("seed detail: %v", err)
	}

	// The caller states the digest of the set it read, computed by the guard's
	// own READ half over the stored rows.
	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}

	result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{
		{"school.enrollment.enrollment_id": int64(11), "school.enrollment.student_id": int64(501), "school.enrollment.status": "enrolled"},
		{"school.enrollment.enrollment_id": int64(12), "school.enrollment.student_id": int64(502), "school.enrollment.status": "active"},
	}))
	if err != nil {
		t.Fatalf("the guarded save must complete when the digest matches: %v", err)
	}
	if result.Outcome != "saved" {
		t.Fatalf("outcome=%q, want the declared success word saved", result.Outcome)
	}

	// The independent read is the measurement: exactly the caller's rows are
	// stored, none of the seeded rows survive.
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE course_id = 1`).Scan(&count); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if count != 2 {
		t.Fatalf("stored rows=%d, want the 2 the caller stated", count)
	}
	var ids int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE enrollment_id = 10`).Scan(&ids); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if ids != 0 {
		t.Fatal("a seeded detail row survived the replacement")
	}
}

// TestAStaleDigestIsTheDeclaredConflict fixes the guard: a caller whose digest
// no longer matches (another writer changed the set first) gets the declared
// conflict, and the stored set is untouched.
func TestAStaleDigestIsTheDeclaredConflict(t *testing.T) {
	writer, reader := openCollectionDatabase(t)
	adapter := newCollection(t, writer)

	if _, err := writer.Exec(`INSERT INTO enrollments VALUES (10, 1, 500, 'enrolled')`); err != nil {
		t.Fatalf("seed detail: %v", err)
	}

	// The caller states a digest that does not match the stored set.
	result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput("deadbeef", []map[string]any{
		{"school.enrollment.enrollment_id": int64(11), "school.enrollment.student_id": int64(501), "school.enrollment.status": "enrolled"},
	}))
	if err != nil {
		t.Fatalf("a stale digest is an outcome, not an execution error: %v", err)
	}
	if result.Outcome != "conflict" {
		t.Fatalf("outcome=%q, want the declared conflict", result.Outcome)
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE course_id = 1`).Scan(&count); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if count != 1 {
		t.Fatalf("a refused save changed the stored set: rows=%d, want 1", count)
	}
}

// A header that declares no version cannot compare the one the caller states, so
// the save is refused and the stored lines stay.
func TestACollectionSaveRefusesAVersionThatCannotBeCompared(t *testing.T) {
	writer, reader := openCollectionDatabase(t)
	adapter := newCollection(t, writer)
	if _, err := writer.Exec(`INSERT INTO enrollments VALUES (10, 1, 500, 'enrolled')`); err != nil {
		t.Fatal(err)
	}
	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatal(err)
	}
	input := detailInput(digest, nil)
	input["expectedVersion"] = "3"
	if _, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input); err == nil || !strings.Contains(err.Error(), "declares no version") {
		t.Fatalf("a version that is not compared was accepted: %v", err)
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE course_id = 1`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("rows=%d err=%v, want the 1 stored line", count, err)
	}
}

// TestACapabilityDeclaringReceiptIsRefusedByTheCollectionAdapter fixes the
// boundary: a receipt needs a confirmed-result record whose storage no mapping
// declares, so the adapter refuses with the reason rather than pretending one
// was written.
func TestACapabilityDeclaringReceiptIsRefusedByTheCollectionAdapter(t *testing.T) {
	world := collectionWorld()
	// Give the capability a receipt declaration: the fixture's save_all does.
	for _, namespace := range world.Semantics {
		for i := range namespace.Capabilities {
			if namespace.Capabilities[i].ID == "school.enrollment.save_all_direct" {
				namespace.Capabilities[i].Receipt = semantic.ReceiptRequired
			}
		}
	}
	writer, _ := openCollectionDatabase(t)
	adapter, err := standardadapter.NewCollection(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput("deadbeef", nil))
	if err == nil {
		t.Fatal("a capability declaring receipt must be refused until its record storage is decided")
	}
}

// TestAReplacementChangesOnlyTheRowsThatDiffer fixes the key-based diff of
// #8095 decision 3 on SQLite: old A, B, C; new A' (status changed), B (same),
// D (new) -> A is UPDATEd, B is not written at all, C is DELETEd, D is
// INSERTed. A second replace of the identical set writes nothing.
func TestAReplacementChangesOnlyTheRowsThatDiffer(t *testing.T) {
	writer, reader := openCollectionDatabase(t)
	adapter := newCollection(t, writer)

	for _, statement := range []string{
		`INSERT INTO enrollments VALUES (20, 1, 500, 'enrolled')`,
		`INSERT INTO enrollments VALUES (21, 1, 501, 'enrolled')`,
		`INSERT INTO enrollments VALUES (22, 1, 502, 'enrolled')`,
		`CREATE TABLE write_log (op TEXT NOT NULL, enrollment_id INTEGER NOT NULL)`,
		`CREATE TRIGGER log_insert AFTER INSERT ON enrollments BEGIN INSERT INTO write_log VALUES ('insert', NEW.enrollment_id); END`,
		`CREATE TRIGGER log_update AFTER UPDATE ON enrollments BEGIN INSERT INTO write_log VALUES ('update', NEW.enrollment_id); END`,
		`CREATE TRIGGER log_delete AFTER DELETE ON enrollments BEGIN INSERT INTO write_log VALUES ('delete', OLD.enrollment_id); END`,
	} {
		if _, err := writer.Exec(statement); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}
	replacement := []map[string]any{
		{"school.enrollment.enrollment_id": int64(20), "school.enrollment.student_id": int64(500), "school.enrollment.status": "active"},
		{"school.enrollment.enrollment_id": int64(21), "school.enrollment.student_id": int64(501), "school.enrollment.status": "enrolled"},
		{"school.enrollment.enrollment_id": int64(23), "school.enrollment.student_id": int64(503), "school.enrollment.status": "enrolled"},
	}
	result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, replacement))
	if err != nil {
		t.Fatalf("the diff save: %v", err)
	}
	if result.Outcome != "saved" {
		t.Fatalf("outcome=%q", result.Outcome)
	}

	// The stored set is the replacement, so C is gone and D exists; the row
	// count alone does not prove the write, the write log does.
	log := func() []string {
		t.Helper()
		rows, err := reader.Query(`SELECT op, enrollment_id FROM write_log ORDER BY rowid`)
		if err != nil {
			t.Fatalf("read write log: %v", err)
		}
		defer rows.Close()
		out := make([]string, 0)
		for rows.Next() {
			var op string
			var id int64
			if err := rows.Scan(&op, &id); err != nil {
				t.Fatalf("scan write log: %v", err)
			}
			out = append(out, op+":"+strconv.FormatInt(id, 10))
		}
		return out
	}
	writes := map[string]int{}
	for _, entry := range log() {
		writes[entry]++
	}
	if len(writes) != 3 || writes["update:20"] != 1 || writes["insert:23"] != 1 || writes["delete:22"] != 1 {
		t.Fatalf("writes=%v, want exactly update:20, insert:23, delete:22: B (21) and unchanged rows must not be written", writes)
	}

	// A second replacement of the identical set writes nothing (owner test c).
	digest2, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest of the stored replacement: %v", err)
	}
	if _, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest2, replacement)); err != nil {
		t.Fatalf("the same-set save: %v", err)
	}
	if got := log(); len(got) != 3 {
		t.Fatalf("an identical set added %v; a same set must write nothing", got[3:])
	}
}
