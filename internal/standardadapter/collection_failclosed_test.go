package standardadapter_test

// These tests fix the fail-closed resolution rule as independent expectations:
// every step of resolving the detail Data, the detail relation, and the FK
// correspondence reads a declaration, and a step that cannot be established is
// a named refusal - never a guess from column names, never a fixed fallback.
// The worlds here are mutations of collectionWorld(): the good path (declared
// correspondence on the parent relation, or the fixture's inverse relation)
// keeps working; everything else refuses.

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/sqlgen"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

func newCollectionWorld(t *testing.T, world ir.World, writer *sql.DB, dialect standardadapter.Dialect) *standardadapter.CollectionAdapter {
	t.Helper()
	adapter, err := standardadapter.NewCollection(world, writer, dialect, "school_core")
	if err != nil {
		t.Fatalf("compose collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	return adapter
}

// mutators operate on the world collectionWorld() builds. The slices are
// addressable, so index assignment mutates the world in place.
func parentRelation(world ir.World) *semantic.Relation {
	return &world.Semantics[0].Data[0].Relations[0]
}

func parentMapping(world ir.World) *persistence.Mapping {
	return &world.Persistence[0]
}

// TestAOneCardinalityRelationIsRefused fixes that a relation the parent
// declares as `one` is not accepted as the detail relation: a save_collection
// replaces a SET, and only a `many` relation names one.
func TestAOneCardinalityRelationIsRefused(t *testing.T) {
	world := collectionWorld()
	parentRelation(world).Cardinality = semantic.CardinalityOne
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, world, writer, sqlitedialect.NewDialect())

	_, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err == nil {
		t.Fatal("a one-cardinality relation must not be accepted as the detail relation")
	}
	if !strings.Contains(err.Error(), "many relation") {
		t.Fatalf("the refusal must name the missing many relation: %v", err)
	}
}

// TestACollectionWithoutADeclaredCorrespondenceIsRefused fixes that a name
// coincidence (the parent's key attribute and a detail column sharing a name)
// is not a declaration: with no correspondence on either side, the adapter
// refuses instead of guessing the FK from column names.
func TestACollectionWithoutADeclaredCorrespondenceIsRefused(t *testing.T) {
	world := collectionWorld()
	parentRelation(world).Keys = nil // and the Enrollment data declares no inverse relation
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, world, writer, sqlitedialect.NewDialect())

	_, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err == nil {
		t.Fatal("a name coincidence must not stand in for a declared correspondence")
	}
	if !strings.Contains(err.Error(), "no declared key correspondence") {
		t.Fatalf("the refusal must name the missing correspondence: %v", err)
	}
}

// The empty set has no rows on which a late type check could fail.
func TestStoredDigestRefusesAnUnusableParentKeyBeforeReadingRows(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	for _, tc := range []struct {
		storage persistence.StorageType
		key     string
		want    string
	}{
		{"", "007", "invalid storage"},
		{"numberish", "007", "invalid storage"},
		{persistence.StorageInt64, "7x", "DETAIL_DIGEST_VALUE_TYPE"},
		{persistence.StorageInt64, "9223372036854775808", "DETAIL_DIGEST_VALUE_TYPE"},
	} {
		world := collectionWorld()
		world.Persistence[1].Columns[1].Storage = tc.storage // school.enrollment.course_id
		adapter := newCollectionWorld(t, world, writer, sqlitedialect.NewDialect())
		_, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", tc.key)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("storage %q key %q: got %v, want %q", tc.storage, tc.key, err, tc.want)
		}
	}
}

// TestACompositeParentKeyIsRefused fixes that a composite parent primary key
// is refused rather than silently identified by its first attribute.
func TestACompositeParentKeyIsRefused(t *testing.T) {
	world := collectionWorld()
	parentMapping(world).PrimaryKey = []core.CanonicalID{"school.course.course_id", "school.course.course_name"}
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, world, writer, sqlitedialect.NewDialect())

	_, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err == nil {
		t.Fatal("a composite parent key must be refused")
	}
	if !strings.Contains(err.Error(), "composite parent key") {
		t.Fatalf("the refusal must name the composite parent key: %v", err)
	}
}

// TestACompositeCorrespondenceIsRefused fixes that a multi-attribute key
// correspondence is refused rather than partially applied.
func TestACompositeCorrespondenceIsRefused(t *testing.T) {
	world := collectionWorld()
	parentRelation(world).Keys = []semantic.RelationKey{
		{SourceAttribute: "school.course.course_id", TargetAttribute: "school.enrollment.course_id"},
		{SourceAttribute: "school.course.course_name", TargetAttribute: "school.enrollment.status"},
	}
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, world, writer, sqlitedialect.NewDialect())

	_, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err == nil {
		t.Fatal("a composite correspondence must be refused")
	}
	if !strings.Contains(err.Error(), "composite correspondence") {
		t.Fatalf("the refusal must name the composite correspondence: %v", err)
	}
}

// TestACorrespondenceOffTheParentPrimaryKeyIsRefused fixes that a
// correspondence whose parent side is not the parent's primary key is refused:
// the detail rows point at the parent's identity, not at any attribute.
func TestACorrespondenceOffTheParentPrimaryKeyIsRefused(t *testing.T) {
	world := collectionWorld()
	parentRelation(world).Keys = []semantic.RelationKey{{
		SourceAttribute: "school.course.course_name", // not the primary key
		TargetAttribute: "school.enrollment.course_id",
	}}
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, world, writer, sqlitedialect.NewDialect())

	_, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err == nil {
		t.Fatal("a correspondence off the parent primary key must be refused")
	}
	if !strings.Contains(err.Error(), "not the parent's primary key") {
		t.Fatalf("the refusal must name the off-key correspondence: %v", err)
	}
}

// ambiguousWorld declares a second many relation from the parent to the same
// detail Data: without a naming input the set is ambiguous.
func ambiguousWorld() ir.World {
	world := collectionWorld()
	world.Semantics[0].Data[0].Relations = append(world.Semantics[0].Data[0].Relations, semantic.Relation{
		ID:          "school.course.enrollmentsArchive",
		Symbol:      "enrollmentsArchive",
		Target:      "school.enrollment",
		Cardinality: semantic.CardinalityMany,
	})
	return world
}

// TestAmbiguousManyRelationsRefuseTheDigestRead fixes that StoredDigest, which
// has no input map to name a relation, refuses when several many relations
// target the same detail Data.
func TestAmbiguousManyRelationsRefuseTheDigestRead(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, ambiguousWorld(), writer, sqlitedialect.NewDialect())

	_, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err == nil {
		t.Fatal("an ambiguous detail relation must refuse the digest read")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("the refusal must name the ambiguity: %v", err)
	}
}

// TestTheInputKeyDisambiguatesAmbiguousRelations fixes the one sanctioned
// disambiguation: the contract names the detail-set field by the relation ID,
// so an input that names exactly one of the relations resolves the guard to it.
// A stated digest that does not match is then the declared conflict - reaching
// that outcome proves the relation resolved.
func TestTheInputKeyDisambiguatesAmbiguousRelations(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, ambiguousWorld(), writer, sqlitedialect.NewDialect())

	input := detailInput("deadbeef", nil)
	input["school.course.enrollments"] = []any{}
	result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
	if err != nil {
		t.Fatalf("an input naming exactly one relation must resolve: %v", err)
	}
	if result.Outcome != "conflict" {
		t.Fatalf("outcome=%q, want the declared conflict (a resolution failure would be an error)", result.Outcome)
	}
}

// TestAmbiguousRelationsWithBothNamesPresentRefuse fixes the boundary of the
// sanctioned disambiguation: an input naming BOTH relations resolves nothing.
func TestAmbiguousRelationsWithBothNamesPresentRefuse(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, ambiguousWorld(), writer, sqlitedialect.NewDialect())

	input := detailInput("deadbeef", nil)
	input["school.course.enrollments"] = []any{}
	input["school.course.enrollmentsArchive"] = []any{}
	_, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
	if err == nil {
		t.Fatal("an input naming both relations must refuse")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("the refusal must name the ambiguity: %v", err)
	}
}

// TestTheFixedShortNameFallbackIsGone fixes that the replacement set is read
// only under the relation ID the contract names: the short display name
// ("enrollments") is not a declaration and is not accepted.
func TestTheFixedShortNameFallbackIsGone(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, collectionWorld(), writer, sqlitedialect.NewDialect())

	input := detailInput("deadbeef", nil)
	input["enrollments"] = []any{}
	delete(input, "school.course.enrollments")
	_, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
	if err == nil {
		t.Fatal("the short name must not be accepted for the detail set")
	}
	if !strings.Contains(err.Error(), "school.course.enrollments") {
		t.Fatalf("the refusal must name the relation ID the contract uses: %v", err)
	}
}

// namedColonDialect implements the Dialect interface with the named-colon
// style this adapter does not compose: an unknown (unsupported) style must be
// refused at statement composition, not lowered to a default that would fail
// at execution with a database error instead of the composition problem it is.
type namedColonDialect struct{}

func (namedColonDialect) Insert(_ context.Context, _ sqlgen.InsertOptions) (sqlgen.SQL, error) {
	return sqlgen.SQL{}, nil
}

func (namedColonDialect) Update(_ context.Context, _ sqlgen.UpdateOptions) (sqlgen.SQL, error) {
	return sqlgen.SQL{}, nil
}

func (namedColonDialect) IsUniqueViolation(_ error) bool { return false }

func (namedColonDialect) PlaceholderStyle() sqlgen.PlaceholderStyle {
	return sqlgen.PlaceholderNamedColon
}

// TestAnUnknownPlaceholderStyleIsRefused fixes that a dialect binding style
// this adapter does not compose is refused with the reason, not silently
// lowered to a default.
func TestAnUnknownPlaceholderStyleIsRefused(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	adapter := newCollectionWorld(t, collectionWorld(), writer, namedColonDialect{})

	input := detailInput("deadbeef", nil)
	input["school.course.enrollments"] = []any{}
	_, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", input)
	if err == nil {
		t.Fatal("an unsupported placeholder style must be refused")
	}
	if !strings.Contains(err.Error(), "named-colon") || !strings.Contains(err.Error(), "positional SQL") {
		t.Fatalf("the refusal must name the style and the supported set: %v", err)
	}
}
