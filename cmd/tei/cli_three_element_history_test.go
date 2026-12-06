package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// The `history` subcommand is the CLI face of threeelement.BuildHistory. These
// expectations write the snapshot documents and the expected events by hand.

// writeHistorySnapshot writes one model snapshot into dir.
func writeHistorySnapshot(t *testing.T, dir, name string, data ...threeelement.DataElement) string {
	t.Helper()
	model := threeelement.NewThreeElementModel("history-cli-probe", "History CLI probe")
	model.DataElements = data
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	raw, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	path := filepath.Join(dir, name+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	return path
}

// runHistory runs the subcommand and returns its decoded result.
func runHistory(t *testing.T, args ...string) threeelement.History {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(append([]string{"history"}, args...), &out)
	if err != nil {
		t.Fatalf("history %v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("history %v exited %d: %s", args, exit, out.String())
	}
	var envelope struct {
		SchemaVersion string               `json:"schemaVersion"`
		OK            bool                 `json:"ok"`
		OKScope       string               `json:"okScope"`
		Result        threeelement.History `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("history %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	if envelope.SchemaVersion != "tei.cli.three-element.history/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if !envelope.OK || envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("ok/okScope = %v/%q", envelope.OK, envelope.OKScope)
	}
	return envelope.Result
}

// Two snapshots with one rename produce one changed event naming both versions.
func TestHistoryCommandRecordsAChange(t *testing.T) {
	dir := t.TempDir()
	first := writeHistorySnapshot(t, dir, "v1", threeelement.DataElement{ID: "order", Name: "Order"})
	second := writeHistorySnapshot(t, dir, "v2", threeelement.DataElement{ID: "order", Name: "Order (renamed)"})

	history := runHistory(t, "-model", first, "-model", second)
	if len(history.Revisions) != 2 {
		t.Fatalf("revisions = %d, want 2", len(history.Revisions))
	}
	if len(history.Events) != 1 {
		t.Fatalf("events = %+v, want one", history.Events)
	}
	event := history.Events[0]
	if event.Event != threeelement.HistoryEventChanged || event.ID != "order" {
		t.Fatalf("event = %+v, want a changed data/order event", event)
	}
	if event.FromRevision != 0 || event.ToRevision != 1 {
		t.Fatalf("event revisions = %d->%d, want 0->1", event.FromRevision, event.ToRevision)
	}
}

// A document that returns to its first fingerprint still has two events. This is
// the property a fingerprint-only comparison cannot produce.
func TestHistoryCommandKeepsAChangeThatReturnsToTheEarlierFingerprint(t *testing.T) {
	dir := t.TempDir()
	first := writeHistorySnapshot(t, dir, "a", threeelement.DataElement{ID: "order", Name: "Order"})
	middle := writeHistorySnapshot(t, dir, "b", threeelement.DataElement{ID: "order", Name: "Order (changed)"})
	back := writeHistorySnapshot(t, dir, "c", threeelement.DataElement{ID: "order", Name: "Order"})

	history := runHistory(t, "-model", first, "-model", middle, "-model", back)
	if len(history.Events) != 2 {
		t.Fatalf("events = %+v, want two", history.Events)
	}
	if history.Revisions[0].ModelFingerprint != history.Revisions[2].ModelFingerprint {
		t.Fatalf("the fixture does not return to the earlier fingerprint")
	}
}

// The flag is order-bearing: reversing the -model order reverses the events'
// revision pair, so the command does not silently sort the snapshots.
func TestHistoryCommandKeepsTheGivenOrder(t *testing.T) {
	dir := t.TempDir()
	first := writeHistorySnapshot(t, dir, "v1", threeelement.DataElement{ID: "order", Name: "Order"})
	second := writeHistorySnapshot(t, dir, "v2", threeelement.DataElement{ID: "order", Name: "Order (renamed)"})

	forward := runHistory(t, "-model", first, "-model", second)
	backward := runHistory(t, "-model", second, "-model", first)
	if forward.Events[0].FromRevision != 0 || backward.Events[0].FromRevision != 0 {
		t.Fatalf("both orders must start at revision 0: %+v / %+v", forward.Events[0], backward.Events[0])
	}
	if forward.Revisions[0].ModelFingerprint == backward.Revisions[0].ModelFingerprint {
		t.Fatalf("the direction of the sequence was lost")
	}
}

// Omitting -model is an argument failure, not an empty history.
func TestHistoryCommandRequiresAtLeastOneSnapshot(t *testing.T) {
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"history"}, &out)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if exit != 2 {
		t.Fatalf("history without -model exited %d, want 2", exit)
	}
	if !bytes.Contains(out.Bytes(), []byte("INVALID_ARGUMENT")) {
		t.Fatalf("history without -model did not name INVALID_ARGUMENT: %s", out.String())
	}
}
