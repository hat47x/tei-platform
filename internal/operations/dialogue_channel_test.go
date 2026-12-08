package operations

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

// TestDialogueChannelIsAConsumerOfTheContract fixes the rule that a dialogue
// channel carries nothing the operation contract does not carry: slots, their
// required flags, the confirmed outcomes and the authority limits all come from
// the same derivation the screen form reads.
func TestDialogueChannelIsAConsumerOfTheContract(t *testing.T) {
	channel, err := BuildDialogueChannel(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	if DialogueChannelSchemaVersion != "tei.operations.dialogue-channel/v0" {
		t.Fatalf("schema version literal changed: %q", DialogueChannelSchemaVersion)
	}
	if channel.SchemaVersion != "tei.operations.dialogue-channel/v0" {
		t.Fatalf("schemaVersion=%q", channel.SchemaVersion)
	}
	if channel.Effect != "read-only" {
		t.Fatalf("channel effect=%q; a channel must not claim execution authority", channel.Effect)
	}
	if channel.Operation != "app.create.sales.customer" || channel.Kind != "create" ||
		channel.Target != "sales.customer" {
		t.Fatalf("channel identity drifted: %+v", channel)
	}
	if len(channel.Slots) != 2 {
		t.Fatalf("slots=%+v", channel.Slots)
	}
	// The slots are the contract's local names, in name order.
	if channel.Slots[0].Name != "customer_id" || channel.Slots[1].Name != "name" {
		t.Fatalf("slot names=%q,%q", channel.Slots[0].Name, channel.Slots[1].Name)
	}
	if !channel.Slots[0].Key {
		t.Fatalf("the business key slot lost its key flag: %+v", channel.Slots[0])
	}
	if !channel.Slots[1].Required {
		t.Fatalf("the required attribute is not a required slot: %+v", channel.Slots[1])
	}
	for _, slot := range channel.Slots {
		if slot.Prompt == "" {
			t.Fatalf("slot %s has no prompt", slot.Name)
		}
		if slot.Label == "" {
			t.Fatalf("slot %s has no label", slot.Name)
		}
	}
	// Confirmed results are the declared outcomes, not invented ones.
	outcomes := map[string]DialogueOutcome{}
	for _, outcome := range channel.Outcomes {
		outcomes[outcome.Outcome] = outcome
		if !dialogueContains(outcome.Confirmation, outcome.Message) {
			t.Fatalf("confirmation %q does not carry the message %q", outcome.Confirmation, outcome.Message)
		}
	}
	if len(outcomes) != 2 || outcomes["created"].Outcome == "" || outcomes["duplicate"].Outcome == "" {
		t.Fatalf("outcomes=%+v", channel.Outcomes)
	}
	found := false
	for _, limit := range channel.AuthorityLimits {
		if limit == "dialogue-channel-is-not-execution-authority" {
			found = true
		}
	}
	if !found {
		t.Fatalf("channel does not state that it is not execution authority: %v", channel.AuthorityLimits)
	}
}

// TestDialogueChannelNamesTheSameThingOnEveryChannel fixes the point of the
// read model: the four entry points and the speech channel name the same
// operation, and the order of the projections does not depend on a map.
func TestDialogueChannelNamesTheSameThingOnEveryChannel(t *testing.T) {
	// The fixture declares the command pattern the CLI runs the capability
	// through; a write whose capability no pattern declares is the gap the
	// command-pattern test fixes.
	channel, err := BuildDialogueChannel(dialogueBoundCommandWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	wantOrder := []string{"gui-form", "cli", "http-api", "natural-language", "voice"}
	if len(channel.Projections) != len(wantOrder) {
		t.Fatalf("projections=%+v", channel.Projections)
	}
	for i, want := range wantOrder {
		if channel.Projections[i].Channel != want {
			t.Fatalf("projection %d is %q, want %q", i, channel.Projections[i].Channel, want)
		}
	}
	byChannel := map[string]ChannelProjection{}
	for _, projection := range channel.Projections {
		byChannel[projection.Channel] = projection
		if projection.Name == "" {
			t.Fatalf("%s has no name", projection.Channel)
		}
	}
	// The CLI runs the capability, not the derived operation ID: `view -command`
	// takes a capability and its -input names are that capability's parameters.
	// Measured on reference/model-driven-pattern: a derived operation ID is
	// refused, so the CLI projection must name the capability and say so.
	if !dialogueContains(byChannel["cli"].Name, channel.Binding) {
		t.Fatalf("cli name %q does not carry the capability %q", byChannel["cli"].Name, channel.Binding)
	}
	if dialogueContains(byChannel["cli"].Name, " -operation ") {
		t.Fatalf("cli name %q still offers the derived operation ID as a CLI command", byChannel["cli"].Name)
	}
	if !dialogueContains(byChannel["cli"].Reason, "parameter names") {
		t.Fatalf("cli reason %q does not say the -input names are parameters", byChannel["cli"].Reason)
	}
	// The API keeps the operation ID as its shared name: that is the name the
	// contract publishes, and the route is undecided.
	if byChannel["http-api"].Name != channel.Operation {
		t.Fatalf("http-api name=%q, want the operation ID", byChannel["http-api"].Name)
	}
	if byChannel["gui-form"].Support != "derived" {
		t.Fatalf("gui-form is not derived: %+v", byChannel["gui-form"])
	}
	// The fixture binds a capability to the create, so the executing channels
	// are derived. A write with no binding is covered by the gap test below.
	if channel.Binding == "" {
		t.Fatalf("the fixture lost its bound capability: %+v", channel)
	}
	if byChannel["cli"].Support != "derived" {
		t.Fatalf("cli=%+v", byChannel["cli"])
	}
	// A create has no row set and declares an outcome, so both speech channels
	// can drive it.
	if byChannel["natural-language"].Support != "derived" {
		t.Fatalf("natural-language=%+v", byChannel["natural-language"])
	}
	if byChannel["voice"].Support != "derived" {
		t.Fatalf("voice=%+v", byChannel["voice"])
	}
	if len(byChannel["natural-language"].DeferredSlots) != 0 {
		t.Fatalf("a plain create deferred slots: %+v", byChannel["natural-language"])
	}
}

// TestDialogueChannelNamesAnUnboundWriteAsAGap fixes the honesty rule the real
// reference workspace exposed: the surface derives a create even when no
// declared capability binds it. A channel that reported "derived" there would
// send a request that has no receiver, so the executing channels are
// unsupported with the reason, and the operation itself is not denied to exist.
func TestDialogueChannelNamesAnUnboundWriteAsAGap(t *testing.T) {
	world := contractWorld()
	// Remove the capability that binds the create. The surface still derives
	// create/update from the persistence mapping, but nothing can execute them.
	world.Semantics[0].Capabilities = nil

	channel, err := BuildDialogueChannel(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	if channel.Binding != "" {
		t.Fatalf("the fixture still binds a capability: %q", channel.Binding)
	}
	byChannel := map[string]ChannelProjection{}
	for _, projection := range channel.Projections {
		byChannel[projection.Channel] = projection
	}
	for _, name := range []string{"cli", "http-api", "natural-language", "voice"} {
		projection := byChannel[name]
		if projection.Support != "unsupported" {
			t.Fatalf("%s claims to execute an unbound write: %+v", name, projection)
		}
		reason := projection.Reason
		if name == "cli" {
			// The CLI needs a capability for a second reason: it runs
			// capabilities, and there is none to name.
			if !dialogueContains(reason, "names no capability") {
				t.Fatalf("%s reason %q does not name the missing capability", name, reason)
			}
			continue
		}
		if !dialogueContains(reason, "no declared capability binds this write") {
			t.Fatalf("%s reason %q does not name the gap", name, reason)
		}
	}
	// The screen material is still derivable: the gap is in execution, not in
	// what the operation takes.
	if byChannel["gui-form"].Support != "derived" {
		t.Fatalf("gui-form=%+v", byChannel["gui-form"])
	}
}

// TestDialogueChannelStatesAVoiceGapForADetailSet fixes the negative case: a
// row set cannot be spoken, so the voice channel is unsupported and names the
// slot it hands to the screen instead of inventing an input. The natural
// language channel stays derived and defers the same slot.
func TestDialogueChannelStatesAVoiceGapForADetailSet(t *testing.T) {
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
		t.Fatalf("the fixture no longer derives a save_collection operation: %+v", surface.Operations)
	}

	channel, err := BuildDialogueChannel(world, "order_entry", core.CanonicalID(operationID))
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	detailSlot := ""
	for _, slot := range channel.Slots {
		if slot.Role == "detail-set" {
			detailSlot = slot.Name
			break
		}
	}
	if detailSlot == "" {
		t.Fatalf("the collection channel has no detail-set slot: %+v", channel.Slots)
	}

	byChannel := map[string]ChannelProjection{}
	for _, projection := range channel.Projections {
		byChannel[projection.Channel] = projection
	}
	if byChannel["gui-form"].Support != "derived" {
		t.Fatalf("gui-form=%+v", byChannel["gui-form"])
	}
	voice := byChannel["voice"]
	if voice.Support != "unsupported" {
		t.Fatalf("voice does not state the row-set gap: %+v", voice)
	}
	if !dialogueContains(voice.Reason, detailSlot) {
		t.Fatalf("voice reason %q does not name the slot %q", voice.Reason, detailSlot)
	}
	if len(voice.DeferredSlots) == 0 {
		t.Fatalf("voice names no deferred slot: %+v", voice)
	}

	natural := byChannel["natural-language"]
	if natural.Support != "derived" {
		t.Fatalf("natural-language=%+v", natural)
	}
	deferredFound := false
	for _, name := range natural.DeferredSlots {
		if name == detailSlot {
			deferredFound = true
		}
	}
	if !deferredFound {
		t.Fatalf("natural-language deferred=%v, want %q", natural.DeferredSlots, detailSlot)
	}
}

// TestDialogueChannelIsDeterministic pins the derivation as a function of the
// World: two derivations of the same contract produce the same value, order
// included.
func TestDialogueChannelIsDeterministic(t *testing.T) {
	first, err := BuildDialogueChannel(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("first derivation: %v", err)
	}
	second, err := BuildDialogueChannel(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("second derivation: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("two derivations of one contract differ:\nfirst=%+v\nsecond=%+v", first, second)
	}
}

// TestDialogueChannelRejectsAnUnknownOperation fixes the error side: an
// operation the surface does not derive is an error, not an empty channel that
// reads like "nothing to say".
func TestDialogueChannelRejectsAnUnknownOperation(t *testing.T) {
	if _, err := BuildDialogueChannel(contractWorld(), "app", "app.read.sales.nothing"); err == nil {
		t.Fatal("an unknown operation produced a channel instead of an error")
	}
}

func dialogueContains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}

// TestTheCLIProjectionDoesNotPretendTheSlotNamesAreInputNames pins the measured
// fact that made this design wrong once: `tei view -command` takes a CAPABILITY
// id and its `-input` names are the capability's parameter names, not the
// attribute local names the slots carry. The read model must name the capability
// and say so, and must never present the derived operation ID as a CLI command.
func TestTheCLIProjectionDoesNotPretendTheSlotNamesAreInputNames(t *testing.T) {
	// The fixture declares the command pattern the CLI runs the capability
	// through; a write without it is the gap the command-pattern test fixes.
	channel, err := BuildDialogueChannel(dialogueBoundCommandWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	var cli ChannelProjection
	for _, projection := range channel.Projections {
		if projection.Channel == "cli" {
			cli = projection
		}
	}
	if cli.Support != "derived" {
		t.Fatalf("the bound create has no CLI route: %+v", cli)
	}
	// The name is a capability, and the capability is the one the contract bound.
	if !dialogueContains(cli.Name, channel.Binding) {
		t.Fatalf("cli name %q does not name the capability %q", cli.Name, channel.Binding)
	}
	// The reason says what the -input names actually are, so a reader does not
	// pass slot names to the CLI and get them refused.
	if !dialogueContains(cli.Reason, "parameter names") {
		t.Fatalf("cli reason %q does not explain the -input names", cli.Reason)
	}
	// The read model states the same thing in its authority limits, where a
	// consumer reads it before writing a translation table.
	found := false
	for _, limit := range channel.AuthorityLimits {
		if limit == "the-cli-names-a-capability-and-its-parameter-names-are-not-slot-names" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the channel does not state the CLI naming gap: %v", channel.AuthorityLimits)
	}
}

// TestTheHTTPChannelPointsAtTheDerivedAPISchemas pins the link between the two
// projections of one contract: the dialogue channel's http-api entry says the
// request and response schemas ARE derived (by `tei operation-api`) while the
// route is not. Saying only "the route is undecided" would hide that an external
// client generator already has schemas to consume.
func TestTheHTTPChannelPointsAtTheDerivedAPISchemas(t *testing.T) {
	channel, err := BuildDialogueChannel(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	var httpAPI ChannelProjection
	for _, projection := range channel.Projections {
		if projection.Channel == "http-api" {
			httpAPI = projection
		}
	}
	if httpAPI.Support != "derived" {
		t.Fatalf("http-api=%+v", httpAPI)
	}
	if !dialogueContains(httpAPI.Reason, "operation-api") {
		t.Fatalf("http-api reason %q does not point at the derived schemas", httpAPI.Reason)
	}
	if !dialogueContains(httpAPI.Reason, "route") {
		t.Fatalf("http-api reason %q does not keep the route gap visible", httpAPI.Reason)
	}
	// The API projection exists and publishes the same operation ID, so the two
	// read models name the same thing.
	api, err := BuildOperationAPI(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the operation API: %v", err)
	}
	if api.Operation != channel.Operation {
		t.Fatalf("operation-api names %q, the channel names %q", api.Operation, channel.Operation)
	}
	if api.Effect != "read-only" {
		t.Fatalf("operation-api effect=%q", api.Effect)
	}
}

// TestDialogueChannelCarriesTheCapabilityParameterNames fixes the gap a caller
// hits when it hands a collected slot value to the CLI. The slot is named after
// the ATTRIBUTE (`order_id`); `tei view -input` names the CAPABILITY's parameter
// (`order`). A command pattern declares the binding between them, and a real
// workspace in this repository binds a different name:
//
//	examples/xtea-lowcode/.../patterns/order-record.tei
//	  input order sales.order.order_id
//
// So the channel carries the differing pairs instead of assuming the names are
// equal. A parameter named exactly like the attribute is omitted, because an
// empty map means "the names are the same" — which is the measured common case.
func TestDialogueChannelCarriesTheCapabilityParameterNames(t *testing.T) {
	world := dialogueBoundCommandWorld()
	channel, err := BuildDialogueChannel(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	if channel.Binding == "" {
		t.Fatalf("the fixture lost its bound capability: %+v", channel)
	}
	// The differing pair is carried under the slot name.
	if got := channel.ParameterNames["customer_id"]; got != "customer" {
		t.Fatalf("customer_id -> %q, want customer (map=%v)", got, channel.ParameterNames)
	}
	// The agreeing pair is not carried: the map stays quiet when the names agree.
	if got, has := channel.ParameterNames["name"]; has {
		t.Fatalf("name is carried as %q even though the names agree", got)
	}
	// Every carried key must be a slot of this channel, so a caller cannot
	// translate a name the channel never asks for.
	slots := map[string]bool{}
	for _, slot := range channel.Slots {
		slots[slot.Name] = true
	}
	for slotName := range channel.ParameterNames {
		if !slots[slotName] {
			t.Fatalf("parameter map names %q, which is not a slot of %s", slotName, channel.Operation)
		}
	}
}

// TestDialogueChannelOmitsTheParameterMapWhenNamesAgree fixes the quiet side: a
// capability with no command binding, or one whose parameters are named like
// their attributes, carries no map rather than a map full of identity pairs.
func TestDialogueChannelOmitsTheParameterMapWhenNamesAgree(t *testing.T) {
	channel, err := BuildDialogueChannel(contractWorld(), "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the dialogue channel: %v", err)
	}
	if channel.ParameterNames != nil {
		t.Fatalf("a fixture with no command binding carries a parameter map: %v", channel.ParameterNames)
	}
}

// dialogueBoundCommandWorld is contractWorld plus a record pattern whose command
// binds the capability parameter `customer` to the attribute
// `sales.customer.customer_id`, and `name` to the attribute of the same name.
func dialogueBoundCommandWorld() ir.World {
	world := contractWorld()
	world.Applications[0].Patterns = []application.Pattern{{
		ID:   "app.customer_record",
		Kind: application.PatternRecord,
		Data: "sales.customer",
		Interaction: &application.Interaction{
			Commands: []application.InteractionCommand{{
				Capability: "sales.customer.register",
				Inputs: []application.CommandInputBinding{
					{Name: "customer", Attribute: "sales.customer.customer_id"},
					{Name: "name", Attribute: "sales.customer.name"},
				},
			}},
		},
	}}
	return world
}

// TestTheCLIProjectionDoesNotRequireACapabilityForARead fixes a measured
// over-refusal: `tei view -pattern roster.class_roster` answers from the granted
// datasource with no capability at all, because a read resolves a pattern or a
// Database Contract Query directly. Before this fix the cli channel refused every
// unbound operation, so on the reference workspace it supported 3 of 25 while
// http-api supported 15 of 25 — a limitation the CLI does not have.
func TestTheCLIProjectionDoesNotRequireACapabilityForARead(t *testing.T) {
	// A read has no binding in the fixture, exactly like a derived read.
	channel, err := BuildDialogueChannel(contractWorld(), "app", "app.read.sales.customer")
	if err != nil {
		t.Fatalf("build the read channel: %v", err)
	}
	if channel.Binding != "" {
		t.Fatalf("the fixture bound a capability to a read: %q", channel.Binding)
	}
	var cli ChannelProjection
	for _, projection := range channel.Projections {
		if projection.Channel == "cli" {
			cli = projection
		}
	}
	if cli.Support != "derived" {
		t.Fatalf("a read needs no capability, but the cli channel refused it: %+v", cli)
	}
	if !dialogueContains(cli.Reason, "needs no capability") {
		t.Fatalf("cli reason %q does not say a read needs no capability", cli.Reason)
	}
	// A write with no binding stays unsupported: nothing declared can run it.
	writeWorld := contractWorld()
	writeWorld.Semantics[0].Capabilities = nil
	write, err := BuildDialogueChannel(writeWorld, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the unbound create channel: %v", err)
	}
	for _, projection := range write.Projections {
		if projection.Channel == "cli" && projection.Support != "unsupported" {
			t.Fatalf("an unbound write is reported executable: %+v", projection)
		}
	}
}
