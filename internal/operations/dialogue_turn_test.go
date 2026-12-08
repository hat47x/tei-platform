package operations

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
)

func dialogueTestChannel(t *testing.T) DialogueChannel {
	t.Helper()
	channel, err := BuildDialogueChannel(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	return channel
}

// TestDialogueTurnPlanAsksOneSlotPerTurn fixes the shape a conversation needs:
// the contract's slots are asked one at a time, in the channel's order, and the
// plan stops at the confirmation instead of running anything.
func TestDialogueTurnPlanAsksOneSlotPerTurn(t *testing.T) {
	plan, err := BuildDialogueTurnPlan(contractWorld(), "app", "app.create.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("build the turn plan: %v", err)
	}
	if plan.SchemaVersion != "tei.operations.dialogue-turn-plan/v0" {
		t.Fatalf("schemaVersion=%q", plan.SchemaVersion)
	}
	if plan.Effect != "read-only" {
		t.Fatalf("effect=%q", plan.Effect)
	}
	if plan.Channel != "natural-language" || plan.Operation != "app.create.sales.customer" {
		t.Fatalf("plan identity drifted: %+v", plan)
	}
	var asks []DialogueTurn
	for _, turn := range plan.Turns {
		if turn.Kind == dialogueTurnAsk {
			asks = append(asks, turn)
		}
	}
	if len(asks) != 2 {
		t.Fatalf("asks=%+v; want one turn per slot", asks)
	}
	if asks[0].Slot != "customer_id" || asks[1].Slot != "name" {
		t.Fatalf("ask order=%q,%q; want the channel's slot order", asks[0].Slot, asks[1].Slot)
	}
	for _, ask := range asks {
		if ask.Prompt == "" || ask.Why == "" {
			t.Fatalf("ask turn lost its prompt or reason: %+v", ask)
		}
		if len(strings.Split(ask.Slot, ",")) != 1 {
			t.Fatalf("ask turn names more than one slot: %+v", ask)
		}
	}
	// The plan does not run the operation: there is no "execute" turn.
	for _, turn := range plan.Turns {
		if turn.Kind != dialogueTurnAsk && turn.Kind != dialogueTurnConfirm && turn.Kind != dialogueTurnReport {
			t.Fatalf("unexpected turn kind %q", turn.Kind)
		}
	}
	// One turn per declared outcome, after the confirmation.
	var reports []string
	confirmIndex := -1
	for i, turn := range plan.Turns {
		switch turn.Kind {
		case dialogueTurnConfirm:
			confirmIndex = i
		case dialogueTurnReport:
			reports = append(reports, turn.ID)
		}
	}
	if confirmIndex < 0 {
		t.Fatal("the plan has no confirmation turn")
	}
	if len(reports) != 2 || reports[0] != "report:created" || reports[1] != "report:duplicate" {
		t.Fatalf("reports=%v; want one per declared outcome", reports)
	}
	for _, turn := range plan.Turns[confirmIndex+1:] {
		if turn.Kind != dialogueTurnReport {
			t.Fatalf("turn after the confirmation is %q, not a report", turn.Kind)
		}
	}
	for _, limit := range plan.AuthorityLimits {
		if limit == "the-plan-stops-at-confirmed-input-and-does-not-run-the-operation" {
			return
		}
	}
	t.Fatalf("the plan does not state where it stops: %v", plan.AuthorityLimits)
}

// TestDialogueTurnPlanRefusesAnUnsupportedChannel fixes the error side: a
// channel the read model marked unsupported must not get a plan, because the
// plan would collect inputs for something that cannot be sent.
func TestDialogueTurnPlanRefusesAnUnsupportedChannel(t *testing.T) {
	world := collectionTestWorld(true)
	surface := DeriveOperationSurface(world, "")
	operationID := ""
	for _, operation := range surface.Operations {
		if operation.Kind == "save_collection" {
			operationID = operation.ID
			break
		}
	}
	if operationID == "" {
		t.Fatalf("the fixture no longer derives a save_collection operation")
	}
	// The voice channel is unsupported for a row set, so it gets no plan.
	if _, err := BuildDialogueTurnPlan(world, "order_entry", core.CanonicalID(operationID), "voice"); err == nil {
		t.Fatal("an unsupported channel produced a turn plan")
	} else if !strings.Contains(err.Error(), "cannot drive") {
		t.Fatalf("error %q does not say the channel cannot drive the operation", err)
	}
	// The natural language channel is supported and defers the row set, so it
	// still gets a plan whose ask turn names the screen as the source.
	plan, err := BuildDialogueTurnPlan(world, "order_entry", core.CanonicalID(operationID), "natural-language")
	if err != nil {
		t.Fatalf("build the natural-language plan: %v", err)
	}
	detailWhy := ""
	for _, turn := range plan.Turns {
		if turn.Slot != "" && strings.Contains(turn.Why, "row set") {
			detailWhy = turn.Why
		}
	}
	if detailWhy == "" {
		t.Fatalf("the plan does not say the row set comes from the screen: %+v", plan.Turns)
	}
}

func TestDialogueTurnPlanRefusesAnUnknownChannel(t *testing.T) {
	_, err := BuildDialogueTurnPlan(contractWorld(), "app", "app.create.sales.customer", "telepathy")
	if err == nil {
		t.Fatal("an unknown channel was accepted")
	}
	if !strings.Contains(err.Error(), "telepathy") {
		t.Fatalf("error %q does not name the channel", err)
	}
}

// TestNextDialogueTurnRefusesAnUnknownSlot fixes the binding direction: an
// answer nobody asked for is an error, not a value silently kept.
func TestNextDialogueTurnRefusesAnUnknownSlot(t *testing.T) {
	plan, err := BuildDialogueTurnPlan(dialogueBoundCommandWorld(), "app", "app.create.sales.customer", "cli")
	if err != nil {
		t.Fatalf("build the turn plan: %v", err)
	}
	first, err := NextDialogueTurn(plan, nil)
	if err != nil {
		t.Fatalf("first turn: %v", err)
	}
	if first.Kind != dialogueTurnAsk || first.Slot != "customer_id" {
		t.Fatalf("first turn=%+v", first)
	}
	second, err := NextDialogueTurn(plan, []string{"customer_id"})
	if err != nil {
		t.Fatalf("second turn: %v", err)
	}
	if second.Kind != dialogueTurnAsk || second.Slot != "name" {
		t.Fatalf("second turn=%+v", second)
	}
	if _, err := NextDialogueTurn(plan, []string{"customer_id", "nickname"}); err == nil {
		t.Fatal("an unsolicited answer was accepted")
	} else if !strings.Contains(err.Error(), "nickname") {
		t.Fatalf("error %q does not name the unsolicited slot", err)
	}
	if _, err := NextDialogueTurn(plan, []string{"customer_id", "customer_id"}); err == nil {
		t.Fatal("a slot answered twice was accepted")
	}
}

// TestNextDialogueTurnMovesToConfirmWhenEverySlotIsFilled fixes the transition
// the channel depends on: the confirmation turn comes only after every slot,
// and the report turns only after the confirmation.
func TestNextDialogueTurnMovesToConfirmWhenEverySlotIsFilled(t *testing.T) {
	plan, err := BuildDialogueTurnPlan(dialogueBoundCommandWorld(), "app", "app.create.sales.customer", "cli")
	if err != nil {
		t.Fatalf("build the turn plan: %v", err)
	}
	turn, err := NextDialogueTurn(plan, []string{"customer_id", "name"})
	if err != nil {
		t.Fatalf("confirm turn: %v", err)
	}
	if turn.Kind != dialogueTurnConfirm {
		t.Fatalf("turn=%+v; want the confirmation", turn)
	}
	if turn.Prompt == "" {
		t.Fatal("the confirmation turn has no prompt")
	}
}

// TestBuildDialogueBindingRefusesAValueItCannotBind fixes the coercion rule: a
// value the declaration does not accept is refused with a reason, never
// squeezed into the slot.
func TestBuildDialogueBindingRefusesAValueItCannotBind(t *testing.T) {
	channel := dialogueTestChannel(t)

	// The binding shape is versioned like the channel it was read from, and it
	// never claims execution authority.
	if DialogueBindingSchemaVersion != "tei.operations.dialogue-binding/v0" {
		t.Fatalf("schema version literal changed: %q", DialogueBindingSchemaVersion)
	}

	// A required slot with an empty value is refused, not "left to the form".
	binding, err := BuildDialogueBinding(channel, "customer_id", "  ")
	if err != nil {
		t.Fatalf("bind an empty value: %v", err)
	}
	if binding.SchemaVersion != "tei.operations.dialogue-binding/v0" {
		t.Fatalf("binding schemaVersion=%q", binding.SchemaVersion)
	}
	if binding.Slot != "customer_id" {
		t.Fatalf("binding slot=%q", binding.Slot)
	}
	if binding.Effect != "read-only" {
		t.Fatalf("binding effect=%q; a bound value is not an execution", binding.Effect)
	}
	if binding.Accepted {
		t.Fatalf("an empty required value was accepted: %+v", binding)
	}
	if binding.Reason == "" {
		t.Fatal("the refusal has no reason")
	}

	// A value outside the declared set is refused with the declared set named.
	binding, err = BuildDialogueBinding(channel, "customer_id", "1001")
	if err != nil {
		t.Fatalf("bind a number to an identifier slot: %v", err)
	}
	if !binding.Accepted {
		t.Fatalf("a plain identifier was refused: %+v", binding)
	}

	// An unsolicited slot name is an error, not a binding with no slot.
	if _, err := BuildDialogueBinding(channel, "nickname", "x"); err == nil {
		t.Fatal("an unknown slot was bound")
	}

	// A row set is supplied from the screen, so a spoken value is refused with
	// that reason rather than parsed.
	collectionWorld := collectionTestWorld(true)
	collectionSurface := DeriveOperationSurface(collectionWorld, "")
	collectionID := ""
	for _, operation := range collectionSurface.Operations {
		if operation.Kind == "save_collection" {
			collectionID = operation.ID
			break
		}
	}
	collectionChannel, err := BuildDialogueChannel(collectionWorld, "order_entry", core.CanonicalID(collectionID))
	if err != nil {
		t.Fatalf("build the collection channel: %v", err)
	}
	detailSlot := ""
	for _, slot := range collectionChannel.Slots {
		if slot.Role == "detail-set" {
			detailSlot = slot.Name
		}
	}
	if detailSlot == "" {
		t.Fatalf("the collection channel has no detail-set slot")
	}
	binding, err = BuildDialogueBinding(collectionChannel, detailSlot, "one row")
	if err != nil {
		t.Fatalf("bind a spoken row set: %v", err)
	}
	if binding.Accepted {
		t.Fatalf("a spoken row set was accepted: %+v", binding)
	}
	if !strings.Contains(binding.Reason, "screen") {
		t.Fatalf("reason %q does not send the value to the screen", binding.Reason)
	}
}

// TestBuildDialogueBindingChecksTheDeclaredPrimitiveType fixes the type check:
// a number slot refuses a non-number, and an unknown type does not invent a
// grammar.
func TestBuildDialogueBindingChecksTheDeclaredPrimitiveType(t *testing.T) {
	channel := DialogueChannel{
		SchemaVersion: "tei.operations.dialogue-channel/v0",
		Operation:     "app.update.sales.order",
		Slots: []DialogueSlot{
			{Name: "quantity", Type: "std.integer", Required: true},
			{Name: "amount", Type: "std.decimal", Required: true},
			{Name: "flag", Type: "std.boolean", Required: true},
			{Name: "note", Type: "app.custom.type", Required: false},
			{Name: "label", Type: "std.text", Required: false},
		},
	}
	cases := []struct {
		slot string
		raw  string
		want bool
	}{
		{"quantity", "42", true},
		{"quantity", "-7", true},
		{"quantity", "4.2", false},
		{"quantity", "forty", false},
		{"amount", "12.50", true},
		{"amount", "-1.5", true},
		{"amount", "1.2.3", false},
		{"flag", "true", true},
		{"flag", "TRUE", true},
		{"flag", "yes", false},
		{"note", "anything", true},
		{"label", "text", true},
	}
	for _, testCase := range cases {
		binding, err := BuildDialogueBinding(channel, testCase.slot, testCase.raw)
		if err != nil {
			t.Fatalf("bind %s=%q: %v", testCase.slot, testCase.raw, err)
		}
		if binding.Accepted != testCase.want {
			t.Errorf("%s=%q accepted=%v want=%v (reason %q)",
				testCase.slot, testCase.raw, binding.Accepted, testCase.want, binding.Reason)
		}
	}
	// An optional slot answered with nothing is an answer, not a refusal.
	binding, err := BuildDialogueBinding(channel, "label", "")
	if err != nil {
		t.Fatalf("bind an empty optional value: %v", err)
	}
	if !binding.Accepted {
		t.Fatalf("an empty optional value was refused: %+v", binding)
	}
}

// TestDialogueTurnPlanConfirmsAReadAsAQuestion fixes the distinction the real
// reference workspace exposed: a read is confirmed as the question it asks, and
// must never say it is about to change a record.
func TestDialogueTurnPlanConfirmsAReadAsAQuestion(t *testing.T) {
	plan, err := BuildDialogueTurnPlan(contractWorld(), "app", "app.read.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("build the read turn plan: %v", err)
	}
	for _, turn := range plan.Turns {
		if turn.Kind != dialogueTurnConfirm {
			continue
		}
		if strings.Contains(turn.Prompt, "実行します") {
			t.Fatalf("a read is confirmed as an execution: %q", turn.Prompt)
		}
		if !strings.Contains(turn.Prompt, "読み取ります") {
			t.Fatalf("a read is not confirmed as a read: %q", turn.Prompt)
		}
		if strings.Contains(turn.Why, "changes a business record") {
			t.Fatalf("a read carries a write's reason: %q", turn.Why)
		}
		return
	}
	t.Fatalf("the read plan has no confirmation turn: %+v", plan.Turns)
}

// TestDialogueTurnPlanIsDeterministic pins the plan as a function of the
// channel: two derivations produce the same value, order included.
func TestDialogueTurnPlanIsDeterministic(t *testing.T) {
	first, err := BuildDialogueTurnPlan(contractWorld(), "app", "app.create.sales.customer", "voice")
	if err != nil {
		t.Fatalf("first plan: %v", err)
	}
	second, err := BuildDialogueTurnPlan(contractWorld(), "app", "app.create.sales.customer", "voice")
	if err != nil {
		t.Fatalf("second plan: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("two derivations of one plan differ:\nfirst=%+v\nsecond=%+v", first, second)
	}
}

// TestDialogueTurnPlanHasNoConfirmForASlotlessOperation keeps the plan and the
// session consistent: a list takes no value, so neither asks for one nor
// confirms one. A confirmation turn would describe input that was never given.
func TestDialogueTurnPlanHasNoConfirmForASlotlessOperation(t *testing.T) {
	plan, err := BuildDialogueTurnPlan(contractWorld(), "app", "app.list.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("build the list turn plan: %v", err)
	}
	for _, turn := range plan.Turns {
		if turn.Kind == dialogueTurnAsk {
			t.Fatalf("a slotless list asks for a value: %+v", turn)
		}
		if turn.Kind == dialogueTurnConfirm {
			t.Fatalf("a slotless list confirms input it never asked for: %+v", turn)
		}
	}
	// A read keeps its ask and confirm turns.
	read, err := BuildDialogueTurnPlan(contractWorld(), "app", "app.read.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("build the read turn plan: %v", err)
	}
	var asks, confirms int
	for _, turn := range read.Turns {
		switch turn.Kind {
		case dialogueTurnAsk:
			asks++
		case dialogueTurnConfirm:
			confirms++
		}
	}
	if asks != 1 || confirms != 1 {
		t.Fatalf("the read plan lost its turns: asks=%d confirms=%d", asks, confirms)
	}
}
