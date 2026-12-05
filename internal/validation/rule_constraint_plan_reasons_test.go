package validation_test

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// The reasons `UnplannedKindReasons` gives are claims about what the
// persistence model can express. Those claims are the whole value of the
// report: "this kind is not answered because no CHECK constraint can be
// proposed" tells a reader why the gap is there and what would close it.
//
// A claim that nothing keeps true becomes false as the code moves. If the
// persistence model gains a CHECK constraint, the reasons that say it has none
// become wrong — and they would stay wrong silently, because nothing reads
// them. This test reads the reason text beside the fact it talks about, so the
// two cannot drift apart without a failure.

// TestUnplannedKindReasonsMatchThePersistenceModel fixes the reasons against
// the persistence model's actual surface.
func TestUnplannedKindReasonsMatchThePersistenceModel(t *testing.T) {
	reasons, _ := validation.UnplannedKindReasons()

	// The two kinds that name a CHECK constraint as the thing that would
	// enforce them. If the persistence model ever gains one, these reasons
	// must change with it.
	checkDependent := []semantic.ValidationKind{
		semantic.ValidationPositive,
		semantic.ValidationNotAfter,
	}
	hasCheck := persistenceModelHasAConstraintOfKind(t, "check")
	for _, kind := range checkDependent {
		reason := reasons[string(kind)]
		if reason == "" {
			t.Fatalf("kind %q has no reason", kind)
		}
		claimsNoCheck := strings.Contains(reason, "has no CHECK constraint")
		switch {
		case hasCheck && claimsNoCheck:
			t.Fatalf("kind %q says the persistence model has no CHECK constraint to propose, "+
				"but the model now has one; the reason is stale: %q", kind, reason)
		case !hasCheck && !claimsNoCheck:
			t.Fatalf("kind %q does not say what is missing; add the fact that blocks it: %q", kind, reason)
		}
	}

	// no-overlap names an exclusion constraint. The persistence model has no
	// such type either, and the same drift check applies.
	overlapReason := reasons[string(semantic.ValidationNoOverlap)]
	if overlapReason == "" {
		t.Fatal("no-overlap has no reason")
	}
	hasExclusion := persistenceModelHasAConstraintOfKind(t, "exclusion")
	if hasExclusion && strings.Contains(overlapReason, "does not express") {
		t.Fatalf("no-overlap says the persistence model does not express an exclusion constraint, "+
			"but it now does; the reason is stale: %q", overlapReason)
	}

	// operator is decided by an implementation, which is a fact about how the
	// kind works rather than about the persistence model. Its reason must name
	// that, so a later edit cannot quietly turn it into "no constraint kind".
	operatorReason := reasons[string(semantic.ValidationOperator)]
	if !strings.Contains(operatorReason, "implementation") {
		t.Fatalf("operator's reason does not name that an implementation decides it: %q", operatorReason)
	}
}

// persistenceModelHasAConstraintOfKind reports whether any persisted mapping
// type or field describes a constraint of the given kind. It reads the mapping
// structs by reflection, so a field added to the model — a `Checks` slice, an
// `Exclusions` slice — is seen without this test listing the model's fields.
func persistenceModelHasAConstraintOfKind(t *testing.T, kind string) bool {
	t.Helper()
	mapping := reflect.TypeOf(persistence.Mapping{})
	for _, structType := range []reflect.Type{
		mapping,
		reflect.TypeOf(persistence.ColumnMapping{}),
		reflect.TypeOf(persistence.UniqueConstraintMapping{}),
		reflect.TypeOf(persistence.IndexMapping{}),
		reflect.TypeOf(persistence.ForeignKeyMapping{}),
	} {
		for i := 0; i < structType.NumField(); i++ {
			field := structType.Field(i)
			if strings.Contains(strings.ToLower(field.Name), kind) {
				return true
			}
		}
	}
	return false
}
