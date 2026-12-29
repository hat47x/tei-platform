package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// decimalPattern is the JSON form of TEI decimals and money: a string so a
// producer cannot round a value the contract never said could be rounded. It is
// declared once because the schema writer and the initial-value conversion must
// agree on what counts as a decimal.
var decimalPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// OperationAPISchemaVersion identifies the API-facing read model derived from ONE
// operation contract. It is a projection of the contract, not a second meaning:
// every type, key, rule and outcome it publishes is read from the same World the
// surface, the contract and the form read.
const OperationAPISchemaVersion = "tei.operations.operation-api/v0"

// OperationAPIOpenAPIVersion is the edition this projection writes. It is fixed
// rather than configurable: a document that claimed an edition it was not written
// for would be read as conformant when it is not.
const OperationAPIOpenAPIVersion = "3.1.0"

// OperationAPITransportBindingNotDerived is the value x-tei-transport.binding
// carries today. The contract declares what an operation takes and answers, not
// how a caller reaches it: no path, verb, media type or security scheme is
// declared anywhere the derivation can read, so none is invented here.
const OperationAPITransportBindingNotDerived = "not-derived"

// OperationAPI is the OpenAPI-shaped projection of one operation contract.
//
// It answers "what does this operation take and give back, in a form an external
// client generator can read" and it answers nothing about where that operation is
// published. `paths` is therefore always the empty object and `x-tei-transport`
// says why: a document that carried an invented `POST /orders/{id}` would be read
// as a deployed endpoint and as permission to call it.
//
// The parts that ARE derived are the request and response schemas: each contract
// field is turned into a JSON Schema from the semantic type the World declares,
// so an integer stays an integer, a decimal travels as a string (TEI's value
// passing rule) and a declared value set becomes an enum.
type OperationAPI struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// OpenAPI is the edition this document is written for; it is not a claim
	// that the document has been validated against a conformance suite.
	OpenAPI    string        `json:"openapi"`
	Operation  string        `json:"operation"`
	Info       APIInfo       `json:"info"`
	Paths      apiPaths      `json:"paths"`
	Components APIComponents `json:"components"`
	// XTeiOperation carries the contract fields that OpenAPI has no home for,
	// verbatim, so a reader never has to look up the contract to know what kind
	// of operation this is or which capability is bound to it.
	XTeiOperation APIOperationRef `json:"x-tei-operation"`
	// XTeiTransport states that no route is derived, with the reason. It is
	// present on every document so an empty `paths` object is never read as
	// "this operation is published nowhere" or "it takes no input".
	XTeiTransport APITransport `json:"x-tei-transport"`
	// XTeiOutcomes lists the confirmed business results the binding declares.
	// They are business results, not HTTP status codes: an outcome named
	// `duplicate` is a refusal the caller must handle, and it is not a 409.
	XTeiOutcomes []APIOutcome `json:"x-tei-outcomes,omitempty"`
	// Unresolved names what this derivation could not express, so a missing
	// keyword is a stated gap rather than a silent omission.
	Unresolved      []APIUnresolved `json:"unresolved,omitempty"`
	AuthorityLimits []string        `json:"authorityLimits"`
}

// apiPaths is the OpenAPI paths object: route -> method -> operation entry.
// It marshals `{}` when no binding declares a route, so an empty object still
// reads as "stated, and nothing is bound" rather than "not stated".
type apiPaths map[string]APIPathItem

// MarshalJSON writes `{}` instead of `null` when nothing is bound.
func (p apiPaths) MarshalJSON() ([]byte, error) {
	if len(p) == 0 {
		return []byte("{}"), nil
	}
	// Map iteration order is not stable, so the routes are emitted in order.
	routes := make([]string, 0, len(p))
	for route := range p {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	buf := &bytes.Buffer{}
	buf.WriteByte('{')
	for i, route := range routes {
		if i > 0 {
			buf.WriteByte(',')
		}
		routeJSON, err := json.Marshal(route)
		if err != nil {
			return nil, err
		}
		buf.Write(routeJSON)
		buf.WriteByte(':')
		itemJSON, err := json.Marshal(p[route])
		if err != nil {
			return nil, err
		}
		buf.Write(itemJSON)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// APIPathItem is one bound route's methods. The key is the verb in lower case,
// as OpenAPI spells it.
type APIPathItem map[string]APIOperationPath

// APIOperationPath is one method's operation entry: which operation it runs and
// which derived schemas answer it. No status codes are named: a business outcome
// is not an HTTP status, and the mapping between them is not derived.
type APIOperationPath struct {
	OperationID  string         `json:"operationId"`
	Description  string         `json:"description,omitempty"`
	RequestBody  *APIPathBody   `json:"requestBody,omitempty"`
	Responses    map[string]any `json:"responses"`
	XTeiOutcomes []APIOutcome   `json:"x-tei-outcomes,omitempty"`
}

// APIPathBody is the request body: one JSON schema by reference.
type APIPathBody struct {
	Required bool           `json:"required"`
	Content  map[string]any `json:"content"`
}

// APIInfo is the OpenAPI info block. Title and version come from the derived
// operation, not from a hand-written document header.
type APIInfo struct {
	Title       string         `json:"title"`
	Version     string         `json:"version"`
	Description string         `json:"description,omitempty"`
	XTeiSource  APISourceShape `json:"x-tei-source"`
}

// APISourceShape names which reading produced the document. The same operation ID
// may exist in two Workspaces with different meaning, and the World fingerprint
// identifies content rather than a Workspace.
type APISourceShape struct {
	ContractSchemaVersion string                       `json:"contractSchemaVersion"`
	SurfaceRule           string                       `json:"surfaceRule,omitempty"`
	WorldFingerprint      string                       `json:"worldFingerprint,omitempty"`
	ModelRevision         string                       `json:"modelRevision,omitempty"`
	Workspace             *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

// APIOperationRef is the contract's non-schema half, carried unchanged.
type APIOperationRef struct {
	Kind   string           `json:"kind"`
	Target core.CanonicalID `json:"target"`
	Origin string           `json:"origin"`
	// OverriddenBy names the declared Pattern that replaced the derived
	// operation when origin is "overridden", copied from the contract so an
	// API consumer can reach the authored route.
	OverriddenBy string `json:"overriddenBy,omitempty"`
	Autonomy     string `json:"autonomy,omitempty"`
	Concurrency  string `json:"concurrency,omitempty"`
	Binding      string `json:"binding,omitempty"`
	Basis        string `json:"basis,omitempty"`
	// UpdateScope is copied from the contract. A non-derived scope is carried
	// with its reason instead of being omitted, so a reader cannot mistake
	// "no writable attribute was derived" for "everything may change".
	UpdateScope *UpdateScope `json:"updateScope,omitempty"`
	// FixedInputs are server-bound values. They are not request properties:
	// a generated client cannot choose their value or publish a free target.
	FixedInputs []FixedInput `json:"fixedInputs,omitempty"`
	// TransitionGuards and TransitionGuardReads are copied from the contract:
	// direct reads (including Operator signature inputs) and the sorted stored
	// attribute union that a save-time precondition must bind.
	TransitionGuards     []semantic.RuleDirectReads `json:"transitionGuards,omitempty"`
	TransitionGuardReads []core.CanonicalID         `json:"transitionGuardReads,omitempty"`
	// Transition is the declared source state, fixed target state and extra
	// validation rules of a named action. It is absent for an ordinary update.
	Transition *application.Transition `json:"transition,omitempty"`
	// DetailSet is copied from the contract for a multi-level save, including
	// the guard and receipt gaps it states.
	DetailSet *DetailSetContract `json:"detailSet,omitempty"`
	// Rules names each rule the operation must satisfy, with its kind.
	Rules []ContractRule `json:"rules,omitempty"`
	// BusinessKey is the local name of each identifying attribute, in the same
	// spelling the request schema uses.
	BusinessKey []core.LocalName `json:"businessKey,omitempty"`
	// AttributeContract is copied from the contract verbatim: the per-attribute
	// facets and their closed reason codes, so an API consumer can branch on the
	// same values a form and the CLI read. Property schemas carry JSON Schema
	// keywords for the parts that have them; this field carries the parts that do
	// not, without a second derivation.
	AttributeContract *AttributeContract `json:"attributeContract,omitempty"`
}

// APITransport states how a caller reaches the operation. Today it states only
// that TEI does not know: the derivation found no route declaration.
type APITransport struct {
	Binding string `json:"binding"`
	Reason  string `json:"reason"`
	// Security is stated as not-derived rather than left empty: an empty
	// requirement list would read as "no authentication needed", which is a
	// claim a contract that declares no auth scheme cannot support.
	Security string `json:"security"`
}

// APIComponents is the OpenAPI components block. Only `schemas` is populated.
type APIComponents struct {
	Schemas map[string]any `json:"schemas"`
}

// APIOutcome is one confirmed business result and the Data it answers with.
type APIOutcome struct {
	Name    core.LocalName   `json:"name"`
	Payload core.CanonicalID `json:"payload,omitempty"`
	// Ref names the component schema of the payload, when this projection
	// emitted one, so the outcome and the schema cannot drift.
	Ref string `json:"ref,omitempty"`
}

// APIUnresolved records one thing the derivation could not express.
//
// It is an alias of ProjectionGap rather than a separate struct with the same
// three fields. Five projections publish the same "subject / reason / detail"
// shape, and an earlier change consolidated four of them into ProjectionGap; this
// one was missed, so the package carried a second declaration of an identical
// type. Keeping one type means a change to the published shape (a new field, a
// renamed tag) cannot land in one projection and leave the others behind.
type APIUnresolved = ProjectionGap

const (
	apiRequestSchemaSuffix  = "Input"
	apiResponseSchemaSuffix = "Output"
)

// OperationAPIAuthorityLimits is the fixed set of statements this projection
// makes about its own authority. It follows InspectionAuthorityLimits: naming a
// type or an outcome never grants execution, publication or acceptance.
func OperationAPIAuthorityLimits() []string {
	return []string{
		"operation-api-is-derived-from-the-operation-contract",
		"openapi-document-is-not-execution-authority",
		"http-path-and-method-come-only-from-a-declared-http-api-binding",
		"document-is-not-a-deployment-or-conformance-claim",
		"document-is-not-owner-meaning-acceptance",
	}
}

// BuildOperationAPI derives the API projection of one operation of one
// application from a loaded World. The operation ID must be one the surface
// derives: an unknown ID is an error, because an empty document would read like
// "this operation takes nothing".
func BuildOperationAPI(world ir.World, applicationID, operationID core.CanonicalID) (OperationAPI, error) {
	contract, err := BuildOperationContract(world, applicationID, operationID)
	if err != nil {
		return OperationAPI{}, err
	}
	return apiForContract(world, applicationID, contract)
}

// OperationAPIWorkspace reads a Workspace root and derives one operation's API
// projection, adding the World and Source Index fingerprints the other read-only
// commands publish. It performs no write and records no acceptance.
func OperationAPIWorkspace(root, applicationID, operationID string) (OperationAPI, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return OperationAPI{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return OperationAPI{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	out, err := BuildOperationAPI(
		loaded.World,
		core.MustCanonicalID(applicationID),
		core.MustCanonicalID(operationID),
	)
	if err != nil {
		return OperationAPI{}, err
	}
	worldFP, _, fpErr := workspaceProjectionFingerprints(loaded.World, idx)
	if fpErr != nil {
		return OperationAPI{}, fpErr
	}
	identity := loaded.Identity()
	out.Info.XTeiSource.WorldFingerprint = worldFP
	out.Info.XTeiSource.ModelRevision = sourceindex.ModelRevision(idx)
	out.Info.XTeiSource.Workspace = &identity
	return out, nil
}

func apiForContract(world ir.World, applicationID core.CanonicalID, contract OperationContract) (OperationAPI, error) {
	types := semanticTypeIndex(world)
	values := typeValueIndex(world)
	attributeFacets := attributeContractFacets(contract)
	// An initial value is the value a NEW record starts with. Publishing it as a
	// JSON Schema default on an update or read request would tell a client to
	// pre-fill an edit with a value the World proposed for creation.
	proposeInitial := contract.Kind == "create"
	target := core.CanonicalID(contract.Target)

	out := OperationAPI{
		SchemaVersion: OperationAPISchemaVersion,
		Effect:        "read-only",
		OpenAPI:       OperationAPIOpenAPIVersion,
		Operation:     contract.Operation,
		Info: APIInfo{
			Title:       apiTitle(contract),
			Version:     OperationAPISchemaVersion,
			Description: "Derived from one TEI operation contract. The request and response schemas are derived; the HTTP route is not.",
			XTeiSource: APISourceShape{
				ContractSchemaVersion: contract.SchemaVersion,
				SurfaceRule:           operationSurfaceRuleID + "/" + operationSurfaceRuleVersion,
			},
		},
		Components: APIComponents{Schemas: map[string]any{}},
		XTeiOperation: APIOperationRef{
			Kind:                 contract.Kind,
			Target:               target,
			Origin:               contract.Origin,
			OverriddenBy:         contract.OverriddenBy,
			Autonomy:             contract.Autonomy,
			Concurrency:          contract.Concurrency,
			Binding:              contract.Binding,
			Basis:                contract.Basis,
			UpdateScope:          contract.UpdateScope,
			FixedInputs:          contract.FixedInputs,
			Transition:           contract.Transition,
			TransitionGuards:     contract.TransitionGuards,
			TransitionGuardReads: contract.TransitionGuardReads,
			DetailSet:            contract.DetailSet,
			Rules:                contract.Rules,
			AttributeContract:    contract.AttributeContract,
		},
		XTeiTransport: APITransport{
			Binding:  OperationAPITransportBindingNotDerived,
			Reason:   "the contract declares no route, verb, media type or security scheme, so none is derived; a path invented from the operation kind would be read as a deployed endpoint",
			Security: OperationAPITransportBindingNotDerived,
		},
		AuthorityLimits: OperationAPIAuthorityLimits(),
	}

	// U13 candidate A: the capability's command pattern can declare how an
	// external caller reaches it. When it does, the route, verb and body format
	// stop being not-derived, and the secret name becomes the document's
	// security statement — the value stays in the environment that declares it.
	bound := httpBindingForCapability(world, applicationID, contract.Binding, routeBasis(contract.Basis, contract.OverriddenBy))
	if bound != nil {
		out.XTeiTransport = APITransport{
			Binding:  bound.Entry,
			Reason:   "the interaction command of the pattern that drives this capability declares this route, verb and body format",
			Security: transportSecurityFor(bound.SecretRef),
		}
		out.Paths = apiPaths{bound.Route: APIPathItem{bound.Method: {
			OperationID: contract.Operation,
			Description: apiTitle(contract) + " (derived from the declared http-api binding)",
			RequestBody: &APIPathBody{
				Required: true,
				Content: map[string]any{
					"application/json": map[string]any{
						"schema": map[string]any{
							"$ref": "#/components/schemas/" + contract.Operation + apiRequestSchemaSuffix,
						},
					},
				},
			},
			Responses: map[string]any{
				"default": map[string]any{
					"description": "the confirmed business outcomes of this operation",
					"content": map[string]any{
						"application/json": map[string]any{
							"schema": map[string]any{
								"$ref": "#/components/schemas/" + contract.Operation + apiResponseSchemaSuffix,
							},
						},
					},
				},
			},
		}}}
	}

	businessKey, err := localNames(contract.BusinessKey)
	if err != nil {
		return OperationAPI{}, err
	}
	out.XTeiOperation.BusinessKey = businessKey

	fixedAttributes := map[core.CanonicalID]bool{}
	for _, fixed := range contract.FixedInputs {
		fixedAttributes[fixed.Attribute] = true
	}
	requestInputs := make([]ContractField, 0, len(contract.Inputs))
	for _, field := range contract.Inputs {
		if fixedAttributes[field.Attribute] {
			continue
		}
		requestInputs = append(requestInputs, field)
	}
	requestProperties, requestRequired, requestGaps, err := apiPropertySet(requestInputs, types, values, attributeFacets, true, true, proposeInitial)
	if err != nil {
		return OperationAPI{}, err
	}
	out.Unresolved = append(out.Unresolved, requestGaps...)

	keyed := map[core.CanonicalID]bool{}
	for _, field := range contract.BusinessKey {
		keyed[field.Attribute] = true
	}
	var mutableInputNames []string
	// An update whose writable scope the contract derives also accepts those
	// attributes. They are optional properties: the contract states which
	// attributes may change, not which must be sent. An attribute the contract
	// carries no type for is reported instead of being published as a bare
	// string.
	if contract.Kind == "update" && contract.UpdateScope != nil && contract.UpdateScope.Derived {
		for _, attributeID := range contract.UpdateScope.Attributes {
			if fixedAttributes[attributeID] {
				continue
			}
			if keyed[attributeID] {
				continue
			}
			field, ok := contractFieldFor(contract, attributeID)
			if !ok {
				out.Unresolved = append(out.Unresolved, APIUnresolved{
					Subject: string(attributeID),
					Reason:  "unresolved-field",
					Detail:  "the derived update scope names this attribute, but the contract carries no type or storage for it, so no JSON schema is stated",
				})
				continue
			}
			field.Required = false
			if name, named := localNameFor(attributeID); named {
				// An attribute the facet marks not editable (an immutable one,
				// for example) stays in the request schema as the contract's
				// x-tei-editable=false statement, but it is not a client
				// mutable input and therefore not a key of expected.
				if facet, known := attributeFacets[attributeID]; !known || facet.Editable.Editable {
					mutableInputNames = append(mutableInputNames, string(name))
				}
			}
			properties, _, gaps, scopeErr := apiPropertySet([]ContractField{field}, types, values, attributeFacets, true, false, false)
			if scopeErr != nil {
				return OperationAPI{}, scopeErr
			}
			for name, schema := range properties {
				if _, exists := requestProperties[name]; exists {
					continue
				}
				requestProperties[name] = schema
			}
			out.Unresolved = append(out.Unresolved, gaps...)
		}
	}
	if contract.Kind == "update" {
		// The generated update entry requires the reserved read-value object
		// ("expected") for ordinary updates, while a transition may omit it
		// because its fixed state is bound by the server. Both forms accept it
		// when mutable inputs are sent. Only client-mutable input names may be
		// keys; a server-fixed transition input is never offered here.
		expectedProperties := map[string]any{}
		for _, name := range mutableInputNames {
			expectedProperties[name] = map[string]any{"type": "string"}
		}
		expected := map[string]any{
			"type":                 "object",
			"properties":           expectedProperties,
			"additionalProperties": false,
			"description":          "value read before the update for each mutable input sent in this request; a server-fixed transition input is never a key",
			"x-tei-role":           "read-state",
		}
		requestProperties[DeclaredUpdateExpectedField] = expected
		if contract.Transition == nil {
			requestRequired = append(requestRequired, DeclaredUpdateExpectedField)
		}
		if operationDeclaresVersion(world, core.CanonicalID(contract.Target)) {
			requestProperties[DeclaredUpdateExpectedVersionField] = map[string]any{
				"type":        "string",
				"description": "the business row version read before this update",
				"x-tei-role":  "read-version",
			}
			requestRequired = append(requestRequired, DeclaredUpdateExpectedVersionField)
		}
	}
	// A declared digest guard is a required input the contract names without
	// making it an attribute. It travels as a string so a caller cannot send a
	// number and have it silently stringified.
	if contract.DetailSet != nil && contract.DetailSet.Guard == "digest" && contract.DetailSet.DigestInput != "" {
		name := string(contract.DetailSet.DigestInput)
		requestProperties[name] = map[string]any{
			"type":        "string",
			"description": "opaque detail-set digest computed by the provider",
			"x-tei-role":  "detail-digest",
		}
		requestRequired = append(requestRequired, name)
	}
	sort.Strings(requestRequired)

	responseProperties, _, responseGaps, err := apiPropertySet(contract.Outputs, types, values, attributeFacets, false, false, false)
	if err != nil {
		return OperationAPI{}, err
	}

	// A create or update reaches TEI's Host when a record pattern runs it. A route
	// declared without one is served by a counterparty, from these JSON types.
	generated := (contract.Kind == "create" || contract.Kind == "update") && (bound == nil || routeRunsOnHost(world, applicationID, contract))
	if generated {
		writeAsEntranceText(world, types, requestProperties, contract.Kind == "create")
	}
	responseSchema := apiObjectSchema(responseProperties, nil)
	answersWhatHappened := generated && bound != nil
	if answersWhatHappened {
		out.Unresolved = append(out.Unresolved, rowInputGaps(world, contract)...)
	}
	if answersWhatHappened {
		responseSchema = hostAnswerSchema()
		answer := out.Paths[bound.Route][bound.Method].Responses["default"].(map[string]any)
		answer["description"] = "what happened to the row; the row itself is not returned"
		if contract.Kind == "create" {
			// The caller of a create may reach the Host itself, which refuses a
			// session, a missing proof or a permission in plain text.
			answer["content"].(map[string]any)["text/plain"] = map[string]any{"schema": map[string]any{"type": "string"}}
		}
	} else {
		out.Unresolved = append(out.Unresolved, responseGaps...)
	}
	if generated && bound != nil && len(mutableInputNames) != 0 {
		// The Command requires every input its Capability declares, so an item that
		// keeps its value is sent as well, with the value that was read.
		sort.Strings(mutableInputNames)
		requestProperties[DeclaredUpdateExpectedField].(map[string]any)["required"] = mutableInputNames
		requestRequired = dedupeStrings(append(append(requestRequired, DeclaredUpdateExpectedField), mutableInputNames...))
		sort.Strings(requestRequired)
	}

	requestName := contract.Operation + apiRequestSchemaSuffix
	responseName := contract.Operation + apiResponseSchemaSuffix
	requestSchema := apiObjectSchema(requestProperties, requestRequired)
	if generated && contract.Kind == "update" {
		requestSchema["description"] = "the request sent to the generated application, whose route adds " + DeclaredUpdateWorkspaceRevisionField + " before the Host"
	}
	out.Components.Schemas[requestName] = requestSchema
	out.Components.Schemas[responseName] = responseSchema

	for _, outcome := range contract.Outcomes {
		entry := APIOutcome{Name: outcome.Name, Payload: outcome.Payload}
		if outcome.Payload == target && !answersWhatHappened {
			entry.Ref = "#/components/schemas/" + responseName
		}
		out.XTeiOutcomes = append(out.XTeiOutcomes, entry)
	}
	if len(out.XTeiOutcomes) == 0 {
		out.Unresolved = append(out.Unresolved, APIUnresolved{
			Subject: "outcomes",
			Reason:  "not-derived",
			Detail:  "the operation declares no bound capability with confirmed outcomes, so the successful answers of this operation are not stated",
		})
	}
	if len(out.Unresolved) == 0 {
		out.Unresolved = nil
	}
	return out, nil
}

// routeBasis names the Pattern whose route an operation uses. A derived operation
// a Pattern overrides keeps its derived basis, but runs as that Pattern.
func routeBasis(basis, overriddenBy string) string {
	if overriddenBy != "" {
		return "declared:" + overriddenBy
	}
	return basis
}

// httpBindingForCapability returns the http-api binding the capability's command
// pattern declares, or nil when none does. The pattern's interaction carries the
// binding; the lookup reads the World rather than a second declaration, so a
// pattern and a document cannot disagree about the route.
//
// A named operation is one Pattern (basis "declared:<pattern>"). Several
// operations, in one or more applications, may run the same capability, so only
// that Pattern's binding is the operation's route. A derived operation has no
// Pattern identity of its own: its route must be the single http-api binding
// for the capability in its own application. A binding in another application
// is not borrowed, and more than one local binding is not chosen by iteration
// order; both cases return nil. An empty applicationID is the capability-level
// view of an execution profile rather than an operation's route.
func httpBindingForCapability(world ir.World, applicationID core.CanonicalID, capabilityID, basis string) *application.InteractionBinding {
	if capabilityID == "" {
		return nil
	}
	declaredBy := patternIDFromDeclaredBasis(basis)
	var found *application.InteractionBinding
	matches := 0
	for i := range world.Applications {
		if applicationID != "" && world.Applications[i].ID != applicationID {
			continue
		}
		for j := range world.Applications[i].Patterns {
			pattern := &world.Applications[i].Patterns[j]
			if pattern.Kind != application.PatternCommand || string(pattern.Capability) != capabilityID {
				continue
			}
			if declaredBy != "" && string(pattern.ID) != declaredBy {
				continue
			}
			if pattern.Interaction == nil {
				continue
			}
			for k := range pattern.Interaction.Commands {
				if string(pattern.Interaction.Commands[k].Capability) != capabilityID {
					continue
				}
				for _, binding := range pattern.Interaction.Commands[k].Bindings {
					if binding.Entry == "http-api" {
						matches++
						copied := binding
						found = &copied
					}
				}
			}
		}
	}
	if matches != 1 {
		// Zero means no route is declared. More than one means the operation
		// has no declared basis that could choose between the candidate routes;
		// return no route instead of taking whichever Pattern happened to be
		// first.
		return nil
	}
	return found
}

// transportSecurityFor states the document's security claim. The name is the
// resource secret's, carried as a scheme name; the value stays in the
// environment. An operation without a secret stays not-derived: an empty
// requirement would read as "no authentication needed", which a contract that
// declares no scheme cannot support.
func transportSecurityFor(secretRef string) string {
	if secretRef == "" {
		return OperationAPITransportBindingNotDerived
	}
	return secretRef
}

// contractFieldFor finds the contract field that describes one attribute,
// preferring the response side (which carries the stored type and column) over
// the input side.
func contractFieldFor(contract OperationContract, attributeID core.CanonicalID) (ContractField, bool) {
	for _, field := range contract.Outputs {
		if field.Attribute == attributeID {
			return field, true
		}
	}
	for _, field := range contract.Inputs {
		if field.Attribute == attributeID {
			return field, true
		}
	}
	return ContractField{}, false
}

func operationDeclaresVersion(world ir.World, target core.CanonicalID) bool {
	return operationVersionAttribute(world, target) != ""
}

// apiTitle names the document from the operation, not from a hand-written header.
func apiTitle(contract OperationContract) string {
	kind := contract.Kind
	if kind == "" {
		kind = "operation"
	}
	return kind + " " + contract.Target
}

// apiObjectSchema builds one JSON Schema object from derived properties. A closed
// object is stated explicitly: a caller that sends a field the contract does not
// declare has stepped outside the contract, and a validator that accepted it
// would hide the difference.
func apiObjectSchema(properties map[string]any, required []string) map[string]any {
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// apiPropertySet turns contract fields into JSON Schema properties.
// `markRequired` decides whether the contract's own required flags become JSON
// Schema `required`: a request must carry its required inputs, while a response
// simply states which properties it may contain (an optional stored column is
// present-but-empty rather than absent-by-rule). `request` says whether the
// schema describes what a caller sends; facets such as the initial value and
// editability are only stated there, because a response neither accepts an edit
// nor proposes an initial value.
func apiPropertySet(
	fields []ContractField,
	types map[core.CanonicalID]semantic.Type,
	values map[core.CanonicalID][]string,
	facets map[core.CanonicalID]AttributeOperationContract,
	request bool,
	markRequired bool,
	proposeInitial bool,
) (map[string]any, []string, []APIUnresolved, error) {
	properties := map[string]any{}
	var required []string
	var gaps []APIUnresolved
	seen := map[core.LocalName]core.CanonicalID{}
	for _, field := range fields {
		name, ok := localNameFor(field.Attribute)
		if !ok {
			return nil, nil, nil, fmt.Errorf("attribute %s has no local name, so it cannot be a JSON property", field.Attribute)
		}
		// Two attributes with the same last segment would collide on one
		// property name. Refusing is the point: silently keeping one would
		// publish a schema that describes a different operation than the
		// contract does.
		if existing, collision := seen[name]; collision && existing != field.Attribute {
			return nil, nil, nil, fmt.Errorf(
				"attributes %s and %s share the local name %q, so neither can be published as one JSON property",
				existing, field.Attribute, name,
			)
		}
		seen[name] = field.Attribute
		schema, unresolved := apiSchemaFor(field, types, values, facets, request, proposeInitial)
		if unresolved != nil {
			gaps = append(gaps, *unresolved)
		}
		properties[string(name)] = schema
		if markRequired && field.Required {
			required = append(required, string(name))
		}
	}
	return properties, dedupeStrings(required), gaps, nil
}

// apiSchemaFor maps one contract field to a JSON Schema. An undeclared semantic
// type is reported, not guessed: a wrong `string` would validate a caller's value
// against a contract TEI never read.
//
// The keywords the attribute contract states are written here: `enum` from the
// declared value vocabulary, `maxLength` from the declared character limit,
// `default` from the declared initial value (when the value can be written in the
// primitive's JSON form) and `x-tei-editable` / `x-tei-checks` /
// `x-tei-on-delete` for the facets JSON Schema has no keyword for. The
// `x-tei-` spellings are deliberate: `readOnly` in an OpenAPI request schema has
// its own meaning (the caller must not send it), which is not what "this
// operation does not write it" says.
func apiSchemaFor(
	field ContractField,
	types map[core.CanonicalID]semantic.Type,
	values map[core.CanonicalID][]string,
	facets map[core.CanonicalID]AttributeOperationContract,
	request bool,
	proposeInitial bool,
) (map[string]any, *APIUnresolved) {
	schema := map[string]any{
		"x-tei-attribute": string(field.Attribute),
	}
	if field.Type != "" {
		schema["x-tei-type"] = string(field.Type)
	}
	if field.Storage != "" {
		schema["x-tei-storage"] = field.Storage
	}
	if field.Column != "" {
		schema["x-tei-column"] = field.Column
	}
	if field.Role != "" {
		schema["x-tei-role"] = field.Role
	}

	if field.Type == "" {
		return schema, &APIUnresolved{
			Subject: string(field.Attribute),
			Reason:  "unresolved-type",
			Detail:  "the contract states no semantic type for this field, so no JSON type is stated",
		}
	}
	primitive, ok := primitiveOf(field.Type, types)
	if !ok {
		return schema, &APIUnresolved{
			Subject: string(field.Attribute),
			Reason:  "unresolved-type",
			Detail:  "the semantic type " + string(field.Type) + " does not resolve to a declared primitive, so no JSON type is stated for this property",
		}
	}
	for key, value := range primitiveSchema(primitive) {
		schema[key] = value
	}

	facet, hasFacet := facets[field.Attribute]
	declaredValues := values[field.Type]
	var gap *APIUnresolved
	if hasFacet && len(facet.SelectionRange.Values) > 0 {
		declaredValues = facet.SelectionRange.Values
	}
	if len(declaredValues) > 0 {
		enum := make([]any, 0, len(declaredValues))
		for _, value := range declaredValues {
			enum = append(enum, value)
		}
		schema["enum"] = enum
	}
	if hasFacet && facet.SelectionRange.MaxLength != nil && plainStringPrimitive(primitive) {
		schema["maxLength"] = *facet.SelectionRange.MaxLength
	}
	if hasFacet && request {
		if proposeInitial && facet.InitialValue.State != attributeFacetNotDeclared {
			schema["x-tei-initial-value"] = facet.InitialValue.Value
			schema["x-tei-initial-value-state"] = facet.InitialValue.State
			if defaultValue, ok := jsonDefaultForInitial(primitive, facet.InitialValue); ok {
				schema["default"] = defaultValue
			} else {
				gap = &APIUnresolved{
					Subject: string(field.Attribute),
					Reason:  "initial-value-not-convertible",
					Detail:  "the initial value clause is not a value of the declared primitive, so it is stated as x-tei-initial-value and not published as a JSON default",
				}
			}
		}
		if !facet.Editable.Editable {
			schema["x-tei-editable"] = false
			schema["x-tei-editability-reason"] = strings.Join(facet.Editable.Reasons, "; ")
		}
		if len(facet.Checks.Rules) > 0 {
			checks := make([]string, 0, len(facet.Checks.Rules))
			for _, check := range facet.Checks.Rules {
				checks = append(checks, string(check.ID))
			}
			schema["x-tei-checks"] = checks
		}
		if facet.OnDelete.State == attributeFacetDeclared {
			schema["x-tei-on-delete"] = facet.OnDelete.Relations
		}
	}
	return schema, gap
}

// routeRunsOnHost reports whether TEI's Host serves the declared route of an
// operation: a record pattern runs it.
func routeRunsOnHost(world ir.World, applicationID core.CanonicalID, contract OperationContract) bool {
	if httpBindingForCapability(world, applicationID, contract.Binding, routeBasis(contract.Basis, contract.OverriddenBy)) == nil {
		return false
	}
	_, _, err := recordPatternRunning(world, applicationID, core.CanonicalID(contract.Operation), APIOperationRef{Target: core.CanonicalID(contract.Target), Binding: contract.Binding})
	return err == nil
}

// ReasonRowInputNotInRequest marks an input that takes a whole row, which the
// declared route's request cannot carry.
const ReasonRowInputNotInRequest = "row-input-not-in-request"

// rowInputGaps names an input a declared create or update cannot be sent. The
// request states attributes only, so a row of any declared Data never arrives:
// an update is refused for the missing input, and the Host does not start with
// such a create. Other entrances can still run the operation.
func rowInputGaps(world ir.World, contract OperationContract) []ProjectionGap {
	capability, ok := capabilityFor(world, core.CanonicalID(contract.Binding))
	if (contract.Kind != "update" && contract.Kind != "create") || !ok || capability.Effect == nil {
		return nil
	}
	rows := map[core.CanonicalID]bool{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			rows[data.ID] = true
		}
	}
	// An input named like an attribute the request states is filled by it.
	stated := map[core.LocalName]bool{}
	for _, input := range contract.Inputs {
		if name, ok := localNameFor(input.Attribute); ok {
			stated[name] = true
		}
	}
	var gaps []ProjectionGap
	for _, input := range capability.Inputs {
		if rows[input.Type] && !stated[input.Name] {
			gaps = append(gaps, ProjectionGap{
				Subject: string(input.Name),
				Reason:  ReasonRowInputNotInRequest,
				Detail:  "a request to the declared route cannot carry this row input, so that route cannot run this operation",
			})
		}
	}
	return gaps
}

// hostAnswerSchema is the answer TEI's Host and the generated application give to
// a declared create or update (DeclaredUpdateAnswer of the Host).
func hostAnswerSchema() map[string]any {
	text := map[string]any{"type": "string"}
	return apiObjectSchema(map[string]any{
		"status": map[string]any{
			"type": "string", "enum": []string{"applied", "rejected", "unknown"},
			"description": "applied: the row holds the values that were sent; rejected: this request stored nothing; unknown: read the row before deciding, do not resend",
		},
		"code":     text,
		"conflict": map[string]any{"type": "string", "enum": []string{"missing", "row-version", "expected-state", "workspace-revision"}},
		"message":  text,
	}, []string{"status"})
}

// writeAsEntranceText states the properties of a request as TEI's Host reads
// them (attribute contract §3.2): every value is JSON text in the spelling
// CheckInputValue takes, and a create may send "" only where that check takes it.
func writeAsEntranceText(world ir.World, types map[core.CanonicalID]semantic.Type, properties map[string]any, create bool) {
	attributes := semanticAttributeIndex(world)
	for _, property := range properties {
		schema := property.(map[string]any)
		text := func(key string) string {
			value, _ := schema[key].(string)
			return value
		}
		primitive, ok := primitiveOf(core.CanonicalID(text("x-tei-type")), types)
		if !ok {
			continue
		}
		attribute, storage := core.CanonicalID(text("x-tei-attribute")), text("x-tei-storage")
		empty := false
		if column := InputColumn(world, attribute, storage, text("x-tei-column")); create && column != nil {
			_, refusal := CheckInputValue(primitive, column, attributes[attribute].Required, "")
			empty = refusal == nil
			if !empty && plainStringPrimitive(primitive) {
				schema["minLength"] = 1
			}
		}
		// The column of an identifier may be an integer; its JSON is text either way.
		kind := storageOfPrimitive(primitive)
		if kind == "" {
			kind = persistence.StorageType(storage)
		}
		spelling := ""
		switch {
		case primitive == "std.time":
			spelling = `([01]?[0-9]|2[0-3]):[0-5][0-9]`
		case kind == persistence.StorageInt64:
			spelling = `[+-]?[0-9]+`
		case kind == persistence.StorageDecimal:
			spelling = `[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)`
		case kind == persistence.StorageBoolean:
			spelling = `true|false`
		}
		if spelling != "" {
			schema["type"] = "string"
			schema["pattern"] = "^(" + spelling + ")$"
			if empty {
				schema["pattern"] = "^(" + spelling + ")?$"
			}
			delete(schema, "format")
			if value, ok := schema["default"]; ok {
				schema["default"] = fmt.Sprint(value)
			}
		} else if format := text("format"); empty && format != "" {
			schema["anyOf"] = []any{map[string]any{"format": format}, map[string]any{"maxLength": 0}}
			delete(schema, "format")
		}
		if values, ok := schema["enum"].([]any); ok && empty {
			schema["enum"] = append(values, "")
		}
	}
}

// plainStringPrimitive reports whether the primitive's JSON form is a bare
// string, which is where `maxLength` can be stated without changing the type.
func plainStringPrimitive(primitive core.CanonicalID) bool {
	switch primitive {
	case "std.text", "std.identifier", "std.code":
		return true
	}
	return false
}

// jsonDefaultForInitial turns a declared initial value into the JSON value of the
// primitive, and refuses when the text does not fit. A DEFAULT that a client
// generator writes must be a valid value of the schema it belongs to; a boolean
// schema with `"default": "yes"` would be a document that validates itself wrong.
func jsonDefaultForInitial(primitive core.CanonicalID, facet InitialValueFacet) (any, bool) {
	raw := facet.Value
	if facet.State == attributeFacetExplicitEmpty {
		raw = ""
	}
	switch primitive {
	case "std.text", "std.identifier", "std.code", "std.date", "std.datetime", "std.time":
		return raw, true
	case "std.integer":
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return nil, false
		}
		return parsed, true
	case "std.boolean":
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, false
		}
		return parsed, true
	case "std.decimal", "std.money":
		if decimalPattern.MatchString(raw) {
			return raw, true
		}
		return nil, false
	}
	return nil, false
}

// primitiveOf resolves a semantic type to the primitive it ultimately denotes.
// An alias chain is followed until a primitive is reached; a cycle or a missing
// link resolves to nothing, which the caller reports rather than guessing.
func primitiveOf(typeID core.CanonicalID, types map[core.CanonicalID]semantic.Type) (core.CanonicalID, bool) {
	current := typeID
	visited := map[core.CanonicalID]bool{}
	for {
		if visited[current] {
			return "", false
		}
		visited[current] = true
		declared, ok := types[current]
		if !ok {
			return "", false
		}
		if declared.Kind == semantic.TypePrimitive {
			return declared.ID, true
		}
		if declared.Underlying == "" {
			return "", false
		}
		current = declared.Underlying
	}
}

// primitiveSchema is the wire form of one TEI primitive in a response and on a
// declared route. Decimals and money are
// strings because TEI passes decimals as text: a JSON number would let a producer
// round a value the contract never said could be rounded.
func primitiveSchema(primitive core.CanonicalID) map[string]any {
	switch primitive {
	case "std.boolean":
		return map[string]any{"type": "boolean"}
	case "std.integer":
		return map[string]any{"type": "integer"}
	case "std.decimal", "std.money":
		return map[string]any{
			"type":    "string",
			"pattern": decimalPattern.String(),
		}
	case "std.date":
		return map[string]any{"type": "string", "format": "date"}
	case "std.datetime":
		return map[string]any{"type": "string", "format": "date-time"}
	case "std.time":
		return map[string]any{"type": "string", "format": "time"}
	case "std.binary":
		return map[string]any{"type": "string", "contentEncoding": "base64"}
	case "std.json":
		// A JSON-valued attribute has no schema this derivation can state.
		return map[string]any{}
	case "std.identifier", "std.code", "std.text":
		return map[string]any{"type": "string"}
	}
	return nil
}

// semanticTypeIndex indexes every declared semantic type by canonical ID.
func semanticTypeIndex(world ir.World) map[core.CanonicalID]semantic.Type {
	out := map[core.CanonicalID]semantic.Type{}
	for _, namespace := range world.Semantics {
		for _, declared := range namespace.Types {
			if _, exists := out[declared.ID]; exists {
				continue
			}
			out[declared.ID] = declared
		}
	}
	return out
}

// typeValueIndex indexes the value vocabulary each declared type allows, in the
// one reading semantic.EffectiveTypeValues owns: a type that states values
// states its own, and an alias that states none inherits the vocabulary of the
// type it refines. The projection and the screen therefore show the same enum
// for an attribute whose declared type is an alias without its own values.
func typeValueIndex(world ir.World) map[core.CanonicalID][]string {
	types := semantic.TypeIndex(world.Semantics)
	out := map[core.CanonicalID][]string{}
	for id := range types {
		if values, declared := semantic.EffectiveTypeValues(types, id); declared {
			out[id] = values
		}
	}
	return out
}

// localNames turns identifying contract fields into the property names the
// request schema uses.
func localNames(fields []ContractField) ([]core.LocalName, error) {
	out := make([]core.LocalName, 0, len(fields))
	for _, field := range fields {
		name, ok := localNameFor(field.Attribute)
		if !ok {
			return nil, fmt.Errorf("attribute %s has no local name, so it cannot be a JSON property", field.Attribute)
		}
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func dedupeStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// ApplicationAPISchemaVersion identifies the API-facing projection of a whole
// application: every operation the standard derivation carries for it, in the
// same document. It is not a second meaning either — each entry is the same
// per-operation projection, and the operation set is the surface's.
const ApplicationAPISchemaVersion = "tei.operations.application-api/v0"

// ApplicationAPI is one application's operations as a single document an
// integrator can hand to a client generator, plus the gaps the derivation could
// not express.
//
// Two things this document deliberately does NOT do. It does not invent routes:
// `paths` is empty for the same reason the per-operation document's is, and
// every operation says so in its own `x-tei-transport`. And it does not
// renumber the business outcomes into HTTP status codes: an outcome named
// `conflict` is a business refusal, and a consumer that mapped it to 409 would
// have invented a transport contract TEI never declared.
type ApplicationAPI struct {
	SchemaVersion string        `json:"schemaVersion"`
	Effect        string        `json:"effect"`
	OpenAPI       string        `json:"openapi"`
	Application   string        `json:"application"`
	Info          APIInfo       `json:"info"`
	Paths         apiPaths      `json:"paths"`
	Components    APIComponents `json:"components"`
	// Operations lists each derived operation's projection, in the surface's
	// order, so the document and the surface cannot disagree about which
	// operations exist.
	Operations []APIOperationEntry `json:"x-tei-operations"`
	// Gaps carries the surface's own gaps verbatim: an operation that could not
	// be derived at all is stated here rather than silently missing.
	Gaps []SurfaceGap `json:"x-tei-gaps,omitempty"`
	// Conflicts carries the surface's declaration conflicts verbatim. A
	// conflicted operation is not a decision, so a document that dropped it
	// would read as a complete interface while two declarations still compete
	// for the same operation.
	Conflicts       []SurfaceConflict `json:"x-tei-conflicts,omitempty"`
	Unresolved      []APIUnresolved   `json:"unresolved,omitempty"`
	AuthorityLimits []string          `json:"authorityLimits"`
}

// APIOperationEntry is one operation inside an application document, with the
// detail an integrator needs to tell them apart.
type APIOperationEntry struct {
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	Target    string `json:"target"`
	// RequestSchema and ResponseSchema name the component schemas this entry
	// published, so a reader does not have to reconstruct the naming rule.
	RequestSchema  string       `json:"requestSchema"`
	ResponseSchema string       `json:"responseSchema"`
	Transport      APITransport `json:"x-tei-transport"`
}

// ApplicationAPIAuthorityLimits is the fixed set of statements this projection
// makes about its own authority, for the application-level document.
func ApplicationAPIAuthorityLimits() []string {
	return []string{
		"application-api-is-derived-from-the-operation-surface-and-contracts",
		"openapi-document-is-not-execution-authority",
		"http-path-and-method-come-only-from-a-declared-http-api-binding",
		"document-is-not-a-deployment-or-conformance-claim",
		"document-is-not-owner-meaning-acceptance",
		"business-outcomes-are-not-http-status-codes",
	}
}

// BuildApplicationAPI derives one application's operations as a single document.
// The application must declare at least one derived operation: an application
// with none gets an error, because an empty document would read like "this
// application exposes nothing" when in fact nothing could be derived.
func BuildApplicationAPI(world ir.World, applicationID core.CanonicalID) (ApplicationAPI, error) {
	surface := DeriveOperationSurface(world, string(applicationID))
	if surface.Application == "" || surface.Application != string(applicationID) {
		return ApplicationAPI{}, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("application %s is not declared, so no document can be derived for it", applicationID),
		}
	}
	if len(surface.Operations) == 0 {
		return ApplicationAPI{}, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("application %s derives no operation, so an empty document would read as 'exposes nothing'", applicationID),
		}
	}

	out := ApplicationAPI{
		SchemaVersion: ApplicationAPISchemaVersion,
		Effect:        "read-only",
		OpenAPI:       OperationAPIOpenAPIVersion,
		Application:   string(applicationID),
		Info: APIInfo{
			Title:       "operations of " + string(applicationID),
			Version:     ApplicationAPISchemaVersion,
			Description: "Derived from the operation surface and one contract per operation. The request and response schemas are derived; the HTTP route is not.",
			XTeiSource: APISourceShape{
				ContractSchemaVersion: OperationContractSchemaVersion,
				SurfaceRule:           operationSurfaceRuleID + "/" + operationSurfaceRuleVersion,
			},
		},
		Components:      APIComponents{Schemas: map[string]any{}},
		Paths:           apiPaths{},
		Gaps:            append([]SurfaceGap(nil), surface.Gaps...),
		Conflicts:       append([]SurfaceConflict(nil), surface.Conflicts...),
		AuthorityLimits: ApplicationAPIAuthorityLimits(),
	}

	for _, operation := range surface.Operations {
		// Every operation the surface lists is expected to have a contract. A
		// missing one is stated as a gap, not skipped: a document that silently
		// omitted it would look complete.
		doc, err := BuildOperationAPI(world, applicationID, core.CanonicalID(operation.ID))
		if err != nil {
			out.Unresolved = append(out.Unresolved, APIUnresolved{
				Subject: operation.ID,
				Reason:  "contract-unavailable",
				Detail: "the surface lists this operation but no contract could be derived for it, so it has no schema in this document: " +
					err.Error(),
			})
			continue
		}
		for name, schema := range doc.Components.Schemas {
			if _, exists := out.Components.Schemas[name]; exists {
				// Two operations publishing one schema name would make one
				// overwrite the other. Refusing keeps the document's schemas
				// and the operations that reference them in agreement.
				return ApplicationAPI{}, fmt.Errorf(
					"two operations of %s publish the component schema %q; a document cannot hold both",
					applicationID, name,
				)
			}
			out.Components.Schemas[name] = schema
		}
		out.Operations = append(out.Operations, APIOperationEntry{
			Operation:      doc.Operation,
			Kind:           doc.XTeiOperation.Kind,
			Target:         string(doc.XTeiOperation.Target),
			RequestSchema:  "#/components/schemas/" + doc.Operation + apiRequestSchemaSuffix,
			ResponseSchema: "#/components/schemas/" + doc.Operation + apiResponseSchemaSuffix,
			Transport:      doc.XTeiTransport,
		})
		// The entry above says how its caller reaches the operation; this
		// document's paths must say the same thing, or one document would state
		// the route twice and disagree with itself. Two operations claiming one
		// route+method cannot share the address, so the document is refused
		// rather than letting one overwrite the other.
		for route, item := range doc.Paths {
			if _, exists := out.Paths[route]; exists {
				return ApplicationAPI{}, fmt.Errorf(
					"two operations of %s bind the route %q; a document cannot hold both",
					applicationID, route,
				)
			}
			out.Paths[route] = item
		}
		out.Unresolved = append(out.Unresolved, doc.Unresolved...)
	}
	if len(out.Unresolved) == 0 {
		out.Unresolved = nil
	}
	return out, nil
}

// ApplicationAPIWorkspace reads a Workspace root and derives one application's
// document, adding the same fingerprints the other read-only commands publish.
func ApplicationAPIWorkspace(root, applicationID string) (ApplicationAPI, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return ApplicationAPI{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return ApplicationAPI{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	out, err := BuildApplicationAPI(loaded.World, core.MustCanonicalID(applicationID))
	if err != nil {
		return ApplicationAPI{}, err
	}
	worldFP, _, fpErr := workspaceProjectionFingerprints(loaded.World, idx)
	if fpErr != nil {
		return ApplicationAPI{}, fpErr
	}
	identity := loaded.Identity()
	out.Info.XTeiSource.WorldFingerprint = worldFP
	out.Info.XTeiSource.ModelRevision = sourceindex.ModelRevision(idx)
	out.Info.XTeiSource.Workspace = &identity
	return out, nil
}
