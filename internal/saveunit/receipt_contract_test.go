package saveunit

import (
	"context"
	"errors"
	"testing"
)

// The declared `receipt required` needs an operation identity and a confirmed
// result record. The generic save path carries the identity on the unit and asks
// the store for a recorder BEFORE applying anything, so a store that cannot
// record refuses while the refusal still has no effect.
func TestSaverRefusesAnOperationIdentityWithoutRecorder(t *testing.T) {
	store := newTestStore()
	adapter := &MemoryStoreAdapter{Store: store}
	unit := &SaveUnit{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		World:       orderLineWorld(),
		OperationID: "op-1",
		Changes: []EntityChange{{
			Data: "sales.order", Kind: ChangeKindCreate, Key: "order=ORD-R1",
			Fields: PatchSet{"sales.order.customer": {Value: strp("C1")}},
		}},
	}
	_, err := NewSaver(WithStore(adapter), WithUnitOfWork(InMemoryUnitOfWork(adapter))).Save(context.Background(), unit)
	if err == nil {
		t.Fatal("a store without a recorder accepted an operation identity")
	}
	var saveErr *SaveError
	if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_RECEIPT_UNSUPPORTED" {
		t.Fatalf("error=%v, want SAVE_RECEIPT_UNSUPPORTED", err)
	}
	// No effect: the refusal happens before any write.
	snapshot, _ := adapter.ReadSnapshot([]EntityKey{{Data: "sales.order", Key: "order=ORD-R1"}})
	if row := snapshot[EntityKey{Data: "sales.order", Key: "order=ORD-R1"}]; row != nil {
		t.Fatal("a refused unit still wrote a row")
	}
}

// recordingStore is an in-memory store adapter that can also record a receipt.
type recordingStore struct {
	*MemoryStoreAdapter
	receipts []SaveReceipt
	failNext bool
}

func (s *recordingStore) RecordReceipt(_ context.Context, receipt SaveReceipt) error {
	if s.failNext {
		return errors.New("the receipt journal is unavailable")
	}
	s.receipts = append(s.receipts, receipt)
	return nil
}

// A unit that carries an identity records exactly one confirmed result, with the
// identity and what was applied.
func TestSaverRecordsAConfirmedResult(t *testing.T) {
	adapter := &recordingStore{MemoryStoreAdapter: &MemoryStoreAdapter{Store: newTestStore()}}
	unit := &SaveUnit{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		World:       orderLineWorld(),
		Owner:       "worker-1",
		Generation:  3,
		OperationID: "op-2",
		Changes: []EntityChange{{
			Data: "sales.order", Kind: ChangeKindCreate, Key: "order=ORD-R2",
			Fields: PatchSet{"sales.order.customer": {Value: strp("C2")}},
		}},
	}
	result, err := NewSaver(WithStore(adapter), WithUnitOfWork(InMemoryUnitOfWork(adapter.MemoryStoreAdapter))).Save(context.Background(), unit)
	if err != nil {
		t.Fatalf("save with a recorder failed: %v", err)
	}
	if len(adapter.receipts) != 1 {
		t.Fatalf("receipts=%d, want exactly one confirmed result", len(adapter.receipts))
	}
	receipt := adapter.receipts[0]
	if receipt.OperationID != "op-2" || receipt.Owner != "worker-1" || receipt.Generation != 3 {
		t.Fatalf("receipt does not name the operation: %+v", receipt)
	}
	if len(receipt.Applied) == 0 || len(result.Applied) == 0 {
		t.Fatalf("receipt carries no applied change: %+v", receipt)
	}
}

// A record that fails AFTER the commit is an unknown effect, not a failed save:
// the rows are stored and only the record is missing, so a caller must look the
// operation up instead of retrying it blind.
func TestSaverReportsAnUnknownEffectWhenTheReceiptFails(t *testing.T) {
	adapter := &recordingStore{MemoryStoreAdapter: &MemoryStoreAdapter{Store: newTestStore()}, failNext: true}

	unit := &SaveUnit{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		World:       orderLineWorld(),
		OperationID: "op-3",
		Changes: []EntityChange{{
			Data: "sales.order", Kind: ChangeKindCreate, Key: "order=ORD-R3",
			Fields: PatchSet{"sales.order.customer": {Value: strp("C3")}},
		}},
	}
	_, err := NewSaver(WithStore(adapter), WithUnitOfWork(InMemoryUnitOfWork(adapter.MemoryStoreAdapter))).Save(context.Background(), unit)
	if err == nil {
		t.Fatal("a failed receipt was reported as a clean save")
	}
	var saveErr *SaveError
	if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_RECEIPT_FAILED" {
		t.Fatalf("error=%v, want SAVE_RECEIPT_FAILED", err)
	}
	if !saveErr.EffectUnknown {
		t.Fatal("a failed receipt after Commit was reported as a known effect")
	}
	// The rows ARE stored: the unit committed, only the record is missing.
	snapshot, _ := adapter.ReadSnapshot([]EntityKey{{Data: "sales.order", Key: "order=ORD-R3"}})
	if row := snapshot[EntityKey{Data: "sales.order", Key: "order=ORD-R3"}]; row == nil {
		t.Fatal("the rows were rolled back although the commit succeeded")
	}
}
