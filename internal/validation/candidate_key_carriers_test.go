package validation

import (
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
