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
			Keys: []semantic.RelationKey{{
				SourceAttribute: "sales.order_line.order_id",
				TargetAttribute: "sales.order.order_id",
			}},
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

func TestOnDeleteDistinguishesParallelRelations(t *testing.T) {
	for _, tc := range []struct {
		name       string
		billPolicy string
		billFK     string
		want       int
	}{
		{"missing billing FK", "cascade", "", 1},
		{"distinct matching policies", "restrict", "restrict", 0},
		{"billing policy mismatch", "restrict", "cascade", 1},
	} {
		for _, reversed := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "/normal", true: "/reversed"}[reversed], func(t *testing.T) {
				w := worldWithOnDeleteRelation("cascade")
				data := &w.Semantics[0].Data[0]
				data.Relations = append(data.Relations, semantic.Relation{
					ID: "sales.order_line.billing", Symbol: "billing", Target: "sales.order", OnDelete: tc.billPolicy,
					Keys: []semantic.RelationKey{{SourceAttribute: "sales.order_line.billing_id", TargetAttribute: "sales.order.order_id"}},
				})
				w.Persistence = append(w.Persistence, persistence.Mapping{ID: "sales_core.order", SemanticData: "sales.order", Table: "public.od_order"})
				w.Persistence[0].ForeignKeys = []persistence.ForeignKeyMapping{{
					Name: "shipping", Attributes: []core.CanonicalID{"sales.order_line.order_id"},
					ReferencedMapping: "sales_core.order", ReferencedAttributes: []core.CanonicalID{"sales.order.order_id"}, OnDelete: "cascade",
				}}
				if tc.billFK != "" {
					w.Persistence[0].ForeignKeys = append(w.Persistence[0].ForeignKeys, persistence.ForeignKeyMapping{
						Name: "billing", Attributes: []core.CanonicalID{"sales.order_line.billing_id"},
						ReferencedMapping: "sales_core.order", ReferencedAttributes: []core.CanonicalID{"sales.order.order_id"}, OnDelete: tc.billFK,
					})
					if reversed {
						fks := w.Persistence[0].ForeignKeys
						fks[0], fks[1] = fks[1], fks[0]
					}
				}
				out := ValidateRelationOnDeleteCorrespondence(w)
				if len(out) != tc.want {
					t.Fatalf("diagnostics=%v, want %d", out, tc.want)
				}
				if tc.want != 0 && (out[0].Subject == nil || out[0].Subject.ID != "sales.order_line.billing") {
					t.Fatalf("diagnostics=%v, want only billing Relation", out)
				}
			})
		}
	}
}

func TestOnDeleteRequiresCompleteCompositeKeyPairs(t *testing.T) {
	relation := semantic.Relation{Keys: []semantic.RelationKey{
		{SourceAttribute: "src.a", TargetAttribute: "dst.x"},
		{SourceAttribute: "src.b", TargetAttribute: "dst.y"},
	}}
	for _, tc := range []struct {
		name     string
		from, to []core.CanonicalID
		want     bool
	}{
		{"matching", []core.CanonicalID{"src.a", "src.b"}, []core.CanonicalID{"dst.x", "dst.y"}, true},
		{"reordered pairs", []core.CanonicalID{"src.b", "src.a"}, []core.CanonicalID{"dst.y", "dst.x"}, true},
		{"swapped target only", []core.CanonicalID{"src.a", "src.b"}, []core.CanonicalID{"dst.y", "dst.x"}, false},
		{"partial", []core.CanonicalID{"src.a"}, []core.CanonicalID{"dst.x"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fk := persistence.ForeignKeyMapping{Attributes: tc.from, ReferencedAttributes: tc.to}
			if got := foreignKeyMatchesRelationKeys(fk, relation); got != tc.want {
				t.Fatalf("match=%v, want %v", got, tc.want)
			}
		})
	}
}
