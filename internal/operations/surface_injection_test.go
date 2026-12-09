package operations

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/workspace"
)

// referenceWorld loads the shipped reference Workspace. The order_entry
// application there declares a browse and a record Pattern on sales.order and a
// command whose capability declares no effect, so the consumers of the surface
// have a replaced operation, a declared command and a derived operation to
// compare.
func referenceWorld(t *testing.T) ir.World {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}
	return loaded.World
}

// TestOperationContractCarriesTheDeclaringPattern fixes that the consumer sees
// which authored declaration replaced the derived operation, instead of only
// that it is "overridden".
func TestOperationContractCarriesTheDeclaringPattern(t *testing.T) {
	world := referenceWorld(t)

	list, err := BuildOperationContract(world, "order_entry", "order_entry.list.sales.order")
	if err != nil {
		t.Fatalf("derive the replaced list contract: %v", err)
	}
	if list.Origin != "overridden" || list.OverriddenBy != "order_entry.recent_orders" {
		t.Fatalf("list contract lost the declaring pattern: origin=%q overriddenBy=%q", list.Origin, list.OverriddenBy)
	}

	read, err := BuildOperationContract(world, "order_entry", "order_entry.read.sales.order")
	if err != nil {
		t.Fatalf("derive the replaced read contract: %v", err)
	}
	if read.Origin != "overridden" || read.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("read contract lost the declaring pattern: origin=%q overriddenBy=%q", read.Origin, read.OverriddenBy)
	}

	// A derived operation the declarations do not touch keeps origin derived and
	// carries no declaring pattern.
	update, err := BuildOperationContract(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("derive the derived update contract: %v", err)
	}
	if update.Origin != "derived" || update.OverriddenBy != "" {
		t.Fatalf("a derived update must not name a declaring pattern: origin=%q overriddenBy=%q", update.Origin, update.OverriddenBy)
	}
}

// TestOperationContractRefusesADeclaredCommandWithItsReason fixes the refusal
// message of a declared command: it names the capability and the basis, instead
// of blaming a missing data on the operation target.
func TestOperationContractRefusesADeclaredCommandWithItsReason(t *testing.T) {
	world := referenceWorld(t)

	_, err := BuildOperationContract(world, "order_entry", "order_entry.submit_order")
	if err == nil {
		t.Fatal("a declared command must not yield a derived contract")
	}
	for _, want := range []string{
		"order_entry.submit_order",
		"declared command",
		"sales.order.submit",
		"declared:order_entry.submit_order",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("refusal must name %q: %v", want, err)
		}
	}
}

// TestOperationFormCarriesTheDeclaringPattern fixes that a screen can tell the
// authored route from the derivation.
func TestOperationFormCarriesTheDeclaringPattern(t *testing.T) {
	world := referenceWorld(t)

	form, err := BuildOperationForm(world, "order_entry", "order_entry.read.sales.order")
	if err != nil {
		t.Fatalf("derive the replaced read form: %v", err)
	}
	if form.Origin != "overridden" || form.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("form lost the declaring pattern: origin=%q overriddenBy=%q", form.Origin, form.OverriddenBy)
	}
	if len(form.Fields) == 0 {
		t.Fatalf("a replaced read must keep its inputs: %+v", form)
	}
}

// TestOperationAPICarriesTheDeclaringPattern fixes that an API consumer can
// reach the authored route from the document's x-tei-operation block.
func TestOperationAPICarriesTheDeclaringPattern(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	doc, err := OperationAPIWorkspace(root, "order_entry", "order_entry.list.sales.order")
	if err != nil {
		t.Fatalf("derive the replaced list API: %v", err)
	}
	if doc.XTeiOperation.Origin != "overridden" || doc.XTeiOperation.OverriddenBy != "order_entry.recent_orders" {
		t.Fatalf("API lost the declaring pattern: origin=%q overriddenBy=%q",
			doc.XTeiOperation.Origin, doc.XTeiOperation.OverriddenBy)
	}
}

// TestOperationContractRefusesADeclaredReadThroughAnUnreachableMapping fixes the
// honest refusal for a declared operation whose data has a persistence mapping
// only in a database the application does not alias: the contract would describe
// storage the application cannot reach.
func TestOperationContractRefusesADeclaredReadThroughAnUnreachableMapping(t *testing.T) {
	world := referenceWorld(t)

	_, err := BuildOperationContract(world, "order_entry", "order_entry.read.customer.customer")
	if err == nil {
		t.Fatal("a declared read over an unreachable mapping must not yield a derived contract")
	}
	for _, want := range []string{
		"order_entry.read.customer.customer",
		"declared",
		"customer.customer",
		"reachable",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("refusal must name %q: %v", want, err)
		}
	}
}

// TestDialogueIndexCarriesTheDeclarationState fixes that a booting channel sees
// the declaration facts the surface records: replaced operations keep their
// entry with origin/overriddenBy, and a declaration whose contract cannot be
// derived is listed as unsupported with the reason instead of appearing as a
// drivable entry with no slots.
func TestDialogueIndexCarriesTheDeclarationState(t *testing.T) {
	world := referenceWorld(t)

	index, err := BuildDialogueIndex(world, "order_entry", dialogueChannelCLI)
	if err != nil {
		t.Fatalf("derive the dialogue index: %v", err)
	}

	byOperation := map[string]DialogueIndexEntry{}
	for _, entry := range index.Entries {
		byOperation[entry.Operation] = entry
	}
	list, ok := byOperation["order_entry.list.sales.order"]
	if !ok {
		t.Fatalf("a replaced operation must keep its entry: %+v", index.Entries)
	}
	if list.Origin != "overridden" || list.OverriddenBy != "order_entry.recent_orders" {
		t.Fatalf("entry lost the declaring pattern: origin=%q overriddenBy=%q", list.Origin, list.OverriddenBy)
	}

	if _, ok := byOperation["order_entry.read.customer.customer"]; ok {
		t.Fatalf("a declared read with no reachable mapping must not be a drivable entry: %+v", index.Entries)
	}
	var unsupported *DialogueIndexGap
	for i := range index.Unsupported {
		if index.Unsupported[i].Operation == "order_entry.read.customer.customer" {
			unsupported = &index.Unsupported[i]
		}
	}
	if unsupported == nil {
		t.Fatalf("the undeclared contract must be listed as unsupported: %+v", index.Unsupported)
	}
	if !strings.Contains(unsupported.Reason, "declared") || !strings.Contains(unsupported.Reason, "reachable") {
		t.Fatalf("the unsupported reason must name the declaration and reachability: %q", unsupported.Reason)
	}
}

// TestDialogueChannelCarriesTheDeclaringPattern fixes that the per-operation
// channel answer carries the same declaration state as the contract and form:
// a channel that booted from it can tell an authored replacement from the
// derivation.
func TestDialogueChannelCarriesTheDeclaringPattern(t *testing.T) {
	world := referenceWorld(t)

	channel, err := BuildDialogueChannel(world, "order_entry", "order_entry.read.sales.order")
	if err != nil {
		t.Fatalf("derive the replaced read channel: %v", err)
	}
	if channel.Origin != "overridden" || channel.OverriddenBy != "order_entry.order_record" {
		t.Fatalf("channel lost the declaring pattern: origin=%q overriddenBy=%q", channel.Origin, channel.OverriddenBy)
	}
	if len(channel.Slots) == 0 {
		t.Fatalf("a replaced read must keep its slots: %+v", channel)
	}

	update, err := BuildDialogueChannel(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("derive the derived update channel: %v", err)
	}
	if update.Origin != "derived" || update.OverriddenBy != "" {
		t.Fatalf("a derived channel must not name a declaring pattern: origin=%q overriddenBy=%q", update.Origin, update.OverriddenBy)
	}
}

// TestApplicationScreenNamesUndeclarableOperations fixes the screen-level path:
// an operation whose contract cannot be derived is not silently dropped from the
// application screen; it is listed as unplaced with the same refusal the contract
// gave.
func TestApplicationScreenNamesUndeclarableOperations(t *testing.T) {
	world := referenceWorld(t)

	screen, err := BuildApplicationScreen(world, "order_entry")
	if err != nil {
		t.Fatalf("derive the application screen: %v", err)
	}
	reasons := map[string]string{}
	for _, gap := range screen.Unplaced {
		reasons[gap.Operation] = gap.Reason
	}
	commandReason, ok := reasons["order_entry.submit_order"]
	if !ok || commandReason == "" {
		t.Fatalf("declared command must be unplaced with a reason, not dropped: %+v", screen.Unplaced)
	}
	readReason, ok := reasons["order_entry.read.customer.customer"]
	if !ok || !strings.Contains(readReason, "reachable") {
		t.Fatalf("declared read over an unreachable mapping must be unplaced with its reason: %+v", screen.Unplaced)
	}
}
