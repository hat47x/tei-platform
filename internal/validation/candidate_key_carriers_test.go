package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// A primary key over the key's attributes carries it. Counting only unique
// constraints reported a key the database enforces as unenforced: measured on
// `examples/shop-catalog`, whose `candidate-key OrderKey` names the attribute
// mapped as `primary-key`, so the PRIMARY KEY carries it and no unique
// constraint does.
func TestCandidateKeyIsNotReportedWhenThePrimaryKeyCarriesIt(t *testing.T) {
	w := candidateKeyWorld(nil)
	w.Persistence[0].PrimaryKey = []core.CanonicalID{core.CanonicalID("sales.order.code")}
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none: the primary key carries the key", out)
	}
}

// A unique index carries it. A `unique-index` declaration creates an index
// rather than a unique constraint, and the index still makes the combination
// unique, so the check must count it or it reports an enforced key as unenforced.
func TestCandidateKeyIsNotReportedWhenAUniqueIndexCarriesIt(t *testing.T) {
	w := candidateKeyWorld(nil)
	w.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:       "code_unique",
		Attributes: []core.CanonicalID{core.CanonicalID("sales.order.code")},
		Unique:     true,
	}}
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none: the unique index carries the key", out)
	}
}

// A unique index whose uniqueness comes from Keys rather than Attributes carries
// it too, because the parser accepts both shapes.
func TestCandidateKeyIsNotReportedWhenAUniqueIndexNamesTheKeyInKeys(t *testing.T) {
	w := candidateKeyWorld(nil)
	w.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:   "code_unique",
		Unique: true,
		Keys: []persistence.IndexKeyMapping{{
			Attribute: core.CanonicalID("sales.order.code"),
		}},
	}}
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none: the unique index names the key in Keys", out)
	}
}

// A non-unique index does not carry it. Counting it would accept a combination
// the database lets repeat.
func TestCandidateKeyIsReportedWhenTheIndexIsNotUnique(t *testing.T) {
	w := candidateKeyWorld(nil)
	w.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name:       "code_lookup",
		Attributes: []core.CanonicalID{core.CanonicalID("sales.order.code")},
		Unique:     false,
	}}
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 1 {
		t.Fatalf("diagnostics=%v, want one: a non-unique index does not make the key unique", out)
	}
}

// An index covering only some rows, or uniqueness over an additional
// expression, cannot establish the candidate key for every row.
func TestCandidateKeyPartialAndExpressionIndexes(t *testing.T) {
	code := core.CanonicalID("sales.order.code")
	predicate := &persistence.ProviderExpressionMapping{
		Provider: "postgres", Dialect: "postgresql", Source: "active = true",
	}
	expression := &persistence.ProviderExpressionMapping{
		Provider: "postgres", Dialect: "postgresql", Source: "lower(category)",
	}
	for _, tc := range []struct {
		name  string
		index persistence.IndexMapping
	}{
		{
			name: "partial attributes",
			index: persistence.IndexMapping{
				Name: "partial_code", Unique: true,
				Attributes: []core.CanonicalID{code}, Predicate: predicate,
			},
		},
		{
			name: "partial keys",
			index: persistence.IndexMapping{
				Name: "partial_code", Unique: true,
				Keys: []persistence.IndexKeyMapping{{Attribute: code}}, Predicate: predicate,
			},
		},
		{
			name: "expression after attribute",
			index: persistence.IndexMapping{
				Name: "code_category", Unique: true,
				Keys: []persistence.IndexKeyMapping{{Attribute: code}, {Expression: expression}},
			},
		},
		{
			name: "expression before attribute",
			index: persistence.IndexMapping{
				Name: "category_code", Unique: true,
				Keys: []persistence.IndexKeyMapping{{Expression: expression}, {Attribute: code}},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := candidateKeyWorld(nil)
			w.Persistence[0].Indexes = []persistence.IndexMapping{tc.index}
			out := ValidateCandidateKeyUniquenessCorrespondence(w)
			if len(out) != 1 || out[0].Code != "CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE" || out[0].Severity != Warning {
				t.Fatalf("diagnostics=%v, want one candidate-key warning", out)
			}
			// A separate full unique constraint still carries the key.
			w.Persistence[0].UniqueConstraints = []persistence.UniqueConstraintMapping{{
				Name: "code_unique", Attributes: []core.CanonicalID{code},
			}}
			if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
				t.Fatalf("diagnostics=%v, want none with an independent full unique constraint", out)
			}
		})
	}
}

// A UNIQUE over an optional column admits any number of rows with no value, so
// it does not identify every row. Declaring NULLs not distinct rejects the
// second empty row but still does not make "no value" an identity (#8288).
func TestCandidateKeyIsReportedWhenTheUniqueDeclarationIsNullable(t *testing.T) {
	code := core.CanonicalID("sales.order.code")
	for name, declare := range map[string]func(*persistence.Mapping){
		"unique constraint": func(m *persistence.Mapping) {
			m.UniqueConstraints = []persistence.UniqueConstraintMapping{{Name: "uq", Attributes: []core.CanonicalID{code}}}
		},
		"nulls not distinct index": func(m *persistence.Mapping) {
			m.Indexes = []persistence.IndexMapping{{
				Name: "uq", Unique: true, Attributes: []core.CanonicalID{code},
				UniqueNullTreatment: persistence.UniqueNullTreatment("not-distinct"),
			}}
		},
		"primary key": func(m *persistence.Mapping) { m.PrimaryKey = []core.CanonicalID{code} },
	} {
		t.Run(name, func(t *testing.T) {
			w := candidateKeyWorld(nil)
			declare(&w.Persistence[0])
			w.Persistence[0].Columns[0].Nullability = persistence.Optional
			out := ValidateCandidateKeyUniquenessCorrespondence(w)
			if len(out) != 1 || out[0].Severity != Warning || !strings.Contains(out[0].Message, "optional column") {
				t.Fatalf("diagnostics=%v, want one warning about the optional column", out)
			}
		})
	}
}
