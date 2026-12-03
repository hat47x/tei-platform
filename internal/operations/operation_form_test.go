package operations

import (
	"testing"

	"tei/internal/core"
)

// TestOperationFormIsAConsumerOfTheContract fixes the rule that a generated form
// carries nothing the operation contract does not carry: labels and values are
// read from the same World, required flags come from the contract, and the
// outcome vocabulary is the binding's.
func TestOperationFormIsAConsumerOfTheContract(t *testing.T) {
	form, err := BuildOperationForm(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the create form: %v", err)
	}
	if OperationFormSchemaVersion != "tei.operations.operation-form/v0" {
		t.Fatalf("schema version literal changed: %q", OperationFormSchemaVersion)
	}
	if form.SchemaVersion != "tei.operations.operation-form/v0" {
		t.Fatalf("schemaVersion=%q", form.SchemaVersion)
	}
	if form.Effect != "read-only" {
		t.Fatalf("form effect=%q; a form must not claim execution authority", form.Effect)
	}
	if form.Title != "create sales.customer" {
		t.Fatalf("title=%q", form.Title)
	}
	if len(form.Fields) != 2 {
		t.Fatalf("fields=%+v", form.Fields)
	}
	for _, field := range form.Fields {
		if field.Attribute != core.CanonicalID("sales.customer."+string(field.Name)) {
			t.Fatalf("field %s lost canonical identity: %s", field.Name, field.Attribute)
		}
		if field.Label == "" {
			t.Fatalf("field %s has no label", field.Name)
		}
		if field.Control == "" {
			t.Fatalf("field %s has no control", field.Name)
		}
	}
	// The business key is named in the form, so a screen can focus it.
	if len(form.BusinessKey) != 1 || form.BusinessKey[0] != "customer_id" {
		t.Fatalf("businessKey=%+v", form.BusinessKey)
	}
	// The create has no update scope: the form must not present one.
	if form.UpdateScope != nil {
		t.Fatalf("create form declares an update scope: %+v", form.UpdateScope)
	}
	// Confirmed results are the declared outcomes, with readable messages.
	names := map[core.LocalName]bool{}
	for _, action := range form.Actions {
		names[action.Outcome] = true
		if action.Message == "" {
			t.Fatalf("action %s has no message", action.Outcome)
		}
	}
	if !names["created"] || !names["duplicate"] || len(names) != 2 {
		t.Fatalf("actions=%+v", form.Actions)
	}
	// The declared rule is shown next to the form.
	if len(form.Messages) != 1 || form.Messages[0].Rule != "sales.customer.name_present" ||
		form.Messages[0].Kind != "positive" {
		t.Fatalf("messages=%+v", form.Messages)
	}
	for _, limit := range form.AuthorityLimits {
		if limit == "form-is-not-execution-authority" {
			return
		}
	}
	t.Fatalf("form does not state that it is not execution authority: %v", form.AuthorityLimits)
}

// TestOperationFormDoesNotOfferAnEditScopeTheContractLacks fixes the update side:
// the surface derives no writable scope, so the form renders the key read-only
// and carries the underived scope instead of inventing editable fields.
func TestOperationFormDoesNotOfferAnEditScopeTheContractLacks(t *testing.T) {
	form, err := BuildOperationForm(contractWorld(), "app", "app.update.sales.customer")
	if err != nil {
		t.Fatalf("build the update form: %v", err)
	}
	if form.Kind != "update" {
		t.Fatalf("kind=%q", form.Kind)
	}
	if form.UpdateScope == nil || form.UpdateScope.Derived {
		t.Fatalf("update form must carry the underived scope: %+v", form.UpdateScope)
	}
	if len(form.Fields) == 0 {
		t.Fatalf("update form has no fields")
	}
	for _, field := range form.Fields {
		if !field.ReadOnly {
			t.Fatalf("update form offers editable field %s although the contract derives no scope", field.Name)
		}
	}
}

// TestOperationFormUnknownOperationIsAnError fixes fail-closed behaviour.
func TestOperationFormUnknownOperationIsAnError(t *testing.T) {
	if _, err := BuildOperationForm(contractWorld(), "app", "app.save.sales.customer"); err == nil {
		t.Fatal("an underived operation received a form")
	}
}

func TestOperationFormDoesNotFallBackToAnotherApplication(t *testing.T) {
	// Form construction is a consumer of the selected application contract,
	// not a way to discover a similarly named operation in another app.
	if _, err := BuildOperationForm(contractWorld(), "other_app", "app.create.sales.customer"); err == nil {
		t.Fatal("a different application's operation was exposed as a form")
	}
}
