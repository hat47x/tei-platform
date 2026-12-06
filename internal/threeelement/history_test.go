package threeelement

import (
	"encoding/json"
	"strings"
	"testing"
)

// This file pins the change history against expected values written here by
// hand from the meaning of the sequence, not read back from BuildHistory.

// historyFixture builds a model with the given data elements and header name.
func historyFixture(name string, data ...DataElement) ThreeElementModel {
	model := NewThreeElementModel("history-probe", name)
	model.DataElements = data
	return model
}

// historyEventsFor returns the events recorded for one identity, in order.
func historyEventsFor(history History, category, id string) []HistoryEvent {
	var out []HistoryEvent
	for _, event := range history.Events {
		if event.Category == category && event.ID == id {
			out = append(out, event)
		}
	}
	return out
}

// An empty sequence is refused: "no snapshots" must not look like "nothing
// changed".
func TestHistoryRefusesAnEmptySequence(t *testing.T) {
	if _, err := BuildHistory(nil); err == nil {
		t.Fatal("an empty snapshot sequence produced a history")
	}
}

// One snapshot is a valid history with no events, and it still records the
// version it was given.
func TestHistoryOfOneSnapshotHasNoEvents(t *testing.T) {
	model := historyFixture("v1", DataElement{ID: "order", Name: "Order"})
	history, err := BuildHistory([]ThreeElementModel{model})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	if len(history.Revisions) != 1 {
		t.Fatalf("revisions = %d, want 1", len(history.Revisions))
	}
	if len(history.Events) != 0 {
		t.Fatalf("events = %+v, want none", history.Events)
	}
	if history.Revisions[0].ModelFingerprint != ModelFingerprint(model) {
		t.Fatalf("the recorded fingerprint is not the snapshot's")
	}
	if history.SchemaVersion != "tei.three-element.history/v0" {
		t.Fatalf("schemaVersion = %q", history.SchemaVersion)
	}
}

// A change between adjacent snapshots is one event naming both revisions.
func TestHistoryRecordsAChangeBetweenAdjacentSnapshots(t *testing.T) {
	first := historyFixture("v1", DataElement{ID: "order", Name: "Order"})
	second := historyFixture("v2", DataElement{ID: "order", Name: "Order (renamed)"})
	history, err := BuildHistory([]ThreeElementModel{first, second})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	events := historyEventsFor(history, DiffCategoryData, "order")
	if len(events) != 1 {
		t.Fatalf("events for order = %+v, want one", events)
	}
	event := events[0]
	if event.Event != HistoryEventChanged {
		t.Fatalf("event = %q, want %q", event.Event, HistoryEventChanged)
	}
	if event.FromRevision != 0 || event.ToRevision != 1 {
		t.Fatalf("event revisions = %d->%d, want 0->1", event.FromRevision, event.ToRevision)
	}
	if !strings.Contains(event.Before, "Order") || !strings.Contains(event.After, "renamed") {
		t.Fatalf("the event does not name both declarations: %+v", event)
	}
}

// Addition and removal are separate kinds, so a reader does not have to infer
// them from empty Before/After fields.
func TestHistoryDistinguishesAddAndRemove(t *testing.T) {
	base := historyFixture("v1", DataElement{ID: "order", Name: "Order"})
	added := historyFixture("v2", DataElement{ID: "order", Name: "Order"}, DataElement{ID: "invoice", Name: "Invoice"})
	removed := historyFixture("v3", DataElement{ID: "order", Name: "Order"})

	history, err := BuildHistory([]ThreeElementModel{base, added, removed})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	// order is declared in every snapshot and never changes, so it has no event.
	if orderEvents := historyEventsFor(history, DiffCategoryData, "order"); len(orderEvents) != 0 {
		t.Fatalf("order events = %+v, want none", orderEvents)
	}
	invoiceEvents := historyEventsFor(history, DiffCategoryData, "invoice")
	if len(invoiceEvents) != 2 {
		t.Fatalf("invoice events = %+v, want an add then a remove", invoiceEvents)
	}
	if invoiceEvents[0].Event != HistoryEventAdded || invoiceEvents[1].Event != HistoryEventRemoved {
		t.Fatalf("invoice events = %+v, want added then removed", invoiceEvents)
	}
	if invoiceEvents[0].FromRevision != 0 || invoiceEvents[0].ToRevision != 1 {
		t.Fatalf("the add is not attached to the first pair: %+v", invoiceEvents[0])
	}
	if invoiceEvents[1].FromRevision != 1 || invoiceEvents[1].ToRevision != 2 {
		t.Fatalf("the remove is not attached to the second pair: %+v", invoiceEvents[1])
	}
}

// A removal of an identity that existed from the first snapshot is a single
// removed event, so the reader does not have to infer it from a missing entry.
func TestHistoryRecordsARemoval(t *testing.T) {
	first := historyFixture("v1",
		DataElement{ID: "order", Name: "Order"}, DataElement{ID: "invoice", Name: "Invoice"})
	second := historyFixture("v2", DataElement{ID: "order", Name: "Order"})
	history, err := BuildHistory([]ThreeElementModel{first, second})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	events := historyEventsFor(history, DiffCategoryData, "invoice")
	if len(events) != 1 || events[0].Event != HistoryEventRemoved {
		t.Fatalf("invoice events = %+v, want one removed event", events)
	}
	if events[0].FromRevision != 0 || events[0].ToRevision != 1 {
		t.Fatalf("the removal is attached to %d->%d, want 0->1", events[0].FromRevision, events[0].ToRevision)
	}
}

// The reason the history exists: A -> B -> A is two changes even though the
// first and last fingerprints are equal. A history derived from fingerprints
// alone would report nothing.
func TestHistoryKeepsAChangeThatReturnsToTheEarlierFingerprint(t *testing.T) {
	a := historyFixture("v1", DataElement{ID: "order", Name: "Order"})
	b := historyFixture("v2", DataElement{ID: "order", Name: "Order (changed)"})
	back := historyFixture("v1", DataElement{ID: "order", Name: "Order"})

	if ModelFingerprint(a) != ModelFingerprint(back) {
		t.Fatalf("the fixture does not return to the same fingerprint")
	}

	history, err := BuildHistory([]ThreeElementModel{a, b, back})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	events := historyEventsFor(history, DiffCategoryData, "order")
	if len(events) != 2 {
		t.Fatalf("events = %+v, want two changes (A->B and B->A)", events)
	}
	if history.Revisions[0].ModelFingerprint != history.Revisions[2].ModelFingerprint {
		t.Fatalf("the two revisions that share a fingerprint recorded different fingerprints")
	}
}

// A header change is a change too: the diff already gives it the `model`
// category, and the history keeps the same vocabulary.
func TestHistoryRecordsHeaderChanges(t *testing.T) {
	first := historyFixture("v1", DataElement{ID: "order", Name: "Order"})
	second := historyFixture("v2", DataElement{ID: "order", Name: "Order"})
	history, err := BuildHistory([]ThreeElementModel{first, second})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	events := historyEventsFor(history, DiffCategoryModel, "name")
	if len(events) != 1 || events[0].Event != HistoryEventChanged {
		t.Fatalf("header events = %+v, want one changed event", events)
	}
}

// A snapshot that declares an identity twice is reported as an ambiguity, so a
// reader does not treat the reduced event as the whole story.
func TestHistoryReportsAmbiguousIdentities(t *testing.T) {
	first := historyFixture("v1", DataElement{ID: "order", Name: "Order"})
	duplicated := historyFixture("v2",
		DataElement{ID: "order", Name: "Order (first)"},
		DataElement{ID: "order", Name: "Order (second)"},
	)
	history, err := BuildHistory([]ThreeElementModel{first, duplicated})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	if len(history.Ambiguities) == 0 {
		t.Fatalf("the duplicate declaration was not reported")
	}
	found := false
	for _, ambiguity := range history.Ambiguities {
		if ambiguity.Category == DiffCategoryData && ambiguity.ID == "order" && ambiguity.Count == 2 {
			found = true
			if ambiguity.Revision != 1 {
				t.Fatalf("the ambiguity is attached to revision %d, want 1", ambiguity.Revision)
			}
		}
	}
	if !found {
		t.Fatalf("ambiguities = %+v, want data/order count 2", history.Ambiguities)
	}
}

// The event kind vocabulary is closed and every value is emitted by at least one
// of these expectations, so the set carries no word nothing produces.
func TestHistoryEventVocabularyIsClosed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
	}{
		{"HistoryEventAdded", HistoryEventAdded},
		{"HistoryEventRemoved", HistoryEventRemoved},
		{"HistoryEventChanged", HistoryEventChanged},
	} {
		if tc.value == "" {
			t.Fatalf("%s is empty", tc.name)
		}
		if _, ok := historyEventKinds[tc.value]; !ok {
			t.Fatalf("%s (%q) is not in the published set", tc.name, tc.value)
		}
	}
	if len(HistoryEventKinds()) != 3 {
		t.Fatalf("HistoryEventKinds() = %v, want three values", HistoryEventKinds())
	}
	kinds := HistoryEventKinds()
	kinds[0] = "mutated"
	if HistoryEventKinds()[0] == "mutated" {
		t.Fatal("HistoryEventKinds returned the package slice")
	}
}

// The history states that it records the snapshots it was given and does not
// decide which of them an Owner accepted.
func TestHistoryStatesItsAuthorityLimits(t *testing.T) {
	history, err := BuildHistory([]ThreeElementModel{historyFixture("v1", DataElement{ID: "order", Name: "Order"})})
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	limits := strings.Join(HistoryAuthorityLimits(), "\n")
	for _, need := range []string{
		"history-records-the-snapshots-it-is-given",
		"history-does-not-decide-which-snapshots-were-accepted",
		"fingerprint-equality-is-not-an-empty-history",
	} {
		if !strings.Contains(limits, need) {
			t.Errorf("HistoryAuthorityLimits does not state %q", need)
		}
	}
	if strings.Join(history.AuthorityLimits, "\n") != limits {
		t.Fatalf("the history does not carry the published limits: %v", history.AuthorityLimits)
	}
}

// Two runs over the same sequence produce the same bytes.
func TestHistoryIsDeterministic(t *testing.T) {
	first := historyFixture("v1",
		DataElement{ID: "b", Name: "B"}, DataElement{ID: "a", Name: "A"})
	second := historyFixture("v2",
		DataElement{ID: "a", Name: "A (changed)"}, DataElement{ID: "b", Name: "B"},
		DataElement{ID: "c", Name: "C"})
	third := historyFixture("v3",
		DataElement{ID: "b", Name: "B (changed)"}, DataElement{ID: "c", Name: "C"})

	encode := func() []byte {
		history, err := BuildHistory([]ThreeElementModel{first, second, third})
		if err != nil {
			t.Fatalf("BuildHistory: %v", err)
		}
		raw, err := json.Marshal(history)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return raw
	}
	baseline := encode()
	for i := 0; i < 5; i++ {
		if got := encode(); string(got) != string(baseline) {
			t.Fatalf("run %d differs from the first run", i+2)
		}
	}
}
