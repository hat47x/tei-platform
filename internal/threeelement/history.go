package threeelement

import (
	"errors"
	"sort"
)

// This file adds the change history the parallel-editing design calls for:
// a record of what happened to each element identity across an ordered sequence
// of model snapshots.
//
// The boundary is the same one the merge keeps. A snapshot's fingerprint
// identifies a version; it does not say whether that version was accepted by an
// Owner. BuildHistory therefore records exactly the snapshots it is given and
// states that limit, instead of pretending the sequence is an accepted lineage.
//
// Two properties matter for parallel editing:
//
//   - the history is per identity, not per document. A document that returns to
//     its earlier fingerprint still has a history: A->B->A is two changes, and
//     the final fingerprint matching the first does not erase them.
//   - an identity a snapshot declares twice cannot be attributed to one
//     declaration, so the ambiguity is reported beside the events rather than
//     being reduced away by the diff.

// HistoryEventKind is the closed vocabulary of what happened to one identity.
const (
	// HistoryEventAdded: the identity is in this snapshot and not in the previous
	// one.
	HistoryEventAdded = "added"
	// HistoryEventRemoved: the identity is in the previous snapshot and not in
	// this one.
	HistoryEventRemoved = "removed"
	// HistoryEventChanged: the identity is in both snapshots and its declaration
	// differs.
	HistoryEventChanged = "changed"
)

var (
	historyEventKindList = []string{HistoryEventAdded, HistoryEventRemoved, HistoryEventChanged}
	historyEventKinds    = sliceToSet(historyEventKindList)
)

// HistoryEventKinds returns the closed set of history event kinds.
func HistoryEventKinds() []string {
	out := make([]string, len(historyEventKindList))
	copy(out, historyEventKindList)
	return out
}

// HistoryAuthorityLimits states what a history does not establish.
func HistoryAuthorityLimits() []string {
	return []string{
		"history-records-the-snapshots-it-is-given",
		"history-does-not-decide-which-snapshots-were-accepted",
		"history-does-not-accept-owner-meaning",
		"fingerprint-equality-is-not-an-empty-history",
		"history-is-read-only-and-writes-no-source",
	}
}

// HistoryRevision is one snapshot in the sequence: its position, the model id
// it declares, and the fingerprint of its content.
type HistoryRevision struct {
	Index            int    `json:"index"`
	ModelID          string `json:"modelId"`
	ModelFingerprint string `json:"modelFingerprint"`
}

// HistoryEvent is one change to one identity between two adjacent snapshots.
// Before and After are summaries of the declaration, not whole elements; a
// reader who needs the element reads the snapshot itself.
type HistoryEvent struct {
	Category string `json:"category"` // one of diffCategoryList
	ID       string `json:"id"`
	Event    string `json:"event"` // one of historyEventKindList
	// FromRevision and ToRevision are indexes into History.Revisions, so an
	// event names the pair of snapshots it was observed between.
	FromRevision int    `json:"fromRevision"`
	ToRevision   int    `json:"toRevision"`
	Before       string `json:"before,omitempty"`
	After        string `json:"after,omitempty"`
}

// HistoryAmbiguity names a snapshot that declares one identity more than once.
// It is reported per revision because attribution is only ambiguous for that
// snapshot: a later snapshot may declare the identity once.
type HistoryAmbiguity struct {
	Revision int    `json:"revision"`
	Side     string `json:"side"` // before | after, relative to the event pair
	Category string `json:"category"`
	ID       string `json:"id"`
	Count    int    `json:"count"`
}

// History is the identifier-level record of a snapshot sequence.
type History struct {
	SchemaVersion   string             `json:"schemaVersion"`
	Revisions       []HistoryRevision  `json:"revisions"`
	Events          []HistoryEvent     `json:"events"`
	Ambiguities     []HistoryAmbiguity `json:"ambiguities,omitempty"`
	AuthorityLimits []string           `json:"authorityLimits,omitempty"`
}

// BuildHistory records the changes between each adjacent pair of snapshots.
//
// One snapshot is a valid history with no events: it states that version and
// nothing about how it came to be. An empty sequence is refused, because it
// would look like "nothing ever changed" when nothing was observed.
func BuildHistory(snapshots []ThreeElementModel) (History, error) {
	if len(snapshots) == 0 {
		return History{}, errors.New("history requires at least one model snapshot")
	}
	history := History{
		SchemaVersion:   "tei.three-element.history/v0",
		AuthorityLimits: HistoryAuthorityLimits(),
	}
	for i, snapshot := range snapshots {
		history.Revisions = append(history.Revisions, HistoryRevision{
			Index:            i,
			ModelID:          snapshot.ModelID,
			ModelFingerprint: ModelFingerprint(snapshot),
		})
	}

	for i := 1; i < len(snapshots); i++ {
		diff := DiffModels(snapshots[i-1], snapshots[i])
		for _, entry := range diff.Added {
			history.Events = append(history.Events, HistoryEvent{
				Category: entry.Category, ID: entry.ID, Event: HistoryEventAdded,
				FromRevision: i - 1, ToRevision: i, After: entry.Name,
			})
		}
		for _, entry := range diff.Removed {
			history.Events = append(history.Events, HistoryEvent{
				Category: entry.Category, ID: entry.ID, Event: HistoryEventRemoved,
				FromRevision: i - 1, ToRevision: i, Before: entry.Name,
			})
		}
		for _, entry := range diff.Changed {
			history.Events = append(history.Events, HistoryEvent{
				Category: entry.Category, ID: entry.ID, Event: HistoryEventChanged,
				FromRevision: i - 1, ToRevision: i, Before: entry.Before, After: entry.After,
			})
		}
		for _, ambiguous := range diff.AmbiguousIdentities {
			history.Ambiguities = append(history.Ambiguities, HistoryAmbiguity{
				Revision: i, Side: ambiguous.Side, Category: ambiguous.Category,
				ID: ambiguous.ID, Count: ambiguous.Count,
			})
		}
	}

	// Deterministic order: by the snapshot pair, then category, then identity,
	// then event kind. The diff already orders its own entries; this makes the
	// sequence across pairs reproducible too.
	sort.SliceStable(history.Events, func(a, b int) bool {
		x, y := history.Events[a], history.Events[b]
		if x.FromRevision != y.FromRevision {
			return x.FromRevision < y.FromRevision
		}
		if x.Category != y.Category {
			return x.Category < y.Category
		}
		if x.ID != y.ID {
			return x.ID < y.ID
		}
		return x.Event < y.Event
	})
	sort.SliceStable(history.Ambiguities, func(a, b int) bool {
		x, y := history.Ambiguities[a], history.Ambiguities[b]
		if x.Revision != y.Revision {
			return x.Revision < y.Revision
		}
		if x.Category != y.Category {
			return x.Category < y.Category
		}
		return x.ID < y.ID
	})
	return history, nil
}
