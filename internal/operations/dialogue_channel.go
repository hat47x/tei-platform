package operations

import (
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// DialogueChannelSchemaVersion identifies the channel-facing read model derived
// from ONE operation contract. It is a projection: every slot, label, value and
// outcome comes from the contract, so a voice UI, a natural-language UI, the CLI
// and an HTTP adapter cannot invent a second meaning.
const DialogueChannelSchemaVersion = "tei.operations.dialogue-channel/v0"

// DialogueChannel is what a conversational channel needs to drive one
// operation: which values to obtain, how to say the operation, and what to say
// when it is done.
type DialogueChannel struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Operation     string `json:"operation"`
	Kind          string `json:"kind"`
	Target        string `json:"target"`
	Title         string `json:"title"`
	// Origin and OverriddenBy are carried from the operation contract so a
	// channel that booted from this answer can tell that a declaration replaced
	// the derived operation and which declaration it was. They are a reading,
	// not execution authority.
	Origin       string `json:"origin"`
	OverriddenBy string `json:"overriddenBy,omitempty"`
	// Binding names the capability that executes a write operation. An empty
	// value on a write is a real gap: the operation is derived from the surface,
	// but no declared capability can run it, so no channel can execute it yet.
	Binding string `json:"binding,omitempty"`
	// ParameterNames maps a slot name to the capability parameter name that the
	// CLI's -input accepts for the same value. It is absent when the capability
	// declares no command binding, or when the two names agree, so the common
	// case stays quiet. A channel that hands a collected value to the CLI reads
	// this map instead of assuming the names are the same (#6806 follow-up).
	ParameterNames map[string]string `json:"parameterNames,omitempty"`
	Slots          []DialogueSlot    `json:"slots,omitempty"`
	// FixedInputs are the server-bound values carried from the contract. A
	// matching slot is read-only and names its FixedValue; a channel must not
	// ask the caller to choose it.
	FixedInputs []FixedInput `json:"fixedInputs,omitempty"`
	// ReadPreconditions are the same displayed-read reservations the form
	// carries. They name read-version/read-state inputs a channel takes from
	// the displayed row, not values it invents for the caller to choose.
	ReadPreconditions []ReadPrecondition  `json:"readPreconditions,omitempty"`
	Utterances        []DialogueUtterance `json:"utterances,omitempty"`
	Outcomes          []DialogueOutcome   `json:"outcomes,omitempty"`
	Projections       []ChannelProjection `json:"projections"`
	AuthorityLimits   []string            `json:"authorityLimits"`
}

// DialogueSlot is one value a channel must obtain. Name is the same local name
// the CLI's -input pairs, the screen's input and the API body use, so the
// channels ask for the same thing by the same name.
type DialogueSlot struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Type     string `json:"type,omitempty"`
	Required bool   `json:"required"`
	ReadOnly bool   `json:"readOnly,omitempty"`
	// FixedValue is the declared server-bound value. When set, ReadOnly is true
	// and the value is not a caller choice.
	FixedValue string   `json:"fixedValue,omitempty"`
	Key        bool     `json:"key,omitempty"`
	Values     []string `json:"values,omitempty"`
	Role       string   `json:"role,omitempty"`
	Prompt     string   `json:"prompt"`
	// Default is the attribute's declared initial value; the channel offers it
	// before the caller states one. It is absent when the attribute declares none
	// and when the declaration is an explicit empty value (the state travels in
	// InitialValueState so "empty" and "none" never merge).
	Default           string   `json:"default,omitempty"`
	InitialValueState string   `json:"initialValueState,omitempty"`
	MaxLength         *int     `json:"maxLength,omitempty"`
	Checks            []string `json:"checks,omitempty"`
	// OnDelete states whether the attribute's owning data declares an
	// on-delete policy naming it. It is a facet state, not the policy itself;
	// the operation contract carries the policy.
	OnDelete string `json:"onDelete,omitempty"`
	// Primitive is the primitive the declared Type denotes, following the
	// alias chain the type definition states. It is the same resolution the
	// screen's control and the API's schema read, so the three entries agree
	// on what kind of value the slot takes. It is absent when the declared
	// type does not resolve: an unresolved type is a gap the channels report,
	// never a licence to guess a shape.
	Primitive string `json:"primitive,omitempty"`
	// AttributeContract is the same per-attribute facet the operation contract
	// carries, copied unchanged. A channel branches on the facet's closed reason
	// codes instead of parsing the prompt or a flat flag; the flat fields above
	// stay for callers that only need them.
	AttributeContract *AttributeOperationContract `json:"attributeContract,omitempty"`
}

// DialogueUtterance is one canonical way to say the operation. Template holds
// slot names in braces; Slots lists the slots the sentence actually asks for,
// in order.
type DialogueUtterance struct {
	Channel  string   `json:"channel"`
	Template string   `json:"template"`
	Slots    []string `json:"slots,omitempty"`
}

// DialogueOutcome is one confirmed result as a channel may report it. The
// confirmation is what a channel asks before the operation runs; the message is
// what it reports after.
type DialogueOutcome struct {
	Outcome      string `json:"outcome"`
	Message      string `json:"message"`
	Confirmation string `json:"confirmation"`
}

// ChannelProjection says whether one channel can drive the operation from this
// contract, and names the thing that channel calls it by. Support is "derived"
// or "unsupported"; an unsupported channel is a gap in that channel, not an
// absence of the operation.
type ChannelProjection struct {
	Channel       string   `json:"channel"`
	Name          string   `json:"name"`
	Support       string   `json:"support"`
	Reason        string   `json:"reason,omitempty"`
	DeferredSlots []string `json:"deferredSlots,omitempty"`
	// Route and Method carry the http-api transport an interaction command
	// declares (U13 candidate A). They sit on the http-api projection only and
	// are absent when no binding declares them: an empty string would read as
	// a route, and an absent field reads as "not declared". The values are the
	// ones `tei operation-api` publishes in paths, so the two projections
	// cannot disagree about where a caller goes.
	Route  string `json:"route,omitempty"`
	Method string `json:"method,omitempty"`
	// ViewPatterns names the patterns the Workspace declares as reading the
	// target Data, in pattern-ID order. A read runs through `tei view
	// -pattern`, so these are the concrete commands the CLI projection's name
	// may take. The field is on the projection, not the channel, because it
	// matters to the entries that run a command (cli), and it is empty unless
	// at least one declared pattern reads the Data.
	ViewPatterns []string `json:"viewPatterns,omitempty"`
}

const (
	dialogueChannelDerived     = "derived"
	dialogueChannelUnsupported = "unsupported"

	dialogueChannelGUIForm  = "gui-form"
	dialogueChannelCLI      = "cli"
	dialogueChannelHTTPAPI  = "http-api"
	dialogueChannelNatural  = "natural-language"
	dialogueChannelVoice    = "voice"
	dialogueChannelDetail   = "detail-set"
	dialogueChannelDigest   = "detail-digest"
	dialogueChannelConfirm  = "。よろしいですか"
	dialogueChannelEffectRO = "read-only"
)

// dialogueChannelAuthorityLimits is identical for every operation: a channel
// read model is not an execution authority, and an unsupported channel does not
// mean the operation is absent.
var dialogueChannelAuthorityLimits = []string{
	"dialogue-channel-is-derived-from-the-operation-contract",
	"dialogue-channel-is-not-execution-authority",
	"a-slot-name-is-the-same-name-the-screen-input-and-the-api-body-use",
	"the-cli-names-a-capability-and-its-parameter-names-are-not-slot-names",
	"unsupported-states-a-gap-and-does-not-mean-the-operation-is-absent",
}

// BuildDialogueChannel derives the channel material for one operation of one
// application. It reads the operation form and nothing else, so the screen
// material and the conversational material are two projections of one contract
// rather than two readings of the World.
func BuildDialogueChannel(world ir.World, applicationID, operationID core.CanonicalID) (DialogueChannel, error) {
	contract, err := BuildOperationContract(world, applicationID, operationID)
	if err != nil {
		return DialogueChannel{}, err
	}
	form := formForContract(world, applicationID, contract)
	out := DialogueChannel{
		SchemaVersion:     DialogueChannelSchemaVersion,
		Effect:            dialogueChannelEffectRO,
		Operation:         form.Operation,
		Kind:              form.Kind,
		Target:            form.Target,
		Title:             form.Title,
		Origin:            form.Origin,
		OverriddenBy:      form.OverriddenBy,
		Binding:           contract.Binding,
		FixedInputs:       append([]FixedInput(nil), contract.FixedInputs...),
		ReadPreconditions: append([]ReadPrecondition(nil), form.ReadPreconditions...),
		AuthorityLimits:   append([]string(nil), dialogueChannelAuthorityLimits...),
	}

	for _, field := range form.Fields {
		out.Slots = append(out.Slots, dialogueSlotFor(field, semanticTypeIndex(world), form.Kind))
	}
	sort.Slice(out.Slots, func(i, j int) bool { return out.Slots[i].Name < out.Slots[j].Name })

	// A slot is named after the attribute. The CLI is not: `view -input` names
	// the CAPABILITY's parameter, and a command pattern may bind a parameter to
	// an attribute of a different name. Measured on examples/xtea-lowcode:
	// `input order sales.order.order_id` binds parameter `order` to attribute
	// `sales.order.order_id`. A channel that collected `order_id` and handed it
	// to the CLI would be refused, so the two names are carried together instead
	// of assuming they are equal.
	out.ParameterNames = dialogueParameterNames(world, applicationID, out.Binding)

	keyNames := make([]string, 0, len(out.Slots))
	for _, slot := range out.Slots {
		if slot.Key {
			keyNames = append(keyNames, slot.Name)
		}
	}
	out.Utterances = []DialogueUtterance{
		dialogueUtterance(dialogueChannelNatural, longUtterance(form.Kind, form.Target, keyNames), utteranceSlots(form.Kind, keyNames)),
		dialogueUtterance(dialogueChannelVoice, shortUtterance(form.Kind, form.Target), utteranceSlots(form.Kind, keyNames)),
	}

	for _, action := range form.Actions {
		out.Outcomes = append(out.Outcomes, DialogueOutcome{
			Outcome:      string(action.Outcome),
			Message:      action.Message,
			Confirmation: action.Message + dialogueChannelConfirm,
		})
	}
	sort.Slice(out.Outcomes, func(i, j int) bool { return out.Outcomes[i].Outcome < out.Outcomes[j].Outcome })

	out.Projections = dialogueProjections(out,
		dialogueViewPatterns(world, applicationID, core.CanonicalID(form.Target)),
		capabilityHasCommandPattern(world, applicationID, out.Binding),
		httpBindingForCapability(world, applicationID, out.Binding, routeBasis(contract.Basis, contract.OverriddenBy)),
		capabilityRunsTransition(world, out.Binding))
	return out, nil
}

// capabilityRunsTransition reports whether a transition of any application runs
// the capability. The CLI names only the capability, so the store refuses it.
func capabilityRunsTransition(world ir.World, capability string) bool {
	for _, app := range world.Applications {
		for _, pattern := range app.Patterns {
			if capability != "" && pattern.Transition != nil && string(pattern.Capability) == capability {
				return true
			}
		}
	}
	return false
}

// dialogueSlotFor turns one contract field into the slot every channel asks
// for. The prompt is fixed wording, not a new vocabulary: it says whether the
// value is chosen from a declared set, typed in, or supplied from the screen.
// The declared type resolves to the primitive it denotes — the same resolution
// the screen's control reads — so a voice channel can tell an integer from a
// free-text value without a second type table.
func dialogueSlotFor(field FormField, declared map[core.CanonicalID]semantic.Type, kind string) DialogueSlot {
	slot := DialogueSlot{
		Name:       string(field.Name),
		Label:      field.Label,
		Type:       string(field.Type),
		Required:   field.Required,
		ReadOnly:   field.ReadOnly,
		FixedValue: field.FixedValue,
		Key:        field.Key,
		Values:     append([]string(nil), field.Values...),
		Role:       field.Role,
	}
	// The attribute contract travels with the field; a channel that collected its
	// own default, limit or rule list would be deriving a second meaning. A
	// declared "explicit-empty" initial value is kept distinct from "no initial
	// value" through InitialValueState: both have an empty Default, and only the
	// state says which one the World declared.
	if facet := field.AttributeContract; facet != nil {
		// Only declared facets are published on a slot: a channel asks the caller
		// for a value, and "the World declares no initial value" is already stated
		// by the operation contract. Repeating every not-declared state on every
		// slot would make the channel JSON noise without adding a declaration.
		// An initial value is proposed only for a create: it is the value a NEW
		// record starts with, not a value an existing record's edit should inherit.
		if kind == "create" {
			switch facet.InitialValue.State {
			case attributeFacetDeclared, attributeFacetExplicitEmpty:
				slot.InitialValueState = facet.InitialValue.State
				slot.Default = facet.InitialValue.Value
			}
		}
		slot.MaxLength = facet.SelectionRange.MaxLength
		for _, check := range facet.Checks.Rules {
			slot.Checks = append(slot.Checks, string(check.ID))
		}
		if facet.OnDelete.State == attributeFacetDeclared {
			slot.OnDelete = attributeFacetDeclared
		}
		carried := *facet
		slot.AttributeContract = &carried
	}
	if primitive, ok := primitiveOf(field.Type, declared); ok {
		slot.Primitive = string(primitive)
	}
	label := slot.Label
	if label == "" {
		label = slot.Name
	}
	switch {
	case slot.Role == dialogueChannelDetail:
		slot.Prompt = "明細の集合は画面で指定する（" + label + "）"
	case slot.Role == dialogueChannelDigest:
		slot.Prompt = "明細ダイジェストは画面で指定する（" + label + "）"
	case slot.FixedValue != "":
		slot.Prompt = label + " はサーバーが固定する値 " + slot.FixedValue + "（利用者は選ばない）"
	case len(slot.Values) > 0:
		slot.Prompt = label + " を次から選ぶ: " + strings.Join(slot.Values, ", ")
	default:
		slot.Prompt = label + " を入力する"
	}
	return slot
}

// longUtterance is the natural-language sentence for a kind. It names what is
// being done to which target; a reference also names the key it reads by.
func longUtterance(kind, target string, keyNames []string) string {
	switch kind {
	case "list":
		return target + " の一覧を表示する"
	case "read":
		if len(keyNames) > 0 {
			return "キー " + strings.Join(keyNames, ", ") + " で " + target + " を表示する"
		}
		return target + " を表示する"
	case "create":
		return target + " を登録する"
	case "update":
		return target + " を更新する"
	case "save_collection":
		return target + " と明細を保存する"
	default:
		return kind + " " + target + " を実行する"
	}
}

// shortUtterance is the voice form: the same operation, without the sentence
// structure that speech recognition handles poorly.
func shortUtterance(kind, target string) string {
	switch kind {
	case "list":
		return target + " の一覧"
	case "read":
		return target + " を表示"
	case "create":
		return target + " を登録"
	case "update":
		return target + " を更新"
	case "save_collection":
		return target + " を保存"
	default:
		return target + " を実行"
	}
}

// utteranceSlots lists the slots an utterance asks for. A list needs no input,
// a read needs its key, and a write takes its values from the form.
func utteranceSlots(kind string, keyNames []string) []string {
	if kind != "read" {
		return nil
	}
	return append([]string(nil), keyNames...)
}

func dialogueUtterance(channel, template string, slots []string) DialogueUtterance {
	return DialogueUtterance{Channel: channel, Template: template, Slots: slots}
}

// dialogueProjections states, for every channel, whether it can drive the
// operation and what it calls it by. The order is fixed so two derivations of
// the same contract compare equal.
//
// viewPatterns carries the patterns the Workspace declares as reading the
// target Data, in pattern-ID order. A read has no input of its own to run the
// Data: the pattern is the concrete command, and the derivation names the
// declared ones instead of leaving the choice to the caller.
//
// hasCommandPattern reports whether a command pattern declares the operation's
// binding, which is the route `tei view -command` actually runs. A bound
// write without one has no receiver on the CLI: the projection reports the
// gap instead of publishing a command that fails.
func dialogueProjections(channel DialogueChannel, viewPatterns []string, hasCommandPattern bool, httpBinding *application.InteractionBinding, hasTransition bool) []ChannelProjection {
	deferred := deferredSlots(channel.Slots)

	gui := ChannelProjection{
		Channel: dialogueChannelGUIForm,
		Name:    "tei operation-form -operation " + channel.Operation,
		Support: dialogueChannelDerived,
	}
	// The CLI route for an operation that needs a capability is the existing
	// `view -pattern -command` form, whose -input names are the CAPABILITY's
	// parameter names. A derived operation ID is not accepted by that command:
	// measured on reference/model-driven-pattern, `view -command
	// roster.create.school.class` fails and `-input request=...` names the
	// capability parameter, not the attribute. So the CLI projection names the
	// capability when there is one, and says plainly that the derived write has
	// no CLI route of its own.
	//
	// A READ is different, and the difference is measured: `tei view -pattern
	// roster.class_roster` answers from the granted datasource without any
	// capability, because a read resolves a pattern or a Database Contract Query
	// directly. Refusing a read here would claim a limitation the CLI does not
	// have — the reference workspace has 25 derived operations and only 3 of
	// them need a capability.
	cli := ChannelProjection{
		Channel: dialogueChannelCLI,
		Name:    channel.Operation,
		Support: dialogueChannelDerived,
	}
	switch {
	case channel.Binding != "" && hasCommandPattern:
		cli.Name = "tei view -command " + channel.Binding + " -input <parameter>=<value>"
		cli.Reason = "the -input names are the capability's parameter names, not the slot names; the operation ID is a derivation, and the CLI runs the capability"
	case channel.Binding != "":
		// The capability is bound but no command pattern declares it, so
		// `view -command` has no route to run it through. Publishing the
		// command anyway would tell a channel to send a request that fails.
		cli.Support = dialogueChannelUnsupported
		cli.Name = channel.Operation
		cli.Reason = "the capability " + channel.Binding + " is bound, but no declared command pattern runs it, so the CLI has no route to this write"
	case !isWriteKind(channel.Kind):
		if len(viewPatterns) > 0 {
			cli.Name = "tei view -pattern " + viewPatterns[0] + " -format json"
			cli.ViewPatterns = append([]string(nil), viewPatterns...)
			cli.Reason = "a read runs through the existing view route, which needs no capability; the patterns declared as reading this Data are named, and each is a concrete command"
		} else {
			cli.Name = "tei view -pattern <pattern> -format json"
			cli.Reason = "a read runs through the existing view route, which needs no capability; no declared pattern reads this Data, so the caller picks a route outside this derivation"
		}
	default:
		cli.Support = dialogueChannelUnsupported
		cli.Reason = "the derived write names no capability, so no channel can execute it yet; the CLI runs capabilities rather than derived operation IDs"
	}
	if hasTransition {
		// A declared transition needs its fixed target, source state and guards
		// applied together. The capability-level CLI route does not bind those
		// declarations, so this entry is not advertised for the operation until
		// the CLI can carry them.
		cli.Support = dialogueChannelUnsupported
		cli.Name = channel.Operation
		cli.Reason = "a declared transition binds a source state, fixed target and guards; the CLI view -command route does not apply those declarations, so this operation is not advertised through the CLI"
	}
	httpAPI := ChannelProjection{
		Channel: dialogueChannelHTTPAPI,
		Name:    channel.Operation,
		Support: dialogueChannelDerived,
		Reason:  "the request and response schemas are derived by `tei operation-api`; the route and method are not, and both projections say so rather than inventing an endpoint",
	}
	// A declared http-api binding makes the route and method derivable: the
	// projection carries the declared values, the same ones `tei operation-api`
	// publishes in paths, so a channel that drives the operation over HTTP and
	// a client that reads the OpenAPI document go to the same address.
	if httpBinding != nil && httpBinding.Entry == "http-api" {
		httpAPI.Route = httpBinding.Route
		httpAPI.Method = httpBinding.Method
		httpAPI.Reason = "the route and method come from the http-api binding the interaction command declares; `tei operation-api` publishes the same route in paths"
	}
	natural := ChannelProjection{
		Channel:       dialogueChannelNatural,
		Name:          channel.Operation,
		Support:       dialogueChannelDerived,
		DeferredSlots: append([]string(nil), deferred...),
	}
	if len(deferred) > 0 {
		natural.Reason = "a row set or an opaque digest is supplied through the screen, not by speech"
	}
	voice := ChannelProjection{
		Channel: dialogueChannelVoice,
		Name:    channel.Operation,
		Support: dialogueChannelDerived,
	}
	// A voice channel cannot read back a row set or a digest, so the operation
	// is handed to the screen for those slots rather than inventing inputs.
	if len(deferred) > 0 {
		voice.Support = dialogueChannelUnsupported
		voice.Reason = "a voice channel cannot supply " + strings.Join(deferred, ", ") + "; use the screen for those slots"
		voice.DeferredSlots = append([]string(nil), deferred...)
	}
	// A spoken "done" has to name what happened. A write whose contract declares
	// no confirmed outcome cannot be confirmed by voice.
	if voice.Support == dialogueChannelDerived && isWriteKind(channel.Kind) && len(channel.Outcomes) == 0 {
		voice.Support = dialogueChannelUnsupported
		voice.Reason = "no confirmed outcome is declared, so a spoken confirmation cannot name what happened"
	}
	// A derived write with no bound capability is a real gap: the surface says
	// the operation exists, but nothing declared can run it. Saying "derived"
	// here would tell a channel to send a request that has no receiver. The cli
	// projection already carries the more specific reason (it runs capabilities,
	// and there is none to name), so this block does not overwrite it.
	if isWriteKind(channel.Kind) && channel.Binding == "" {
		reason := "no declared capability binds this write, so no channel can execute it yet"
		httpAPI.Support, httpAPI.Reason = dialogueChannelUnsupported, reason
		natural.Support, natural.Reason = dialogueChannelUnsupported, reason
		natural.DeferredSlots = nil
		voice.Support, voice.Reason = dialogueChannelUnsupported, reason
		voice.DeferredSlots = nil
	}
	return []ChannelProjection{gui, cli, httpAPI, natural, voice}
}

// deferredSlots names the slots a speech channel must leave to the screen: a
// row set and an opaque digest are supplied, not spoken.
func deferredSlots(slots []DialogueSlot) []string {
	var out []string
	for _, slot := range slots {
		if slot.Role == dialogueChannelDetail || slot.Role == dialogueChannelDigest {
			out = append(out, slot.Name)
		}
	}
	sort.Strings(out)
	return out
}

func isWriteKind(kind string) bool {
	switch kind {
	case "create", "update", "save_collection":
		return true
	default:
		return false
	}
}

// dialogueParameterNames maps a slot name (the attribute local name) to the
// capability parameter name a command pattern binds to that attribute.
//
// Only a command pattern declares the binding: `command <cap> { input <param>
// <attribute> }`. Without that declaration the CLI cannot run the capability at
// all, so an empty map is the honest answer and the caller falls back to the
// slot name.
//
// The result contains only the pairs whose names DIFFER. When a parameter is
// named exactly like the attribute, the map omits it: an empty map means "the
// names are the same", which is the common case measured on
// examples/xtea-lowcode (5 of 6 command patterns).
func dialogueParameterNames(world ir.World, applicationID core.CanonicalID, capability string) map[string]string {
	if capability == "" {
		return nil
	}
	out := map[string]string{}
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.Kind != application.PatternCommand && pattern.Kind != application.PatternRecord {
				continue
			}
			if pattern.Interaction == nil {
				continue
			}
			for _, command := range pattern.Interaction.Commands {
				if string(command.Capability) != capability {
					continue
				}
				for _, binding := range command.Inputs {
					local := attributeLocalName(binding.Attribute)
					if local == "" || local == string(binding.Name) {
						continue
					}
					out[local] = string(binding.Name)
				}
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// capabilityHasCommandPattern reports whether a command pattern of one
// application declares the capability, which is the route `tei view -command`
// runs the capability through. An empty capability answers false: there is
// nothing to run.
func capabilityHasCommandPattern(world ir.World, applicationID core.CanonicalID, capability string) bool {
	if capability == "" {
		return false
	}
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.Kind != application.PatternCommand && pattern.Kind != application.PatternRecord {
				continue
			}
			if pattern.Interaction == nil {
				continue
			}
			for _, command := range pattern.Interaction.Commands {
				if string(command.Capability) == capability {
					return true
				}
			}
		}
	}
	return false
}

// dialogueViewPatterns returns the pattern IDs the application declares as
// reading one Data, in pattern-ID order.
//
// A browse pattern names its Data directly (`pattern X browse { data D }`); a
// record pattern reads one Data through its interaction; a header-detail
// pattern reads the Data its relation points at. The CLI's read route is
// `tei view -pattern <id>`, so naming the declared patterns turns the old
// "the caller picks a pattern" into the concrete commands the derivation can
// already see. A Data no declared pattern reads returns nothing, which the
// projection reports as a gap rather than inventing a pattern.
func dialogueViewPatterns(world ir.World, applicationID, dataID core.CanonicalID) []string {
	var out []string
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for _, pattern := range app.Patterns {
			reads := pattern.Data == dataID
			if pattern.Relation != "" && relationTargetsTo(world, pattern.Relation, dataID) {
				reads = true
			}
			if reads {
				out = append(out, string(pattern.ID))
			}
		}
	}
	sort.Strings(out)
	return out
}

// relationTargetsTo reports whether one relation of one Data points at
// dataID. A header-detail pattern declares the relation, and the relation's
// target is the Data the pattern reads.
func relationTargetsTo(world ir.World, relationID, dataID core.CanonicalID) bool {
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID != dataID {
				continue
			}
			for _, relation := range data.Relations {
				if relation.ID == relationID {
					return true
				}
			}
		}
	}
	return false
}

// attributeLocalName is the last dot-separated segment of an attribute ID, the
// same rule the form and the dialogue slot use for a name.
func attributeLocalName(attribute core.CanonicalID) string {
	raw := string(attribute)
	for i := len(raw) - 1; i >= 0; i-- {
		if raw[i] == '.' {
			return raw[i+1:]
		}
	}
	return raw
}
