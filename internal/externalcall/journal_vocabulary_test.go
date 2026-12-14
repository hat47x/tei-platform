package externalcall

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadJournalRejectsUnsupportedVocabulary(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"null", `null`},
		{"empty object", `{}`},
		{"unknown version", `{"schemaVersion":"future/v99","kind":"send","phase":"completed"}`},
		{"unknown kind", `{"schemaVersion":"tei.external-call-journal/v0","kind":"typo","idempotencyKey":"K1","outcome":"pending"}`},
		{"unknown phase", `{"schemaVersion":"tei.external-call-journal/v0","kind":"send","phase":"typo"}`},
		{"truncated", `{"schemaVersion":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "journal.jsonl")
			if err := os.WriteFile(path, []byte(tc.body+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if records, err := ReadJournal(path); err == nil || records != nil {
				t.Fatalf("invalid record accepted: records=%+v err=%v", records, err)
			}
		})
	}
}

func TestReadJournalRetainsLegacyAndCurrentVocabulary(t *testing.T) {
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	at := mustTime(t)
	start := NewIntentRecord(plan, ReplayFirst, 1, at)
	done := NewRecord(plan, Result{Outcome: OutcomeTransportError, Attempt: Attempt{Number: 1}}, at)
	lookup := NewLookupRecord(done, true, plan, Result{Outcome: OutcomeLookupNotFound}, at)
	legacy := done
	legacy.Kind = ""
	legacy.Phase = ""
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	for _, record := range []Record{legacy, start, done, lookup} {
		if err := AppendJournal(path, record); err != nil {
			t.Fatal(err)
		}
	}
	records, err := ReadJournal(path)
	if err != nil || len(records) != 4 {
		t.Fatalf("records=%+v err=%v", records, err)
	}
	if records[0].Kind != "" || records[0].Phase != "" ||
		records[1].Phase != recordPhaseStart || records[2].Phase != recordPhaseDone ||
		records[3].Kind != recordKindLookup {
		t.Fatalf("record vocabulary changed: %+v", records)
	}
}
