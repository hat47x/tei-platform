package opsmanual

import (
	"sort"
	"strings"

	"tei/internal/semantic"
)

// ContextSchemaVersion identifies the grounds a generative assistant may answer
// from. Every citation either names a declared TEI subject or says it is not
// declared; the context states what it does not know instead of leaving a gap
// that an assistant could fill by guessing.
const ContextSchemaVersion = "tei.operations.ops-manual-context/v0"

// Citation is what one step names, resolved against the Workspace. Declared
// false means the reference is not established as declared by this comparison;
// it does not prove absence when the scope was not comparable.
type Citation struct {
	Kind          string   `json:"kind"`
	Subject       string   `json:"subject"`
	Declared      bool     `json:"declared"`
	Detail        string   `json:"detail,omitempty"`
	OperationKind string   `json:"operationKind,omitempty"`
	Target        string   `json:"target,omitempty"`
	Preconditions []string `json:"preconditions,omitempty"`
	Outcomes      []string `json:"outcomes,omitempty"`
	Pattern       string   `json:"pattern,omitempty"`
	Data          string   `json:"data,omitempty"`
	Query         string   `json:"query,omitempty"`
	// SourceFile is the Workspace-relative Source that declares the subject,
	// when the declaring read carries one (a decision table names its file).
	SourceFile string `json:"sourceFile,omitempty"`
	// Effects are the declared effects of the operation a failure or recovery
	// step names. They are declared meaning, not observed side effects.
	Effects []string `json:"effects,omitempty"`
	// RecordKinds are the operations-timeline sources a recovery step says it
	// reads. An empty list means the step names none.
	RecordKinds []string `json:"recordKinds,omitempty"`
	// MediaTemplate is the print-template a report pattern declares, when the
	// citation is a report step.
	MediaTemplate string `json:"mediaTemplate,omitempty"`
	// DeclaredIn names which of the two reads declared the subject:
	// "workspace" for the compared Workspace, "governance" for the optional
	// regulation-governance Workspace. An assistant that cites a rule must be
	// able to tell the two apart.
	DeclaredIn string `json:"declaredIn,omitempty"`
	// ComparisonCoverage is unestablished when a report step was not compared.
	// Declared false in that case is not evidence that its pattern is absent.
	ComparisonCoverage semantic.Coverage `json:"comparisonCoverage,omitempty"`
}

// StepContext is one step plus what it cites.
type StepContext struct {
	StepID   string   `json:"stepId"`
	Action   string   `json:"action"`
	Expect   string   `json:"expect,omitempty"`
	Note     string   `json:"note,omitempty"`
	Line     int      `json:"line,omitempty"`
	Citation Citation `json:"citation"`
}

// ProcedureContext groups the steps of one `##` section.
type ProcedureContext struct {
	Title string        `json:"title"`
	Steps []StepContext `json:"steps"`
}

// ProseMentionContext is one prose reference plus whether it was declared. A
// resolved mention is a documented name, not evidence that the manual operates
// the subject; it never covers a step.
type ProseMentionContext struct {
	Written   string `json:"written"`
	Reference string `json:"reference"`
	Kind      string `json:"kind,omitempty"`
	Procedure string `json:"procedure,omitempty"`
	Line      int    `json:"line,omitempty"`
	Declared  bool   `json:"declared"`
	Detail    string `json:"detail,omitempty"`

	ComparisonCoverage semantic.Coverage `json:"comparisonCoverage,omitempty"`
}

// ManualContext is the per-manual half of the grounds.
type ManualContext struct {
	ManualID    string             `json:"manual"`
	Title       string             `json:"title,omitempty"`
	Application string             `json:"application,omitempty"`
	Status      string             `json:"status,omitempty"`
	VerifiedBy  string             `json:"verifiedBy,omitempty"`
	VerifiedAt  string             `json:"verifiedAt,omitempty"`
	Path        string             `json:"path"`
	Digest      string             `json:"artifactDigest"`
	Procedures  []ProcedureContext `json:"procedures"`
	// ProseMentions are the inline-code references written in prose, resolved
	// where the Workspace declares them. They are documented names, not steps.
	ProseMentions []ProseMentionContext `json:"proseReferences"`
}

// NotDerived is one fact the context does not carry. It is delivered so the
// assistant answers "unknown" instead of deriving the fact from prose.
type NotDerived struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// Context is the read-only grounds for generative operation support.
type Context struct {
	SchemaVersion   string          `json:"schemaVersion"`
	Effect          string          `json:"effect"`
	ManualRevision  string          `json:"manualRevision"`
	Design          DesignFacts     `json:"design"`
	Manuals         []ManualContext `json:"manuals"`
	NotDerived      []NotDerived    `json:"notDerived"`
	RefusalPolicy   []string        `json:"refusalPolicy"`
	AuthorityLimits []string        `json:"authorityLimits"`

	// Governance retains the existing read facts when context is exported on
	// its own. Version coverage does not establish regulation clause evidence.
	Governance                *GovernanceFacts  `json:"governance,omitempty"`
	GovernanceVersionCoverage semantic.Coverage `json:"governanceVersionCoverage"`
}

// BuildContext resolves every step's citation so an assistant can answer from
// the manuals and the declared meaning together. It grants no execution
// authority and records no acceptance.
func BuildContext(reading Reading, design Design) Context {
	context := Context{
		SchemaVersion:   ContextSchemaVersion,
		Effect:          "read-only",
		ManualRevision:  reading.Revision,
		NotDerived:      contextNotDerived(reading, design),
		RefusalPolicy:   contextRefusalPolicy(),
		AuthorityLimits: contextAuthorityLimits(),
		Design: DesignFacts{
			WorldFingerprint:       design.WorldFingerprint,
			SourceIndexFingerprint: design.SourceIndexFingerprint,
			ModelRevision:          design.ModelRevision,
		},
	}
	context.Governance = design.Governance
	context.GovernanceVersionCoverage = governanceVersionCoverage(reading, design)
	for _, manual := range reading.Manuals {
		manualContext := ManualContext{
			ManualID: manual.ID, Title: manual.Title, Application: manual.Application,
			Status: manual.Status, VerifiedBy: manual.VerifiedBy, VerifiedAt: manual.VerifiedAt,
			Path: manual.Path, Digest: manual.Digest,
		}
		for _, procedure := range manual.Procedures {
			procedureContext := ProcedureContext{Title: procedure.Title}
			for _, step := range procedure.Steps {
				citation := citationFor(design, manual, step)
				if code, detail := governanceStepRefusal(design, step, context.GovernanceVersionCoverage); code != "" {
					citation = Citation{Kind: string(step.Action.Kind), Subject: step.Action.Target,
						Detail: detail, ComparisonCoverage: semantic.CoverageUnestablished}
				}
				procedureContext.Steps = append(procedureContext.Steps, StepContext{
					StepID: step.ID, Action: step.Action.String(), Expect: step.Expect,
					Note: step.Note, Line: step.Line,
					Citation: citation,
				})
			}
			if procedureContext.Steps == nil {
				procedureContext.Steps = []StepContext{}
			}
			manualContext.Procedures = append(manualContext.Procedures, procedureContext)
		}
		if manualContext.Procedures == nil {
			manualContext.Procedures = []ProcedureContext{}
		}
		for _, mention := range manual.ProseMentions {
			declared := proseReferenceDeclared(design, mention)
			detail := ""
			var coverage semantic.Coverage
			if governanceProseRefused(design, mention, context.GovernanceVersionCoverage) {
				declared = false
				detail = governanceVersionMissingDetail
				coverage = semantic.CoverageUnestablished
			} else if !declared {
				detail = "no World source declares this reference"
			}
			manualContext.ProseMentions = append(manualContext.ProseMentions, ProseMentionContext{
				Written: mention.Written, Reference: mention.Reference, Kind: mention.Kind,
				Procedure: mention.Procedure, Line: mention.Line,
				Declared: declared, Detail: detail, ComparisonCoverage: coverage,
			})
		}
		if manualContext.ProseMentions == nil {
			manualContext.ProseMentions = []ProseMentionContext{}
		}
		context.Manuals = append(context.Manuals, manualContext)
	}
	if context.Manuals == nil {
		context.Manuals = []ManualContext{}
	}
	applicationIDs := make([]string, 0, len(design.applications))
	for id := range design.applications {
		applicationIDs = append(applicationIDs, id)
	}
	sort.Strings(applicationIDs)
	context.Design.Applications = applicationIDs
	return context
}

// citationFor resolves one step's subject. A manual/UI/job action has no TEI
// subject at all: the citation says that, so an assistant does not present the
// step as a declared operation.
func citationFor(design Design, manual Manual, step Step) Citation {
	citation := Citation{Kind: string(step.Action.Kind), Subject: step.Action.Target}
	switch step.Action.Kind {
	case ActionOperation:
		kind, target, found := operationShape(design, manual.Application, step.Action.Target)
		if !found {
			citation.Detail = "the application declares no derived operation of this id"
			return citation
		}
		for _, operation := range design.surfaces[manual.Application].Operations {
			if operation.ID == step.Action.Target {
				citation.Preconditions = append([]string{}, operation.Preconditions...)
				break
			}
		}
		citation.Declared = true
		citation.OperationKind = kind
		citation.Target = target
		citation.Outcomes = append([]string{}, design.outcomes[step.Action.Target]...)
		return citation
	case ActionQuery:
		citation.Declared = design.queries[step.Action.Target]
		if !citation.Declared {
			citation.Detail = "no World source declares a query of this id"
			return citation
		}
		if pattern, ok := browsePatternForQuery(design, manual.Application, step.Action.Target); ok {
			citation.Pattern = string(pattern.ID)
			citation.Data = string(pattern.Data)
			citation.Query = string(pattern.Query)
		}
		return citation
	case ActionRule:
		citation.Declared = ruleDeclared(design, step.Action.Target)
		switch {
		case !citation.Declared:
			citation.Detail = "no World source declares a validation of this id"
		case design.governanceRules[step.Action.Target] && !design.validations[step.Action.Target]:
			citation.DeclaredIn = "governance"
		default:
			citation.DeclaredIn = "workspace"
		}
		return citation
	case ActionDecision:
		file, declared := design.governanceDecisions[step.Action.Target]
		citation.Declared = declared
		if !declared {
			if design.Governance == nil {
				citation.Detail = "no governance Workspace was read, so decision tables are unknown rather than absent"
			} else {
				citation.Detail = "the governance Workspace declares no decision table for this operator ID"
			}
			return citation
		}
		citation.DeclaredIn = "governance"
		citation.SourceFile = file
		return citation
	case ActionFail:
		kind, target, found := operationShape(design, manual.Application, step.Action.Target)
		if !found {
			citation.Detail = "the application declares no derived operation of this id"
			return citation
		}
		citation.Declared = true
		citation.OperationKind = kind
		citation.Target = target
		citation.Effects = operationEffects(design, manual.Application, step.Action.Target)
		return citation
	case ActionRecover:
		recordKind, operationID, ok := parseRecoverTarget(step.Action.Target)
		if !ok {
			citation.Detail = "the recover action must be written recover:<record-kind>:<operation-id>"
			return citation
		}
		kind, target, found := operationShape(design, manual.Application, operationID)
		if !found {
			citation.Detail = "the application declares no derived operation of this id"
			return citation
		}
		if !recordKindKnown(recordKind) {
			citation.Detail = "the record kind " + recordKind + " is not one of the operations-timeline sources"
			return citation
		}
		citation.Declared = true
		citation.OperationKind = kind
		citation.Target = target
		citation.Effects = operationEffects(design, manual.Application, operationID)
		citation.RecordKinds = []string{recordKind}
		return citation
	case ActionReportIssue, ActionReportReissue, ActionReportCorrect:
		pattern, code, detail := resolveReportStep(design, manual, step)
		if code != "" {
			citation.Detail = detail
			if code == CheckReportComparisonUnestablished {
				citation.ComparisonCoverage = semantic.CoverageUnestablished
			}
			return citation
		}
		citation.Declared = true
		citation.DeclaredIn = "workspace"
		citation.Pattern = string(pattern.ID)
		citation.MediaTemplate = pattern.PrintTemplate
		return citation
	case ActionApproval, ActionException, ActionControl:
		citation.Detail = "the regulation governance model declares approvals, exceptions and controls as records, not as an executable subject; the manual records practice here"
		return citation
	}
	citation.Detail = "this action kind is not a declared TEI subject; it is operation practice the manual records"
	return citation
}

func contextNotDerived(reading Reading, design Design) []NotDerived {
	withoutOutcomes := map[string]bool{}
	for _, surface := range design.surfaces {
		applicationID := surface.Application
		if applicationID == "" {
			continue
		}
		for _, operation := range surface.Operations {
			if len(design.outcomes[operation.ID]) == 0 {
				withoutOutcomes[applicationID+" "+operation.ID] = true
			}
		}
	}
	keys := make([]string, 0, len(withoutOutcomes))
	for key := range withoutOutcomes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	details := []NotDerived{
		{Code: "operation-transport-not-derived", Detail: "this context does not read HTTP routes, verbs, body formats or secret names; `tei operation-api` states those an operation declares"},
		{Code: "runtime-state-not-observed", Detail: "no runtime state, deployment status or database content is read"},
		{Code: "operator-contacts-not-declared", Detail: "escalation contacts, on-call rosters and shift rules are not part of the Workspace"},
		{Code: "manual-prose-not-interpreted", Detail: "prose outside tei-ops-step tables is not read as a statement; only canonical-shaped inline-code references are resolved"},
	}
	if len(keys) > 0 {
		details = append(details, NotDerived{
			Code:   "operation-outcomes-not-declared",
			Detail: "the following operations declare no confirmed business outcome: " + strings.Join(keys, "; "),
		})
	}
	details = append(details, NotDerived{
		Code:   "timeline-not-read",
		Detail: "no operations-timeline journal was read; the context carries the manual expectation, not observed facts",
	})
	if design.Governance == nil {
		details = append(details, NotDerived{
			Code:   "governance-not-read",
			Detail: "no regulation-governance Workspace was read; approvals, time-boxed exceptions, controls and decision tables are unknown rather than absent",
		})
	} else {
		details = append(details, NotDerived{
			Code:   "governance-execution-not-observed",
			Detail: "approvals, exception grants and control evidence are declared records; this context does not observe whether they were granted, signed, revoked or still valid",
		}, NotDerived{
			Code:   "governance-clause-records-not-read",
			Detail: "no regulation record version or clause binding was read; a declared rule or decision table is not a citation of a regulation clause",
		})
		if governanceVersionCoverage(reading, design) == semantic.CoverageUnestablished {
			details = append(details, NotDerived{Code: "governance-version-unestablished", Detail: governanceVersionMissingDetail})
		}
	}
	if len(reading.Manuals) == 0 {
		details = append(details, NotDerived{Code: "no-manual-read", Detail: "the read observed no manual, so no manual fact is available"})
	}
	return details
}

func contextRefusalPolicy() []string {
	return []string{
		"answer only from citations whose declared field is true, and cite the manual id, the step id and the subject",
		"when a citation is not declared or a notDerived code names the fact, answer that it is unknown; do not infer the missing fact",
		"never state that an operation was performed, that a test passed or that a meaning was accepted",
		"never instruct a caller to run an operation: this context grants no execution authority",
	}
}

func contextAuthorityLimits() []string {
	return []string{
		"ops-manual-context-is-read-only",
		"manual-steps-are-knowledge-assets-not-execution-authority",
		"citation-is-a-declared-subject-not-an-acceptance",
		"the-context-does-not-observe-runtime-state",
		"the-context-does-not-authorize-an-operation",
	}
}
