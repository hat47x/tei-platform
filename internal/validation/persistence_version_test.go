package validation

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func versionColumnWorld(storage persistence.StorageType, nullability persistence.Nullability, primary bool) ir.World {
	attribute := core.MustCanonicalID("sales.order.revision")
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "sales.order",
				Attributes: []semantic.Attribute{{
					ID: attribute, TypeRef: "std.integer",
				}},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "sales_core.order",
			Database:     "sales_core",
			SemanticData: "sales.order",
			Table:        "public.orders",
			Columns: []persistence.ColumnMapping{{
				Attribute: attribute, Column: "revision", Storage: storage, Nullability: nullability,
			}},
			VersionAttribute: attribute,
		}},
	}
	if primary {
		world.Persistence[0].PrimaryKey = []core.CanonicalID{attribute}
	}
	return world
}

func TestPersistenceVersionNeedsARequiredInt64Column(t *testing.T) {
	if diagnostics := ValidatePersistenceVersionColumns(versionColumnWorld(persistence.StorageInt64, persistence.Required, false)); len(diagnostics) != 0 {
		t.Fatalf("a required int64 counter was refused: %+v", diagnostics)
	}
	cases := []struct {
		name        string
		storage     persistence.StorageType
		nullability persistence.Nullability
		primary     bool
		want        string
	}{
		{name: "varchar", storage: persistence.StorageVarchar, nullability: persistence.Required, want: "PERSISTENCE_VERSION_UNSUPPORTED"},
		{name: "nullable", storage: persistence.StorageInt64, nullability: persistence.Optional, want: "PERSISTENCE_VERSION_UNSUPPORTED"},
		{name: "primary key", storage: persistence.StorageInt64, nullability: persistence.Required, primary: true, want: "PERSISTENCE_VERSION_KEY_ATTRIBUTE"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := ValidatePersistenceVersionColumns(versionColumnWorld(test.storage, test.nullability, test.primary))
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == test.want {
					return
				}
			}
			t.Fatalf("diagnostics=%+v, want %s", diagnostics, test.want)
		})
	}
}
