package operations

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// TestFormAndDialogueProjectTheAPIsReadPreconditions pins the reserved
// display-time inputs against the API schema that doesn't duplicate them. The
// form and dialogue carry the API's names, x-tei-role values, requiredness and
// the expected object's mutable keys; they never turn those read values into
// editable fields or answered slots.
func TestFormAndDialogueProjectTheAPIsReadPreconditions(t *testing.T) {
	cases := []struct {
		name  string
		world ir.World
		op    string
	}{
		{"versioned ordinary update", outcomeNamedActionVersionedWorld(), "order_entry.update.sales.order"},
		{"versioned approve", outcomeNamedActionVersionedWorld(), "order_entry.approve_order"},
		{"unversioned ordinary update", outcomeNamedActionMixedWorld(), "order_entry.update.sales.order"},
		{"unversioned cancel", outcomeNamedActionMixedWorld(), "order_entry.cancel_order"},
		{"create", immutableAttributeWorld(), "order_entry.create.sales.order"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op := core.CanonicalID(tc.op)
			api, err := BuildOperationAPI(tc.world, "order_entry", op)
			if err != nil {
				t.Fatalf("api: %v", err)
			}
			schema := schemaObject(t, api, tc.op+"Input")
			properties, _ := schema["properties"].(map[string]any)
			required := map[string]bool{}
			if raw, ok := schema["required"].([]string); ok {
				for _, name := range raw {
					required[name] = true
				}
			}
			contract, err := BuildOperationContract(tc.world, "order_entry", op)
			if err != nil {
				t.Fatalf("contract: %v", err)
			}
			var want []ReadPrecondition
			for _, name := range []string{DeclaredUpdateExpectedField, DeclaredUpdateExpectedVersionField} {
				property, present := properties[name].(map[string]any)
				if !present {
					continue
				}
				pre := ReadPrecondition{
					Name:     name,
					Role:     property["x-tei-role"].(string),
					Required: required[name],
				}
				if name == DeclaredUpdateExpectedVersionField {
					attribute := contract.versionAttribute
					if attribute == "" {
						t.Fatalf("api has %s but no mapped version attribute", name)
					}
					pre.Attribute = attribute
				} else {
					if keys, ok := property["properties"].(map[string]any); ok {
						for key := range keys {
							pre.Fields = append(pre.Fields, core.LocalName(key))
						}
					}
					sort.Slice(pre.Fields, func(i, j int) bool { return pre.Fields[i] < pre.Fields[j] })
				}
				want = append(want, pre)
			}

			form, err := BuildOperationForm(tc.world, "order_entry", op)
			if err != nil {
				t.Fatalf("form: %v", err)
			}
			if !reflect.DeepEqual(form.ReadPreconditions, want) {
				t.Fatalf("form readPreconditions=%+v, want API %+v", form.ReadPreconditions, want)
			}
			channel, err := BuildDialogueChannel(tc.world, "order_entry", op)
			if err != nil {
				t.Fatalf("dialogue: %v", err)
			}
			if !reflect.DeepEqual(channel.ReadPreconditions, want) {
				t.Fatalf("dialogue readPreconditions=%+v, want API %+v", channel.ReadPreconditions, want)
			}
			for _, field := range form.Fields {
				if field.Name == DeclaredUpdateExpectedField || field.Name == DeclaredUpdateExpectedVersionField {
					t.Fatalf("form turned the reserved read input %s into a writable field", field.Name)
				}
			}
			for _, slot := range channel.Slots {
				if slot.Name == DeclaredUpdateExpectedField || slot.Name == DeclaredUpdateExpectedVersionField {
					t.Fatalf("dialogue turned the reserved read input %s into a caller slot", slot.Name)
				}
			}
		})
	}
}

// TestReadPreconditionsRequireTheDisplayedVersionOnlyWhenMapped pins the
// version source: the form and dialogue name the mapped version attribute as a
// required read-version only for a versioned update, and never for a create.
func TestReadPreconditionsRequireTheDisplayedVersionOnlyWhenMapped(t *testing.T) {
	for _, tc := range []struct {
		name  string
		world ir.World
	}{
		{"versioned", outcomeNamedActionVersionedWorld()},
		{"unversioned", outcomeNamedActionOperationWorld()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form, err := BuildOperationForm(tc.world, "order_entry", "order_entry.update.sales.order")
			if err != nil {
				t.Fatalf("form: %v", err)
			}
			var got *ReadPrecondition
			for i := range form.ReadPreconditions {
				if form.ReadPreconditions[i].Role == "read-version" {
					got = &form.ReadPreconditions[i]
				}
			}
			wantVersioned := tc.name == "versioned"
			if (got != nil) != wantVersioned {
				t.Fatalf("read-version projection=%+v, versioned=%t", got, wantVersioned)
			}
			if got != nil && (!got.Required || got.Name != DeclaredUpdateExpectedVersionField || got.Attribute != "sales.order.row_version") {
				t.Fatalf("read-version=%+v", got)
			}
		})
	}
}

// TestDialogueSessionCarriesReadPreconditions makes the dialogue consumer see
// the same reservation as its channel without turning those displayed values
// into answer slots.
func TestDialogueSessionCarriesReadPreconditions(t *testing.T) {
	world := outcomeNamedActionVersionedWorld()
	channel, err := BuildDialogueChannel(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("channel: %v", err)
	}
	session, err := StartDialogueSession(world, "order_entry", "order_entry.update.sales.order", "gui-form")
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	if !reflect.DeepEqual(session.ReadPreconditions, channel.ReadPreconditions) {
		t.Fatalf("session readPreconditions=%+v, want channel %+v", session.ReadPreconditions, channel.ReadPreconditions)
	}
	limitFound := false
	for _, limit := range session.AuthorityLimits {
		if strings.Contains(limit, "complete-means") && strings.Contains(limit, "readPreconditions") {
			limitFound = true
		}
	}
	if !limitFound {
		t.Fatalf("session does not state that Complete does not mean the read preconditions were supplied: %v", session.AuthorityLimits)
	}
	for _, reserved := range []string{DeclaredUpdateExpectedField, DeclaredUpdateExpectedVersionField} {
		for _, name := range session.Remaining {
			if name == reserved {
				t.Fatalf("the session asks %s as an answer slot: %v", reserved, session.Remaining)
			}
		}
	}
}

// Two Databases may map one Data. Only the mapping this operation writes says
// whether its update has a version; the other one's version is compared by nobody.
func TestTheVersionComesFromTheMappingTheOperationWrites(t *testing.T) {
	const op = core.CanonicalID("order_entry.update.sales.order")
	for _, tc := range []struct {
		name          string
		world         ir.World
		other         core.CanonicalID
		wantVersioned bool
	}{
		{"only the other database declares a version", outcomeNamedActionMixedWorld(), "sales.order.order_id", false},
		{"only the written database declares a version", outcomeNamedActionVersionedWorld(), "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mapping := range tc.world.Persistence {
				if mapping.SemanticData == "sales.order" {
					mapping.ID, mapping.Database, mapping.VersionAttribute = "archive.order", "archive", tc.other
					// First, so that taking whichever comes first is not enough.
					tc.world.Persistence = append([]persistence.Mapping{mapping}, tc.world.Persistence...)
					break
				}
			}
			form, err := BuildOperationForm(tc.world, "order_entry", op)
			if err != nil {
				t.Fatal(err)
			}
			asked := false
			for _, precondition := range form.ReadPreconditions {
				asked = asked || precondition.Name == DeclaredUpdateExpectedVersionField
			}
			api, err := BuildOperationAPI(tc.world, "order_entry", op)
			if err != nil {
				t.Fatal(err)
			}
			_, inAPI := schemaObject(t, api, string(op)+"Input")["properties"].(map[string]any)[DeclaredUpdateExpectedVersionField]
			update, err := DeriveDeclaredUpdate(tc.world, "order_entry", "order_entry.approve_order")
			if err != nil {
				t.Fatal(err)
			}
			if asked != tc.wantVersioned || inAPI != tc.wantVersioned || update.Versioned != tc.wantVersioned {
				t.Fatalf("version asked by form=%v api=%v host=%v, want %v", asked, inAPI, update.Versioned, tc.wantVersioned)
			}
		})
	}
}
