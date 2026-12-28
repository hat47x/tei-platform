package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func updateInputBindingWorld(capInputs []semantic.Parameter, bindings []application.CommandInputBinding) ir.World {
	world := outcomeNamedActionMixedWorld()
	for i := range world.Semantics[0].Capabilities {
		if world.Semantics[0].Capabilities[i].ID == "sales.order.approve" {
			world.Semantics[0].Capabilities[i].Inputs = capInputs
		}
	}
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.approve_order" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Commands {
			if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
				pattern.Interaction.Commands[j].Inputs = bindings
			}
		}
	}
	return world
}

func alignedUpdateInputBindingWorld() ir.World {
	return updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
			{Name: "memo", Type: "std.text"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
			{Name: "memo", Attribute: "sales.order.memo"},
		},
	)
}

// TestDeclaredUpdateRefusesInputNameBoundToDifferentAttribute fixes the
// measured projection defect: a Capability input named like one request field
// was bound to another attribute, so the Host wrote that other attribute
// while it compared the expected value with the stated one. The names and attributes must be one identity.
func TestDeclaredUpdateRefusesInputNameBoundToDifferentAttribute(t *testing.T) {
	world := alignedUpdateInputBindingWorld()
	if _, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order"); err != nil {
		t.Fatalf("aligned input bindings must derive: %v", err)
	}
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.approve_order" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Commands {
			if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
				for k := range pattern.Interaction.Commands[j].Inputs {
					if pattern.Interaction.Commands[j].Inputs[k].Name == "memo" {
						pattern.Interaction.Commands[j].Inputs[k].Attribute = "sales.order.status"
					}
				}
			}
		}
	}
	_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err == nil ||
		!strings.Contains(err.Error(), "input memo is bound to attribute sales.order.status") ||
		!strings.Contains(err.Error(), "request field named memo is attribute sales.order.memo") {
		t.Fatalf("misbound Capability input was not refused with names: %v", err)
	}
}

// TestWriteScopeFieldOutsideCapabilityIsRemovedFromThisOperation fixes the
// other half of the binding rule. A Database Contract may permit several writes
// and several operations may share that Contract. An attribute the bound
// Capability does not name is not this operation's request field: it is removed
// from the request projection (no form/API/dialogue/precondition offers it and
// no generated route sends it) instead of being accepted and silently dropped.
// The write declaration itself is unchanged.
func TestWriteScopeFieldOutsideCapabilityIsRemovedFromThisOperation(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
		},
	)
	const operation = "order_entry.update.sales.order"
	contract, err := BuildOperationContract(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("contract: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		t.Fatalf("scope not derived: %+v", contract.UpdateScope)
	}
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order.memo" {
			t.Fatalf("the contract still offers memo, which this Capability cannot supply: %v", contract.UpdateScope.Attributes)
		}
	}
	api, err := BuildOperationAPI(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("api: %v", err)
	}
	properties := schemaProperties(t, api, operation+"Input")
	if _, offered := properties["memo"]; offered {
		t.Fatalf("the API request offers a field the Capability cannot supply: %v", properties)
	}
	if _, offered := properties["status"]; !offered {
		t.Fatalf("the API request lost the supported mutable field status: %v", properties)
	}
	form, err := BuildOperationForm(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	for _, field := range form.Fields {
		if field.Name == "memo" {
			t.Fatalf("the form offers a field the Capability cannot supply: %+v", field)
		}
	}
	for _, precondition := range form.ReadPreconditions {
		for _, name := range precondition.Fields {
			if name == "memo" {
				t.Fatalf("the read precondition expects a field the Capability cannot supply: %+v", precondition)
			}
		}
	}
	channel, err := BuildDialogueChannel(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("dialogue: %v", err)
	}
	for _, slot := range channel.Slots {
		if slot.Name == "memo" {
			t.Fatalf("the dialogue asks for a field the Capability cannot supply: %+v", slot)
		}
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("the shared write scope must derive for this operation: %v", err)
	}
	if _, offered := update.Mutable["memo"]; offered {
		t.Fatalf("the declared update still lists memo as mutable: %v", update.Mutable)
	}
	if update.Mutable["status"] != "sales.order.status" {
		t.Fatalf("the supported mutable field status is missing: %v", update.Mutable)
	}
}

// TestFixedTransitionInputDoesNotNeedACapabilityInput fixes the regression the
// first binding check introduced. The server supplies a transition's fixed
// target attribute, so that attribute stays in the update scope and is a valid
// FixedInput even when the Capability names no input for it. The mutable memo
// keeps its normal request field.
func TestFixedTransitionInputDoesNotNeedACapabilityInput(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "memo", Type: "std.text"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "memo", Attribute: "sales.order.memo"},
		},
	)
	const operation = "order_entry.approve_order"
	contract, err := BuildOperationContract(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("contract: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		t.Fatalf("scope not derived: %+v", contract.UpdateScope)
	}
	foundStatus := false
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order.status" {
			foundStatus = true
		}
	}
	if !foundStatus {
		t.Fatalf("the server-fixed transition target was dropped from the scope: %v", contract.UpdateScope.Attributes)
	}
	form, err := BuildOperationForm(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	status := formFieldOf(t, form, "status")
	if !status.ReadOnly || status.FixedValue != "T" {
		t.Fatalf("fixed transition status=%+v, want read-only fixed T", status)
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("a fixed transition input must not require a Capability input: %v", err)
	}
	if len(update.FixedInputs) != 1 || update.FixedInputs[0].Name != "status" || update.FixedInputs[0].Value != "T" {
		t.Fatalf("fixed transition inputs=%+v", update.FixedInputs)
	}
	if update.Mutable["memo"] != "sales.order.memo" {
		t.Fatalf("the mutable memo field is missing: %v", update.Mutable)
	}
	if _, supplied := update.Mutable["status"]; supplied {
		t.Fatalf("the fixed transition target leaked into mutable fields: %v", update.Mutable)
	}
}

// TestSharedWriteScopeLeavesExtraFieldOutOfANamedAction fixes the shared
// Contract case behind the Owner-adopted scope test: the Contract permits memo
// and status, this cancellation/approval Capability names only the key and
// status. The operation still derives (it does not reject the shared Contract),
// but memo is not in its request scope and status stays the server-fixed input.
func TestSharedWriteScopeLeavesExtraFieldOutOfANamedAction(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
		},
	)
	const operation = "order_entry.approve_order"
	contract, err := BuildOperationContract(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("contract: %v", err)
	}
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order.memo" {
			t.Fatalf("memo leaked into a Capability that does not name it: %v", contract.UpdateScope.Attributes)
		}
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", operation)
	if err != nil {
		t.Fatalf("the shared Contract must still derive this named action: %v", err)
	}
	if len(update.Mutable) != 0 {
		t.Fatalf("the named action invented mutable fields: %v", update.Mutable)
	}
	if len(update.FixedInputs) != 1 || update.FixedInputs[0].Name != "status" || update.FixedInputs[0].Value != "T" {
		t.Fatalf("the fixed transition input was lost: %+v", update.FixedInputs)
	}
}

// TestDeclaredUpdateRefusesCapabilityInputOutsideItsRequestFields fixes the
// name half of the same rule: a Capability input that is neither a Key nor a
// client-mutable field can never be supplied by the generated request.
func TestDeclaredUpdateRefusesCapabilityInputOutsideItsRequestFields(t *testing.T) {
	world := alignedUpdateInputBindingWorld()
	for i := range world.Semantics[0].Capabilities {
		if world.Semantics[0].Capabilities[i].ID == "sales.order.approve" {
			world.Semantics[0].Capabilities[i].Inputs = append(world.Semantics[0].Capabilities[i].Inputs,
				semantic.Parameter{Name: "extra", Type: "std.text"})
		}
	}
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.approve_order" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Commands {
			if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
				pattern.Interaction.Commands[j].Inputs = append(pattern.Interaction.Commands[j].Inputs,
					application.CommandInputBinding{Name: "extra", Attribute: "sales.order.status"})
			}
		}
	}
	_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err == nil || !strings.Contains(err.Error(), "Capability sales.order.approve input extra is not a Key or client-mutable field") {
		t.Fatalf("Capability input outside the request fields was not refused: %v", err)
	}
}

// The Command runs the record Pattern, so its binding decides the column that
// is written even when the http-api Pattern states the right one.
func TestDeclaredUpdateRefusesAMisboundRecordPatternBehindACorrectRoute(t *testing.T) {
	for _, tc := range []struct{ memo, refusal string }{
		{memo: "sales.order.memo"},
		{memo: "sales.order.status", refusal: "input memo is bound to attribute sales.order.status"},
	} {
		world := alignedUpdateInputBindingWorld()
		changed := 0
		for i := range world.Applications[0].Patterns {
			pattern := &world.Applications[0].Patterns[i]
			if pattern.Kind != application.PatternRecord || pattern.Interaction == nil {
				continue
			}
			for j := range pattern.Interaction.Commands {
				if pattern.Interaction.Commands[j].Capability == "sales.order.approve" {
					pattern.Interaction.Commands[j].Inputs = []application.CommandInputBinding{
						{Name: "order_id", Attribute: "sales.order.order_id"},
						{Name: "status", Attribute: "sales.order.status"},
						{Name: "memo", Attribute: core.CanonicalID(tc.memo)},
					}
					changed++
				}
			}
		}
		if changed != 1 {
			t.Fatalf("changed %d record Patterns, want 1", changed)
		}
		_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
		if tc.refusal == "" && err != nil {
			t.Fatalf("a correctly bound record Pattern must derive: %v", err)
		}
		if tc.refusal != "" && (err == nil || !strings.Contains(err.Error(), tc.refusal)) {
			t.Fatalf("a misbound record Pattern was not refused: %v", err)
		}
	}
}

// TestAnInputBoundUnderAnotherNameStaysInTheUpdateScope: the scope is read by
// attribute, also by the write entrance that takes attribute IDs, so the binding
// decides it and not the input's name. The generated route sends attribute-local
// names, which such a Capability does not take, so that route is still refused.
func TestAnInputBoundUnderAnotherNameStaysInTheUpdateScope(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
			{Name: "note", Type: "std.text"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
			{Name: "note", Attribute: "sales.order.memo"},
		},
	)
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, attribute := range contract.UpdateScope.Attributes {
		found = found || attribute == "sales.order.memo"
	}
	if !found {
		t.Fatalf("memo is bound to an input of the Capability but left the scope: %v", contract.UpdateScope.Attributes)
	}
	if update, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order"); err == nil {
		t.Fatalf("the generated route cannot supply the input note, but derived %+v", update)
	}
}

// TestAnUnboundInputKeepsItsAttributeLocalName: the Command resolves an input
// the Pattern does not bind by its attribute-local name, which is the request
// field of that name. Binding only some inputs is therefore not a mismatch.
func TestAnUnboundInputKeepsItsAttributeLocalName(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
			{Name: "memo", Type: "std.text"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
		},
	)
	update, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("memo is unbound and names the attribute memo: %v", err)
	}
	if update.Mutable["memo"] != "sales.order.memo" || update.Mutable["status"] != "sales.order.status" {
		t.Fatalf("mutable fields: %v", update.Mutable)
	}
}

// TestAnotherPatternBindingDoesNotWidenThisOperationsScope fixes the scope
// leak of the binding-based narrowing: a binding stated only by a different
// Pattern of the same Capability must not add its attribute to this operation.
// Only this operation's own Pattern and the record Patterns of its target count.
func TestAnotherPatternBindingDoesNotWidenThisOperationsScope(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
			{Name: "note", Type: "std.text"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
		},
	)
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.unrelated_note", Kind: application.PatternCommand,
		Capability: "sales.order.approve",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
			Capability: "sales.order.approve",
			Inputs: []application.CommandInputBinding{
				{Name: "note", Attribute: "sales.order.memo"},
			},
			Bindings: []application.InteractionBinding{{
				Entry: "http-api", Route: "/orders/unrelated-note", Method: "post", BodyFormat: "json",
			}},
		}}},
	})

	contract, err := BuildOperationContract(world, "order_entry", "order_entry.approve_order")
	if err != nil {
		t.Fatalf("contract: %v", err)
	}
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order.memo" {
			t.Fatalf("another Pattern's note-to-memo binding leaked into this operation's scope: %v", contract.UpdateScope.Attributes)
		}
	}
	foundStatus := false
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order.status" {
			foundStatus = true
		}
	}
	if !foundStatus {
		t.Fatalf("this operation's own status binding was lost: %v", contract.UpdateScope.Attributes)
	}
}

// TestAnotherPatternsBindingDoesNotWidenThisUpdateScope: the input bindings that
// narrow one operation are the bindings of that operation's own command
// Patterns. A second operation that runs the same Capability and binds an input
// to another attribute must not add that attribute to this operation's request
// scope: the contracts of two operations on one Capability stay separate.
func TestAnotherPatternsBindingDoesNotWidenThisUpdateScope(t *testing.T) {
	world := alignedUpdateInputBindingWorld()
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.order.note", Symbol: "note", TypeRef: "std.text"})
	world.Persistence[0].Columns = append(world.Persistence[0].Columns,
		persistence.ColumnMapping{
			Attribute: "sales.order.note", Column: "note",
			Storage: persistence.StorageVarchar, Nullability: persistence.Optional,
		})
	world.Databases[0].Contracts[0].Writes = append(world.Databases[0].Contracts[0].Writes, "sales.order.note")
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.other_approve", Kind: application.PatternCommand, Capability: "sales.order.approve",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
			Capability: "sales.order.approve",
			Inputs: []application.CommandInputBinding{{
				Name: "memo", Attribute: "sales.order.note",
			}},
		}}},
	})

	contract, err := BuildOperationContract(world, "order_entry", core.CanonicalID("order_entry.update.sales.order"))
	if err != nil {
		t.Fatalf("the operation contract with a second Pattern: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		t.Fatalf("the operation lost its derived update scope: %+v", contract.UpdateScope)
	}
	for _, attribute := range contract.UpdateScope.Attributes {
		if attribute == "sales.order.note" {
			t.Fatalf("another Pattern's binding added sales.order.note to this operation's scope: %v", contract.UpdateScope.Attributes)
		}
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", core.CanonicalID("order_entry.update.sales.order"))
	if err != nil {
		t.Fatalf("another Pattern's binding broke this operation's derivation: %v", err)
	}
	if _, offered := update.Mutable["note"]; offered {
		t.Fatalf("another Pattern's binding offered note in this operation's Mutable: %v", update.Mutable)
	}
	if update.Mutable["memo"] != "sales.order.memo" {
		t.Fatalf("this operation's own bound memo field is missing: %v", update.Mutable)
	}
}

// TestADerivedOperationsProjectionsNameTheSameScopeAsItsDerivedUpdate: a
// derived operation (its basis names no declared Pattern) must present the same
// narrowed scope in Form, ReadPreconditions, Dialogue and API, and hand exactly
// that scope to the declared update. A write-scope attribute the narrowing
// removed (memo) is in none of them.
func TestADerivedOperationsProjectionsNameTheSameScopeAsItsDerivedUpdate(t *testing.T) {
	world := updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
		},
	)
	const operation = "order_entry.update.sales.order"
	op := core.CanonicalID(operation)
	contract, err := BuildOperationContract(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		t.Fatalf("the derived operation lost its derived scope: %+v", contract.UpdateScope)
	}
	if len(contract.UpdateScope.Attributes) != 1 || contract.UpdateScope.Attributes[0] != "sales.order.status" {
		t.Fatalf("the derived operation's scope=%v, want only sales.order.status", contract.UpdateScope.Attributes)
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", op)
	if err != nil {
		t.Fatalf("the derived operation must derive: %v", err)
	}
	if len(update.Mutable) != 1 || update.Mutable["status"] != "sales.order.status" {
		t.Fatalf("the derived update's Mutable=%v, want only status", update.Mutable)
	}

	form, err := BuildOperationForm(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	var formEditable []core.CanonicalID
	for _, field := range form.Fields {
		if !field.ReadOnly {
			formEditable = append(formEditable, field.Attribute)
		}
		if field.Name == "memo" {
			t.Fatalf("the form offers the removed write-scope attribute: %+v", field)
		}
	}
	if len(formEditable) != 1 || formEditable[0] != "sales.order.status" {
		t.Fatalf("the form's editable attributes=%v, want only sales.order.status", formEditable)
	}
	var formExpected []core.LocalName
	for _, precondition := range form.ReadPreconditions {
		if precondition.Name == DeclaredUpdateExpectedField {
			formExpected = precondition.Fields
		}
	}
	if len(formExpected) != 1 || string(formExpected[0]) != "status" {
		t.Fatalf("ReadPreconditions expected fields=%v, want only status", formExpected)
	}
	channel, err := BuildDialogueChannel(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	var dialogueAnswerable []string
	for _, slot := range channel.Slots {
		if !slot.ReadOnly {
			dialogueAnswerable = append(dialogueAnswerable, slot.Name)
		}
		if slot.Name == "memo" {
			t.Fatalf("the dialogue asks for the removed write-scope attribute: %+v", slot)
		}
	}
	if len(dialogueAnswerable) != 1 || dialogueAnswerable[0] != "status" {
		t.Fatalf("the dialogue's answerable slots=%v, want only status", dialogueAnswerable)
	}
	api, err := BuildOperationAPI(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	properties := schemaProperties(t, api, operation+"Input")
	expected, ok := properties[DeclaredUpdateExpectedField].(map[string]any)
	if !ok {
		t.Fatalf("API has no expected object: %v", properties)
	}
	expectedProperties, _ := expected["properties"].(map[string]any)
	if len(expectedProperties) != 1 {
		t.Fatalf("API expected properties=%v, want only status", expectedProperties)
	}
	if _, offered := expectedProperties["status"]; !offered {
		t.Fatalf("API expected properties=%v, want status", expectedProperties)
	}
	if _, offered := properties["memo"]; offered {
		t.Fatalf("API publishes the removed write-scope attribute memo as a request field")
	}
}

// TestWithoutBindingsTheCapabilityStillLimitsTheRequest: the Command resolves an
// input no Pattern binds by its attribute-local name, so a field the Capability
// does not take would be dropped behind an answer that says applied.
func TestWithoutBindingsTheCapabilityStillLimitsTheRequest(t *testing.T) {
	const operation = "order_entry.update.sales.order"
	inputs := []semantic.Parameter{{Name: "order_id", Type: "std.code"}, {Name: "status", Type: "sales.order_status"}}
	world := updateInputBindingWorld(inputs, nil)
	update, err := DeriveDeclaredUpdate(world, "order_entry", operation)
	if err != nil {
		t.Fatal(err)
	}
	if len(update.Mutable) != 1 || update.Mutable["status"] != "sales.order.status" {
		t.Fatalf("the request offers %v; the Capability takes only status", update.Mutable)
	}
	api, err := BuildOperationAPI(world, "order_entry", operation)
	if err != nil {
		t.Fatal(err)
	}
	if _, offered := schemaProperties(t, api, operation+"Input")["memo"]; offered {
		t.Fatal("the document offers memo, which the Capability does not take")
	}
	_, err = DeriveDeclaredUpdate(updateInputBindingWorld(append(inputs, semantic.Parameter{Name: "extra", Type: "std.text"}), nil), "order_entry", operation)
	if err == nil || !strings.Contains(err.Error(), "input extra is not a Key or client-mutable field") {
		t.Fatalf("an input no request can carry was not refused: %v", err)
	}
	_, err = DeriveDeclaredUpdate(updateInputBindingWorld(nil, nil), "order_entry", operation)
	if err == nil || !strings.Contains(err.Error(), "is not an input of Capability") {
		t.Fatalf("a Capability without inputs was not refused: %v", err)
	}
}
