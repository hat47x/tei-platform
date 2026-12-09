package operations

import (
	"sort"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// IntegrationSurfaceSchemaVersion identifies the read-only projection of the
// external connections an application declares: the effect rules that run
// around its capabilities.
const IntegrationSurfaceSchemaVersion = "tei.operations.integration-surface/v0"

// IntegrationBehaviourNotDerived is the value each connection's transport and
// delivery fields carry today. An effect rule declares WHAT runs around a
// capability, WHEN, and VIA WHICH capability. It declares no endpoint, no
// message format, no retry policy, no idempotency key and no delivery receipt,
// so none is invented here.
const IntegrationBehaviourNotDerived = "not-derived"

// IntegrationSurface is what an application's declared effect rules say about
// its external connections, read without executing anything.
//
// The value it carries is narrow and honest: for each declared effect rule it
// names the triggering capability, the stage, the effect, and the capability
// the effect is delegated to. Everything a connecting system actually needs in
// order to be called — destination, payload shape, authentication, retry,
// idempotency, delivery confirmation — is stated as not-derived, because the
// declaration does not carry it. A projection that guessed a webhook URL from
// a capability ID would be read as a deployed integration and as permission to
// call a third party.
type IntegrationSurface struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Application is the requested -application filter, echoed so the document
	// states which narrowing produced it. It is absent when no filter was given.
	Application string `json:"application,omitempty"`
	// ApplicationFound states whether the requested application ID is declared
	// in the Workspace. It is absent when no filter was given. With a filter it
	// is always present: false means the name is not declared, so an empty
	// document reads as "nothing was narrowed to" rather than "this
	// application declares nothing here".
	ApplicationFound *bool `json:"applicationFound,omitempty"`
	// WorldFingerprint and ModelRevision identify the reading.
	WorldFingerprint string `json:"worldFingerprint,omitempty"`
	ModelRevision    string `json:"modelRevision,omitempty"`
	// Connections lists one entry per declared effect rule that involves a
	// capability, in a deterministic order.
	Connections []IntegrationConnection `json:"connections"`
	// UnattributedRules names effect rules that could not be placed on a
	// connection, with the reason. They are stated rather than dropped.
	UnattributedRules []IntegrationGap `json:"unattributedRules,omitempty"`
	// Declarations counts what was read, so a reader can tell "no connections"
	// from "nothing was examined".
	Declarations    IntegrationDeclarations `json:"declarations"`
	AuthorityLimits []string                `json:"authorityLimits"`
}

// IntegrationConnection is one declared external connection.
type IntegrationConnection struct {
	RuleID string `json:"ruleId"`
	// Trigger names the capability whose execution raises this effect. It is
	// the business operation the connection hangs off, not an event name.
	Trigger       core.CanonicalID `json:"trigger"`
	Stage         string           `json:"stage"`
	EffectKind    string           `json:"effectKind"`
	EffectData    core.CanonicalID `json:"effectData"`
	ViaCapability core.CanonicalID `json:"viaCapability,omitempty"`
	OnFailure     string           `json:"onFailure,omitempty"`
	// Delivery states what the declaration does not say about reaching an
	// external system. Every field is not-derived; they are present so a reader
	// cannot mistake silence for "no authentication needed" or "safe to retry".
	Delivery IntegrationDelivery `json:"delivery"`
	// Unresolved names the specific gaps for this connection.
	Unresolved []IntegrationGap `json:"unresolved,omitempty"`
}

// IntegrationDelivery states the connection behaviour TEI does not declare.
type IntegrationDelivery struct {
	Destination     string `json:"destination"`
	MessageFormat   string `json:"messageFormat"`
	Authentication  string `json:"authentication"`
	Retry           string `json:"retry"`
	IdempotencyKey  string `json:"idempotencyKey"`
	DeliveryReceipt string `json:"deliveryReceipt"`
	Reason          string `json:"reason"`
}

type IntegrationGap = ProjectionGap

// IntegrationDeclarations counts the declarations this projection read.
// IntegrationDeclarations counts the declarations this projection read.
//
// Every counter here pairs with a list on the surface, so a reader can check the
// number against the entries rather than trusting it. EffectRules is the total
// read; Connections and UnattributedRules split that total, and
// connections + unattributedRules must equal effectRules because every rule is
// either attributed to a declared capability or named as unattributed.
type IntegrationDeclarations struct {
	EffectRules int `json:"effectRules"`
	// Connections counts the rules projected as connections. It pairs with
	// surface.connections.
	Connections int `json:"connections"`
	// UnattributedRules counts the rules whose trigger capability the World does
	// not declare. It counts RULES, not gap entries: one such rule can add two
	// entries (an unknown trigger and an unknown effect target), so this number
	// pairs with the count of distinct subjects in surface.unattributedRules,
	// not with its length.
	UnattributedRules int `json:"unattributedRules"`
	WithViaCapability int `json:"withViaCapability"`
	PerConnection     int `json:"perConnection"`
}

// IntegrationSurfaceAuthorityLimits is the fixed set of statements this
// projection makes about its own authority.
func IntegrationSurfaceAuthorityLimits() []string {
	return []string{
		"integration-surface-is-a-derived-read-only-projection",
		"declared-effect-is-not-a-sent-message",
		"connection-behaviour-is-not-derived-from-an-effect-rule",
		"no-endpoint-authentication-or-retry-is-granted",
		"local-commit-is-not-external-receipt",
	}
}

// DeriveIntegrationSurface projects an application's declared effect rules as
// the external connections it intends. An application filter restricts the
// result to rules whose triggering capability belongs to that application's
// declared capabilities; an empty filter reads every rule in the World.
//
// A rule whose trigger names no declared capability is reported as
// unattributed rather than dropped, because a dangling rule is exactly the
// kind of integration nobody is running.
func DeriveIntegrationSurface(world ir.World, applicationFilter string) IntegrationSurface {
	out := IntegrationSurface{
		SchemaVersion:   IntegrationSurfaceSchemaVersion,
		Effect:          "read-only",
		Connections:     []IntegrationConnection{},
		AuthorityLimits: IntegrationSurfaceAuthorityLimits(),
	}

	capabilities := semanticCapabilityIndex(world)
	declaredData := semanticDataIndex(world)
	appCapabilities := capabilities
	if applicationFilter != "" {
		appCapabilities = capabilitiesOfApplication(world, core.CanonicalID(applicationFilter))
		found := ApplicationDeclaredInWorld(world, core.CanonicalID(applicationFilter))
		out.Application = applicationFilter
		out.ApplicationFound = &found
	}

	rules := allEffectRules(world)

	for _, rule := range rules {
		if applicationFilter != "" {
			if _, ok := appCapabilities[rule.OnCapability]; !ok {
				continue
			}
		}
		// Count the rule only once it is actually reported on. Counting before the
		// filter would make EffectRules include rules the answer never mentions,
		// which breaks the identity connections + unattributedRules == effectRules
		// as soon as a filter narrows to an application that uses fewer rules: the
		// total would keep the unfiltered number while its parts covered only the
		// filtered ones. A total that cannot be reconciled with its parts is the
		// defect this projection's counters exist to prevent.
		out.Declarations.EffectRules++
		if _, ok := capabilities[rule.OnCapability]; !ok {
			// This rule is unattributed. Count it once even though it may add two
			// gap entries below (unknown trigger AND unknown effect Data): the
			// counter pairs with rules, not with gap entries.
			out.Declarations.UnattributedRules++
			out.UnattributedRules = append(out.UnattributedRules, IntegrationGap{
				Subject: string(rule.ID),
				Reason:  "unknown-trigger",
				Detail:  "the rule names capability " + string(rule.OnCapability) + ", which the World does not declare",
			})
			// The effect target is checked here too. A rule nobody can attach
			// still names Data, and a target that does not exist is a defect in
			// the declaration that fixing the trigger would not remove. Listing
			// only the trigger would hide it.
			if _, ok := declaredData[rule.EffectData]; !ok {
				out.UnattributedRules = append(out.UnattributedRules, IntegrationGap{
					Subject: string(rule.ID),
					Reason:  "unknown-effect-data",
					Detail:  "the rule declares an effect on " + string(rule.EffectData) + ", which the World does not declare as Data",
				})
			}
			continue
		}
		connection := IntegrationConnection{
			RuleID:        string(rule.ID),
			Trigger:       rule.OnCapability,
			Stage:         rule.Stage,
			EffectKind:    string(rule.EffectKind),
			EffectData:    rule.EffectData,
			ViaCapability: rule.ViaCapability,
			OnFailure:     rule.OnFailure,
			Delivery: IntegrationDelivery{
				Destination:     IntegrationBehaviourNotDerived,
				MessageFormat:   IntegrationBehaviourNotDerived,
				Authentication:  IntegrationBehaviourNotDerived,
				Retry:           IntegrationBehaviourNotDerived,
				IdempotencyKey:  IntegrationBehaviourNotDerived,
				DeliveryReceipt: IntegrationBehaviourNotDerived,
				Reason:          "an effect rule declares what runs around a capability, not where or how it is reached; no endpoint, payload, credential, retry rule, idempotency key or delivery receipt is invented",
			},
		}
		if rule.ViaCapability != "" {
			out.Declarations.WithViaCapability++
			if _, ok := capabilities[rule.ViaCapability]; !ok {
				connection.Unresolved = append(connection.Unresolved, IntegrationGap{
					Subject: string(rule.ID),
					Reason:  "unknown-via-capability",
					Detail:  "the rule delegates the effect to capability " + string(rule.ViaCapability) + ", which the World does not declare",
				})
			}
		} else {
			connection.Unresolved = append(connection.Unresolved, IntegrationGap{
				Subject: string(rule.ID),
				Reason:  "no-via-capability",
				Detail:  "the rule declares no capability to carry the effect, so nothing is declared to perform it",
			})
		}
		// The effect's Data is resolved the same way the trigger and the
		// via-capability are. A rule naming Data nobody declares would
		// otherwise project as a clean connection, which is the silent pass the
		// other checks exist to prevent.
		if _, ok := declaredData[rule.EffectData]; !ok {
			connection.Unresolved = append(connection.Unresolved, IntegrationGap{
				Subject: string(rule.ID),
				Reason:  "unknown-effect-data",
				Detail:  "the rule declares an effect on " + string(rule.EffectData) + ", which the World does not declare as Data",
			})
		}
		out.Declarations.Connections++
		out.Connections = append(out.Connections, connection)
		out.Declarations.PerConnection++
	}

	sort.Slice(out.Connections, func(i, j int) bool {
		return out.Connections[i].RuleID < out.Connections[j].RuleID
	})
	sort.Slice(out.UnattributedRules, func(i, j int) bool {
		return out.UnattributedRules[i].Subject < out.UnattributedRules[j].Subject
	})
	if len(out.UnattributedRules) == 0 {
		out.UnattributedRules = nil
	}
	return out
}

// IntegrationSurfaceWorkspace reads a Workspace root and derives the
// integration surface, adding the fingerprints the other read-only commands
// publish.
func IntegrationSurfaceWorkspace(root, applicationID string) (IntegrationSurface, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return IntegrationSurface{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return IntegrationSurface{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	worldFP, _, err := workspaceProjectionFingerprints(loaded.World, idx)
	if err != nil {
		return IntegrationSurface{}, err
	}
	out := DeriveIntegrationSurface(loaded.World, applicationID)
	out.WorldFingerprint = worldFP
	out.ModelRevision = sourceindex.ModelRevision(idx)
	return out, nil
}

// semanticCapabilityIndex indexes every declared capability by canonical ID.
func semanticCapabilityIndex(world ir.World) map[core.CanonicalID]semantic.Capability {
	out := map[core.CanonicalID]semantic.Capability{}
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if _, exists := out[capability.ID]; exists {
				continue
			}
			out[capability.ID] = capability
		}
	}
	return out
}

// capabilitiesOfApplication returns the capabilities one application can reach:
// the capabilities declared in the semantic namespaces it uses. An unknown
// application yields an empty set, so a filter that matches nothing answers
// nothing rather than falling back to every rule in the World.
func capabilitiesOfApplication(world ir.World, applicationID core.CanonicalID) map[core.CanonicalID]semantic.Capability {
	uses := map[core.CanonicalID]bool{}
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for _, namespace := range app.SemanticUses {
			uses[namespace] = true
		}
	}
	out := map[core.CanonicalID]semantic.Capability{}
	for _, namespace := range world.Semantics {
		if !uses[namespace.ID] {
			continue
		}
		for _, capability := range namespace.Capabilities {
			if _, exists := out[capability.ID]; exists {
				continue
			}
			out[capability.ID] = capability
		}
	}
	return out
}

// allEffectRules collects every declared effect rule in a deterministic order.
func allEffectRules(world ir.World) []semantic.EffectRule {
	var out []semantic.EffectRule
	for _, namespace := range world.Semantics {
		out = append(out, namespace.EffectRules...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
