// Package modelcases derives candidate test cases from a declared Workspace.
//
// It reads what the model states about its Data elements — the attribute types,
// the declared requirements, and the rules — and produces, for each Data
// element, rows meant to exercise a rule in one of four classes: normal (every
// derived rule holds), boundary (a value sits on a declared limit), abnormal
// (one derived rule is made not to hold), and undecided (a rule reads a value
// the record does not hold).
//
// What the cases are: candidates. They are not accepted business data, they are
// not a fixture the Owner agreed to, and passing the check is not a verdict on
// the model. The one thing the run establishes is narrower and stated in the
// answer: for every case whose answer was derived from a declaration, the
// running evaluator answered the same thing the declaration implies. A
// disagreement is a finding, because either the derivation or the
// declaration/evaluator pair is wrong and a person has to decide which.
//
// What they are not: a proof that the rule is right, that the values are
// realistic for the business, or that a database holds the same rows. The
// Workspace is read from disk and no database or provider is touched.
package modelcases

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// SchemaVersion names the answer shape.
const SchemaVersion = "tei.model-test-cases/v0"

// OKScope words are values so a consumer can branch without reading prose.
const (
	// OKScopeCandidatesProducedOnly: the cases were produced. Nothing was
	// accepted, executed, or accepted as the business meaning.
	OKScopeCandidatesProducedOnly = "candidates-produced-only"
)

// Case classes. They are a closed vocabulary: a consumer of the answer
// branches on the class to tell a satisfied case from a counterexample.
const (
	CaseNormal    = "normal"
	CaseBoundary  = "boundary"
	CaseAbnormal  = "abnormal"
	CaseUndecided = "undecided"
)

// Expected answers. They use the same words the evaluator publishes.
const (
	ExpectSatisfied    = "satisfied"
	ExpectNotSatisfied = "not-satisfied"
	ExpectUndecided    = "undecided"
	// ExpectNotDerived is used when the declaration does not settle what the
	// rule should answer for the case. The case is still emitted, but its check
	// is neither an agreement nor a disagreement.
	ExpectNotDerived = "not-derived"
)

// Finding codes. They are values, not prose.
const (
	FindingRuleNotDerived           = "RULE_NOT_DERIVED"
	FindingAttributeNotGenerated    = "ATTRIBUTE_NOT_GENERATED"
	FindingValueRangeNotDeclared    = "VALUE_RANGE_NOT_DECLARED"
	FindingRequiredWithoutRule      = "REQUIRED_WITHOUT_RULE"
	FindingMaxLengthWithoutRule     = "MAX_LENGTH_WITHOUT_RULE"
	FindingRuleBoundsFromAttributes = "RULE_BOUNDS_FROM_ATTRIBUTES"
	FindingRuleRowScoped            = "RULE_ROW_SCOPED"
	FindingOperatorUnselected       = "OPERATOR_IMPLEMENTATION_UNSELECTED"
	FindingDomainConflict           = "DECLARED_CONSTRAINTS_CONFLICT"
	FindingVerificationDisagrees    = "VERIFICATION_DISAGREES"
	// FindingRuleExampleMismatch: an authored example expects one answer and
	// the evaluator answers another. Which of the two is wrong is a person's
	// decision; it is not this generator's verdict.
	FindingRuleExampleMismatch = "RULE_EXAMPLE_MISMATCH"
	// FindingRuleExampleNotChecked: an authored example could not be asked (an
	// unselected implementation, a contract mismatch, or a reading error).
	FindingRuleExampleNotChecked        = "RULE_EXAMPLE_NOT_CHECKED"
	FindingProcedureStepRuleWithoutCase = "PROCEDURE_STEP_RULE_WITHOUT_CASE"
	FindingProcedureBranchNotLinked     = "PROCEDURE_BRANCH_NOT_LINKED_TO_RULE"
	FindingProcedureMeaningNotAccepted  = "PROCEDURE_MEANING_NOT_ACCEPTED"
	// FindingVerificationNotAsked: a derived answer was stated, but the
	// evaluator could not be asked it (an unresolved implementation, a
	// contract mismatch, or a reading error). The check proved nothing and is
	// counted as not evaluated, never as an agreement.
	FindingVerificationNotAsked = "VERIFICATION_NOT_ASKED"
)

// Severity words.
const (
	SeverityInfo    = "info"
	SeverityWarning = "warning"
	SeverityError   = "error"
)

// Not-covered values. They name, as values, what this answer does not judge.
const (
	NotCoveredRealDatabase = "real-database-rows"
	NotCoveredOwnerMeaning = "owner-meaning-acceptance"
	// NotCoveredRowOperatorResidual names the operator rules over a relation
	// this generator still cannot state: an input whose bound or comparison
	// value is read from another attribute, and a subject type no generator
	// fills. The shipped row operators are derived for constant inputs.
	NotCoveredRowOperatorResidual = "operator-rules-over-a-relation-with-uncaptured-inputs"
	NotCoveredAttributeRanges     = "ranges-stated-by-other-attributes"
	NotCoveredBusinessProcedure   = "business-procedure-execution"
	NotCoveredDataRealism         = "business-realism-of-the-values"
	NotCoveredFormatRules         = "format-and-max-length-rules"
	// NotCoveredVerificationNotAsked: a derived answer the evaluator was not
	// asked (or could not answer). Its check proved nothing.
	NotCoveredVerificationNotAsked = "derived-answers-the-evaluator-was-not-asked"
)

// NotCoveredValues returns the closed list of what this answer does not judge.
func NotCoveredValues() []string {
	return []string{
		NotCoveredRealDatabase, NotCoveredOwnerMeaning, NotCoveredRowOperatorResidual,
		NotCoveredAttributeRanges, NotCoveredBusinessProcedure,
		NotCoveredDataRealism, NotCoveredFormatRules, NotCoveredVerificationNotAsked,
	}
}

// authorityLimits travels with the answer. A reader of the cases must not read
// them as accepted data or as a verdict on the model.
func authorityLimits() []string {
	return []string{
		"the-cases-are-candidates-not-accepted-business-data",
		"passing-the-verification-does-not-mean-the-model-is-right",
		"the-expected-answers-are-derived-from-the-declaration-not-from-owner-review",
		"an-authored-example-is-a-hand-written-baseline-not-owner-acceptance",
		"no-database-or-provider-was-read",
	}
}

// Cell is one value of one record.
type Cell struct {
	State string `json:"state"` // present | null | not-generated
	Value string `json:"value,omitempty"`
}

// Check is one rule asked about one case.
type Check struct {
	CaseID   string `json:"caseId"`
	RuleID   string `json:"ruleId"`
	Expected string `json:"expected"`
	Got      string `json:"got,omitempty"`
	Agrees   bool   `json:"agrees"`
	// Detail says why the check did not run, or what the evaluator said when it
	// disagreed. It is empty for a plain agreement.
	Detail string `json:"detail,omitempty"`
}

// Case is one candidate record and the answers derived for it.
type Case struct {
	CaseID       string        `json:"caseId"`
	Class        string        `json:"class"`
	DataID       string        `json:"dataId"`
	Subject      string        `json:"subject,omitempty"`
	Cells        []Cell        `json:"cells"`
	Expectations []Expectation `json:"expectations"`
	Note         string        `json:"note,omitempty"`
	// ProcedureSteps names the read-only business procedure steps that use the
	// rule this case exercises. It is navigation, not execution: a step naming
	// a rule says which declared work the rule belongs to, never that the step
	// ran or that the procedure's meaning was accepted.
	ProcedureSteps []string `json:"procedureSteps,omitempty"`
}

// Expectation is one rule's derived answer for one case.
type Expectation struct {
	RuleID   string `json:"ruleId"`
	Expected string `json:"expected"`
	// Basis names the declaration the answer was derived from.
	Basis string `json:"basis,omitempty"`
}

// Dataset is the cases of one Data element.
type Dataset struct {
	DataID                 string `json:"dataId"`
	Symbol                 string `json:"symbol,omitempty"`
	Cases                  []Case `json:"cases"`
	Attributes             int    `json:"attributes"`
	AttributesGenerated    int    `json:"attributesGenerated"`
	AttributesNotGenerated int    `json:"attributesNotGenerated"`
	Rules                  int    `json:"rules"`
	RulesDerived           int    `json:"rulesDerived"`
	RulesNotDerived        int    `json:"rulesNotDerived"`
}

// Coverage counts what the generation managed to derive.
type Coverage struct {
	DataElements           int `json:"dataElements"`
	Attributes             int `json:"attributes"`
	AttributesGenerated    int `json:"attributesGenerated"`
	AttributesNotGenerated int `json:"attributesNotGenerated"`
	Rules                  int `json:"rules"`
	RulesDerived           int `json:"rulesDerived"`
	RulesNotDerived        int `json:"rulesNotDerived"`
	Cases                  int `json:"cases"`
	ChecksAgree            int `json:"checksAgree"`
	ChecksDisagree         int `json:"checksDisagree"`
	ChecksNotDerived       int `json:"checksNotDerived"`
	ChecksNotEvaluated     int `json:"checksNotEvaluated"`
	// Relation fields count the relation-scoped rules and their row-set cases.
	// They are separate from the per-Data single-record counts above.
	RelationRules           int `json:"relationRules"`
	RelationRulesDerived    int `json:"relationRulesDerived"`
	RelationRulesNotDerived int `json:"relationRulesNotDerived"`
	RelationCases           int `json:"relationCases"`
	// Example fields count the authored example baseline, which is checked
	// against the evaluator, not against the generated cases. Examples counts
	// example tables and ExampleFiles the documents that hold them.
	ExampleFiles        int `json:"exampleFiles"`
	Examples            int `json:"examples"`
	ExampleExpectations int `json:"exampleExpectations"`
	ExampleAgrees       int `json:"exampleAgrees"`
	ExampleMismatches   int `json:"exampleMismatches"`
	ExampleNotChecked   int `json:"exampleNotChecked"`
}

// Verification is the evaluator's answer compared with the derivation.
type Verification struct {
	Checks       []Check `json:"checks"`
	Agrees       int     `json:"agrees"`
	Disagrees    int     `json:"disagrees"`
	NotDerived   int     `json:"notDerived"`
	NotEvaluated int     `json:"notEvaluated"`
	Evaluated    int     `json:"evaluated"`
}

// Finding is one thing the run found that a person has to decide about.
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Subject  string `json:"subject,omitempty"`
	Message  string `json:"message"`
}

// Report is the whole answer of one run.
type Report struct {
	SchemaVersion string    `json:"schemaVersion"`
	ModelID       string    `json:"modelId,omitempty"`
	Datasets      []Dataset `json:"datasets"`
	// RelationDatasets holds the cases of rules that read every row of a
	// relation: one record cannot state their answer, so they get their own
	// shape (a row set plus the read coverage).
	RelationDatasets []RelationDataset  `json:"relationDatasets,omitempty"`
	Procedures       []ProcedureSummary `json:"procedures,omitempty"`
	// Examples is the authored example baseline compared with the evaluator.
	// It is separate from the generated cases' verification: an authored
	// example is a hand-written expectation, and its disagreement with the
	// evaluator is not this generator's error count.
	Examples        *ExampleBaseline `json:"examples,omitempty"`
	Verification    Verification     `json:"verification"`
	Coverage        Coverage         `json:"coverage"`
	Findings        []Finding        `json:"findings"`
	NotCovered      []string         `json:"notCovered"`
	AuthorityLimits []string         `json:"authorityLimits"`
}

// workspaceFacts is the projection of one Load the generation reads.
type workspaceFacts struct {
	types map[core.CanonicalID]semantic.Type
	// relationByID holds every relation a Data element declares. A relation
	// belongs to its declaring Data element; the target is the Data whose rows
	// a relation-scoped rule reads.
	relationByID             map[core.CanonicalID]semantic.Relation
	rules                    []semantic.Validation
	ruleByID                 map[core.CanonicalID]semantic.Validation
	operators                []semantic.Operator
	dataByAttr               map[core.CanonicalID]semantic.Data
	dataByID                 map[core.CanonicalID]semantic.Data
	attributesByData         map[core.CanonicalID][]core.CanonicalID
	implementations          []validationeval.OperatorImplementation
	implementationByOperator map[core.CanonicalID]string
	// exampleBaseline is the comparison of the Workspace's authored examples
	// with the evaluator. It is nil when the Workspace authors none.
	exampleBaseline *ExampleBaseline
}

// Generate derives the cases of one loaded Workspace.
func Generate(loaded workspace.Result) (Report, error) {
	return GenerateWithProcedures(loaded, nil)
}

// GenerateWithProcedures derives the cases of one loaded Workspace and links
// each derived rule's cases to the read-only business procedure steps that name
// that rule.
//
// The procedures are a projection the caller already read (see
// ProcedureContext). A step naming a rule is navigation between two declared
// things, not a run: this function executes no step and accepts no procedure
// meaning.
func GenerateWithProcedures(loaded workspace.Result, procedures []ProcedureContext) (Report, error) {
	facts, initialFindings, err := collectFacts(loaded)
	if err != nil {
		return Report{}, err
	}

	report := Report{
		SchemaVersion:   SchemaVersion,
		Datasets:        []Dataset{},
		Examples:        facts.exampleBaseline,
		Verification:    Verification{Checks: []Check{}},
		Findings:        append([]Finding{}, initialFindings...),
		NotCovered:      NotCoveredValues(),
		AuthorityLimits: authorityLimits(),
	}

	ids := make([]string, 0, len(facts.dataByID))
	for id := range facts.dataByID {
		ids = append(ids, string(id))
	}
	sort.Strings(ids)

	operators := validationeval.Operators{
		Declared:        facts.operators,
		Implementations: facts.implementations,
	}

	var relationPlans []*relationRulePlan
	for _, rawID := range ids {
		data := facts.dataByID[core.CanonicalID(rawID)]
		dataset, rowPlans, dataFindings, err := generateDataset(facts, data, operators)
		if err != nil {
			return Report{}, fmt.Errorf("data %s: %w", data.ID, err)
		}
		report.Findings = append(report.Findings, dataFindings...)
		report.Datasets = append(report.Datasets, dataset)
		relationPlans = append(relationPlans, rowPlans...)
	}

	// Render the relation-scoped cases. A plan the generator could not derive
	// already carries its own finding; it contributes no dataset.
	var relationDatasets []RelationDataset
	report.Coverage.RelationRules = len(relationPlans)
	for _, plan := range relationPlans {
		if !plan.derived {
			report.Coverage.RelationRulesNotDerived++
			continue
		}
		report.Coverage.RelationRulesDerived++
		dataset := relationDataset(plan)
		report.Coverage.RelationCases += len(dataset.Cases)
		relationDatasets = append(relationDatasets, dataset)
	}
	sortRelationDatasets(relationDatasets)
	report.RelationDatasets = relationDatasets

	// Link the derived cases to the read-only business procedure steps that
	// name their rules. A step naming a rule is navigation, not a run.
	if len(procedures) > 0 {
		summaries, procedureFindings := linkProcedures(procedures, report.Datasets, facts)
		report.Procedures = summaries
		report.Findings = append(report.Findings, procedureFindings...)
	}

	// Verify: every case's derived expectation is asked of the evaluator.
	verification, verifyFindings := verifyReport(facts, report.Datasets, report.RelationDatasets, operators)
	report.Verification = verification
	report.Findings = append(report.Findings, verifyFindings...)

	// Coverage is counted from what was emitted.
	report.Coverage.DataElements = len(report.Datasets)
	for _, dataset := range report.Datasets {
		report.Coverage.Attributes += dataset.Attributes
		report.Coverage.AttributesGenerated += dataset.AttributesGenerated
		report.Coverage.AttributesNotGenerated += dataset.AttributesNotGenerated
		report.Coverage.Rules += dataset.Rules
		report.Coverage.RulesDerived += dataset.RulesDerived
		report.Coverage.RulesNotDerived += dataset.RulesNotDerived
		report.Coverage.Cases += len(dataset.Cases)
	}
	report.Coverage.ChecksAgree = report.Verification.Agrees
	report.Coverage.ChecksDisagree = report.Verification.Disagrees
	report.Coverage.ChecksNotDerived = report.Verification.NotDerived
	report.Coverage.ChecksNotEvaluated = report.Verification.NotEvaluated
	if baseline := report.Examples; baseline != nil {
		report.Coverage.ExampleFiles = baseline.Files
		report.Coverage.Examples = baseline.Tables
		report.Coverage.ExampleExpectations = baseline.Expectations
		report.Coverage.ExampleAgrees = baseline.Agrees
		report.Coverage.ExampleMismatches = baseline.Mismatches
		report.Coverage.ExampleNotChecked = baseline.NotChecked
	}
	return report, nil
}

// verifyReport asks every case's stated expectation of the evaluator and
// compares the two answers.
func verifyReport(facts workspaceFacts, datasets []Dataset, relationDatasets []RelationDataset, operators validationeval.Operators) (Verification, []Finding) {
	verification := Verification{Checks: []Check{}}
	var findings []Finding
	for _, dataset := range datasets {
		for _, c := range dataset.Cases {
			source := caseSource{caseID: c.CaseID, cells: verifyCase(facts, c)}
			for _, expectation := range c.Expectations {
				check := verifyExpectation(facts, source, expectation, operators)
				recordCheck(&verification, &findings, c.CaseID, expectation, check)
			}
		}
	}
	for _, dataset := range relationDatasets {
		checks, relationFindings := verifyRelationDataset(facts, dataset, operators)
		for index, check := range checks {
			relationCase := dataset.Cases[index]
			expectation := Expectation{RuleID: dataset.Subject, Expected: ExpectNotDerived}
			if len(relationCase.Expectations) == 1 {
				expectation = relationCase.Expectations[0]
			}
			recordCheck(&verification, &findings, relationCase.CaseID, expectation, check)
		}
		findings = append(findings, relationFindings...)
	}
	verification.Evaluated = verification.Agrees + verification.Disagrees
	return verification, findings
}

// recordCheck counts one check and turns a disagreement or a check nobody
// answered into a finding.
func recordCheck(verification *Verification, findings *[]Finding, caseID string, expectation Expectation, check Check) {
	verification.Checks = append(verification.Checks, check)
	switch {
	case expectation.Expected == ExpectNotDerived:
		verification.NotDerived++
	case check.Got == "":
		// The evaluator did not answer a derived expectation. That is not an
		// agreement and not a disagreement: nothing was established.
		verification.NotEvaluated++
		*findings = append(*findings, Finding{
			Code:     FindingVerificationNotAsked,
			Severity: SeverityWarning,
			Subject:  expectation.RuleID,
			Message: fmt.Sprintf("case %s stated %s for rule %s, but the evaluator did not answer: %s",
				caseID, expectation.Expected, expectation.RuleID, check.Detail),
		})
	case check.Agrees:
		verification.Agrees++
	default:
		verification.Disagrees++
		*findings = append(*findings, Finding{
			Code:     FindingVerificationDisagrees,
			Severity: SeverityError,
			Subject:  expectation.RuleID,
			Message: fmt.Sprintf("case %s expects %s but the evaluator answered %s%s",
				caseID, expectation.Expected, check.Got, detailSuffix(check.Detail)),
		})
	}
}

// VerifyExisting re-verifies the cases of a report against the loaded model,
// using the expectations the report states. It exists so a caller that wrote,
// edited, or received a candidate set can ask the evaluator about it without
// generating a new set, and so a test can prove the verifier reports a wrong
// expectation as a disagreement.
//
// It also re-runs the authored-example comparison because the same facts are
// read; the returned findings therefore include RULE_EXAMPLE_MISMATCH and
// RULE_EXAMPLE_NOT_CHECKED beside the generated cases' verification findings.
func VerifyExisting(loaded workspace.Result, report Report) (Verification, []Finding, error) {
	facts, initialFindings, err := collectFacts(loaded)
	if err != nil {
		return Verification{}, nil, err
	}
	operators := validationeval.Operators{
		Declared:        facts.operators,
		Implementations: facts.implementations,
	}
	verification, findings := verifyReport(facts, report.Datasets, report.RelationDatasets, operators)
	return verification, append(append([]Finding{}, initialFindings...), findings...), nil
}

// detailSuffix renders a check's detail for a finding message.
func detailSuffix(detail string) string {
	if detail == "" {
		return ""
	}
	return " (" + detail + ")"
}

// collectFacts reads the loaded Workspace into the projection this generator
// uses. It reports declarations that cannot reach a case.
func collectFacts(loaded workspace.Result) (workspaceFacts, []Finding, error) {
	out := workspaceFacts{
		types:                    map[core.CanonicalID]semantic.Type{},
		relationByID:             map[core.CanonicalID]semantic.Relation{},
		ruleByID:                 map[core.CanonicalID]semantic.Validation{},
		dataByAttr:               map[core.CanonicalID]semantic.Data{},
		dataByID:                 map[core.CanonicalID]semantic.Data{},
		attributesByData:         map[core.CanonicalID][]core.CanonicalID{},
		implementationByOperator: map[core.CanonicalID]string{},
	}
	var findings []Finding

	for _, namespace := range loaded.World.Semantics {
		for _, typ := range namespace.Types {
			out.types[typ.ID] = typ
		}
		for _, declared := range namespace.Data {
			out.dataByID[declared.ID] = declared
			for _, relation := range declared.Relations {
				if relation.ID == "" {
					continue
				}
				out.relationByID[relation.ID] = relation
			}
			attributes := make([]core.CanonicalID, 0, len(declared.Attributes))
			for _, attribute := range declared.Attributes {
				if attribute.ID == "" {
					continue
				}
				out.dataByAttr[attribute.ID] = declared
				attributes = append(attributes, attribute.ID)
			}
			sort.Slice(attributes, func(i, j int) bool { return attributes[i] < attributes[j] })
			out.attributesByData[declared.ID] = attributes
		}
		out.rules = append(out.rules, namespace.Validations...)
		out.operators = append(out.operators, namespace.Operators...)
	}
	for _, rule := range out.rules {
		out.ruleByID[rule.ID] = rule
	}

	if len(out.dataByID) == 0 {
		return out, findings, fmt.Errorf("the loaded Workspace declares no Data element; there is nothing to generate")
	}

	// Resolve the operator implementations the Workspace selected. A selection
	// this tei cannot honour is a finding, not a fatal error: rules that do not
	// need an operator can still be derived.
	selections := make([]validationeval.ImplementationSelection, 0, len(loaded.OperatorImplementations))
	for _, selection := range loaded.OperatorImplementations {
		selections = append(selections, validationeval.ImplementationSelection{
			Operator:       core.CanonicalID(selection.Operator),
			Implementation: selection.Implementation,
		})
		out.implementationByOperator[core.CanonicalID(selection.Operator)] = selection.Implementation
	}
	available := validationeval.BuiltinImplementations()
	implementations, err := validationeval.ResolveImplementations(selections, available, nil)
	if err != nil {
		findings = append(findings, Finding{
			Code:     FindingOperatorUnselected,
			Severity: SeverityWarning,
			Message:  fmt.Sprintf("the Workspace's operator implementation selection cannot be resolved: %v", err),
		})
	} else {
		out.implementations = implementations
	}
	// The authored example tables are a hand-written baseline. The evaluator is
	// asked about them here, once, and the answers are reported separately from
	// the generated cases' verification.
	baseline, exampleFindings, err := compareAuthoredExamples(loaded, available)
	if err != nil {
		return out, findings, err
	}
	out.exampleBaseline = baseline
	findings = append(findings, exampleFindings...)
	return out, findings, nil
}

// shortName returns the last segment of a canonical identity, which is what a
// reader recognises in a case id.
func shortName(id core.CanonicalID) string {
	text := string(id)
	if index := strings.LastIndex(text, "."); index >= 0 {
		return text[index+1:]
	}
	return text
}

// The CLI builds its own failure envelope; this package answers only the
// produced report, so it carries no second envelope shape that could drift.
