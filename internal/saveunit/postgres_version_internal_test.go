package saveunit

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

func versionConfigStore() (*PostgresStore, PostgresStoreMapping) {
	store := configStore()
	entry := store.mappings["sales.order"]
	entry.Mapping.Columns = append(append([]persistence.ColumnMapping(nil), entry.Mapping.Columns...), persistence.ColumnMapping{
		Attribute: "sales.order.revision", Column: "revision", Storage: persistence.StorageInt64, Nullability: persistence.Required,
	})
	entry.Mapping.VersionAttribute = "sales.order.revision"
	store.mappings["sales.order"] = entry
	return store, entry
}

func TestPostgresStoreRefusesUnsupportedVersionDeclarations(t *testing.T) {
	store, entry := versionConfigStore()
	if err := validatePostgresMapping(store.mappings["sales.order"]); err != nil {
		t.Fatalf("the valid version mapping was refused: %v", err)
	}

	unmapped := entry
	unmapped.Mapping.VersionAttribute = "sales.order.absent"
	if err := validatePostgresMapping(unmapped); !isConfigCode(err, "SAVE_PG_VERSION_ATTRIBUTE_UNMAPPED") {
		t.Fatalf("unmapped version attribute: %v", err)
	}

	unsupported := entry
	unsupported.Mapping.Columns = append([]persistence.ColumnMapping(nil), entry.Mapping.Columns...)
	unsupported.Mapping.Columns[len(unsupported.Mapping.Columns)-1].Storage = persistence.StorageVarchar
	if err := validatePostgresMapping(unsupported); !isConfigCode(err, "SAVE_PG_VERSION_UNSUPPORTED") {
		t.Fatalf("non-counter version column: %v", err)
	}

	key := entry
	key.Mapping.PrimaryKey = []core.CanonicalID{"sales.order.revision"}
	if err := validatePostgresMapping(key); !isConfigCode(err, "SAVE_PG_VERSION_KEY_ATTRIBUTE") {
		t.Fatalf("version column as key: %v", err)
	}
}

func TestPostgresStoreRequiresAndValidatesTheVersionChange(t *testing.T) {
	store, entry := versionConfigStore()
	keyValues := map[core.CanonicalID]string{"sales.order.order_id": "A-1"}
	field := func(name string) PatchSet {
		return PatchSet{name: {Value: configPtr("next")}}
	}

	// No version was read: the update is refused before a statement is built.
	if err := store.updateChange(context.Background(), nil, entry, EntityChange{
		Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
		Fields: field("sales.order.status"),
	}, keyValues); !isSaveCode(err, "SAVE_PG_VERSION_REQUIRED") {
		t.Fatalf("missing version: %v", err)
	}

	// The version is compared, not assigned through the change fields.
	version := "7"
	if err := store.updateChange(context.Background(), nil, entry, EntityChange{
		Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
		Fields:          PatchSet{"sales.order.revision": {Value: configPtr("8")}},
		ExpectedVersion: &version,
	}, keyValues); !isSaveCode(err, "SAVE_PG_VERSION_CHANGE_FIELD") {
		t.Fatalf("version as change field: %v", err)
	}

	// The version is not an ordinary expected state either.
	if err := store.updateChange(context.Background(), nil, entry, EntityChange{
		Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
		Fields:          field("sales.order.status"),
		ExpectedVersion: &version,
		ExpectedState:   map[core.CanonicalID]string{"sales.order.revision": "7"},
	}, keyValues); !isSaveCode(err, "SAVE_PG_VERSION_AS_EXPECTED_STATE") {
		t.Fatalf("version in expected state: %v", err)
	}

	// A value the int64 counter cannot carry is a type refusal, not a write.
	bad := "not-a-number"
	if err := store.updateChange(context.Background(), nil, entry, EntityChange{
		Data: "sales.order", Kind: ChangeKindUpdate, Key: salesKey("A-1"),
		Fields:          field("sales.order.status"),
		ExpectedVersion: &bad,
	}, keyValues); !isSaveCode(err, "SAVE_PG_VERSION_TYPE") {
		t.Fatalf("non-numeric expected version: %v", err)
	}
}

func TestPostgresStoreRefusesAmbiguousExpectedState(t *testing.T) {
	store := configStore()
	_, _, err := store.expectedStateCondition(EntityChange{
		Data:              "sales.order",
		ExpectedState:     map[core.CanonicalID]string{"sales.order.status": "open"},
		ExpectedNullState: map[core.CanonicalID]bool{"sales.order.status": true},
	}, 1)
	if !isSaveCode(err, "SAVE_PG_EXPECTED_STATE_AMBIGUOUS") {
		t.Fatalf("value and NULL expectation: %v", err)
	}
}
