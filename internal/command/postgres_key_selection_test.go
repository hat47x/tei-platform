package command

import (
	"errors"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// The store addresses a row by the contract's key and never by declaration
// order (#8563).
func TestThePostgresStoreUsesTheContractKey(t *testing.T) {
	code := semantic.CandidateKey{ID: "s.order.z_code", Attributes: []core.CanonicalID{"s.order.code"}}
	business := semantic.CandidateKey{ID: "s.order.a_business", Attributes: []core.CanonicalID{"s.order.number"}}
	world := func(keys ...semantic.CandidateKey) ir.World {
		return ir.World{
			Semantics:   []semantic.Namespace{{ID: "s", Data: []semantic.Data{{ID: "s.order", CandidateKeys: keys}}}},
			Persistence: []persistence.Mapping{{SemanticData: "s.order", PrimaryKey: []core.CanonicalID{"s.order.id"}}},
		}
	}
	effect := &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "s.order"}
	values := map[core.CanonicalID]string{"s.order.id": "1", "s.order.code": "A/1", "s.order.number": "9"}

	change, err := postgresEntityChange(world(code), effect, values)
	if err != nil || change.Key != saveunit.EncodeKey(saveunit.KeyValue{Attribute: "s.order.code", Value: "A/1"}) {
		t.Fatalf("change=%+v err=%v", change, err)
	}

	for _, ambiguous := range []ir.World{world(code, business), world(business, code)} {
		if _, err := postgresEntityChange(ambiguous, effect, values); !errors.Is(err, operations.ErrAmbiguousRecordKey) {
			t.Fatalf("err=%v, want the ambiguous-key refusal", err)
		}
		mappings, err := PostgresMappingsFromWorld(ambiguous)
		if err != nil || len(mappings) != 0 {
			t.Fatalf("mappings=%v err=%v, want the ambiguous Data left unmapped", mappings, err)
		}
	}
}
