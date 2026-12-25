package saveunit

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The receipt journal is named at composition time, because it is infrastructure
// (a lookup record of which operation committed), not a business declaration. A
// name that is absent or not a plain table name is refused before any statement
// is built, so a configured value cannot smuggle SQL.
func TestReceiptTableNameRefusals(t *testing.T) {
	cases := []struct {
		name  string
		table ReceiptTable
		code  string
	}{
		{"no table", "", "SAVE_RECEIPT_NO_TABLE"},
		{"too many parts", "a.b.c", "SAVE_RECEIPT_TABLE_INVALID"},
		{"sql injection", "public.receipts; drop table x", "SAVE_RECEIPT_TABLE_INVALID"},
		{"empty part", "public.", "SAVE_RECEIPT_TABLE_INVALID"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReceiptTableDDL(tc.table)
			if err == nil {
				t.Fatalf("the table name was accepted")
			}
			var configErr *ConfigError
			if !errors.As(err, &configErr) || configErr.Code != tc.code {
				t.Fatalf("error=%v, want code %s", err, tc.code)
			}
		})
	}

	// A plain, optionally qualified name is accepted: the store writes to that
	// table and nowhere else.
	ddl, err := ReceiptTableDDL("public.sl_receipts")
	if err != nil {
		t.Fatalf("a plain table name was refused: %v", err)
	}
	if !strings.Contains(ddl, "public.sl_receipts") || !strings.Contains(ddl, "operation_id text PRIMARY KEY") {
		t.Fatalf("the DDL does not name the table and its operation identity: %s", ddl)
	}
}

// A confirmed result without an operation identity is refused: a record nobody
// can look up confirms nothing.
func TestRecordReceiptNeedsAnOperationIdentity(t *testing.T) {
	store := &PostgresStore{}
	recorder, err := store.WithReceipts("public.sl_receipts")
	if err != nil {
		t.Fatalf("a store could not carry the capability: %v", err)
	}
	if err := recorder.RecordReceipt(context.Background(), SaveReceipt{}); err == nil {
		t.Fatal("a confirmed result without an identity was recorded")
	} else {
		var saveErr *SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_RECEIPT_NO_IDENTITY" {
			t.Fatalf("error=%v, want SAVE_RECEIPT_NO_IDENTITY", err)
		}
	}
}

// One journal entry belongs to one attempt. A store without a complete identity,
// or one that already carries an attempt, is refused before any transaction, and
// binding leaves the shared store unbound for the next request.
func TestForAttemptNeedsOneCompleteIdentity(t *testing.T) {
	store := &PostgresStore{}
	journal, err := store.WithReceipts("public.sl_receipts")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := journal.ForAttempt("attempt", "owner", 1)
	if err != nil || bound == nil || bound.attempt == nil {
		t.Fatalf("a complete identity was not bound: %v", err)
	}
	if store.attempt != nil {
		t.Fatal("binding one attempt changed the shared store")
	}
	again, err := bound.WithReceipts("public.sl_receipts")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		journal    *ReceiptableStore
		id, owner  string
		generation int
	}{
		{"no operation identity", journal, "", "owner", 1},
		{"no owner", journal, "attempt", "", 1},
		{"no generation", journal, "attempt", "owner", 0},
		{"a store that already carries an attempt", again, "next", "owner", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.journal.ForAttempt(tc.id, tc.owner, tc.generation)
			var saveErr *SaveError
			if got != nil || !errors.As(err, &saveErr) || saveErr.Code != "SAVE_RECEIPT_INVALID" {
				t.Fatalf("store=%v error=%v, want SAVE_RECEIPT_INVALID and no store", got, err)
			}
		})
	}
}
