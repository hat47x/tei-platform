package opsmanual

import (
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/opstimeline"
	"tei/internal/scenariotest"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// ReportSchemaVersion identifies the consistency report.
const ReportSchemaVersion = "tei.operations.ops-manual-consistency/v0"

// Direction names which side of the comparison a check speaks for. The two
// directions are separate lists because they answer different questions: a
// manual-to-design check says the manual names something the design does not
// declare, a design-to-manual check says the design declares something no
// manual step operates.
type Direction string

const (
	// DirectionManualToDesign reads: does every TEI subject the manual names
	// exist in the Workspace, and is every expectation a declared outcome?
	DirectionManualToDesign Direction = "manual-to-design"
	// DirectionDesignToManual reads: does every derived operation of the
	// application appear in at least one manual step?
	DirectionDesignToManual Direction = "design-to-manual"
)

// Check codes. They are stable strings a caller may match; the detail text is
// for humans and may change.
const (
	// CheckUnresolvedOperation: a step names an operation the application's
	// derived surface does not carry.
	CheckUnresolvedOperation = "unresolved-operation"
	// CheckUnresolvedQuery: a step names a query no World source declares.
	CheckUnresolvedQuery = "unresolved-query"
	// CheckUnresolvedRule: a step names a validation no World source declares.
	CheckUnresolvedRule = "unresolved-rule"
	// CheckExpectationNotDeclared: a step expects a business outcome the
	// operation's contract does not declare. It is not read as a failure: the
	// manual and the contract disagree about what the operation answers.
	CheckExpectationNotDeclared = "expectation-not-declared"
	// CheckUnknownApplication: a manual names an application the Workspace does
	// not declare.
	CheckUnknownApplication = "unknown-application"
	// CheckManualWithoutApplication: a manual declares no application, so no
	// operation surface can be compared with it.
	CheckManualWithoutApplication = "manual-without-application"
	// CheckUnresolvedProseReference: the manual prose names a canonical ID in
	// inline code that no World source declares. The prose is not interpreted;
	// only the spelling it names is resolved.
	CheckUnresolvedProseReference = "unresolved-prose-reference"
	// CheckUnresolvedDecision: a step names a decision table that no read
	// Workspace declares. When no governance Workspace was given, the detail
	// says the decision tables were not read rather than that they do not exist.
	CheckUnresolvedDecision = "unresolved-decision"
	// CheckUnknownRecordKind: a recovery step names a record kind that is not
	// one of the operations-timeline sources. The Sources list is the only
	// vocabulary; a second alias would make two spellings look different.
	CheckUnknownRecordKind = "unknown-record-kind"
	// CheckRecoveryWithoutFailure: a recovery step names an operation that no
	// failure step documents. The recovery has no stated trigger; both halves
	// of the pair are required to read the procedure as one.
	CheckRecoveryWithoutFailure = "recovery-without-failure"
	// CheckFailureProcedureGap: an operation with effects has neither a failure
	// step nor a recovery step. It is a candidate point for adding a procedure,
	// not a claim that the operation cannot fail.
	CheckFailureProcedureGap = "failure-procedure-gap"
	// CheckUnresolvedReport: a step names a report pattern no compared
	// Workspace declares.
	CheckUnresolvedReport = "unresolved-report"
	// CheckReportComparisonUnestablished: the manual has no comparable
	// application, so a report reference was not resolved at all.
	CheckReportComparisonUnestablished = "report-comparison-unestablished"
	// CheckReportWithoutTemplate: the step names a declared pattern, but that
	// pattern declares no print template, so the media the step issues is not
	// declared (the manual has a procedure, the design has no media).
	CheckReportWithoutTemplate = "report-without-template"
	// CheckReportIssueProcedureGap: a pattern with a declared print template is
	// issued by no manual step. Reissue and correction procedures are optional;
	// issuance is the gap unit because a report with no issuance procedure has
	// no documented way to be produced at all.
	CheckReportIssueProcedureGap = "report-issue-procedure-gap"
	// CheckGovernanceDecisionGap: a decision table declared by the governance
	// Workspace is named by no manual step. It is a candidate point for adding
	// a procedure, not a defect verdict about the manual.
	CheckGovernanceDecisionGap = "governance-decision-gap"
	// CheckGovernanceComparisonUnestablished: a governance declaration cannot
	// serve as a version-bound citation when either read has no identity.
	CheckGovernanceComparisonUnestablished = "governance-comparison-unestablished"
	// CheckManualGap: an operation of the application appears in no manual step.
	// It is a navigation observation, not a defect verdict: the operation may be
	// operated elsewhere.
	CheckManualGap = "manual-gap"
)

// Candidate kinds. A candidate is a proposal for the Owner to review; none of
// them is a declared requirement.
const (
	// CandidateUndeclaredCondition: a step note states a condition the manual
	// relies on, and no declared rule is named by the same step.
	CandidateUndeclaredCondition = "undeclared-condition"
	// CandidateUndesignedAction: a step performs an action kind TEI does not
	// model (manual, screen, ui, job).
	CandidateUndesignedAction = "undesigned-action"
	// CandidateUndeclaredControlStep: a step performs an approval, an exception
	// or a control — a record the regulation-governance model describes but does
	// not publish as an executable subject. The proposal is to declare the
	// control basis or to record the step as practice outside TEI.
	CandidateUndeclaredControlStep = "undeclared-control-step"
	// CandidateUndeclaredOutcome was considered and folded into the
	// expectation-not-declared check: the contract says nothing, which is not a
	// proposal about a missing design element.
)

// Check is one bidirectional consistency observation.
type Check struct {
	Direction Direction `json:"direction"`
	Code      string    `json:"code"`
	ManualID  string    `json:"manual"`
	Procedure string    `json:"procedure,omitempty"`
	StepID    string    `json:"step,omitempty"`
	Subject   string    `json:"subject"`
	Detail    string    `json:"detail"`
	Line      int       `json:"line,omitempty"`

	// ComparisonCoverage is unestablished when the step was outside the
	// report comparison scope; it is not a runtime or inventory observation.
	ComparisonCoverage semantic.Coverage `json:"comparisonCoverage,omitempty"`
}

// Candidate is one specification-discovery proposal, derived from what a manual
// states but the design does not declare. It is never a requirement.
type Candidate struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	ManualID  string `json:"manual"`
	Procedure string `json:"procedure,omitempty"`
	StepID    string `json:"step,omitempty"`
	Subject   string `json:"subject"`
	Note      string `json:"note,omitempty"`
	Proposal  string `json:"proposal"`
	Line      int    `json:"line,omitempty"`
}

// GeneratedStep is one executable test step proposed from a manual step. It is
// expressed in the existing `tei-scenario-md` vocabulary so the proposal can be
// parsed by the scenario test reader; it was not run.
type GeneratedStep struct {
	ScenarioStepID string `json:"scenarioStepId"`
	Operation      string `json:"operation"`
	Pattern        string `json:"pattern"`
	ExpectKind     string `json:"expectKind"`
	ExpectData     string `json:"expectData"`
	ExpectQuery    string `json:"expectQuery,omitempty"`
	ManualID       string `json:"manual"`
	Procedure      string `json:"procedure"`
	StepID         string `json:"step"`
	SourceAction   string `json:"sourceAction,omitempty"`
	Line           int    `json:"line,omitempty"`
}

// GeneratedScenario groups the steps proposed for one application and states
// whether the rendered `tei-scenario-md` block parses. Parsed means the shape
// is readable; it does not mean the test would pass or that it was run.
type GeneratedScenario struct {
	ScenarioID  string          `json:"scenarioId"`
	Application string          `json:"application"`
	Steps       []GeneratedStep `json:"steps"`
	Markdown    string          `json:"markdown"`
	Parsed      bool            `json:"parsed"`
	ParseError  string          `json:"parseError,omitempty"`
}

// NotGenerated records why one manual step produced no test proposal. Silence
// is refused: every step either yields a proposal or a stated reason.
type NotGenerated struct {
	ManualID  string `json:"manual"`
	Procedure string `json:"procedure,omitempty"`
	StepID    string `json:"step"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
	Line      int    `json:"line,omitempty"`
}

// NotEvaluated is one thing this report did not read. It is stated rather than
// omitted so an empty list of a category is not read as "nothing to report".
type NotEvaluated struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// DesignFacts records which Workspace observations the report was computed
// against. The fingerprints identify the World and the complete Source Index;
// they are not a Shared Acceptance revision.
type DesignFacts struct {
	WorldFingerprint       string   `json:"worldFingerprint"`
	SourceIndexFingerprint string   `json:"sourceIndexFingerprint"`
	ModelRevision          string   `json:"modelRevision"`
	Applications           []string `json:"applications"`
}

// GovernanceDecision is one declared decision table: the operator its rows
// answer for and the Workspace-relative Source that declares it.
type GovernanceDecision struct {
	ID   string `json:"id"`
	File string `json:"file"`
}

// GovernanceFacts records what a second, regulation-governance Workspace
// declared. It is read-only: it names decision tables and validations a manual
// may reference; it does not accept approvals, exceptions or controls.
type GovernanceFacts struct {
	WorldFingerprint       string               `json:"worldFingerprint"`
	SourceIndexFingerprint string               `json:"sourceIndexFingerprint"`
	ModelRevision          string               `json:"modelRevision"`
	Validations            []string             `json:"validations"`
	Decisions              []GovernanceDecision `json:"decisions"`
	Applications           []string             `json:"applications"`
}

// FailureProcedure is one operation with effects and what the manuals state
// about its failure handling. Covered flags are observations about the manuals,
// not claims that the operation failed or that a recovery ran.
type FailureProcedure struct {
	Operation       string   `json:"operation"`
	Application     string   `json:"application"`
	Effects         []string `json:"effects"`
	FailureCovered  bool     `json:"failureCovered"`
	RecoveryCovered bool     `json:"recoveryCovered"`
	RecordKinds     []string `json:"recordKinds,omitempty"`
}

// ReportDeclaration is one declared report media: the pattern, the print template
// it names, and which procedures the manuals in this read cover. The three
// booleans are observations about the manuals, not claims that a procedure ran.
type ReportDeclaration struct {
	Pattern        string `json:"pattern"`
	Application    string `json:"application"`
	Template       string `json:"template"`
	IssueCovered   bool   `json:"issueCovered"`
	ReissueCovered bool   `json:"reissueCovered"`
	CorrectCovered bool   `json:"correctCovered"`
}

// Report is the read-only result of one manual/design comparison.
type Report struct {
	SchemaVersion      string              `json:"schemaVersion"`
	Effect             string              `json:"effect"`
	ManualRevision     string              `json:"manualRevision"`
	Design             DesignFacts         `json:"design"`
	Governance         *GovernanceFacts    `json:"governance,omitempty"`
	Reports            []ReportDeclaration `json:"reports,omitempty"`
	FailureProcedures  []FailureProcedure  `json:"failureProcedures,omitempty"`
	Checks             []Check             `json:"checks"`
	Candidates         []Candidate         `json:"specificationCandidates"`
	GeneratedScenarios []GeneratedScenario `json:"generatedScenarios"`
	NotGenerated       []NotGenerated      `json:"notGenerated"`
	// Diagnostics are the read's refusals, carried next to the comparison so a
	// refused table or row is not read as "the manual never declared it".
	Diagnostics     []Diagnostic   `json:"diagnostics"`
	NotEvaluated    []NotEvaluated `json:"notEvaluated"`
	AuthorityLimits []string       `json:"authorityLimits"`

	// GovernanceVersionCoverage describes only the two read identities, not
	// regulation records, clause bindings or runtime observations.
	GovernanceVersionCoverage semantic.Coverage `json:"governanceVersionCoverage"`
}

// Design is everything the comparison reads from the Workspace, gathered once
// so the checks stay pure functions over read facts.
type Design struct {
	WorldFingerprint       string
	SourceIndexFingerprint string
	ModelRevision          string
	Identity               *workspace.WorkspaceIdentity

	surfaces     map[string]operations.OperationSurface
	validations  map[string]bool
	queries      map[string]bool
	patterns     map[string][]application.Pattern
	outcomes     map[string][]string
	applications map[string]bool

	// Governance is the optional second Workspace read for the governance
	// seam. When it is nil the comparison states that the governance
	// declarations were not read; it does not report them as absent.
	Governance *GovernanceFacts
	// governanceRules and governanceDecisions index what the governance
	// Workspace declared, so rule/decision steps can resolve across both reads.
	governanceRules     map[string]bool
	governanceDecisions map[string]string
}

// DesignFromWorkspace reads the Workspace observations the comparison uses.
func DesignFromWorkspace(root string) (Design, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return Design{}, err
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return Design{}, err
	}
	worldFingerprint, sourceFingerprint, err := operations.WorkspaceProjectionFingerprints(loaded.World, index)
	if err != nil {
		return Design{}, err
	}
	design := newDesign(loaded.World)
	design.WorldFingerprint = worldFingerprint
	design.SourceIndexFingerprint = sourceFingerprint
	design.ModelRevision = sourceindex.ModelRevision(index)
	identity := loaded.Identity()
	design.Identity = &identity
	return design, nil
}

// GovernanceFromWorkspace reads the optional regulation-governance Workspace.
// It indexes the declarations a manual may name: validations (rules) and
// decision tables (by the operator their rows answer for). It records the same
// two fingerprints as the main read; it accepts nothing.
func GovernanceFromWorkspace(root string) (GovernanceFacts, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return GovernanceFacts{}, err
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return GovernanceFacts{}, err
	}
	worldFingerprint, sourceFingerprint, err := operations.WorkspaceProjectionFingerprints(loaded.World, index)
	if err != nil {
		return GovernanceFacts{}, err
	}
	facts := GovernanceFacts{
		WorldFingerprint:       worldFingerprint,
		SourceIndexFingerprint: sourceFingerprint,
		ModelRevision:          sourceindex.ModelRevision(index),
	}
	var validations []string
	for _, namespace := range loaded.World.Semantics {
		for _, validation := range namespace.Validations {
			validations = append(validations, string(validation.ID))
		}
	}
	sort.Strings(validations)
	facts.Validations = validations
	decisions := make([]GovernanceDecision, 0, len(loaded.DecisionTables))
	for _, table := range loaded.DecisionTables {
		decisions = append(decisions, GovernanceDecision{ID: string(table.Operator), File: table.File})
	}
	sort.Slice(decisions, func(i, j int) bool { return decisions[i].ID < decisions[j].ID })
	facts.Decisions = decisions
	applications := make([]string, 0, len(loaded.World.Applications))
	for _, declared := range loaded.World.Applications {
		applications = append(applications, string(declared.ID))
	}
	sort.Strings(applications)
	facts.Applications = applications
	return facts, nil
}

// WithGovernance attaches a governance read to the design. It returns a copy,
// so a Design read once can be compared with and without the governance seam.
func (d Design) WithGovernance(facts GovernanceFacts) Design {
	d.Governance = &facts
	d.governanceRules = map[string]bool{}
	for _, validation := range facts.Validations {
		d.governanceRules[validation] = true
	}
	d.governanceDecisions = map[string]string{}
	for _, decision := range facts.Decisions {
		d.governanceDecisions[decision.ID] = decision.File
	}
	return d
}

// newDesign indexes the World once. It is exported to the package for tests that
// build a World without a Workspace directory.
func newDesign(world ir.World) Design {
	design := Design{
		surfaces:            map[string]operations.OperationSurface{},
		validations:         map[string]bool{},
		queries:             map[string]bool{},
		patterns:            map[string][]application.Pattern{},
		outcomes:            map[string][]string{},
		applications:        map[string]bool{},
		governanceRules:     map[string]bool{},
		governanceDecisions: map[string]string{},
	}
	for _, declared := range world.Applications {
		appID := string(declared.ID)
		design.applications[appID] = true
		design.patterns[appID] = declared.Patterns
		design.surfaces[appID] = operations.DeriveOperationSurface(world, appID)
	}
	for _, surface := range design.surfaces {
		for _, operation := range surface.Operations {
			design.outcomes[operation.ID] = declaredOutcomes(world, surface.Application, operation.ID)
		}
	}
	for _, namespace := range world.Semantics {
		for _, validation := range namespace.Validations {
			design.validations[string(validation.ID)] = true
		}
	}
	for _, query := range world.Queries {
		design.queries[string(query.ID)] = true
	}
	for _, query := range world.RelationQueries {
		design.queries[string(query.ID)] = true
	}
	return design
}

// declaredOutcomes returns the confirmed business outcomes of one operation, or
// nil when the contract declares none (or could not be derived). Nil is not the
// same as "no outcomes allowed", so callers report a missing expectation as
// undeclared rather than as a contradiction.
func declaredOutcomes(world ir.World, applicationID, operationID string) []string {
	api, err := operations.BuildOperationAPI(world, core.CanonicalID(applicationID), core.CanonicalID(operationID))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(api.XTeiOutcomes))
	for _, outcome := range api.XTeiOutcomes {
		out = append(out, string(outcome.Name))
	}
	sort.Strings(out)
	return out
}

// governanceVersionCoverage is about identification of the compared reads,
// not completeness of their contents. Both identities are required.
func governanceVersionCoverage(reading Reading, design Design) semantic.Coverage {
	if len(reading.Manuals) == 0 || reading.Revision == "" || design.Governance == nil ||
		design.Governance.WorldFingerprint == "" || design.Governance.SourceIndexFingerprint == "" ||
		design.Governance.ModelRevision == "" {
		return semantic.CoverageUnestablished
	}
	return semantic.CoverageComplete
}

// governanceStepUsesRead keeps ordinary Workspace rules independent of the
// optional governance read. Decisions use the governance Workspace by contract.
func governanceStepUsesRead(design Design, step Step) bool {
	return step.Action.Kind == ActionDecision ||
		(step.Action.Kind == ActionRule && design.governanceRules[step.Action.Target] && !design.validations[step.Action.Target])
}

const governanceVersionMissingDetail = "the manual revision or governance Workspace identity is missing; the governance comparison is not established"

// governanceStepRefusal is shared by Compare and BuildContext. Keep the
// published not-read decision code without interpreting an unread Workspace
// as an absent declaration.
func governanceStepRefusal(design Design, step Step, coverage semantic.Coverage) (string, string) {
	if coverage != semantic.CoverageUnestablished || !governanceStepUsesRead(design, step) {
		return "", ""
	}
	if design.Governance == nil && step.Action.Kind == ActionDecision {
		return CheckUnresolvedDecision, "a decision table reference was not resolved because no governance Workspace was read; decision tables are unknown rather than absent; pass -governance-workspace to read the decision tables"
	}
	return CheckGovernanceComparisonUnestablished, governanceVersionMissingDetail
}

// governanceProseRefused uses the same subject lookup on the same Design,
// with the optional governance read excluded. A prose reference that already
// resolves in the primary Workspace is not made unavailable by missing
// governance identity. No second subject index is constructed.
func governanceProseRefused(design Design, mention ProseMention, coverage semantic.Coverage) bool {
	if coverage != semantic.CoverageUnestablished || !proseReferenceDeclared(design, mention) {
		return false
	}
	primary := design
	primary.Governance = nil
	primary.governanceRules = nil
	primary.governanceDecisions = nil
	return !proseReferenceDeclared(primary, mention)
}

// Check compares one manual reading with one Workspace reading.
func Compare(reading Reading, design Design) Report {
	report := Report{
		SchemaVersion:  ReportSchemaVersion,
		Effect:         "read-only",
		ManualRevision: reading.Revision,
		Design: DesignFacts{
			WorldFingerprint:       design.WorldFingerprint,
			SourceIndexFingerprint: design.SourceIndexFingerprint,
			ModelRevision:          design.ModelRevision,
		},
		NotEvaluated:    reportNotEvaluated(),
		AuthorityLimits: reportAuthorityLimits(),
	}
	report.GovernanceVersionCoverage = governanceVersionCoverage(reading, design)
	applicationIDs := make([]string, 0, len(design.applications))
	for id := range design.applications {
		applicationIDs = append(applicationIDs, id)
	}
	sort.Strings(applicationIDs)
	report.Design.Applications = applicationIDs

	var generatedByApplication = map[string][]GeneratedStep{}
	covered := map[string]map[string]bool{} // application -> operation id -> true
	failureStates := map[string]*failureState{}

	for _, manual := range reading.Manuals {
		applicationID := manual.Application
		if applicationID == "" {
			report.Checks = append(report.Checks, Check{
				Direction: DirectionManualToDesign,
				Code:      CheckManualWithoutApplication,
				ManualID:  manual.ID,
				Subject:   manual.ID,
				Detail:    "the manual declares no application, so its steps cannot be compared with an operation surface",
			})
		} else if !design.applications[applicationID] {
			report.Checks = append(report.Checks, Check{
				Direction: DirectionManualToDesign,
				Code:      CheckUnknownApplication,
				ManualID:  manual.ID,
				Subject:   applicationID,
				Detail:    "the Workspace declares no application of this id",
			})
			applicationID = ""
		}
		if applicationID != "" {
			if covered[applicationID] == nil {
				covered[applicationID] = map[string]bool{}
			}
			if failureStates[applicationID] == nil {
				failureStates[applicationID] = newFailureState()
			}
		}

		for _, step := range manual.Steps {
			// Rule and decision references are resolved against the two Workspace
			// reads, not against the manual application, so they are checked even
			// when the manual declares no application. Operation and query
			// references need the application surface and are checked only when
			// it was found. Report references also enter checkStep without an
			// application, to state that their comparison is unestablished.
			if code, detail := governanceStepRefusal(design, step, report.GovernanceVersionCoverage); code != "" {
				report.Checks = append(report.Checks, Check{
					Direction: DirectionManualToDesign, Code: code, ManualID: manual.ID,
					Procedure: step.Procedure, StepID: step.ID, Subject: step.Action.Target,
					Detail: detail, Line: step.Line, ComparisonCoverage: semantic.CoverageUnestablished,
				})
			} else if applicationID != "" || step.Action.Kind == ActionRule || step.Action.Kind == ActionDecision || isReportAction(step.Action.Kind) {
				report.Checks = append(report.Checks, checkStep(design, manual, step)...)
			}
			if candidate, ok := candidateForStep(design, manual, step); ok {
				report.Candidates = append(report.Candidates, candidate)
			}
			if applicationID == "" {
				report.NotGenerated = append(report.NotGenerated, NotGenerated{
					ManualID: manual.ID, Procedure: step.Procedure, StepID: step.ID,
					Action: step.Action.String(), Reason: "manual-application-not-comparable", Line: step.Line,
				})
				continue
			}
			if step.Action.Kind == ActionOperation {
				covered[applicationID][step.Action.Target] = true
			}
			failureStates[applicationID].note(step)
			generated, reason := generateStep(design, applicationID, manual, step)
			if reason != "" {
				report.NotGenerated = append(report.NotGenerated, NotGenerated{
					ManualID: manual.ID, Procedure: step.Procedure, StepID: step.ID,
					Action: step.Action.String(), Reason: reason, Line: step.Line,
				})
				continue
			}
			generatedByApplication[applicationID] = append(generatedByApplication[applicationID], generated)
		}
		for _, mention := range manual.ProseMentions {
			if governanceProseRefused(design, mention, report.GovernanceVersionCoverage) {
				report.Checks = append(report.Checks, Check{
					Direction: DirectionManualToDesign, Code: CheckGovernanceComparisonUnestablished, ManualID: manual.ID,
					Procedure: mention.Procedure, Subject: mention.Reference, Detail: governanceVersionMissingDetail,
					Line: mention.Line, ComparisonCoverage: semantic.CoverageUnestablished,
				})
				continue
			}
			report.Checks = append(report.Checks, checkProseMention(design, manual, mention)...)
		}
	}

	// The design-to-manual direction is reported only for the applications the
	// manuals claim to cover: an application with no manual is not a gap of this
	// manual set, and listing every operation of every application would drown
	// the gaps that concern the manuals actually read.
	gapApplications := make([]string, 0, len(covered))
	for applicationID := range covered {
		gapApplications = append(gapApplications, applicationID)
	}
	sort.Strings(gapApplications)
	for _, applicationID := range gapApplications {
		surface := design.surfaces[applicationID]
		for _, operation := range surface.Operations {
			if covered[applicationID][operation.ID] {
				continue
			}
			report.Checks = append(report.Checks, Check{
				Direction: DirectionDesignToManual,
				Code:      CheckManualGap,
				Subject:   operation.ID,
				Detail:    "no manual step of " + applicationID + " names this derived operation (kind " + operation.Kind + ", target " + operation.Target + ")",
			})
		}
	}

	// Failure and recovery correspondence. A recovery step whose operation has
	// no failure step has no stated trigger: both halves of the pair are needed
	// to read the procedure as one. A write operation with neither half is a
	// candidate point for adding a procedure, not a claim that it cannot fail.
	failureApplications := make([]string, 0, len(failureStates))
	for applicationID := range failureStates {
		failureApplications = append(failureApplications, applicationID)
	}
	sort.Strings(failureApplications)
	writeOperationCount := 0
	for _, applicationID := range failureApplications {
		state := failureStates[applicationID]
		recoveryOperations := make([]string, 0, len(state.recovery))
		for operationID := range state.recovery {
			recoveryOperations = append(recoveryOperations, operationID)
		}
		sort.Strings(recoveryOperations)
		for _, operationID := range recoveryOperations {
			if state.failure[operationID] {
				continue
			}
			report.Checks = append(report.Checks, Check{
				Direction: DirectionManualToDesign,
				Code:      CheckRecoveryWithoutFailure,
				Subject:   operationID,
				Detail:    "a recovery step names this operation (" + applicationID + "), but no failure step documents why it can fail",
			})
		}
		surface := design.surfaces[applicationID]
		writeOperations := make([]operations.Operation, 0, len(surface.Operations))
		for _, operation := range surface.Operations {
			if len(operation.Effects) == 0 {
				continue
			}
			writeOperations = append(writeOperations, operation)
		}
		sort.Slice(writeOperations, func(i, j int) bool { return writeOperations[i].ID < writeOperations[j].ID })
		for _, operation := range writeOperations {
			writeOperationCount++
			facts := FailureProcedure{
				Operation:       operation.ID,
				Application:     applicationID,
				Effects:         append([]string{}, operation.Effects...),
				FailureCovered:  state.failure[operation.ID],
				RecoveryCovered: state.recovery[operation.ID],
				RecordKinds:     append([]string{}, state.recordKindsByID[operation.ID]...),
			}
			report.FailureProcedures = append(report.FailureProcedures, facts)
			if facts.FailureCovered || facts.RecoveryCovered {
				continue
			}
			report.Checks = append(report.Checks, Check{
				Direction: DirectionDesignToManual,
				Code:      CheckFailureProcedureGap,
				Subject:   operation.ID,
				Detail:    "the operation has effects (" + strings.Join(operation.Effects, ",") + ") but no manual step documents its failure or recovery",
			})
		}
	}
	if writeOperationCount == 0 {
		report.NotEvaluated = append(report.NotEvaluated, NotEvaluated{
			Code:   "no-effect-operation",
			Detail: "the covered applications derive no operation with effects, so failure procedure gaps were not evaluated",
		})
	}
	scenarioIDs := make([]string, 0, len(generatedByApplication))
	for applicationID := range generatedByApplication {
		scenarioIDs = append(scenarioIDs, applicationID)
	}
	sort.Strings(scenarioIDs)
	for _, applicationID := range scenarioIDs {
		steps := generatedByApplication[applicationID]
		sort.Slice(steps, func(i, j int) bool { return steps[i].ScenarioStepID < steps[j].ScenarioStepID })
		kept, colliding := dropCollidingScenarioStepIDs(steps)
		for _, duplicate := range colliding {
			report.NotGenerated = append(report.NotGenerated, NotGenerated{
				ManualID: duplicate.ManualID, Procedure: duplicate.Procedure, StepID: duplicate.StepID,
				Action: duplicate.SourceAction, Reason: "scenario-step-id-collision", Line: duplicate.Line,
			})
		}
		if len(kept) == 0 {
			continue
		}
		report.GeneratedScenarios = append(report.GeneratedScenarios, renderScenario(applicationID, kept))
	}

	// The governance seam: a decision table the governance Workspace declares
	// but no manual step names is a candidate point for adding a procedure. The
	// direction is design-to-manual and is reported only when the governance
	// Workspace was read; reading nothing is stated as "not read", not as "no
	// declaration". Decision-table references resolve across every application
	// of the compared Workspace — the same workspace-wide contract as rule
	// references — because a regulation applies beyond one application's
	// surface. With no manual read there is no manual side to compare, so the
	// inventory is not run and that is stated.
	if design.Governance != nil {
		if report.GovernanceVersionCoverage == semantic.CoverageComplete {
			referenced := map[string]bool{}
			for _, manual := range reading.Manuals {
				for _, step := range manual.Steps {
					if step.Action.Kind == ActionDecision {
						referenced[step.Action.Target] = true
					}
				}
			}
			for _, decision := range design.Governance.Decisions {
				if referenced[decision.ID] {
					continue
				}
				report.Checks = append(report.Checks, Check{
					Direction: DirectionDesignToManual,
					Code:      CheckGovernanceDecisionGap,
					Subject:   decision.ID,
					Detail:    "the governance Workspace declares this decision table (" + decision.File + "), but no manual step names it with decision:<id>",
				})
			}
		} else {
			report.NotEvaluated = append(report.NotEvaluated, NotEvaluated{
				Code:   "governance-inventory-not-run",
				Detail: "the two read identities are not established, so the decision-table inventory was not run",
			})
		}
		report.Governance = design.Governance
		report.NotEvaluated = append(report.NotEvaluated, NotEvaluated{
			Code:   "governance-clause-records-not-read",
			Detail: "Workspace declarations do not identify the version and clause of an actual regulation record; those records and bindings were not read",
		})
	} else {
		report.NotEvaluated = append(report.NotEvaluated, NotEvaluated{
			Code:   "governance-workspace-not-read",
			Detail: "no -governance-workspace was given, so approval, exception, control and decision references were not resolved against the regulation governance model",
		})
	}

	// Report media seam. A pattern that declares a print template is a media
	// the compared Workspace publishes; the manuals' report steps cover
	// issuance, reissue and correction. Issuance is the gap unit: a report with
	// no issuance procedure has no documented way to be produced at all, while
	// reissue and correction are optional operational coverage. Pattern
	// references resolve across every application of the compared Workspace —
	// the same workspace-wide contract as rule and decision references — while
	// operation references resolve within the manual's own application. The
	// coverage flags follow the same contract as the checks: only a manual
	// whose declared application exists in the Workspace can resolve its report
	// steps, so only those steps set a coverage flag. With no manual read the
	// issue-gap inventory is not run and that is stated.
	reportCoverage := map[string]*ReportDeclaration{}
	for applicationID, patterns := range design.patterns {
		for _, pattern := range patterns {
			if pattern.PrintTemplate == "" {
				continue
			}
			reportCoverage[string(pattern.ID)] = &ReportDeclaration{
				Pattern:     string(pattern.ID),
				Application: applicationID,
				Template:    pattern.PrintTemplate,
			}
		}
	}
	for _, manual := range reading.Manuals {
		for _, step := range manual.Steps {
			if !isReportAction(step.Action.Kind) {
				continue
			}
			_, code, _ := resolveReportStep(design, manual, step)
			if code != "" {
				continue
			}
			declaration, declared := reportCoverage[step.Action.Target]
			if !declared {
				continue
			}
			switch step.Action.Kind {
			case ActionReportIssue:
				declaration.IssueCovered = true
			case ActionReportReissue:
				declaration.ReissueCovered = true
			case ActionReportCorrect:
				declaration.CorrectCovered = true
			}
		}
	}
	if len(reportCoverage) > 0 {
		patterns := make([]string, 0, len(reportCoverage))
		for patternID := range reportCoverage {
			patterns = append(patterns, patternID)
		}
		sort.Strings(patterns)
		for _, patternID := range patterns {
			declaration := reportCoverage[patternID]
			report.Reports = append(report.Reports, *declaration)
			if declaration.IssueCovered || len(reading.Manuals) == 0 {
				continue
			}
			report.Checks = append(report.Checks, Check{
				Direction: DirectionDesignToManual,
				Code:      CheckReportIssueProcedureGap,
				Subject:   patternID,
				Detail:    "the Compared Workspace declares a print-template for this pattern, but no comparable manual step issues it with report-issue:<pattern-id>",
			})
		}
		if len(reading.Manuals) == 0 {
			report.NotEvaluated = append(report.NotEvaluated, NotEvaluated{
				Code:   "report-inventory-not-run",
				Detail: "no manual was read, so the print-template inventory (which manual issues which medium) was not run",
			})
		}
	} else {
		report.NotEvaluated = append(report.NotEvaluated, NotEvaluated{
			Code:   "report-media-not-declared",
			Detail: "the compared Workspace declares no print-template, so report media gaps were not evaluated",
		})
	}

	if len(reading.Manuals) == 0 {
		report.NotEvaluated = append(report.NotEvaluated, NotEvaluated{Code: "no-manual-read", Detail: "the read observed no manual, so the design-to-manual direction has nothing to compare"})
	}
	report.Diagnostics = append([]Diagnostic{}, reading.Diagnostics...)
	if report.Checks == nil {
		report.Checks = []Check{}
	}
	if report.Candidates == nil {
		report.Candidates = []Candidate{}
	}
	if report.GeneratedScenarios == nil {
		report.GeneratedScenarios = []GeneratedScenario{}
	}
	if report.NotGenerated == nil {
		report.NotGenerated = []NotGenerated{}
	}
	if report.Diagnostics == nil {
		report.Diagnostics = []Diagnostic{}
	}
	return report
}

// checkStep reports the manual-to-design observations of one step.
func checkStep(design Design, manual Manual, step Step) []Check {
	if !step.Action.Kind.isTEISubject() {
		return nil
	}
	var checks []Check
	add := func(code, detail string) {
		checks = append(checks, Check{
			Direction: DirectionManualToDesign, Code: code, ManualID: manual.ID,
			Procedure: step.Procedure, StepID: step.ID, Subject: step.Action.Target,
			Detail: detail, Line: step.Line,
		})
	}
	switch step.Action.Kind {
	case ActionOperation:
		surface := design.surfaces[manual.Application]
		found := false
		for _, operation := range surface.Operations {
			if operation.ID == step.Action.Target {
				found = true
				break
			}
		}
		if !found {
			add(CheckUnresolvedOperation, "the application declares no derived operation of this id")
			return checks
		}
		if name, ok := outcomeExpectation(step.Expect); ok {
			declared := false
			for _, outcome := range design.outcomes[step.Action.Target] {
				if outcome == name {
					declared = true
					break
				}
			}
			if !declared {
				add(CheckExpectationNotDeclared, "the operation contract declares no outcome "+name+"; the step and the contract disagree")
			}
		}
	case ActionQuery:
		if !design.queries[step.Action.Target] {
			add(CheckUnresolvedQuery, "no World source declares a query of this id")
		}
	case ActionRule:
		if !ruleDeclared(design, step.Action.Target) {
			add(CheckUnresolvedRule, "no World source declares a validation of this id")
		}
	case ActionFail:
		if _, _, found := operationShape(design, manual.Application, step.Action.Target); !found {
			add(CheckUnresolvedOperation, "the application declares no derived operation of this id, so a failure step cannot name it")
		}
	case ActionRecover:
		recordKind, operationID, ok := parseRecoverTarget(step.Action.Target)
		if !ok {
			add(CheckUnknownRecordKind, "the recover action must be written recover:<record-kind>:<operation-id>")
			return checks
		}
		if !recordKindKnown(recordKind) {
			checks = append(checks, Check{
				Direction: DirectionManualToDesign, Code: CheckUnknownRecordKind, ManualID: manual.ID,
				Procedure: step.Procedure, StepID: step.ID, Subject: recordKind,
				Detail: "the record kind " + recordKind + " is not one of the operations-timeline sources", Line: step.Line,
			})
		}
		if _, _, found := operationShape(design, manual.Application, operationID); !found {
			checks = append(checks, Check{
				Direction: DirectionManualToDesign, Code: CheckUnresolvedOperation, ManualID: manual.ID,
				Procedure: step.Procedure, StepID: step.ID, Subject: operationID,
				Detail: "the application declares no derived operation of this id, so a recovery step cannot name it", Line: step.Line,
			})
		}
	case ActionReportIssue, ActionReportReissue, ActionReportCorrect:
		_, code, detail := resolveReportStep(design, manual, step)
		if code != "" {
			add(code, detail)
			if code == CheckReportComparisonUnestablished {
				checks[len(checks)-1].ComparisonCoverage = semantic.CoverageUnestablished
			}
		}
	case ActionDecision:
		if design.Governance == nil {
			add(CheckUnresolvedDecision, "a decision table reference was not resolved because no governance Workspace was read; pass -governance-workspace to read the decision tables")
			return checks
		}
		if _, declared := design.governanceDecisions[step.Action.Target]; !declared {
			add(CheckUnresolvedDecision, "the governance Workspace declares no decision table for this operator ID")
		}
	}
	return checks
}

// parseRecoverTarget splits a recover action target into the record kind and the
// operation ID. The operation ID may contain dots but not colons, so the first
// colon separates the two halves.
func parseRecoverTarget(target string) (recordKind, operationID string, ok bool) {
	parts := strings.SplitN(target, ":", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	recordKind = strings.TrimSpace(parts[0])
	operationID = strings.TrimSpace(parts[1])
	if recordKind == "" || operationID == "" {
		return "", "", false
	}
	return recordKind, operationID, true
}

// recordKindKnown reports whether a record kind is one the operations timeline
// reads. opstimeline.Sources is the only vocabulary.
func recordKindKnown(kind string) bool {
	for _, source := range opstimeline.Sources {
		if string(source) == kind {
			return true
		}
	}
	return false
}

// failureState collects the failure and recovery statements for one application
// from the steps of the manuals that declare it.
type failureState struct {
	failure         map[string]bool
	recovery        map[string]bool
	recordKindsByID map[string][]string
}

func newFailureState() *failureState {
	return &failureState{
		failure:         map[string]bool{},
		recovery:        map[string]bool{},
		recordKindsByID: map[string][]string{},
	}
}

func (s *failureState) note(step Step) {
	switch step.Action.Kind {
	case ActionFail:
		s.failure[step.Action.Target] = true
	case ActionRecover:
		recordKind, operationID, ok := parseRecoverTarget(step.Action.Target)
		if !ok || !recordKindKnown(recordKind) {
			// An unknown record kind is reported by checkStep; it is not copied
			// into the facts, where it would look like a source the timeline
			// could read.
			return
		}
		s.recovery[operationID] = true
		for _, existing := range s.recordKindsByID[operationID] {
			if existing == recordKind {
				return
			}
		}
		s.recordKindsByID[operationID] = append(s.recordKindsByID[operationID], recordKind)
	}
}

// operationEffects returns the declared effects of one operation, or nil when
// the application does not declare the operation. It is a declared fact, not an
// observed side effect.
func operationEffects(design Design, applicationID, operationID string) []string {
	surface, declared := design.surfaces[applicationID]
	if !declared {
		return nil
	}
	for _, operation := range surface.Operations {
		if operation.ID == operationID {
			return append([]string{}, operation.Effects...)
		}
	}
	return nil
}

func isReportAction(kind ActionKind) bool {
	switch kind {
	case ActionReportIssue, ActionReportReissue, ActionReportCorrect:
		return true
	}
	return false
}

// resolveReportStep is the shared comparison for checks, media coverage and
// AI citations. A missing application is not a negative lookup of a pattern.
// Once the manual is comparable, the existing Workspace-wide lookup applies.
func resolveReportStep(design Design, manual Manual, step Step) (application.Pattern, string, string) {
	if manual.Application == "" {
		return application.Pattern{}, CheckReportComparisonUnestablished, "the manual declares no application, so this report step was not compared"
	}
	if !design.applications[manual.Application] {
		return application.Pattern{}, CheckReportComparisonUnestablished, "the manual declares an unknown application, so this report step was not compared"
	}
	pattern, found := patternByID(design, step.Action.Target)
	if !found {
		return application.Pattern{}, CheckUnresolvedReport, "no application declares a pattern of this id"
	}
	if pattern.PrintTemplate == "" {
		return pattern, CheckReportWithoutTemplate, "the pattern " + string(pattern.ID) + " declares no print-template, so the report media this step issues is not declared"
	}
	return pattern, "", ""
}

// patternByID resolves a pattern ID across every application of the compared
// Workspace. A pattern ID is application-prefixed in the reference data, so one
// scan answers "is this report declared" without inventing a second namespace.
func patternByID(design Design, patternID string) (application.Pattern, bool) {
	for _, patterns := range design.patterns {
		for _, pattern := range patterns {
			if string(pattern.ID) == patternID {
				return pattern, true
			}
		}
	}
	return application.Pattern{}, false
}

// ruleDeclared resolves a validation reference across the main Workspace and
// the optional governance Workspace. The two reads are separate: a rule that
// only the governance Workspace declares is still declared, but it is not a
// rule of the main Workspace and the citation says which read carried it.
func ruleDeclared(design Design, validationID string) bool {
	return design.validations[validationID] || design.governanceRules[validationID]
}

// checkProseMention reports a canonical reference written in prose that no
// World source declares. A resolved reference produces no check: naming something
// is not evidence that the manual operates it, so it never covers a manual gap.
func checkProseMention(design Design, manual Manual, mention ProseMention) []Check {
	if proseReferenceDeclared(design, mention) {
		return nil
	}
	kind := mention.Kind
	if kind == "" {
		kind = "unqualified"
	}
	return []Check{{
		Direction: DirectionManualToDesign,
		Code:      CheckUnresolvedProseReference,
		ManualID:  manual.ID,
		Procedure: mention.Procedure,
		Subject:   mention.Reference,
		Detail:    "the prose names " + mention.Reference + " (" + kind + ") in inline code, but no World source declares it",
		Line:      mention.Line,
	}}
}

// proseReferenceDeclared resolves one prose reference against the declared
// subjects. An unqualified reference may name an operation, a query, a
// validation or a pattern; a prefixed one must resolve in its own kind.
func proseReferenceDeclared(design Design, mention ProseMention) bool {
	reference := mention.Reference
	switch mention.Kind {
	case "operation":
		for _, surface := range design.surfaces {
			for _, operation := range surface.Operations {
				if operation.ID == reference {
					return true
				}
			}
		}
		return false
	case "query":
		return design.queries[reference]
	case "rule":
		return ruleDeclared(design, reference)
	}
	if design.queries[reference] || ruleDeclared(design, reference) {
		return true
	}
	if _, declared := design.governanceDecisions[reference]; declared {
		return true
	}
	for _, surface := range design.surfaces {
		for _, operation := range surface.Operations {
			if operation.ID == reference {
				return true
			}
		}
	}
	for _, patterns := range design.patterns {
		for _, pattern := range patterns {
			if string(pattern.ID) == reference {
				return true
			}
		}
	}
	return false
}

// outcomeExpectation reads an `expect` cell in the `outcome:<name>` form. Other
// expected spellings are not interpreted here; the generator reports them.
func outcomeExpectation(expect string) (string, bool) {
	const prefix = "outcome:"
	if !strings.HasPrefix(expect, prefix) {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimPrefix(expect, prefix))
	if name == "" {
		return "", false
	}
	return name, true
}

// candidateForStep turns what a step states but the design does not declare into
// a specification-discovery proposal. A step that names a declared subject and
// declares no condition yields no candidate: the design already states what the
// step relies on.
func candidateForStep(design Design, manual Manual, step Step) (Candidate, bool) {
	base := manual.ID + "-" + step.ID
	note := strings.TrimSpace(step.Note)
	if note == "-" {
		note = ""
	}
	// A condition candidate is proposed only for a step whose operation the
	// design declares: when the operation is unresolved there is no declared
	// element to attach a condition to, and the unresolved check already
	// reports the disagreement.
	_, _, operationDeclared := operationShape(design, manual.Application, step.Action.Target)
	switch {
	case step.Action.Kind == ActionOperation && operationDeclared && note != "":
		return Candidate{
			ID: "candidate-condition-" + base, Kind: CandidateUndeclaredCondition,
			ManualID: manual.ID, Procedure: step.Procedure, StepID: step.ID,
			Subject: note, Note: note, Line: step.Line,
			Proposal: "the manual step relies on the stated condition; declare it as a validation or effect rule (or annotate the step with a declared rule) before treating it as design",
		}, true
	case step.Action.Kind.isGovernancePractice():
		proposal := "the step performs an approval, an exception or a control; the regulation governance model declares these records but not an executable subject, so decide whether a control basis should be declared or the step recorded as practice outside TEI"
		if design.Governance != nil {
			proposal += "; the governance Workspace was read, so name the decision table or rule the step relies on with decision:<id> or rule:<id>"
		} else {
			proposal += "; no governance Workspace was read, so this proposal cannot say whether the record shape is declared"
		}
		return Candidate{
			ID: "candidate-control-" + base, Kind: CandidateUndeclaredControlStep,
			ManualID: manual.ID, Procedure: step.Procedure, StepID: step.ID,
			Subject: step.Action.String(), Note: note, Line: step.Line,
			Proposal: proposal,
		}, true
	case !step.Action.Kind.isTEISubject():
		return Candidate{
			ID: "candidate-action-" + base, Kind: CandidateUndesignedAction,
			ManualID: manual.ID, Procedure: step.Procedure, StepID: step.ID,
			Subject: step.Action.String(), Note: note, Line: step.Line,
			Proposal: "the manual performs an action kind TEI does not model; decide whether a declared capability, screen or job should exist, or record it as practice outside TEI",
		}, true
	}
	return Candidate{}, false
}

// generateStep proposes one executable scenario step from one manual step, or
// states why none can be proposed. The proposal is expressed in the existing
// scenario vocabulary, so the caller can feed it to the scenario reader.
func generateStep(design Design, applicationID string, manual Manual, step Step) (GeneratedStep, string) {
	switch step.Action.Kind {
	case ActionOperation:
		_, ok := expectationCode(step.Expect)
		if !ok {
			return GeneratedStep{}, "expectation-is-not-a-pattern-observation"
		}
		kind, target, found := operationShape(design, applicationID, step.Action.Target)
		if !found {
			return GeneratedStep{}, "unresolved-operation"
		}
		scenarioStepID := manual.ID + "-" + step.ID
		switch kind {
		case "read":
			pattern, ok := recordPattern(design, applicationID, target)
			if !ok {
				return GeneratedStep{}, "no-record-pattern"
			}
			return GeneratedStep{
				ScenarioStepID: scenarioStepID, Operation: "resolve-pattern",
				Pattern: pattern, ExpectKind: "record", ExpectData: target,
				ManualID: manual.ID, Procedure: step.Procedure, StepID: step.ID, SourceAction: step.Action.String(), Line: step.Line,
			}, ""
		case "list":
			pattern, ok := browsePatternForData(design, applicationID, target)
			if !ok || pattern.Query == "" {
				return GeneratedStep{}, "no-browse-pattern"
			}
			return GeneratedStep{
				ScenarioStepID: scenarioStepID, Operation: "resolve-pattern",
				Pattern: string(pattern.ID), ExpectKind: "browse", ExpectData: target,
				ExpectQuery: string(pattern.Query),
				ManualID:    manual.ID, Procedure: step.Procedure, StepID: step.ID, Line: step.Line,
			}, ""
		}
		return GeneratedStep{}, "operation-kind-not-pattern-capable"
	case ActionQuery:
		if expect := strings.TrimSpace(step.Expect); expect != "" && expect != "-" {
			return GeneratedStep{}, "expectation-is-not-a-pattern-observation"
		}
		pattern, ok := browsePatternForQuery(design, applicationID, step.Action.Target)
		if !ok {
			return GeneratedStep{}, "no-browse-pattern-for-query"
		}
		if pattern.Data == "" {
			return GeneratedStep{}, "browse-pattern-declares-no-data"
		}
		return GeneratedStep{
			ScenarioStepID: manual.ID + "-" + step.ID, Operation: "resolve-pattern",
			Pattern: string(pattern.ID), ExpectKind: "browse", ExpectData: string(pattern.Data),
			ExpectQuery: step.Action.Target,
			ManualID:    manual.ID, Procedure: step.Procedure, StepID: step.ID, Line: step.Line,
		}, ""
	}
	return GeneratedStep{}, "action-kind-not-pattern-capable"
}

// expectationCode reads the expectation forms the scenario vocabulary can carry.
func expectationCode(expect string) (string, bool) {
	trimmed := strings.TrimSpace(expect)
	if trimmed == "" || trimmed == "-" || trimmed == "ok" {
		return "ok", true
	}
	return "", false
}

func operationShape(design Design, applicationID, operationID string) (kind, target string, ok bool) {
	surface, declared := design.surfaces[applicationID]
	if !declared {
		return "", "", false
	}
	for _, operation := range surface.Operations {
		if operation.ID == operationID {
			return operation.Kind, operation.Target, true
		}
	}
	return "", "", false
}

func recordPattern(design Design, applicationID, data string) (string, bool) {
	for _, pattern := range design.patterns[applicationID] {
		if string(pattern.Kind) == "record" && string(pattern.Data) == data {
			return string(pattern.ID), true
		}
	}
	return "", false
}

func browsePatternForData(design Design, applicationID, data string) (application.Pattern, bool) {
	for _, pattern := range design.patterns[applicationID] {
		if string(pattern.Kind) == "browse" && string(pattern.Data) == data {
			return pattern, true
		}
	}
	return application.Pattern{}, false
}

func browsePatternForQuery(design Design, applicationID, query string) (application.Pattern, bool) {
	for _, pattern := range design.patterns[applicationID] {
		if string(pattern.Kind) == "browse" && string(pattern.Query) == query {
			return pattern, true
		}
	}
	return application.Pattern{}, false
}

// renderScenario writes the proposed steps in the existing `tei-scenario-md`
// form and records whether the scenario reader accepts the rendition. A
// rendition the reader refuses is a defect of the generator, reported instead of
// emitted.
func renderScenario(applicationID string, steps []GeneratedStep) GeneratedScenario {
	scenario := GeneratedScenario{
		ScenarioID:  "ops-manual-" + applicationID,
		Application: applicationID,
		Steps:       steps,
		Markdown:    renderScenarioMarkdown("ops-manual-"+applicationID, applicationID, steps),
	}
	if _, err := scenariotest.ParseMarkdownScenarioTables(scenario.Markdown, scenario.ScenarioID); err != nil {
		scenario.ParseError = err.Error()
		return scenario
	}
	scenario.Parsed = true
	return scenario
}

// renderScenarioMarkdown writes one `tei-scenario-md` block. Only the
// resolve-pattern form is emitted, because the generator only proposes steps
// whose expectation is a resolved pattern.
func renderScenarioMarkdown(scenarioID, applicationID string, steps []GeneratedStep) string {
	var builder strings.Builder
	builder.WriteString("---\napplication: " + applicationID + "\n---\n\n")
	builder.WriteString("```" + "tei-scenario-md\n")
	// The scenario reader ignores comment lines, so provenance travels with the
	// rendition without changing what the reader accepts.
	for _, step := range steps {
		builder.WriteString("# sourced from " + step.ManualID + "/" + step.StepID + " (procedure: " + step.Procedure + ")\n")
	}
	builder.WriteString("| step id | operation | pattern | expect | fixture | expected result |\n")
	builder.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, step := range steps {
		expect := step.ExpectKind + ":" + step.ExpectData
		if step.ExpectQuery != "" {
			expect += ",query:" + step.ExpectQuery
		}
		builder.WriteString("| " + step.ScenarioStepID + " | resolve-pattern | " + step.Pattern + " | " + expect + " | - | - |\n")
	}
	builder.WriteString("```\n")
	return builder.String()
}

// dropCollidingScenarioStepIDs removes the steps whose scenario step id is
// produced by more than one source step. The concatenation `manual-step` is
// unambiguous only while the ids do not split the same way in two places; a
// collision is stated per step instead of being hidden by a later overwrite.
func dropCollidingScenarioStepIDs(steps []GeneratedStep) (kept, colliding []GeneratedStep) {
	counts := map[string]int{}
	for _, step := range steps {
		counts[step.ScenarioStepID]++
	}
	for _, step := range steps {
		if counts[step.ScenarioStepID] > 1 {
			colliding = append(colliding, step)
			continue
		}
		kept = append(kept, step)
	}
	return kept, colliding
}

func reportNotEvaluated() []NotEvaluated {
	return []NotEvaluated{
		{Code: "runtime-not-observed", Detail: "no runtime state is read; the report compares a manual with declared meaning"},
		{Code: "prose-not-interpreted", Detail: "prose is not interpreted as a statement; only canonical-shaped inline-code references in prose are resolved"},
		{Code: "meaning-not-accepted", Detail: "no Owner meaning acceptance is recorded or implied"},
		{Code: "tests-not-run", Detail: "generated scenarios were parsed, not executed"},
	}
}

func reportAuthorityLimits() []string {
	return []string{
		"ops-manual-consistency-is-read-only",
		"a-manual-step-is-not-an-acceptance-or-execution-authority",
		"a-manual-gap-is-a-navigation-observation-not-a-defect-verdict",
		"a-specification-candidate-is-a-proposal-not-a-declared-requirement",
		"a-generated-test-is-a-proposal-and-was-not-run",
		"workspace-meaning-remains-the-owner-authority",
	}
}

// readingNotGenerated states why diagnostics of the read produced no proposal.
func readingNotGenerated(reading Reading) []NotGenerated {
	var out []NotGenerated
	for _, diagnostic := range reading.Diagnostics {
		out = append(out, NotGenerated{
			ManualID: diagnostic.Path,
			StepID:   "",
			Action:   "",
			Reason:   "read-diagnostic:" + diagnostic.Code,
			Line:     diagnostic.Line,
		})
	}
	return out
}

// String renders one check for a human report.
func (c Check) String() string {
	return string(c.Direction) + " " + c.Code + " " + c.Subject
}
