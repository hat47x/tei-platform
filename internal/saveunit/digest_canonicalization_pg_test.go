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

// TestStudioReadAndSaveunitWriteDigestsDivergeOnTheSameDetailSet measures the
// two digest canonicalizations against the SAME real detail set, and fixes the
// divergence that issue #8359 asks the Owner to resolve.
//
// The read half (standardadapter.CollectionAdapter.StoredDigest, the resolver
// the Studio digest entrance delegates to) and the write half
// (saveunit.PostgresStore.DetailDigest, what the Saver compares inside its
// transaction) both SHA-256 the stored detail rows. This test shows each half
// is stable across repeated reads and that their values differ, so a digest
// read through one half cannot be stated to the other.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run TestStudioReadAndSaveunitWriteDigestsDivergeOnTheSameDetailSet -v
func TestStudioReadAndSaveunitWriteDigestsDivergeOnTheSameDetailSet(t *testing.T) {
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
		ParentKey: "course_id=1",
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
	// The measured divergence: the same stored rows, two different digests.
	if studioRead == saveunitWrite {
		t.Fatalf("the two halves agree (%q); the divergence #8359 records no longer holds", studioRead)
	}
	if !strings.HasPrefix(saveunitWrite, "sha256:") {
		t.Fatalf("the generic store's digest lost its prefix: %q", saveunitWrite)
	}
	if strings.HasPrefix(studioRead, "sha256:") {
		t.Fatalf("the collection adapter's digest grew the generic prefix: %q", studioRead)
	}
	t.Logf("measured divergence: collection adapter (Studio read) = %s; generic store (saveunit write) = %s", studioRead, saveunitWrite)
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
		`CREATE TABLE public.canon_enrollments (enrollment_id bigint PRIMARY KEY, course_id bigint NOT NULL, student_id text, status text)`,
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

// TestAStatedStudioDigestConflictsThroughTheGenericSavePath fixes the
// consequence the divergence implies: a digest read through the Studio read
// entrance, stated back through the generic save path, is refused as
// SAVE_DETAIL_DIGEST_CONFLICT even when the detail set has not moved —
// because the two halves canonicalize the rows differently. The control save
// with the generic store's own digest applies. This is the cross-pairing
// #8359 asks the Owner to resolve.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run TestAStatedStudioDigestConflictsThroughTheGenericSavePath -v
func TestAStatedStudioDigestConflictsThroughTheGenericSavePath(t *testing.T) {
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
			Key: "enrollment_id=" + id,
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
				Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: "course_id=1",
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

	// Control: the generic store's own digest states cleanly.
	ref := saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: "course_id=1",
	}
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

	// The consequence: a FRESH Studio read of the now-current set is still
	// refused, because the halves canonicalize differently — the conflict is
	// the pairing, not a stale value.
	studioDigest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest through the collection adapter: %v", err)
	}
	if studioDigest == ownDigest {
		t.Fatalf("the halves agree (%q); the divergence #8359 records no longer holds", studioDigest)
	}
	_, saveErr := saver.Save(ctx, guardedUnit(studioDigest, statedChild("22", "s22")))
	if saveErr == nil {
		t.Fatal("a stated Studio digest was accepted by the generic save path")
	}
	var code string
	var se *saveunit.SaveError
	if errors.As(saveErr, &se) {
		code = se.Code
	}
	if code != "SAVE_DETAIL_DIGEST_CONFLICT" {
		t.Fatalf("the stated Studio digest error code=%q (err=%v), want SAVE_DETAIL_DIGEST_CONFLICT", code, saveErr)
	}
	if err := db.QueryRowContext(ctx, `select count(*) from public.canon_enrollments where enrollment_id = 22`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("the refused cross-pairing save wrote a row: count=%d err=%v", count, err)
	}
}
