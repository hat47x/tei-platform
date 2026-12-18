package operations

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// Two candidate keys and no declaration naming the identity (#8563): neither
// declaration order nor ID order picks one, so no operation that addresses a row
// is derived and the configuration check says why.
func TestSeveralCandidateKeysAreAmbiguous(t *testing.T) {
	code := semantic.CandidateKey{ID: "sales.customer.z_code", Attributes: []core.CanonicalID{"sales.customer.name"}}
	// Neither is the physical primary key (customer_id), which would be the identity.
	business := semantic.CandidateKey{ID: "sales.customer.a_business", Attributes: []core.CanonicalID{"sales.customer.customer_id", "sales.customer.name"}}
	for _, keys := range [][]semantic.CandidateKey{{code, business}, {business, code}} {
		world := writeContractWorld()
		world.Semantics[0].Data[0].CandidateKeys = keys

		surface := DeriveOperationSurface(world, "app")
		for _, operation := range surface.Operations {
			if operation.Kind != "list" {
				t.Fatalf("derived %s although the identity key is ambiguous", operation.ID)
			}
		}
		refused := map[string]bool{}
		for _, gap := range surface.Gaps {
			if gap.Reason == "ambiguous-identity-key" {
				refused[gap.Kind] = true
			}
		}
		if !reflect.DeepEqual(refused, map[string]bool{"read": true, "create": true}) {
			t.Fatalf("ambiguous gaps=%v, want read and create", refused)
		}
		diagnostics := OperationKindDiagnostics(world)
		if len(diagnostics) != 1 || diagnostics[0].Code != "AMBIGUOUS_IDENTITY_KEY" ||
			!strings.Contains(diagnostics[0].Message, "sales.customer.a_business, sales.customer.z_code") {
			t.Fatalf("diagnostics=%v", diagnostics)
		}
		list, err := BuildOperationContract(world, "app", "app.list.sales.customer")
		if err != nil || len(list.BusinessKey) != 0 {
			t.Fatalf("list contract key=%v err=%v, want a contract with no business key", list.BusinessKey, err)
		}
	}
}

// Several candidates, one of which is the physical primary key (in any attribute
// order): that is the identity. Without it the keys stay ambiguous.
func TestPrimaryKeyAmongCandidatesIsTheRecordKey(t *testing.T) {
	pk := semantic.CandidateKey{ID: "s.d.pk", Attributes: []core.CanonicalID{"s.d.b", "s.d.a"}}
	uq := semantic.CandidateKey{ID: "s.d.uq", Attributes: []core.CanonicalID{"s.d.c"}}
	mapping := persistence.Mapping{PrimaryKey: []core.CanonicalID{"s.d.a", "s.d.b"}}
	got, err := RecordKey(semantic.Data{ID: "s.d", CandidateKeys: []semantic.CandidateKey{uq, pk}}, mapping)
	if err != nil || !reflect.DeepEqual(got, []core.CanonicalID{"s.d.b", "s.d.a"}) {
		t.Fatalf("key=%v err=%v", got, err)
	}
	if _, err := RecordKey(semantic.Data{ID: "s.d", CandidateKeys: []semantic.CandidateKey{uq, pk}}, persistence.Mapping{PrimaryKey: []core.CanonicalID{"s.d.z"}}); !errors.Is(err, ErrAmbiguousRecordKey) {
		t.Fatalf("err=%v, want ambiguous", err)
	}
}
