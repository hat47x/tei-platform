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

// A chosen key that names an attribute no row can be addressed by (#8563): the
// surface, the contract and the recipe composition give one answer. Only list is
// carried, the gap names the attribute, and the contract refuses every row
// operation for the reason the gap states.
func TestAKeyThatCannotAddressARowGivesOneAnswerEverywhere(t *testing.T) {
	const region = core.CanonicalID("sales.customer.region")
	typed := semantic.Attribute{ID: region, Symbol: "region", TypeRef: "std.code"}
	for _, step := range []struct {
		name     string
		declared []semantic.Attribute
		stored   bool
		why      string // empty: the key is usable
	}{
		{"declared and stored", []semantic.Attribute{typed}, true, ""},
		{"not stored", []semantic.Attribute{typed}, false, "sales.customer.region is not stored by persistence mapping"},
		{"not declared", nil, true, "sales.customer.region is not declared under data sales.customer"},
	} {
		t.Run(step.name, func(t *testing.T) {
			world := writeContractWorld()
			data := &world.Semantics[0].Data[0]
			data.Attributes = append(data.Attributes, step.declared...)
			data.CandidateKeys[0].Attributes = []core.CanonicalID{"sales.customer.customer_id", region}
			if step.stored {
				world.Persistence[0].Columns = append(world.Persistence[0].Columns, persistenceColumn(string(region), "region"))
			}

			surface := DeriveOperationSurface(world, "app")
			var kinds []string
			for _, operation := range surface.Operations {
				kinds = append(kinds, operation.Kind)
			}
			gaps := map[string]string{}
			for _, gap := range surface.Gaps {
				if gap.Reason == "unresolved-identity-key" {
					gaps[gap.Kind] = gap.Detail
				}
			}
			recipe := compositionOf(t, DeriveStandardRecipes(world, "app"), "sales.customer")
			list := conditionContract(t, world, "app.list.sales.customer")

			if step.why == "" {
				if want := []string{"list", "read", "create", "update"}; !reflect.DeepEqual(kinds, want) || len(gaps) != 0 {
					t.Fatalf("operations=%v gaps=%v, want %v and no key gap", kinds, gaps, want)
				}
				if recipe.State != CompositionUsable || len(list.BusinessKey) != 2 {
					t.Fatalf("recipe=%s list key=%v, want usable and both key attributes", recipe.State, list.BusinessKey)
				}
				return
			}
			if !reflect.DeepEqual(kinds, []string{"list"}) {
				t.Fatalf("operations=%v, want only list", kinds)
			}
			if len(gaps) != 2 || !strings.Contains(gaps["read"], step.why) || gaps["create"] != gaps["read"] {
				t.Fatalf("gaps=%v, want read and create naming %q", gaps, step.why)
			}
			if recipe.State != CompositionPartial || recipe.NextStep == nil || recipe.NextStep.Reason != "unresolved-identity-key" {
				t.Fatalf("recipe state=%s next=%+v, want partial and the key as the next step", recipe.State, recipe.NextStep)
			}
			if len(list.Inputs) != 0 || len(list.BusinessKey) != 0 {
				t.Fatalf("list inputs=%v key=%v, want a contract that names no key", list.Inputs, list.BusinessKey)
			}
			for _, kind := range []string{"read", "create", "update"} {
				if asked := conditionRefusal(t, world, core.CanonicalID("app."+kind+".sales.customer")); !strings.Contains(asked, gaps["read"]) {
					t.Fatalf("asking for the %s contract answers %q, want the gap's reason", kind, asked)
				}
				reason := conditionSyntheticRefusal(t, world, Operation{
					ID: "app." + kind + ".sales.customer", Kind: kind, Target: "sales.customer", Origin: "derived",
					Inputs: []string{"sales.customer.customer_id"},
				})
				if !strings.Contains(reason, gaps["read"]) {
					t.Fatalf("%s refusal %q does not state the gap's reason %q", kind, reason, gaps["read"])
				}
			}
		})
	}
}

// A stored attribute without a type (#8563). As a key it leaves only list, like
// any key no row can be addressed by. The list contract is refused as well, but
// for its output and not for the key: the same attribute outside the key refuses
// the same contract, while the surface and the composition, which do not read
// output types, still carry every operation. Declaring the type settles both.
func TestAStoredAttributeWithoutATypeRefusesTheContractForItsOutput(t *testing.T) {
	const region = core.CanonicalID("sales.customer.region")
	const untyped = "attribute sales.customer.region declares no semantic type"
	all := []string{"list", "read", "create", "update"}
	for _, step := range []struct {
		name    string
		typeRef core.CanonicalID
		inKey   bool
		kinds   []string
		state   string
	}{
		{"key without a type", "", true, []string{"list"}, CompositionPartial},
		{"other attribute without a type", "", false, all, CompositionUsable},
		{"key with a type", "std.code", true, all, CompositionUsable},
		{"other attribute with a type", "std.code", false, all, CompositionUsable},
	} {
		t.Run(step.name, func(t *testing.T) {
			world := writeContractWorld()
			data := &world.Semantics[0].Data[0]
			data.Attributes = append(data.Attributes, semantic.Attribute{ID: region, Symbol: "region", TypeRef: step.typeRef})
			world.Persistence[0].Columns = append(world.Persistence[0].Columns, persistenceColumn(string(region), "region"))
			if step.inKey {
				data.CandidateKeys[0].Attributes = []core.CanonicalID{"sales.customer.customer_id", region}
			}

			surface := DeriveOperationSurface(world, "app")
			var kinds []string
			for _, operation := range surface.Operations {
				kinds = append(kinds, operation.Kind)
			}
			if !reflect.DeepEqual(kinds, step.kinds) {
				t.Fatalf("operations=%v, want %v", kinds, step.kinds)
			}
			if recipe := compositionOf(t, DeriveStandardRecipes(world, "app"), "sales.customer"); string(recipe.State) != step.state {
				t.Fatalf("recipe=%s, want %s", recipe.State, step.state)
			}
			if step.typeRef != "" {
				for _, kind := range all {
					conditionContract(t, world, core.CanonicalID("app."+kind+".sales.customer"))
				}
				return
			}
			list := conditionRefusal(t, world, "app.list.sales.customer")
			if !strings.Contains(list, "output sales.customer.region: "+untyped) || strings.Contains(list, "identity key") {
				t.Fatalf("list refusal %q, want the output type and not the key", list)
			}
			read := conditionRefusal(t, world, "app.read.sales.customer")
			if !strings.Contains(read, untyped) || strings.Contains(read, "unresolved-identity-key") != step.inKey {
				t.Fatalf("read refusal %q, want the missing type, named as the key only when it is one", read)
			}
		})
	}
}

// The header of a collection save is addressed by the same key condition.
func TestACollectionWhoseHeaderKeyIsNotStoredIsNotDerived(t *testing.T) {
	world := collectionTestWorld(true)
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData != "sales.order" {
			continue
		}
		key, err := RecordKey(semanticDataIndex(world)["sales.order"], world.Persistence[i])
		if err != nil || len(key) == 0 {
			t.Fatalf("fixture key=%v err=%v", key, err)
		}
		var kept []persistence.ColumnMapping
		for _, column := range world.Persistence[i].Columns {
			if column.Attribute != key[0] {
				kept = append(kept, column)
			}
		}
		world.Persistence[i].Columns = kept
	}
	surface := DeriveOperationSurface(world, "order_entry")
	for _, operation := range surface.Operations {
		if operation.Target == "sales.order" && operation.Kind != "list" {
			t.Errorf("derived %s although its key is not stored", operation.ID)
		}
	}
	found := false
	for _, gap := range surface.Gaps {
		found = found || gap.Target == "sales.order" && gap.Kind == "save_collection" && gap.Reason == "unresolved-identity-key"
	}
	if !found {
		t.Errorf("gaps=%+v, want the save_collection gap to name the key", surface.Gaps)
	}
}

// The surface rule states the condition the contract refuses on. Each published
// rule keeps the fingerprint of its own text, so changing a stated condition
// without raising the version fails here (#8563).
func TestAChangedConditionShowsInTheRuleFingerprint(t *testing.T) {
	world := writeContractWorld()
	surface := DeriveOperationSurface(world, "app").Rule
	recipe := DeriveStandardRecipes(world, "app").Rule
	for _, rule := range []struct{ name, got, want string }{
		{"surface", surface.Version + " " + surface.Fingerprint, "v7 sha256:002d89694d1fd5374e0e4f9767e0b4261e20df3037e6353f5506a66216f914fb"},
		{"recipe", recipe.Version + " " + recipe.Fingerprint, "v10 sha256:5c915fc5ed943abe66f970a574afbcfe8beb2c20814a0b24b67638f3dd4b5a6e"},
	} {
		if rule.got != rule.want {
			t.Errorf("%s rule = %q, want %q: a changed rule text needs a new version", rule.name, rule.got, rule.want)
		}
	}
}
