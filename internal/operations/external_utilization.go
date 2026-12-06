package operations

import (
	"sort"
	"strings"
)

// ExternalUtilizationSchemaVersion identifies the read-only projection of what
// consuming one imported external operation would require.
const ExternalUtilizationSchemaVersion = "tei.operations.external-utilization/v0"

// ExternalUtilizationNotDerived is the value each requirement's source field
// carries when no declaration in TEI states it. A document says what a call
// looks like; it says nothing about which TEI declaration would supply the base
// URL, the credential, the timeout or the retry rule.
const ExternalUtilizationNotDerived = "not-derived"

// ExternalUtilizationReadiness states, per imported external operation, what a
// TEI call would need and what is missing.
//
// It answers the question the import side leaves open. `tei external-contract`
// says what a document declares; a person who wants to *use* that endpoint asks
// a different question — "to call this from TEI, which declarations do I need,
// which of them does TEI have nowhere to put, and which part of the document
// would have to be decided first?"
//
// The answer separates three things that are easy to conflate:
//
//   - **readable from the document**: method, path, the parameter names, the
//     request and response schemas, the security scheme names
//   - **not in the document at all**: the base URL TEI would send to, the
//     credential's value, the timeout, the retry rule, the idempotency key —
//     a document may name a security *scheme*, but the secret is not in it
//   - **the decision**: which TEI meaning each external field corresponds to
//     (U15). That is a human's answer, and this projection only counts how
//     many are still open
type ExternalUtilizationSurface struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Document is the identity of the imported document, carried from the
	// import so a reader can tie this answer to the reading it came from.
	Document ExternalDocumentIdentity `json:"document"`
	// Operations lists one entry per imported external operation.
	Operations []ExternalUtilization `json:"operations"`
	// Declarations counts what was read and what is still open, so "nothing
	// is callable" is distinguishable from "nothing was examined".
	Declarations ExternalUtilizationDeclarations `json:"declarations"`
	// AuthorityLimits states what this answer does not grant.
	AuthorityLimits []string `json:"authorityLimits"`
}

// ExternalUtilization is one imported operation's readiness.
type ExternalUtilization struct {
	// OperationID is the document's own operationId when it declares one, and
	// Method+Path otherwise. It is the name a reader can cite.
	OperationID string `json:"operationId,omitempty"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	// Known lists what the document states about this call. Each entry is
	// something TEI could hold in a declaration without a human deciding
	// anything first.
	Known []ExternalUtilizationFact `json:"known"`
	// Requirements lists what a call needs but the document does not supply.
	// Every entry's Source is not-derived: no TEI declaration states it today.
	Requirements []ExternalUtilizationRequirement `json:"requirements"`
	// Decision names the meaning question still open for this operation, with
	// the count of external fields whose TEI meaning nobody has chosen.
	Decision *ExternalUtilizationDecision `json:"decision,omitempty"`
	// Unresolved names what this projection could not resolve for the
	// operation, carried from the import.
	Unresolved []ExternalUnresolved `json:"unresolved,omitempty"`
}

// ExternalUtilizationFact is one thing the document states.
type ExternalUtilizationFact struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// ExternalUtilizationRequirement is one thing a call needs that no declaration
// states.
type ExternalUtilizationRequirement struct {
	// Kind names what is missing: base-url, credential, timeout,
	// retry-rule, idempotency-key, media-type.
	Kind string `json:"kind"`
	// Source states where TEI would read it. It is not-derived for every
	// requirement today: the declaration that would carry it has not been
	// decided (U14/U16), so this projection reports the gap instead of
	// choosing an answer.
	Source string `json:"source"`
	// Detail explains why the document does not supply it.
	Detail string `json:"detail"`
	// Blocking is true when the fragment can never be called from TEI without
	// this. A base URL and a credential block; a retry rule does not make a
	// call impossible, it makes it unspecified.
	Blocking bool `json:"blocking"`
}

// ExternalUtilizationDecision is the meaning question open for one operation.
//
// U15 asks which TEI meaning an external field corresponds to. This records how
// many external fields the import found and how many already have a candidate
// mapping, without choosing any of them.
type ExternalUtilizationDecision struct {
	// Question is the decision this operation waits on.
	Question string `json:"question"`
	// ExternalFields is the number of fields this operation's request and
	// response schemas declare, as the import shaped them.
	ExternalFields int `json:"externalFields"`
	// CandidateFields, AmbiguousFields and UnmappedFields carry the import's
	// own type-mapping status counts, so the reader sees how much is a
	// choice and how much the document does not say enough about.
	CandidateFields int `json:"candidateFields"`
	AmbiguousFields int `json:"ambiguousFields"`
	UnmappedFields  int `json:"unmappedFields"`
	// LinkedSchemas names the component schemas this operation's request and
	// response bodies link to. An empty list means the document linked none,
	// which is different from "the schemas declare no fields": a retained
	// fixture may carry the schemas without wiring them to the operations.
	LinkedSchemas []string `json:"linkedSchemas,omitempty"`
}

// ExternalUtilizationDeclarations counts what this projection read and what it
// found open.
type ExternalUtilizationDeclarations struct {
	Operations      int `json:"operations"`
	BlockingGaps    int `json:"blockingGaps"`
	UnspecifiedGaps int `json:"unspecifiedGaps"`
	OpenDecisions   int `json:"openDecisions"`
	ExternalFields  int `json:"externalFields"`
	CandidateFields int `json:"candidateFields"`
	AmbiguousFields int `json:"ambiguousFields"`
	UnmappedFields  int `json:"unmappedFields"`
}

// ExternalUtilizationAuthorityLimits is the fixed set of statements this
// projection makes about its own authority.
func ExternalUtilizationAuthorityLimits() []string {
	return []string{
		"external-utilization-is-a-derived-read-only-projection",
		"an-imported-operation-is-not-a-callable-provider",
		"a-documents-security-scheme-is-not-a-credential",
		"no-call-is-generated-or-sent",
		"the-field-meaning-decision-remains-a-humans-answer",
	}
}

// DeriveExternalUtilizationSurface answers, per imported external operation,
// what a TEI call would need and what is missing.
//
// The answer is derived only from the import. It never fills a gap: every
// requirement is reported with Source = not-derived rather than with a guessed
// default, because a guessed base URL or timeout would read as a decision
// nobody made.
func DeriveExternalUtilizationSurface(contract ExternalContract) ExternalUtilizationSurface {
	out := ExternalUtilizationSurface{
		SchemaVersion:   ExternalUtilizationSchemaVersion,
		Effect:          "read-only",
		Document:        contract.Document,
		Operations:      []ExternalUtilization{},
		AuthorityLimits: ExternalUtilizationAuthorityLimits(),
	}

	fieldsBySchema := externalFieldsBySchema(contract.Schemas)

	operations := append([]ExternalOperation(nil), contract.Operations...)
	sort.Slice(operations, func(i, j int) bool {
		if operations[i].Path != operations[j].Path {
			return operations[i].Path < operations[j].Path
		}
		if operations[i].Method != operations[j].Method {
			return operations[i].Method < operations[j].Method
		}
		return operations[i].OperationID < operations[j].OperationID
	})

	for _, operation := range operations {
		out.Declarations.Operations++

		entry := ExternalUtilization{
			OperationID:  operation.OperationID,
			Method:       operation.Method,
			Path:         operation.Path,
			Known:        externalKnownFacts(operation),
			Requirements: externalRequirements(operation, contract.Document),
		}

		// The meaning question. A field count of zero means the schemas this
		// operation uses were not shaped by the import, which is different
		// from "the operation takes nothing".
		decision := ExternalUtilizationDecision{
			Question:      "which TEI meaning does each external field correspond to",
			LinkedSchemas: externalOperationSchemas(operation),
		}
		for _, schema := range decision.LinkedSchemas {
			if fields, ok := fieldsBySchema[schema]; ok {
				for _, field := range fields.Properties {
					decision.ExternalFields++
					switch field.TypeMapping.Status {
					case "candidate":
						decision.CandidateFields++
					case "ambiguous":
						decision.AmbiguousFields++
					case "unmapped":
						decision.UnmappedFields++
					}
				}
			}
		}
		// An operation that links no schema leaves the meaning question
		// unanswered for a different reason than an operation whose schemas
		// the import could not shape: the document itself wires no schema to
		// it. Saying which one happened keeps the two apart.
		if len(decision.LinkedSchemas) == 0 {
			decision.Question = "the document links no schema to this operation, so there is no external field whose TEI meaning could be chosen"
			entry.Unresolved = append(entry.Unresolved, ExternalUnresolved{
				Subject: string(operation.Method) + " " + operation.Path,
				Reason:  "no-schema-linked",
				Detail:  "the document declares the operation with no request or response schema reference, so no external field is available to map",
			})
		}
		entry.Decision = &decision
		out.Declarations.OpenDecisions++
		out.Declarations.ExternalFields += decision.ExternalFields
		out.Declarations.CandidateFields += decision.CandidateFields
		out.Declarations.AmbiguousFields += decision.AmbiguousFields
		out.Declarations.UnmappedFields += decision.UnmappedFields

		for _, requirement := range entry.Requirements {
			if requirement.Blocking {
				out.Declarations.BlockingGaps++
			} else {
				out.Declarations.UnspecifiedGaps++
			}
		}
		for _, gap := range operation.Unresolved {
			entry.Unresolved = append(entry.Unresolved, ExternalUnresolved{
				Subject: string(operation.Method) + " " + operation.Path,
				Reason:  "import-left-unresolved",
				Detail:  gap,
			})
		}
		out.Operations = append(out.Operations, entry)
	}

	return out
}

// externalKnownFacts lists what the document states about one call.
//
// Only what an import already read is listed. Nothing is added here, so a
// reader can compare this list against the import and find them equal.
func externalKnownFacts(operation ExternalOperation) []ExternalUtilizationFact {
	facts := []ExternalUtilizationFact{
		{Kind: "method", Detail: operation.Method},
		{Kind: "path", Detail: operation.Path},
	}
	if operation.OperationID != "" {
		facts = append(facts, ExternalUtilizationFact{Kind: "operation-id", Detail: operation.OperationID})
	}
	if len(operation.PathParameters) > 0 {
		facts = append(facts, ExternalUtilizationFact{
			Kind:   "path-parameters",
			Detail: strings.Join(operation.PathParameters, ","),
		})
	}
	if len(operation.QueryParameters) > 0 {
		facts = append(facts, ExternalUtilizationFact{
			Kind:   "query-parameters",
			Detail: strings.Join(operation.QueryParameters, ","),
		})
	}
	if len(operation.HeaderParameters) > 0 {
		facts = append(facts, ExternalUtilizationFact{
			Kind:   "header-parameters",
			Detail: strings.Join(operation.HeaderParameters, ","),
		})
	}
	if operation.RequestSchema != "" {
		facts = append(facts, ExternalUtilizationFact{Kind: "request-schema", Detail: operation.RequestSchema})
	}
	if len(operation.ResponseSchemas) > 0 {
		codes := make([]string, 0, len(operation.ResponseSchemas))
		for code := range operation.ResponseSchemas {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			detail := code
			if schema := operation.ResponseSchemas[code]; schema != "" {
				detail = code + ":" + schema
			}
			facts = append(facts, ExternalUtilizationFact{Kind: "response-schema", Detail: detail})
		}
	} else {
		// A response the document declares with no schema is still a declared
		// response. Saying so keeps "no responses" apart from "responses with
		// no schema".
		facts = append(facts, ExternalUtilizationFact{
			Kind:   "response-schema",
			Detail: "the operation declares no response schema",
		})
	}
	for _, scheme := range operation.Security {
		facts = append(facts, ExternalUtilizationFact{Kind: "security-scheme", Detail: scheme})
	}
	return facts
}

// externalRequirements lists what a call needs that the document does not
// supply.
//
// The list is fixed rather than data-driven on purpose: these are the things a
// fragment must have before TEI can send it, and reporting them per operation
// makes the same gap visible for every fragment instead of only for the one
// whose document happened to omit a field.
func externalRequirements(operation ExternalOperation, document ExternalDocumentIdentity) []ExternalUtilizationRequirement {
	requirements := []ExternalUtilizationRequirement{
		{
			Kind:     "base-url",
			Source:   ExternalUtilizationNotDerived,
			Detail:   "the document states no base URL TEI would send to; a declared server list is not a selected base URL, because choosing one from it is a decision TEI has no place for",
			Blocking: true,
		},
		{
			Kind:     "credential",
			Source:   ExternalUtilizationNotDerived,
			Detail:   "the document states no credential; a security scheme names how a caller authenticates, never the secret itself, and a scheme's absence is not a statement that no authentication is needed",
			Blocking: true,
		},
		{
			Kind:     "transport",
			Source:   ExternalUtilizationNotDerived,
			Detail:   "the document states no media type TEI would send; a request schema name is not a serialization",
			Blocking: false,
		},
		{
			Kind:     "timeout",
			Source:   ExternalUtilizationNotDerived,
			Detail:   "the document states no timeout; a call without one is unspecified, not unlimited",
			Blocking: false,
		},
		{
			Kind:     "retry-rule",
			Source:   ExternalUtilizationNotDerived,
			Detail:   "the document states no retry rule; whether a retry is safe depends on the operation's idempotency, which the document usually does not state",
			Blocking: false,
		},
		{
			Kind:     "idempotency-key",
			Source:   ExternalUtilizationNotDerived,
			Detail:   "the document states no idempotency key; a non-idempotent call retried without one can duplicate the effect",
			Blocking: false,
		},
	}
	// A server list does not become a base URL, and saying it exists without
	// saying it is not a choice would let a reader take it as one.
	if len(document.Servers) > 0 {
		for i := range requirements {
			if requirements[i].Kind != "base-url" {
				continue
			}
			requirements[i].Detail = "the document declares " +
				strings.Join(document.Servers, ",") +
				"; a server list is not a selected base URL, because choosing one from it is a decision TEI has no place for"
		}
	}
	// The same distinction for the credential: naming a scheme and naming none
	// are different facts, and only one of them can be said of this operation.
	// A scheme still never supplies the secret, so the gap stays either way.
	if len(operation.Security) > 0 {
		for i := range requirements {
			if requirements[i].Kind != "credential" {
				continue
			}
			requirements[i].Detail = "the document names the security scheme(s) " +
				strings.Join(operation.Security, ",") +
				", but a scheme names how a caller authenticates; it is never the secret, and never a permission to call"
		}
	}
	return requirements
}

// externalOperationSchemas lists the component schema names one operation
// touches, in a deterministic order, with no duplicates.
func externalOperationSchemas(operation ExternalOperation) []string {
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	add(operation.RequestSchema)
	for _, schema := range operation.ResponseSchemas {
		add(schema)
	}
	sort.Strings(out)
	return out
}

// externalFieldsBySchema indexes the shaped schemas by name.
func externalFieldsBySchema(schemas ExternalSchemas) map[string]ExternalSchemaFields {
	out := map[string]ExternalSchemaFields{}
	for _, fields := range schemas.Fields {
		if _, exists := out[fields.Schema]; exists {
			continue
		}
		out[fields.Schema] = fields
	}
	return out
}
