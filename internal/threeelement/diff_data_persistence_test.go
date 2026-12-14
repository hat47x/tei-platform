package threeelement

import (
	"reflect"
	"strings"
	"testing"
)

// #8277: diff and merge compare persistence and authority declarations even
// when all identities stay the same. Authority does not change the structural
// fingerprint's existing contract.
func TestDataPersistenceDeclarationsAreComparedAndMerged(t *testing.T) {
	order := DataElement{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "id", Name: "ID", Type: "text", Key: true},
			{ID: "a", Name: "A", Type: "text"},
			{ID: "b", Name: "B", Type: "text"},
			{ID: "c", Name: "C", Type: "text"},
		},
	}
	customer := DataElement{
		ID: "customer", Name: "Customer",
		Attributes: []DataAttribute{{ID: "customer_id", Name: "ID", Type: "text", Key: true}},
	}
	withTable := func(table string) DataElement {
		d := order
		d.Table = table
		return d
	}
	withUnique := func(attribute string) DataElement {
		d := order
		if attribute != "" {
			d.UniqueConstraints = []UniqueConstraint{{Attributes: []string{attribute}}}
		}
		return d
	}
	withForeign := func(attribute string) DataElement {
		d := order
		if attribute != "" {
			d.ForeignKeys = []ForeignKeyConstraint{{
				Attributes: []string{attribute}, TargetDataID: "customer", TargetAttributes: []string{"customer_id"},
			}}
		}
		return d
	}
	withAuthority := func(limit string) DataElement {
		d := order
		if limit != "" {
			d.AuthorityLimits = []string{limit}
		}
		return d
	}
	model := func(d DataElement) ThreeElementModel {
		return mergeFixture(withData(d, customer))
	}

	for _, tc := range []struct {
		name               string
		field              string
		base, ours, theirs DataElement
	}{
		{"table", "table", withTable("orders"), withTable("orders_v2"), withTable("orders_v3")},
		{"unique-add", "uniqueConstraints", withUnique(""), withUnique("a"), withUnique("b")},
		{"unique-change", "uniqueConstraints", withUnique("a"), withUnique("b"), withUnique("c")},
		{"unique-remove", "uniqueConstraints", withUnique("a"), withUnique(""), withUnique("b")},
		{"foreign-add", "foreignKeys", withForeign(""), withForeign("a"), withForeign("b")},
		{"foreign-change", "foreignKeys", withForeign("a"), withForeign("b"), withForeign("c")},
		{"foreign-remove", "foreignKeys", withForeign("a"), withForeign(""), withForeign("b")},
		{"authority-add", "authorityLimits", withAuthority(""), withAuthority("read-only"), withAuthority("candidate-only")},
		{"authority-change", "authorityLimits", withAuthority("observation-only"), withAuthority("read-only"), withAuthority("candidate-only")},
		{"authority-remove", "authorityLimits", withAuthority("observation-only"), withAuthority(""), withAuthority("candidate-only")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, ours, theirs := model(tc.base), model(tc.ours), model(tc.theirs)
			sameFingerprint := ModelFingerprint(base) == ModelFingerprint(ours)
			if sameFingerprint != (tc.field == "authorityLimits") {
				t.Fatal("diff/merge declaration comparison must not silently redefine the structural fingerprint")
			}
			diff := DiffModels(base, ours)
			if len(diff.Added) != 0 || len(diff.Removed) != 0 || len(diff.Changed) != 1 {
				t.Fatalf("expected exactly one changed Data, got %+v", diff)
			}
			entry := diff.Changed[0]
			if entry.Category != DiffCategoryData || entry.ID != "order" ||
				!strings.HasPrefix(entry.Before, tc.field+"=") ||
				!strings.HasPrefix(entry.After, tc.field+"=") || entry.Before == entry.After {
				t.Fatalf("change does not identify the declaration: %+v", entry)
			}
			self := DiffModels(ours, ours)
			if len(self.Added)+len(self.Removed)+len(self.Changed) != 0 {
				t.Fatalf("self comparison changed: %+v", self)
			}

			for _, pair := range []struct {
				name, status string
				left, right  ThreeElementModel
			}{
				{"ours", MergeResolutionOursOnly, ours, base},
				{"theirs", MergeResolutionTheirsOnly, base, ours},
				{"both", MergeResolutionBothIdentical, ours, ours},
			} {
				t.Run(pair.name, func(t *testing.T) {
					result := MergeModels(base, pair.left, pair.right)
					if result.Status != MergeStatusClean {
						t.Fatalf("unexpected conflict: %+v", result.Conflicts)
					}
					if got := mergeResolutionFor(t, result, DiffCategoryData, "order").Status; got != pair.status {
						t.Fatalf("resolution = %q, want %q", got, pair.status)
					}
					for _, d := range result.Merged.DataElements {
						if d.ID == "order" {
							if !reflect.DeepEqual(d, tc.ours) {
								t.Fatalf("merged Data = %+v, want %+v", d, tc.ours)
							}
							return
						}
					}
					t.Fatal("merged Data missing")
				})
			}

			conflicted := MergeModels(base, ours, theirs)
			if conflicted.Status != MergeStatusConflicted {
				t.Fatalf("different concurrent declarations were not reported as a conflict: %+v", conflicted)
			}
			if got := mergeConflictFor(t, conflicted, DiffCategoryData, "order").Kind; got != MergeConflictModifyModify {
				t.Fatalf("conflict kind = %q, want modify-modify", got)
			}
			for _, d := range conflicted.Merged.DataElements {
				if d.ID == "order" {
					t.Fatal("conflicted Data was silently selected")
				}
			}
		})
	}
}

func TestDataComparisonIgnoresEmptyOptionalSlices(t *testing.T) {
	base := DataElement{ID: "order", Name: "Order"}
	observed := base
	observed.AuthorityLimits = []string{}
	observed.Attributes = []DataAttribute{}
	observed.Relations = []DataRelation{}
	observed.CompositeKey = []string{}
	observed.UniqueConstraints = []UniqueConstraint{}
	observed.ForeignKeys = []ForeignKeyConstraint{}
	before := mergeFixture(withData(base))
	after := mergeFixture(withData(observed))
	if ModelFingerprint(before) != ModelFingerprint(after) {
		t.Fatal("fixture changed structural fingerprint")
	}
	if diff := DiffModels(before, after); len(diff.Changed)+len(diff.Added)+len(diff.Removed) != 0 {
		t.Fatalf("empty optional declarations became a change: %+v", diff)
	}
}

// Test the summary against independently specified changes: nil and an empty
// composite key are equivalent, but actual key members remain significant.
func TestDataChangeSummaryIgnoresEmptyCompositeKeyRepresentation(t *testing.T) {
	base := DataElement{ID: "order", Name: "Order", Table: "orders"}
	for _, reverse := range []bool{false, true} {
		before, after := base, base
		after.Table = "orders_v2"
		if reverse {
			before.CompositeKey = []string{}
		} else {
			after.CompositeKey = []string{}
		}
		left := mergeFixture(withData(before))
		right := mergeFixture(withData(after))
		diff := DiffModels(left, right)
		if len(diff.Changed) != 1 || diff.Changed[0].Before != "table=orders" ||
			diff.Changed[0].After != "table=orders_v2" {
			t.Fatalf("empty key representation obscured table change: %+v", diff)
		}
		after.Table = before.Table
		right = mergeFixture(withData(after))
		if ModelFingerprint(left) != ModelFingerprint(right) {
			t.Fatal("empty key representation changed the structural fingerprint")
		}
		if diff := DiffModels(left, right); len(diff.Changed)+len(diff.Added)+len(diff.Removed) != 0 {
			t.Fatalf("empty key representation became a change: %+v", diff)
		}
	}

	base.Attributes = []DataAttribute{
		{ID: "a", Name: "A", Type: "text"},
		{ID: "b", Name: "B", Type: "text"},
		{ID: "c", Name: "C", Type: "text"},
	}
	before, after := base, base
	before.CompositeKey = []string{"a", "b"}
	after.CompositeKey = []string{"a", "c"}
	diff := DiffModels(mergeFixture(withData(before)), mergeFixture(withData(after)))
	if len(diff.InputProblems) != 0 || len(diff.Changed) != 1 ||
		diff.Changed[0].Before != `compositeKey=["a","b"]` ||
		diff.Changed[0].After != `compositeKey=["a","c"]` {
		t.Fatalf("actual key change was not reported: %+v", diff)
	}
}
