package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// worldWithOnDeleteRelation builds the smallest world that reaches the check:
// one Data with a relation that states a policy, and a persistence mapping for
// that Data so the relation has a table the policy would have to reach.
func worldWithOnDeleteRelation(policy string) ir.World {
	dataID := core.CanonicalID("sales.order_line")
	relationID := core.CanonicalID("sales.order_line.order")
	var relations []semantic.Relation
	if policy != "" {
		relations = append(relations, semantic.Relation{
			ID:       relationID,
			Symbol:   "order",
			Target:   core.CanonicalID("sales.order"),
			OnDelete: policy,
		})
	}
	return ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{{
				ID:        dataID,
				Relations: relations,
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.order_line"),
			SemanticData: dataID,
			Table:        "public.od_order_line",
		}},
	}
}

// A relation that states a policy the database never carries is reported. The
// claim under test is the measured one: no foreign key type has a field for the
// policy, and the DDL emits no on delete clause.
func TestOnDeleteIsReportedWhenNoPhysicalLayerCarriesIt(t *testing.T) {
	for _, policy := range []string{"cascade", "restrict", "preserve"} {
		t.Run(policy, func(t *testing.T) {
			w := worldWithOnDeleteRelation(policy)
			out := ValidateRelationOnDeleteCorrespondence(w)
			if len(out) != 1 {
				t.Fatalf("diagnostics=%d, want one for on-delete %q", len(out), policy)
			}
			if out[0].Code != "ON_DELETE_NOT_CARRIED_BY_STORAGE" {
				t.Fatalf("code=%q", out[0].Code)
			}
			if out[0].Severity != Warning {
				t.Fatalf("severity=%v, want a warning: the declaration is valid meaning", out[0].Severity)
			}
			if !strings.Contains(out[0].Message, string(policy)) {
				t.Fatalf("message=%q, want the policy named", out[0].Message)
			}
		})
	}
}

// A relation that states no policy is not reported: nobody declared anything,
// so nothing fails to carry it.
func TestOnDeleteIsNotReportedWithoutADeclaration(t *testing.T) {
	w := worldWithOnDeleteRelation("")
	if out := ValidateRelationOnDeleteCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none without a declaration", out)
	}
}

// A relation whose Data has no persistence mapping is not reported: there is no
// table, so there is nothing the policy fails to reach. Reporting it would tell
// an author to fix a layer that does not exist yet.
func TestOnDeleteIsNotReportedWithoutATable(t *testing.T) {
	w := worldWithOnDeleteRelation("cascade")
	w.Persistence = nil
	if out := ValidateRelationOnDeleteCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when no mapping realizes the Data", out)
	}
}

// A foreign-key declaration carrying the SAME policy satisfies the relation's
// statement: the check is about correspondence, not about demanding a policy.
func TestOnDeleteCarriedWhenTheDeclarationStatesTheSamePolicy(t *testing.T) {
	w := worldWithOnDeleteRelation("cascade")
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.od_order",
		PrimaryKey:   []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
		},
	})
	w.Persistence[0].ForeignKeys = []persistence.ForeignKeyMapping{{
		Name:                 "order_line_order",
		Attributes:           []core.CanonicalID{core.CanonicalID("sales.order_line.order_id")},
		ReferencedMapping:    core.CanonicalID("sales_core.order"),
		ReferencedAttributes: []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
		OnDelete:             "cascade",
	}}
	if out := ValidateRelationOnDeleteCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none: the declaration states the same policy", out)
	}
}

// A foreign-key declaration carrying a DIFFERENT policy is reported, naming both
// sides so the author sees which declaration to change.
func TestOnDeleteIsReportedWhenTheDeclarationStatesAnotherPolicy(t *testing.T) {
	w := worldWithOnDeleteRelation("cascade")
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.od_order",
		PrimaryKey:   []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id"},
		},
	})
	w.Persistence[0].ForeignKeys = []persistence.ForeignKeyMapping{{
		Name:                 "order_line_order",
		Attributes:           []core.CanonicalID{core.CanonicalID("sales.order_line.order_id")},
		ReferencedMapping:    core.CanonicalID("sales_core.order"),
		ReferencedAttributes: []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
		OnDelete:             "restrict",
	}}
	out := ValidateRelationOnDeleteCorrespondence(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if !strings.Contains(out[0].Message, "cascade") ||
		!strings.Contains(out[0].Message, "restrict") {
		t.Fatalf("message=%q, want both policies named", out[0].Message)
	}
}

// A declaration that carries the reference but states no policy is reported: the
// DDL would create the key without a clause, which is not the stated policy.
func TestOnDeleteIsReportedWhenTheDeclarationStatesNone(t *testing.T) {
	w := worldWithOnDeleteRelation("restrict")
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.od_order",
	})
	w.Persistence[0].ForeignKeys = []persistence.ForeignKeyMapping{{
		Name:                 "order_line_order",
		Attributes:           []core.CanonicalID{core.CanonicalID("sales.order_line.order_id")},
		ReferencedMapping:    core.CanonicalID("sales_core.order"),
		ReferencedAttributes: []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
	}}
	out := ValidateRelationOnDeleteCorrespondence(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if !strings.Contains(out[0].Message, "states no on-delete policy") {
		t.Fatalf("message=%q, want the missing policy named", out[0].Message)
	}
}
