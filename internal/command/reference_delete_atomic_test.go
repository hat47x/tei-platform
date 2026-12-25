package command

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tei/internal/semantic"
)

func TestReferenceDeleteRestoresStoreOnDeepRestrict(t *testing.T) {
	world := cascadeNoteWorld()
	for i := range world.Semantics[0].Data {
		if world.Semantics[0].Data[i].ID != "sales.note" {
			continue
		}
		for j := range world.Semantics[0].Data[i].Relations {
			world.Semantics[0].Data[i].Relations[j].OnDelete = "restrict"
		}
	}
	store := NewMemoryStore()
	executor := ReferenceDataExecutor{World: world, Store: store}
	seedOrder(t, store, "ORD-1")
	createLine(t, executor, "ORD-1")
	if _, err := executor.Execute(context.Background(), Request{
		Application: "order_entry",
		Pattern:     "order_entry.note_record",
		Capability:  "sales.create_note",
		Inputs:      map[string]string{"note_line": "ORD-1"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := executor.Execute(context.Background(), request()); err == nil {
		t.Fatal("deep restrict did not reject the delete")
	}
	if len(store.Records("sales.order")) != 1 || len(store.Records("sales.line")) != 1 || len(store.Records("sales.note")) != 1 {
		t.Fatalf("partial delete was not rolled back: orders=%d lines=%d notes=%d",
			len(store.Records("sales.order")), len(store.Records("sales.line")), len(store.Records("sales.note")))
	}
}

// The cascade runs before the record's own delete. When that own delete is
// refused because the record is absent, the cascaded lines must come back (#6058).
func TestReferenceDeleteRestoresCascadeWhenTheRecordIsMissing(t *testing.T) {
	store := NewMemoryStore()
	if err := store.Apply(&semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.line"}, map[string]string{"id": "L1"}); err != nil {
		t.Fatal(err)
	}
	executor := ReferenceDataExecutor{World: deletePolicyWorld("cascade"), Store: store}

	_, err := executor.Execute(context.Background(), request())
	var failure *ReferenceFailure
	if !errors.As(err, &failure) || failure.Code != ReferenceRecordMissing {
		t.Fatalf("error=%v, want %s", err, ReferenceRecordMissing)
	}
	records := store.Records("sales.line")
	if len(records) != 1 {
		t.Fatalf("lines=%d, want 1: the cascade was not rolled back", len(records))
	}
	if line, ok := store.Get("sales.line", "id=L1"); !ok || line["id"] != "L1" {
		t.Fatalf("line=%v present=%t, want the original line", line, ok)
	}
}

func TestReferenceDeleteRefusalNamesTheRelationAndTheRecord(t *testing.T) {
	store := NewMemoryStore()
	seedDeleteStore(t, store)
	executor := ReferenceDataExecutor{World: deletePolicyWorld("restrict"), Store: store}

	_, err := executor.Execute(context.Background(), request())
	if outcome, ok := FailureOutcome(err); !ok || outcome != "rule-rejected" {
		t.Fatalf("outcome=%q ok=%t error=%v", outcome, ok, err)
	}
	for _, want := range []string{"sales.line.order", "sales.order", "ORD-1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error=%q does not name %q", err, want)
		}
	}
	for _, kind := range []semantic.DataEffectKind{semantic.DataEffectCreate, semantic.DataEffectUpdate, semantic.DataEffectDelete} {
		if kind == semantic.DataEffectUpdate {
			store = NewMemoryStore()
		}
		err := store.ApplyWithKey(&semantic.DataEffect{Kind: kind, Data: "sales.order"}, "a=1\x00b=2", nil)
		if kind == semantic.DataEffectCreate && err == nil {
			err = store.ApplyWithKey(&semantic.DataEffect{Kind: kind, Data: "sales.order"}, "a=1\x00b=2", nil)
		}
		if err == nil || !strings.Contains(err.Error(), "record a=1, b=2 ") {
			t.Errorf("%s: error=%q does not name the composite key readably", kind, err)
		}
	}
	if got := displayRecordKey("a=1\x00b=2"); got != "a=1, b=2" {
		t.Errorf("displayRecordKey=%q", got)
	}
}
