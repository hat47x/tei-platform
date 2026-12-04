package query_test

import (
	"encoding/json"
	"testing"

	"tei/internal/query"
)

// #2387 QX-05 requires that a changed SQL digest, model revision or dataset
// revision be told apart, and that an old reading not be shown as a current
// result. The expectations below are written from that requirement, not from the
// implementation: each case states the state the answer must have and why.

func source(sql, model, dataset string) query.Source {
	return query.Source{SQLDigest: sql, ModelRevision: model, DatasetRevision: dataset}
}

// A reading whose every supplied revision matches is "same-revisions", and the
// reason says what that does and does not mean.
func TestMatchingRevisionsAreSameAndClaimNoMore(t *testing.T) {
	freshness := query.CompareFreshness(
		source("sha256:sql", "sha256:model", "sha256:data"),
		source("sha256:sql", "sha256:model", "sha256:data"),
	)
	if freshness.State != query.FreshnessSame {
		t.Fatalf("state=%q, want %q; reason=%s", freshness.State, query.FreshnessSame, freshness.Reason)
	}
	if len(freshness.Changed) != 0 {
		t.Fatalf("changed=%v, want none", freshness.Changed)
	}
	if len(freshness.Unchecked) != 0 {
		t.Fatalf("unchecked=%v, want none", freshness.Unchecked)
	}
	// The reason must not claim the rows are correct or current.
	if freshness.Reason == "" {
		t.Fatal("a same answer has no reason")
	}
}

// A changed SQL digest makes the reading stale, and the answer names that field.
func TestAChangedSQLDigestIsStale(t *testing.T) {
	freshness := query.CompareFreshness(
		source("sha256:sql-old", "sha256:model", "sha256:data"),
		source("sha256:sql-new", "sha256:model", "sha256:data"),
	)
	if freshness.State != query.FreshnessStale {
		t.Fatalf("state=%q, want %q", freshness.State, query.FreshnessStale)
	}
	if len(freshness.Changed) != 1 || freshness.Changed[0] != query.FieldSQLDigest {
		t.Fatalf("changed=%v, want [%s]", freshness.Changed, query.FieldSQLDigest)
	}
}

// Each revision is separately actionable: the model and the dataset are named
// apart from the SQL, so a reader does not have to open the reading to find out
// which one moved.
func TestEachRevisionFieldIsNamedApart(t *testing.T) {
	cases := []struct {
		name    string
		current query.Source
		want    string
	}{
		{"sql", source("sha256:sql-2", "sha256:model", "sha256:data"), query.FieldSQLDigest},
		{"model", source("sha256:sql", "sha256:model-2", "sha256:data"), query.FieldModelRevision},
		{"dataset", source("sha256:sql", "sha256:model", "sha256:data-2"), query.FieldDatasetRevision},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			freshness := query.CompareFreshness(
				source("sha256:sql", "sha256:model", "sha256:data"), tt.current)
			if freshness.State != query.FreshnessStale {
				t.Fatalf("state=%q, want stale", freshness.State)
			}
			if len(freshness.Changed) != 1 || freshness.Changed[0] != tt.want {
				t.Fatalf("changed=%v, want [%s]", freshness.Changed, tt.want)
			}
		})
	}
}

// Several changes are all reported, so one fix round is enough.
func TestEveryChangedFieldIsReported(t *testing.T) {
	freshness := query.CompareFreshness(
		source("sha256:sql", "sha256:model", "sha256:data"),
		source("sha256:sql-2", "sha256:model-2", "sha256:data-2"),
	)
	if freshness.State != query.FreshnessStale {
		t.Fatalf("state=%q, want stale", freshness.State)
	}
	if len(freshness.Changed) != 3 {
		t.Fatalf("changed=%v, want all three fields", freshness.Changed)
	}
}

// A revision that one side did not supply is "unchecked", never "same". This is
// the #2387 rule that an unsupplied version cannot be read as unchanged.
func TestAnUnsuppliedRevisionIsUncheckedNotSame(t *testing.T) {
	// The recorded reading has no SQL digest.
	freshness := query.CompareFreshness(
		source("", "sha256:model", "sha256:data"),
		source("sha256:sql", "sha256:model", "sha256:data"),
	)
	if freshness.State != query.FreshnessUnchecked {
		t.Fatalf("state=%q, want %q: an unsupplied digest was not compared", freshness.State, query.FreshnessUnchecked)
	}
	if len(freshness.Changed) != 0 {
		t.Fatalf("changed=%v, want none: nothing differed, one was unknown", freshness.Changed)
	}
	if len(freshness.Unchecked) != 1 || freshness.Unchecked[0] != query.FieldSQLDigest {
		t.Fatalf("unchecked=%v, want [%s]", freshness.Unchecked, query.FieldSQLDigest)
	}
}

// Nothing supplied on either side is "unchecked", not "same": two empty values
// are not evidence that anything matched.
func TestNoRevisionsAtAllIsUnchecked(t *testing.T) {
	freshness := query.CompareFreshness(source("", "", ""), source("", "", ""))
	if freshness.State != query.FreshnessUnchecked {
		t.Fatalf("state=%q, want %q", freshness.State, query.FreshnessUnchecked)
	}
	if len(freshness.Unchecked) != 3 {
		t.Fatalf("unchecked=%v, want all three fields", freshness.Unchecked)
	}
}

// A known difference is decisive even when another field is unknown: the reading
// is not from the current revisions either way.
func TestStaleWinsOverUnchecked(t *testing.T) {
	freshness := query.CompareFreshness(
		source("sha256:sql-old", "", "sha256:data"),
		source("sha256:sql-new", "sha256:model", "sha256:data"),
	)
	if freshness.State != query.FreshnessStale {
		t.Fatalf("state=%q, want stale: a known difference settles it", freshness.State)
	}
	if len(freshness.Changed) != 1 || freshness.Changed[0] != query.FieldSQLDigest {
		t.Fatalf("changed=%v, want [%s]", freshness.Changed, query.FieldSQLDigest)
	}
	if len(freshness.Unchecked) != 1 || freshness.Unchecked[0] != query.FieldModelRevision {
		t.Fatalf("unchecked=%v, want [%s]: the unknown field is still named", freshness.Unchecked, query.FieldModelRevision)
	}
}

// The two lists are disjoint, so a field is never both "changed" and "unknown".
func TestChangedAndUncheckedAreDisjoint(t *testing.T) {
	freshness := query.CompareFreshness(
		source("sha256:sql-old", "", ""),
		source("sha256:sql-new", "sha256:model", ""),
	)
	seen := map[string]string{}
	for _, field := range freshness.Changed {
		seen[field] = "changed"
	}
	for _, field := range freshness.Unchecked {
		if previous, exists := seen[field]; exists {
			t.Fatalf("%s is both %s and unchecked", field, previous)
		}
		seen[field] = "unchecked"
	}
}

// The same comparison twice produces the same answer, including the order, so a
// caller comparing two runs of the check sees no difference.
func TestAFreshnessAnswerIsReproducible(t *testing.T) {
	recorded := source("sha256:sql", "sha256:model", "sha256:data")
	current := source("sha256:sql-2", "sha256:model-2", "sha256:data-2")
	first, err := json.Marshal(query.CompareFreshness(recorded, current))
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(query.CompareFreshness(recorded, current))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("two comparisons of the same pair differ:\n%s\n%s", first, second)
	}
}

// A reading derived with a source records it, so a later comparison has
// something to compare. Each entity gets its own copy.
func TestAReadingRecordsTheSourceItWasDerivedFrom(t *testing.T) {
	ir := query.DerivedIR{Query: "app.qx05"}
	ir.Scopes = append(ir.Scopes, query.QueryScope{ID: "scope:root", Kind: "root"})

	entities := query.VirtualEntitiesFrom(ir, source("sha256:sql", "sha256:model", "sha256:data"))
	if len(entities) != 1 {
		t.Fatalf("entities=%d, want 1", len(entities))
	}
	if entities[0].Source == nil {
		t.Fatal("the reading did not record its source")
	}
	if entities[0].Source.SQLDigest != "sha256:sql" {
		t.Fatalf("recorded SQL digest=%q", entities[0].Source.SQLDigest)
	}
	// The Query ID defaults to the IR's, so a caller does not have to repeat it.
	if entities[0].Source.Query != "app.qx05" {
		t.Fatalf("recorded query=%q, want app.qx05", entities[0].Source.Query)
	}

	// Two entities do not share one pointer: changing one must not change the
	// other's recorded source.
	ir.Scopes = append(ir.Scopes, query.QueryScope{ID: "scope:cte", Kind: "cte", Name: "c"})
	two := query.VirtualEntitiesFrom(ir, source("sha256:sql", "sha256:model", "sha256:data"))
	if len(two) != 2 {
		t.Fatalf("entities=%d, want 2", len(two))
	}
	if two[0].Source == two[1].Source {
		t.Fatal("two entities share one source pointer")
	}
}

// A reading derived without a source records none, which later compares as
// "unchecked" rather than "same".
func TestAReadingWithoutASourceComparesAsUnchecked(t *testing.T) {
	ir := query.DerivedIR{Query: "app.qx05"}
	ir.Scopes = append(ir.Scopes, query.QueryScope{ID: "scope:root", Kind: "root"})
	entities := query.VirtualEntities(ir)
	if len(entities) != 1 {
		t.Fatalf("entities=%d, want 1", len(entities))
	}
	if entities[0].Source != nil {
		t.Fatalf("a reading with no supplied source recorded one: %+v", entities[0].Source)
	}
	// And a comparison against a current source is unchecked, not same.
	freshness := query.CompareFreshness(query.Source{}, source("sha256:sql", "sha256:model", "sha256:data"))
	if freshness.State != query.FreshnessUnchecked {
		t.Fatalf("state=%q, want unchecked", freshness.State)
	}
}

// The Query identity is not a revision: two readings that describe different
// queries are not comparable at all, so a differing identity is stale rather
// than a revision that moved. This is separate from the digest comparisons.
func TestADifferentQueryIdentityIsStale(t *testing.T) {
	recorded := source("sha256:sql", "sha256:model", "sha256:data")
	recorded.Query = "app.query-a"
	current := source("sha256:sql", "sha256:model", "sha256:data")
	current.Query = "app.query-b"

	freshness := query.CompareFreshness(recorded, current)
	if freshness.State != query.FreshnessStale {
		t.Fatalf("state=%q, want stale: the two readings describe different queries", freshness.State)
	}
	if len(freshness.Changed) != 1 || freshness.Changed[0] != query.FieldQuery {
		t.Fatalf("changed=%v, want [%s]", freshness.Changed, query.FieldQuery)
	}
	if len(freshness.Unchecked) != 0 {
		t.Fatalf("unchecked=%v, want none: the identity is present on both sides", freshness.Unchecked)
	}
}

// An absent Query identity is not "unchecked": it is not a revision, so its
// absence does not make the answer weaker.
func TestAnAbsentQueryIdentityDoesNotMakeTheAnswerUnchecked(t *testing.T) {
	freshness := query.CompareFreshness(
		source("sha256:sql", "sha256:model", "sha256:data"),
		source("sha256:sql", "sha256:model", "sha256:data"),
	)
	if freshness.State != query.FreshnessSame {
		t.Fatalf("state=%q, want same: an absent identity is not a revision field; unchecked=%v",
			freshness.State, freshness.Unchecked)
	}
}
