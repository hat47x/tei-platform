package realization

import (
	"testing"
)

func TestContractQueryExecutorBindingFormDefaultsToNativeSQL(t *testing.T) {
	_, _, _, bindings := contractQueryBindingFixture()
	if got := bindings[0].EffectiveForm(); got != DBExecutionFormNativeSQL {
		t.Fatalf("an omitted form must mean native SQL, got %q", got)
	}
	bindings[0].Form = DBExecutionFormDatabaseFunction
	if got := bindings[0].EffectiveForm(); got != DBExecutionFormDatabaseFunction {
		t.Fatalf("an explicit form was not returned, got %q", got)
	}
}

// A form change does not rename the binding: the selection target is the
// environment, instance and Contract Query. One target still has one binding,
// so two forms for the same target are a duplicate selection, not two entries.
func TestContractQueryExecutorBindingFormDoesNotRenameTheBinding(t *testing.T) {
	_, _, _, bindings := contractQueryBindingFixture()
	native := bindings[0]
	callable := bindings[0]
	callable.Form = DBExecutionFormDatabaseFunction
	if native.Identity() != callable.Identity() {
		t.Fatalf("a form change renamed the binding identity: %s vs %s", native.Identity(), callable.Identity())
	}
}
