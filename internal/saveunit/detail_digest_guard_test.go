package saveunit

import (
	"context"
	"errors"
	"testing"
)

// The declared detailGuard digest is a guard the caller satisfies by stating the
// digest it read. A store that cannot read one cannot compare it, and the Saver
// must refuse rather than apply the change unguarded: dropping a declared guard
// silently is worse than a refusal.
func TestSaverRefusesAStatedDigestWithoutReader(t *testing.T) {
	store := newTestStore()
	adapter := &MemoryStoreAdapter{Store: store}
	_ = store.Apply(memoryEffect{Kind: ChangeKindCreate, Data: "sales.order"},
		map[string]string{"sales.order.order_id": "ORD-1", "sales.order.customer": "C1", "_key": "order=ORD-1"})

	unit := &SaveUnit{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		World:       orderLineWorld(),
		Changes: []EntityChange{{
			Data: "sales.order", Kind: ChangeKindUpdate, Key: "order=ORD-1",
			Fields: PatchSet{"sales.order.status": {Value: strp("closed")}},
			Relations: []RelationChange{{
				Relation: "sales.order.lines", Target: "sales.line", Kind: ChangeKindUpdate,
				ExpectedDetailDigest: "sha256:stated",
			}},
		}},
	}

	_, err := NewSaver(WithStore(adapter), WithUnitOfWork(InMemoryUnitOfWork(adapter))).Save(context.Background(), unit)
	if err == nil {
		t.Fatal("a store without a detail-digest read applied a guarded change")
	}
	var saveErr *SaveError
	if !errors.As(err, &saveErr) {
		t.Fatalf("error is not a SaveError: %v", err)
	}

	if saveErr.Code != "SAVE_DETAIL_DIGEST_UNSUPPORTED" {
		t.Fatalf("code=%q, want SAVE_DETAIL_DIGEST_UNSUPPORTED", saveErr.Code)
	}
	// No effect: the guarded change is refused before the store is asked to
	// apply it.
	snapshot, _ := adapter.ReadSnapshot([]EntityKey{{Data: "sales.order", Key: "order=ORD-1"}})
	row := snapshot[EntityKey{Data: "sales.order", Key: "order=ORD-1"}]
	if row != nil {
		if status, ok := row["sales.order.status"]; ok && status != nil && *status == "closed" {
			t.Fatal("a refused guarded change still wrote the row")
		}
	}
}
