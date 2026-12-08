package operations

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
)

// TestDialogueSessionCollectsAndEmitsCommandInputs fixes the closing step a
// speech channel needs: collect one value per slot, and hand the caller exactly
// the names the existing command route accepts.
func TestDialogueSessionCollectsAndEmitsCommandInputs(t *testing.T) {
	session, err := StartDialogueSession(contractWorld(), "app", "app.create.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	if session.SchemaVersion != "tei.operations.dialogue-session/v0" {
		t.Fatalf("schemaVersion=%q", session.SchemaVersion)
	}
	if session.Effect != "read-only" {
		t.Fatalf("effect=%q", session.Effect)
	}
	if session.Complete() {
		t.Fatal("a fresh session reports complete")
	}
	// Nothing is executable until every slot is answered.
	if session.Inputs != nil {
		t.Fatalf("a partial session emits inputs: %v", session.Inputs)
	}
	if session.Next == nil || session.Next.Kind != dialogueTurnAsk {
		t.Fatalf("a fresh session does not ask: %+v", session.Next)
	}
	// The remaining slots are the plan's, in a stable order.
	wantRemaining := []string{"customer_id", "name"}
	if !reflect.DeepEqual(session.Remaining, wantRemaining) {
		t.Fatalf("remaining=%v, want %v", session.Remaining, wantRemaining)
	}

	// Answer both slots. With no command-pattern binding, the emitted inputs use
	// the slot names, because that is what the route accepts for this fixture.
	for _, answer := range [][2]string{{"customer_id", "C-1"}, {"name", "Ada"}} {
		binding, err := session.Answer(answer[0], answer[1])
		if err != nil {
			t.Fatalf("answer %s: %v", answer[0], err)
		}
		if !binding.Accepted {
			t.Fatalf("answer %s was refused: %s", answer[0], binding.Reason)
		}
	}
	if !session.Complete() {
		t.Fatalf("the session is not complete after every slot: remaining=%v", session.Remaining)
	}
	want := map[string]string{"customer_id": "C-1", "name": "Ada"}
	if !reflect.DeepEqual(session.Inputs, want) {
		t.Fatalf("inputs=%v, want %v", session.Inputs, want)
	}
	// The next turn is the confirmation, not the operation.
	if session.Next == nil || session.Next.Kind != dialogueTurnConfirm {
		t.Fatalf("next=%+v, want the confirmation", session.Next)
	}
	// The session states it does not execute.
	found := false
	for _, limit := range session.AuthorityLimits {
		if limit == "dialogue-session-is-not-execution-authority" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the session does not state that it is not execution authority: %v", session.AuthorityLimits)
	}
}

// TestDialogueSessionDoesNotKeepARefusedValue fixes the rule that a refused
// value never becomes an answer, so a caller that ignores Accepted cannot run
// with it. The CLI channel needs the command pattern the route runs through.
func TestDialogueSessionDoesNotKeepARefusedValue(t *testing.T) {
	session, err := StartDialogueSession(dialogueBoundCommandWorld(), "app", "app.create.sales.customer", "cli")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	// The required slot refuses an empty value.
	binding, err := session.Answer("customer_id", "   ")
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if binding.Accepted {
		t.Fatal("an empty required value was accepted")
	}
	if _, kept := session.Filled["customer_id"]; kept {
		t.Fatalf("a refused value was kept: %v", session.Filled)
	}
	if session.Complete() {
		t.Fatal("a refused answer completed the session")
	}
	// An unsolicited slot name is an error, not a binding with no effect.
	if _, err := session.Answer("nickname", "x"); err == nil {
		t.Fatal("an unsolicited slot was answered")
	}
}

// TestDialogueSessionRefusesASecondAnswer fixes the rule that an answer is not
// silently replaced: a conversation that overwrites loses the value the person
// first gave.
func TestDialogueSessionRefusesASecondAnswer(t *testing.T) {
	session, err := StartDialogueSession(dialogueBoundCommandWorld(), "app", "app.create.sales.customer", "cli")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	if binding, err := session.Answer("customer_id", "C-1"); err != nil || !binding.Accepted {
		t.Fatalf("first answer: %v %+v", err, binding)
	}
	binding, err := session.Answer("customer_id", "C-2")
	if err != nil {
		t.Fatalf("second answer: %v", err)
	}
	if binding.Accepted {
		t.Fatal("a second answer replaced the first")
	}
	if got := session.Filled["customer_id"]; got != "C-1" {
		t.Fatalf("filled=%q, want the first answer", got)
	}
}

// TestDialogueSessionEmitsTheCapabilityParameterName fixes the handover: when a
// command pattern binds a parameter to an attribute of a different name, the
// emitted input carries the PARAMETER name, which is what the route accepts.
func TestDialogueSessionEmitsTheCapabilityParameterName(t *testing.T) {
	world := dialogueBoundCommandWorld()
	session, err := StartDialogueSession(world, "app", "app.create.sales.customer", "cli")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	for _, answer := range [][2]string{{"customer_id", "C-1"}, {"name", "Ada"}} {
		if binding, err := session.Answer(answer[0], answer[1]); err != nil || !binding.Accepted {
			t.Fatalf("answer %s: %v %+v", answer[0], err, binding)
		}
	}
	// `customer` is the capability parameter bound to sales.customer.customer_id;
	// `name` is bound to an attribute of the same name, so it stays `name`.
	want := map[string]string{"customer": "C-1", "name": "Ada"}
	if !reflect.DeepEqual(session.Inputs, want) {
		t.Fatalf("inputs=%v, want %v", session.Inputs, want)
	}
	line := session.CommandLine()
	if !strings.Contains(line, "-input customer=C-1") {
		t.Fatalf("command line %q does not carry the capability parameter name", line)
	}
	if strings.Contains(line, "-input customer_id=") {
		t.Fatalf("command line %q carries the slot name the route would refuse", line)
	}
	// The session carries the SAME mapping the channel derived, so a caller
	// that sees Inputs keyed by `customer` can explain why the slot it asked
	// for was `customer_id` — without deriving the channel again.
	if !reflect.DeepEqual(session.ParameterNames, map[string]string{"customer_id": "customer"}) {
		t.Fatalf("parameterNames=%v, want the channel's own mapping", session.ParameterNames)
	}
}

func TestDialogueSessionRefusesAnUnsupportedChannel(t *testing.T) {
	world := collectionTestWorld(true)
	operationID := ""
	for _, operation := range DeriveOperationSurface(world, "").Operations {
		if operation.Kind == "save_collection" {
			operationID = operation.ID
			break
		}
	}
	if operationID == "" {
		t.Fatalf("the fixture no longer derives a save_collection operation")
	}
	if _, err := StartDialogueSession(world, "order_entry", core.CanonicalID(operationID), "voice"); err == nil {
		t.Fatal("an unsupported channel produced a session")
	} else if !strings.Contains(err.Error(), "cannot drive") {
		t.Fatalf("error %q does not say the channel cannot drive the operation", err)
	}
}

func TestDialogueSessionCommandLineIsEmptyUntilComplete(t *testing.T) {
	session, err := StartDialogueSession(dialogueBoundCommandWorld(), "app", "app.create.sales.customer", "cli")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	if line := session.CommandLine(); line != "" {
		t.Fatalf("a partial session renders a command line: %q", line)
	}
}

// TestDialogueSessionDoesNotConfirmAnOperationWithNoInput fixes the nonsense a
// listener would hear: a list takes no value, so "入力した条件で読み取ります" asks
// about input that was never given. The session reports the operation as ready
// instead of a confirmation turn whose premise is false.
func TestDialogueSessionDoesNotConfirmAnOperationWithNoInput(t *testing.T) {
	session, err := StartDialogueSession(contractWorld(), "app", "app.list.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	if !session.Complete() {
		t.Fatalf("a list with no slots is not complete: remaining=%v", session.Remaining)
	}
	if session.Next != nil {
		t.Fatalf("a list with no input produced a turn: %+v", session.Next)
	}
	if len(session.Inputs) != 0 {
		t.Fatalf("a list with no input produced inputs: %v", session.Inputs)
	}
	// A read DOES take a key, so it keeps its confirmation turn.
	read, err := StartDialogueSession(contractWorld(), "app", "app.read.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("start the read session: %v", err)
	}
	if read.Next == nil || read.Next.Kind != dialogueTurnAsk {
		t.Fatalf("a read does not ask for its key: %+v", read.Next)
	}
}
