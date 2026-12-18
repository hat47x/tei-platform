package saveunit_test

import (
	"context"
	"errors"
	"testing"

	"tei/internal/saveunit"
)

// These two tests name the digest refusals the owner decision added: a parent
// that does not exist is refused before a digest can represent its absence
// (#8362), and a stored value whose declared storage type has no canonical text
// is refused instead of hashed.

func TestTheDetailDigestRefusesAParentThatDoesNotExist(t *testing.T) {
	_, world, _, store := canonicalizationFixture(t)
	_ = world
	ctx := context.Background()

	_, err := store.ReadDetailDigest(ctx, saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: courseKey("999"),
	})
	if err == nil {
		t.Fatal("a digest was read for a parent that does not exist")
	}
	var saveErr *saveunit.SaveError
	if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_PARENT_MISSING" {
		t.Fatalf("the refusal does not name SAVE_PG_PARENT_MISSING: %v", err)
	}
}

func TestTheDetailDigestRefusesAValueItsStorageCannotCanonicalize(t *testing.T) {
	db, world, _, store := canonicalizationFixture(t)
	_ = store
	ctx := context.Background()

	// The store is rebuilt over the same database with one detail column
	// declaring a storage type that has no canonical text. The mapping shape is
	// otherwise the fixture's, so the refusal is about the value rather than
	// about the table.
	mappings := []saveunit.PostgresStoreMapping{
		{
			Mapping: world.Persistence[0],
			Key:     []saveunit.KeyPart{{Label: "course_id", Attribute: "school.course.course_id"}},
		},
		{
			Mapping: world.Persistence[1],
			Key:     []saveunit.KeyPart{{Label: "enrollment_id", Attribute: "school.enrollment.enrollment_id"}},
		},
	}
	mappings[1].Mapping.Columns[3].Storage = "blob"
	unusable, err := saveunit.NewPostgresStore(db, irSemanticWorld{world: world}, mappings)
	if err != nil {
		t.Fatalf("build the store with an unusable storage type: %v", err)
	}

	_, err = unusable.ReadDetailDigest(ctx, saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: courseKey("1"),
	})
	if err == nil {
		t.Fatal("a digest was read for a value whose storage has no canonical text")
	}
	var saveErr *saveunit.SaveError
	if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_DIGEST_VALUE" {
		t.Fatalf("the refusal does not name SAVE_PG_DIGEST_VALUE: %v", err)
	}
}

// TestAnExtraPhysicalColumnDoesNotReachTheDigest fixes the "physical column
// order / surplus columns" expectation of the #8359 review addendum: the digest
// reads the DECLARED attributes only, so a column the model does not declare
// cannot change the value an entry computes. Two entrances that agree only
// because they both read the same wrong column set would fail this.
func TestAnExtraPhysicalColumnDoesNotReachTheDigest(t *testing.T) {
	db, _, _, store := canonicalizationFixture(t)
	ctx := context.Background()

	ref := saveunit.DetailSetRef{
		Relation:  "school.course.enrollments",
		Target:    "school.enrollment",
		Parent:    "school.course",
		ParentKey: courseKey("1"),
	}
	before, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("read the digest: %v", err)
	}
	// A physical column arrives that the persistence mapping does not declare.
	if _, err := db.ExecContext(ctx, `ALTER TABLE public.canon_enrollments ADD COLUMN observer_note text`); err != nil {
		t.Fatalf("add a physical column: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE public.canon_enrollments SET observer_note = 'x' WHERE enrollment_id = 11`); err != nil {
		t.Fatalf("fill the physical column: %v", err)
	}
	after, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("read the digest after the physical column arrived: %v", err)
	}
	if after != before {
		t.Fatalf("an undeclared physical column changed the digest: %s -> %s", before, after)
	}
}
