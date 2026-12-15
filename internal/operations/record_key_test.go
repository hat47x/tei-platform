package operations

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// Two candidate keys and no declaration naming the identity (#8563): neither
// declaration order nor ID order picks one, so no operation that addresses a row
// is derived and the configuration check says why.
func TestSeveralCandidateKeysAreAmbiguous(t *testing.T) {
	code := semantic.CandidateKey{ID: "sales.customer.z_code", Attributes: []core.CanonicalID{"sales.customer.name"}}
	business := semantic.CandidateKey{ID: "sales.customer.a_business", Attributes: []core.CanonicalID{"sales.customer.customer_id"}}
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
