package saveunit

import (
	"context"
	"errors"
	"testing"

	"database/sql"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// A row whose Scan fails stands for a database that refused the read. The
// store must name that refusal rather than report a missing row.
func TestPostgresStoreReportsAFailedRead(t *testing.T) {
	store := configStore()
	readFailure := errors.New("connection reset by peer")
	snapshot, err := store.readSnapshot([]EntityKey{{Data: "sales.order", Key: salesKey("A-1")}},
		func(string, []any) rowScanner { return failingRow{err: readFailure} })
	if !isSaveCode(err, "SAVE_PG_READ_FAILED") {
		t.Fatalf("a failed read: %v", err)
	}
	if snapshot != nil {
		t.Fatalf("a failed read returned a snapshot: %+v", snapshot)
	}
}

// failingRow is a row whose Scan always fails.
type failingRow struct{ err error }

func (r failingRow) Scan(...any) error { return r.err }

// Two mappings for the same Data are refused: the store would not know which
// one to use.
func TestPostgresStoreRefusesTwoMappingsForOneData(t *testing.T) {
	entry := PostgresStoreMapping{
		Mapping: persistence.Mapping{
			ID: "sl_core.order", Database: "sl_core", SemanticData: "sales.order",
			Table: "public.sl_order",
			Columns: []persistence.ColumnMapping{{
				Attribute: "sales.order.order_id", Column: "order_id", Storage: persistence.StorageText,
			}},
		},
		Key: []KeyPart{{Label: "orderId", Attribute: "sales.order.order_id"}},
	}
	other := entry
	other.Mapping.ID = "sl_core.order_copy"
	_, err := NewPostgresStore(&sql.DB{}, configWorldResult(), []PostgresStoreMapping{entry, other})
	if !isConfigCode(err, "SAVE_PG_DUPLICATE_MAPPING") {
		t.Fatalf("two mappings for one Data: %v", err)
	}
}

// A create that names a key column with a different value than the key it
// addresses is refused: the row would be written under two identities.
func TestPostgresStoreRefusesAConflictingKeyValue(t *testing.T) {
	store := configStore()
	entry := store.mappings["sales.order"]
	err := store.insertChange(context.Background(), nil, entry, EntityChange{
		Data: "sales.order", Kind: ChangeKindCreate,
		Fields: PatchSet{"order_id": {Value: configPtr("A-2")}},
	}, map[core.CanonicalID]string{"sales.order.order_id": "A-1"})
	if !isSaveCode(err, "SAVE_PG_KEY_CONFLICT") {
		t.Fatalf("a create with two key values: %v", err)
	}
}
