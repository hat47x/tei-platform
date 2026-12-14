package standardadapter

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// TestASelfReferencingDetailKeepsTheRowByRowPath states the guard the batched
// write needs (#8796): a detail Data whose relation targets itself can carry an
// immediate foreign key from one row to another row of the same table, so the
// order rows are written in is part of the outcome. The adapter must therefore
// not batch that detail set; the guard is asked directly so a later change
// cannot drop it silently.
func TestASelfReferencingDetailKeepsTheRowByRowPath(t *testing.T) {
	check := func(world ir.World) bool {
		t.Helper()
		world.Persistence = []persistence.Mapping{{
			ID: "storage.enrollment", SemanticData: "school.enrollment",
		}}
		adapter := CollectionAdapter{World: world}
		mapping, err := adapter.mappingFor("school.enrollment")
		if err != nil {
			t.Fatal(err)
		}
		if mapping.ID == mapping.SemanticData {
			t.Fatal("fixture must distinguish Mapping and Data identities")
		}
		return detailIsSelfReferencing(world, mapping)
	}
	selfReferencing := ir.World{Semantics: []semantic.Namespace{{
		ID: "school",
		Data: []semantic.Data{{
			ID: "school.enrollment",
			Relations: []semantic.Relation{{
				ID:     "school.enrollment.previous",
				Symbol: "previous",
				Target: "school.enrollment",
			}},
		}},
	}}}
	if !check(selfReferencing) {
		t.Fatal("a relation that targets the same Data was not taken as self-referencing")
	}

	plain := ir.World{Semantics: []semantic.Namespace{{
		ID: "school",
		Data: []semantic.Data{{
			ID: "school.enrollment",
			Relations: []semantic.Relation{{
				ID:     "school.enrollment.student",
				Symbol: "student",
				Target: "school.student",
			}},
		}},
	}}}
	if check(plain) {
		t.Fatal("a World without a self-targeting relation was taken as self-referencing")
	}

	// A relation of ANOTHER Data that happens to target this one is the parent
	// side, not a self-reference.
	parentSide := ir.World{Semantics: []semantic.Namespace{{
		ID: "school",
		Data: []semantic.Data{
			{ID: "school.course", Relations: []semantic.Relation{{
				ID: "school.course.enrollments", Symbol: "enrollments", Target: "school.enrollment",
			}}},
			{ID: "school.enrollment"},
		},
	}}}
	if check(parentSide) {
		t.Fatal("a parent-side relation was taken as a self-reference of the detail Data")
	}
}

func TestUnresolvedDetailDataKeepsTheRowByRowPath(t *testing.T) {
	for _, mapping := range []persistence.Mapping{
		{ID: "storage.enrollment"},
		{ID: "storage.enrollment", SemanticData: "school.missing"},
	} {
		if !detailIsSelfReferencing(ir.World{}, mapping) {
			t.Fatal("unresolved Data must not enable batching")
		}
	}
}

func TestAmbiguousDetailDataKeepsTheRowByRowPath(t *testing.T) {
	// Even when neither candidate declares a self-reference, the adapter
	// cannot establish the unique Data whose relations would justify batching.
	world := ir.World{Semantics: []semantic.Namespace{{
		ID: "school",
		Data: []semantic.Data{
			{ID: "school.enrollment"},
			{ID: "school.enrollment"},
		},
	}}}
	mapping := persistence.Mapping{ID: "storage.enrollment", SemanticData: "school.enrollment"}
	if !detailIsSelfReferencing(world, mapping) {
		t.Fatal("ambiguous Data must not enable batching")
	}
}
