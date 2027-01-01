package saveunit_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

// canonicalizationWorld is the school roster world, declared once and read by
// BOTH digest halves: the collection adapter's StoredDigest (the Studio read
// entrance's resolver, main) and the generic save unit store's DetailDigest
// (this branch). The declarations are the fixture's, not either
// implementation's answers.
func canonicalizationWorld() ir.World {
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
				ID:          "school.enrollment.save_all_direct",
				Effect:      &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.course"},
				Inputs:      []semantic.Parameter{{Name: "enrollment", Type: "school.enrollment"}},
				DetailGuard: semantic.DetailGuardDigest,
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
				Table:        "public.canon_courses",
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
				Table:        "public.canon_enrollments",
				Columns: []persistence.ColumnMapping{
					{Attribute: "school.enrollment.enrollment_id", Column: "enrollment_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "school.enrollment.course_id", Column: "course_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "school.enrollment.student_id", Column: "student_id", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
					{Attribute: "school.enrollment.status", Column: "status", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
				},
				PrimaryKey: []core.CanonicalID{"school.enrollment.enrollment_id"},
			},
		},
	}
}

// irSemanticWorld adapts an ir.World to the SemanticWorld view the generic
// store reads its declared relation keys from.
type irSemanticWorld struct{ world ir.World }

func (w irSemanticWorld) Semantics() []semantic.Namespace { return w.world.Semantics }

// TestTheStudioReadAndTheSaveunitWriteAgreeOnTheSameDetailSet fixes the state
// after the Owner decision of 2026-12-12 (#8359, option 1): the read half
// (standardadapter.CollectionAdapter.StoredDigest, the resolver the Studio
// digest entrance delegates to) and the write half
// (saveunit.PostgresStore.DetailDigest, what the Saver compares inside its
// transaction) compute ONE canonicalization, so the same stored set yields the
// same digest from both and a digest read through either half can be stated to
// either writer.
//
// This test used to measure a divergence (each half was stable but the values
// differed). That is the history the decision resolved: the measurement is
// kept as its shape, with the expectation flipped to the agreed value.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run TestStudioReadAndSaveunitWriteDigestsDivergeOnTheSameDetailSet -v
func TestTheStudioReadAndTheSaveunitWriteAgreeOnTheSameDetailSet(t *testing.T) {
	db, world, adapter, store := canonicalizationFixture(t)
	_, _ = db, world
	ctx := context.Background()

	studioRead, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest through the collection adapter: %v", err)
	}

	ref := saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: courseKey("1"),
	}
	saveunitWrite, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("read the digest through the generic store: %v", err)
	}

	// Each half is stable across repeated reads: the difference below is the
	// canonicalization, not read noise.
	studioReadAgain, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("re-read the digest through the collection adapter: %v", err)
	}
	if studioReadAgain != studioRead {
		t.Fatalf("the collection adapter's digest is not stable: %q then %q", studioRead, studioReadAgain)
	}
	saveunitWriteAgain, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("re-read the digest through the generic store: %v", err)
	}
	if saveunitWriteAgain != saveunitWrite {
		t.Fatalf("the generic store's digest is not stable: %q then %q", saveunitWrite, saveunitWriteAgain)
	}

	if studioRead == "" || saveunitWrite == "" {
		t.Fatalf("a half returned no digest: adapter=%q store=%q", studioRead, saveunitWrite)
	}
	// The agreed value: the same stored rows, one canonicalization.
	if studioRead != saveunitWrite {
		t.Fatalf("the two halves disagree after the shared canonicalization: adapter=%q store=%q", studioRead, saveunitWrite)
	}
	if !strings.HasPrefix(studioRead, "sha256:") {
		t.Fatalf("the shared digest lost its prefix: %q", studioRead)
	}
	t.Logf("agreed digest: collection adapter (Studio read) = %s; generic store (saveunit write) = %s", studioRead, saveunitWrite)
}

// canonicalizationFixture gates on the disposable database, builds the shared
// real tables and seed, and composes BOTH digest halves over the same
// declarations. Both canonicalization tests run over this one fixture so the
// measured values describe the same stored rows.
func canonicalizationFixture(t *testing.T) (*sql.DB, ir.World, *standardadapter.CollectionAdapter, *saveunit.PostgresStore) {
	t.Helper()
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()

	var current string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&current); err != nil || current != "tei_saveunit_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", current, err)
	}

	world := canonicalizationWorld()
	for _, ddl := range []string{
		`DROP TABLE IF EXISTS public.canon_enrollments`,
		`DROP TABLE IF EXISTS public.canon_courses`,
		`CREATE TABLE public.canon_courses (course_id bigint PRIMARY KEY, course_name text)`,
		`CREATE TABLE public.canon_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id char(5), status text)`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.canon_enrollments`)
		_, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.canon_courses`)
	})
	seed := []string{
		`INSERT INTO public.canon_courses VALUES (1, 'Algebra I')`,
		`INSERT INTO public.canon_enrollments VALUES (11, 1, 's1', 'active')`,
		`INSERT INTO public.canon_enrollments VALUES (12, 1, 's2', 'withdrawn')`,
		`INSERT INTO public.canon_enrollments VALUES (13, 1, 's3', 'active')`,
	}
	for _, statement := range seed {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	adapter, err := standardadapter.NewCollection(world, db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the collection adapter: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, irSemanticWorld{world: world}, []saveunit.PostgresStoreMapping{
		{
			Mapping: world.Persistence[0],
			Key:     []saveunit.KeyPart{{Label: "course_id", Attribute: "school.course.course_id"}},
		},
		{
			Mapping: world.Persistence[1],
			Key:     []saveunit.KeyPart{{Label: "enrollment_id", Attribute: "school.enrollment.enrollment_id"}},
		},
	})
	if err != nil {
		t.Fatalf("build the generic store: %v", err)
	}
	return db, world, adapter, store
}

// TestAStatedStudioDigestAppliesAndAStaleOneConflictsThroughTheGenericSavePath
// fixes the state after the Owner decision of 2026-12-12 (#8359, option 1). A
// digest read through the Studio read entrance, stated back through the generic
// save path, now applies: both halves compute one canonicalization. The control
// save with the generic store's own digest applies too, and the pair proves the
// cross-pairing works in both directions. A digest read before another change
// is still refused as a business conflict and writes nothing.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run TestAStatedStudioDigestAppliesAndAStaleOneConflictsThroughTheGenericSavePath -v
func TestAStatedStudioDigestAppliesAndAStaleOneConflictsThroughTheGenericSavePath(t *testing.T) {
	db, world, adapter, store := canonicalizationFixture(t)
	ctx := context.Background()

	saver := saveunit.NewSaver(
		saveunit.WithStore(store),
		saveunit.WithUnitOfWork(store.UnitOfWork()),
	)

	// A child the control save adds; the key names the row so the save unit
	// says what it means without naming any table or column.
	statedChild := func(id, student string) saveunit.EntityChange {
		return saveunit.EntityChange{
			Data: "school.enrollment", Kind: saveunit.ChangeKindCreate,
			Key: enrollmentKey(id),
			Fields: saveunit.PatchSet{
				"school.enrollment.course_id":  {Value: ptr("1")},
				"school.enrollment.student_id": {Value: ptr(student)},
				"school.enrollment.status":     {Value: ptr("active")},
			},
		}
	}
	guardedUnit := func(digest string, child saveunit.EntityChange) *saveunit.SaveUnit {
		return &saveunit.SaveUnit{
			Application: "roster",
			Pattern:     "roster.course_roster",
			World:       irSemanticWorld{world: world},
			Changes: []saveunit.EntityChange{{
				Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: courseKey("1"),
				Fields: saveunit.PatchSet{"school.course.course_name": {Value: ptr("Algebra I")}},
				Relations: []saveunit.RelationChange{{
					Relation: "school.course.enrollments", Target: "school.enrollment",
					Kind:                 saveunit.ChangeKindUpdate,
					Children:             []saveunit.EntityChange{child},
					ExpectedDetailDigest: digest,
				}},
			}},
		}
	}

	ref := saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: courseKey("1"),
	}

	// 1. Control: the generic store's own digest states cleanly.
	ownDigest, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("read the generic digest: %v", err)
	}
	if _, err := saver.Save(ctx, guardedUnit(ownDigest, statedChild("21", "s21"))); err != nil {
		t.Fatalf("a save stating the generic store's own digest was refused: %v", err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `select count(*) from public.canon_enrollments where enrollment_id = 21`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("the control save did not write its row: count=%d err=%v", count, err)
	}

	// 2. The cross-pairing: a FRESH Studio read of the current set is the same
	// value as the generic store's read, and a save stating it applies.
	studioDigest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest through the collection adapter: %v", err)
	}
	nowDigest, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("re-read the generic digest: %v", err)
	}
	if studioDigest != nowDigest {
		t.Fatalf("the two halves disagree on the current set: adapter=%q store=%q", studioDigest, nowDigest)
	}
	if _, err := saver.Save(ctx, guardedUnit(studioDigest, statedChild("22", "s22"))); err != nil {
		t.Fatalf("a save stating the Studio digest was refused after the shared canonicalization: %v", err)
	}
	if err := db.QueryRowContext(ctx, `select count(*) from public.canon_enrollments where enrollment_id = 22`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("the cross-pairing save did not write its row: count=%d err=%v", count, err)
	}

	// 3. A digest that predates a change is refused as a business conflict and
	// writes nothing: the guard still works, it is only one spelling now.
	staleDigest := studioDigest
	if _, err := saver.Save(ctx, guardedUnit(ownDigest, statedChild("23", "s23"))); err == nil {
		t.Fatal("a stale digest was accepted")
	}
	nowDigest, err = store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("re-read the generic digest after the second save: %v", err)
	}
	if nowDigest == staleDigest {
		t.Fatalf("the set did not move, so the stale-digest step proves nothing: %q", nowDigest)
	}
	_, saveErr := saver.Save(ctx, guardedUnit(staleDigest, statedChild("24", "s24")))
	if saveErr == nil {
		t.Fatal("a stale-digest save was accepted")
	}
	var code string
	var se *saveunit.SaveError
	if errors.As(saveErr, &se) {
		code = se.Code
	}
	if code != "SAVE_DETAIL_DIGEST_CONFLICT" {
		t.Fatalf("the stale digest error code=%q (err=%v), want SAVE_DETAIL_DIGEST_CONFLICT", code, saveErr)
	}
	if err := db.QueryRowContext(ctx, `select count(*) from public.canon_enrollments where enrollment_id = 24`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("the refused stale-digest save wrote a row: count=%d err=%v", count, err)
	}
}

func courseKey(id string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "school.course.course_id", Value: id})
}

func enrollmentKey(id string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "school.enrollment.enrollment_id", Value: id})
}
