package externalcall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAppendJournalSeparatesCompleteFinalRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	first := NewIntentRecord(plan, ReplayFirst, 1, mustTime(t))
	body, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	second := NewRecord(plan, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1}}, mustTime(t))
	if err := AppendJournal(path, second); err != nil {
		t.Fatal(err)
	}
	records, err := ReadJournal(path)
	if err != nil || len(records) != 2 || records[0].Phase != "started" ||
		records[1].Phase != "completed" || records[1].Outcome != OutcomeTransportError {
		t.Fatalf("records=%+v err=%v", records, err)
	}
}

func TestAppendJournalRefusesTruncatedFinalRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	original := []byte(`{"schemaVersion":"tei.external-call-journal/v0","attempt":`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	if err := AppendJournal(path, NewIntentRecord(plan, ReplayFirst, 1, mustTime(t))); err == nil {
		t.Fatal("append accepted truncated record")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(original) {
		t.Fatalf("truncated evidence changed: %q err=%v", after, err)
	}
}
