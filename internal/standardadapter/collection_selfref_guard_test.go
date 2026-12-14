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
	if !detailIsSelfReferencing(selfReferencing, persistence.Mapping{ID: "school.enrollment"}) {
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
	if detailIsSelfReferencing(plain, persistence.Mapping{ID: "school.enrollment"}) {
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
	if detailIsSelfReferencing(parentSide, persistence.Mapping{ID: "school.enrollment"}) {
		t.Fatal("a parent-side relation was taken as a self-reference of the detail Data")
	}
}
