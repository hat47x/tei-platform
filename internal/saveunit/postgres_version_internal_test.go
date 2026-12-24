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

func TestPostgresStoreDeleteRequiresTheDeclaredVersion(t *testing.T) {
	store, entry := versionConfigStore()
	version, bad := "7", "not-a-number"
	unversioned := entry
	unversioned.Mapping.VersionAttribute = ""
	for _, test := range []struct {
		name      string
		entry     PostgresStoreMapping
		change    EntityChange
		condition string
		args      int
	}{
		{"without a version column the key alone is enough", unversioned, EntityChange{}, "", 0},
		{"the version", entry, EntityChange{ExpectedVersion: &version}, `"revision" = $2`, 1},
		{"a value and the version", entry, EntityChange{
			ExpectedState: map[core.CanonicalID]string{"sales.order.status": "open"}, ExpectedVersion: &version,
		}, `"status" = $2 and "revision" = $3`, 2},
		{"NULL and the version", entry, EntityChange{
			ExpectedNullState: map[core.CanonicalID]bool{"sales.order.status": true}, ExpectedVersion: &version,
		}, `"status" is null and "revision" = $2`, 1},
	} {
		test.change.Data = "sales.order"
		condition, args, err := store.deletePrecondition(test.entry, test.change, 2)
		if err != nil || condition != test.condition || len(args) != test.args {
			t.Errorf("%s: condition=%q args=%v err=%v", test.name, condition, args, err)
		}
	}

	for _, test := range []struct {
		name   string
		entry  PostgresStoreMapping
		change EntityChange
		code   string
	}{
		{"no version", entry, EntityChange{}, "SAVE_PG_VERSION_REQUIRED"},
		{"a value without the version", entry, EntityChange{
			ExpectedState: map[core.CanonicalID]string{"sales.order.status": "open"},
		}, "SAVE_PG_VERSION_REQUIRED"},
		{"a value the counter cannot carry", entry, EntityChange{ExpectedVersion: &bad}, "SAVE_PG_VERSION_TYPE"},
		{"the version as expected state", entry, EntityChange{
			ExpectedState: map[core.CanonicalID]string{"sales.order.revision": "7"},
		}, "SAVE_PG_VERSION_AS_EXPECTED_STATE"},
		{"the version expected NULL", entry, EntityChange{
			ExpectedNullState: map[core.CanonicalID]bool{"sales.order.revision": true},
		}, "SAVE_PG_VERSION_AS_EXPECTED_STATE"},
		{"a version without a version column", unversioned, EntityChange{ExpectedVersion: &version}, "SAVE_PG_VERSION_NOT_DECLARED"},
	} {
		test.change.Data = "sales.order"
		if _, _, err := store.deletePrecondition(test.entry, test.change, 2); !isSaveCode(err, test.code) {
			t.Errorf("%s: err=%v, want %s", test.name, err, test.code)
		}
	}
}
