package query

import (
	"fmt"
	"sort"
)

// Source is the set of revisions one virtual-entity reading was derived from.
//
// #2387 QX-05 requires that a changed SQL source, model revision or dataset
// revision be told apart, and that an old reading not be shown as a current
// result. Doing that needs the reading to say what it was derived from; a
// fingerprint of the output alone cannot answer "is this still current", because
// two different inputs can produce the same surface and one input can produce a
// different one after an unrelated edit.
//
// The fields are separate rather than one combined digest so a reader can say
// which one moved. "The reading is stale" is not actionable; "the SQL changed
// but the model did not" is.
type Source struct {
	// Query is the canonical Query ID the analysis described.
	Query string `json:"query,omitempty"`
	// SQLDigest is the digest of the SQL source bytes the analysis read, when
	// the caller has them. An empty value means "not supplied", which refuses a
	// currency claim rather than matching an empty expectation.
	SQLDigest string `json:"sqlDigest,omitempty"`
	// ModelRevision names the semantic model revision the analysis resolved
	// against, when the caller has it.
	ModelRevision string `json:"modelRevision,omitempty"`
	// DatasetRevision names the dataset/snapshot revision the analysis resolved
	// against, when the caller has it.
	DatasetRevision string `json:"datasetRevision,omitempty"`
}

// FreshnessState is what a comparison supports. There is deliberately no
// "current" value: the strongest thing a comparison of supplied revisions
// supports is that none of the supplied ones differs, and a caller must not read
// that as "the reading is current".
const (
	// FreshnessSame means every revision the reading recorded matches the one it
	// is compared against, and at least one revision was actually supplied on
	// both sides. It is not "current": an unsupplied revision was not compared.
	FreshnessSame = "same-revisions"
	// FreshnessStale means a recorded revision differs from the current one.
	FreshnessStale = "stale"
	// FreshnessUnchecked means the comparison could not be made, because at
	// least one side did not supply the revision. It is not "same".
	FreshnessUnchecked = "unchecked"
)

// Freshness is the answer to "is this reading still derived from the same
// revisions?".
type Freshness struct {
	State string `json:"state"`
	// Changed names every revision field that differs, so a reader fixes all of
	// them at once instead of one per round.
	Changed []string `json:"changed,omitempty"`
	// Unchecked names every revision field that could not be compared because a
	// side did not supply it. A field appears here and not in Changed; the two
	// lists are disjoint so "unknown" never reads as "same".
	Unchecked []string `json:"unchecked,omitempty"`
	// Reason states the outcome in one sentence for a log or a status line.
	Reason string `json:"reason"`
}

// The revision fields by the name a reader sees, so Changed and Unchecked use
// one vocabulary.
const (
	FieldQuery           = "query"
	FieldSQLDigest       = "sql-digest"
	FieldModelRevision   = "model-revision"
	FieldDatasetRevision = "dataset-revision"
)

// CompareFreshness compares a reading's recorded source with the current one.
//
// The rule is that a difference in any supplied pair makes the reading stale, and
// a pair where either side is empty makes that field unchecked. Stale wins over
// unchecked because a known difference is decisive even when another field is
// unknown: the reading is not from the current revisions.
//
// An empty current and empty recorded pair is not "same": nothing was compared.
func CompareFreshness(recorded, current Source) Freshness {
	changed := []string{}
	unchecked := []string{}

	pair := func(name, recordedValue, currentValue string) {
		if recordedValue == "" || currentValue == "" {
			unchecked = append(unchecked, name)
			return
		}
		if recordedValue != currentValue {
			changed = append(changed, name)
		}
	}
	pair(FieldSQLDigest, recorded.SQLDigest, current.SQLDigest)
	pair(FieldModelRevision, recorded.ModelRevision, current.ModelRevision)
	pair(FieldDatasetRevision, recorded.DatasetRevision, current.DatasetRevision)

	// The Query identity is not a revision: it says which query the reading
	// describes, not how current it is. Two readings of the same query are
	// comparable; a differing identity means they are not the same subject at
	// all, which is stale rather than a revision that moved. An absent identity
	// is therefore not "unchecked" -- it is simply not a revision field.
	if recorded.Query != "" && current.Query != "" && recorded.Query != current.Query {
		changed = append(changed, FieldQuery)
	}

	// A stable order so two comparisons of the same pair produce the same answer.
	sort.Strings(changed)
	sort.Strings(unchecked)

	switch {
	case len(changed) > 0:
		return Freshness{
			State:     FreshnessStale,
			Changed:   changed,
			Unchecked: unchecked,
			Reason:    fmt.Sprintf("%s changed after this reading was derived", joinFields(changed)),
		}
	case len(unchecked) == 3:
		return Freshness{
			State:     FreshnessUnchecked,
			Unchecked: unchecked,
			Reason:    "no revision was supplied on both sides, so nothing was compared",
		}
	case len(unchecked) > 0:
		return Freshness{
			State:     FreshnessUnchecked,
			Unchecked: unchecked,
			Reason:    fmt.Sprintf("%s could not be compared, so the reading is not shown as current", joinFields(unchecked)),
		}
	default:
		return Freshness{
			State:  FreshnessSame,
			Reason: "every supplied revision matches; this compares the recorded revisions and does not prove the rows",
		}
	}
}

// joinFields renders a field list for one sentence.
func joinFields(fields []string) string {
	out := ""
	for i, field := range fields {
		switch {
		case i == 0:
			out = field
		case i == len(fields)-1:
			out += " and " + field
		default:
			out += ", " + field
		}
	}
	return out
}

// VirtualEntitiesFrom derives the surfaces and records what they were derived
// from, so a later comparison can tell a stale reading from a current one.
//
// It is the form a caller with the SQL bytes and the model revision should use.
// VirtualEntities is kept for callers that only have the analysis; those
// readings carry no source, and a comparison of them is "unchecked" rather than
// "same".
func VirtualEntitiesFrom(ir DerivedIR, source Source) []VirtualEntity {
	entities := VirtualEntities(ir)
	if len(entities) == 0 {
		return entities
	}
	if source.Query == "" {
		source.Query = string(ir.Query)
	}
	for i := range entities {
		// A copy per entity: a caller holding one entity must not change what
		// another entity reports it was derived from.
		recorded := source
		entities[i].Source = &recorded
	}
	return entities
}
