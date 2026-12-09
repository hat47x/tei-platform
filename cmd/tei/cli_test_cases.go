package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"tei/internal/businessprocedure"
	"tei/internal/modelcases"
	"tei/internal/workspace"
)

// testCasesResponse is the answer envelope of the case generator. It uses the
// same ok/okScope/error shape as the other JSON commands so a caller reads one
// envelope form.
type testCasesResponse struct {
	SchemaVersion string                       `json:"schemaVersion"`
	OK            bool                         `json:"ok"`
	OKScope       string                       `json:"okScope,omitempty"`
	Workspace     *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
	// Verification repeats the counts at the envelope level: a caller that
	// reads only ok/okScope must not read "the command ran" as "the derived
	// answers were verified". The result carries the per-check detail.
	Verification *testCasesVerification `json:"verification,omitempty"`
	// Examples is the authored-example baseline's envelope-level summary. It is
	// separate from Verification: an authored example's disagreement with the
	// evaluator is a warning and does not change the exit code, which reports
	// the generated cases' verification only.
	Examples *testCasesExamples `json:"examples,omitempty"`
	// FixedCandidates is the comparison of the generated candidates with a
	// hand-written fixed finite fixture (the #4134 P0-B shape). It is separate
	// from Verification: the fixture's expectations are written by a person and
	// the comparison says whether the candidates still answer them.
	FixedCandidates *testCasesFixedCandidates `json:"fixedCandidates,omitempty"`
	Result          *modelcases.Report        `json:"result,omitempty"`
	Error           *cliInspectionFailure     `json:"error,omitempty"`
}

// testCasesExamples is the envelope-level summary of the authored-example
// baseline.
type testCasesExamples struct {
	Files        int `json:"files"`
	Tables       int `json:"tables"`
	Expectations int `json:"expectations"`
	Agrees       int `json:"agrees"`
	Mismatches   int `json:"mismatches"`
	NotChecked   int `json:"notChecked"`
}

// testCasesVerification is the envelope-level summary of the comparison
// between the derived expectations and the evaluator's answers.
type testCasesVerification struct {
	Agrees       int `json:"agrees"`
	Disagrees    int `json:"disagrees"`
	NotDerived   int `json:"notDerived"`
	NotEvaluated int `json:"notEvaluated"`
	// Evaluated is agrees+disagrees: the checks the evaluator actually
	// answered.
	Evaluated int `json:"evaluated"`
}

// testCasesFixedCandidates is the envelope-level summary of the fixed
// candidate fixture comparison.
type testCasesFixedCandidates struct {
	SchemaVersion       string                              `json:"schemaVersion"`
	CasesExpected       int                                 `json:"casesExpected"`
	SingleCasesFound    int                                 `json:"singleCasesFound"`
	RelationCasesFound  int                                 `json:"relationCasesFound"`
	ExpectationsChecked int                                 `json:"expectationsChecked"`
	CellChecks          int                                 `json:"cellChecks"`
	ViolationsChecked   int                                 `json:"violationsChecked"`
	Agrees              int                                 `json:"agrees"`
	Mismatches          []modelcases.FixedCandidateMismatch `json:"mismatches"`
}

func writeTestCasesJSON(out io.Writer, response testCasesResponse, exit int) (int, error) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(response); err != nil {
		return 2, err
	}
	return exit, nil
}

func failTestCases(out io.Writer, code, message string, exit int) (int, error) {
	return writeTestCasesJSON(out, testCasesResponse{
		SchemaVersion: "tei.cli.model-test-cases/v0",
		Error:         &cliInspectionFailure{Code: code, Message: message},
	}, exit)
}

// runTestCasesCommand derives candidate test cases from a declared Workspace.
//
// The command writes no file and reads no database: it loads the Workspace from
// disk and answers with the candidate cases, the evaluator's answers compared
// with them, and the declarations that stopped a case from being derived.
// Candidate cases are not accepted business data and passing the comparison is
// not a verdict on the model; the answer says both.
//
// With -procedure, it also reads one read-only business procedure projection and
// names the procedure steps that use each derived rule's cases. The step linkage
// is navigation; nothing here executes a step.
func runTestCasesCommand(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("test-cases", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspacePath := fs.String("workspace", "", "TEI workspace directory (required)")
	procedurePath := fs.String("procedure", "", "path to a one-level business procedure reference JSON (optional)")
	fixedCandidatesPath := fs.String("fixed-candidates", "", "path to a hand-written fixed candidate fixture (optional)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printTestCasesHelp(out)
			return 0, nil
		}
		return failTestCases(out, "INVALID_ARGUMENT", err.Error(), 2)
	}
	if requestedHelp(args) {
		printTestCasesHelp(out)
		return 0, nil
	}
	// This command parses its own FlagSet, so the shared pass that refuses a
	// repeated single-value flag does not run for it.
	if err := validateRepeatableArguments("test-cases", args); err != nil {
		return failTestCases(out, "INVALID_ARGUMENT", err.Error(), 2)
	}
	if fs.NArg() != 0 {
		// A positional argument would stop the flag parse, and a flag written
		// after it would be silently ignored. Refuse it instead of running
		// with less input than the caller wrote.
		return failTestCases(out, "INVALID_ARGUMENT",
			fmt.Sprintf("test-cases does not accept positional arguments (got %q)", fs.Arg(0)), 2)
	}
	if strings.TrimSpace(*workspacePath) == "" {
		return failTestCases(out, "INVALID_ARGUMENT",
			"test-cases requires -workspace: the declared Workspace names the Data elements and rules the cases are derived from", 2)
	}
	loaded, err := workspace.Load(*workspacePath)
	if err != nil {
		return failTestCases(out, "WORKSPACE_LOAD_FAILED", err.Error(), 2)
	}

	var procedures []modelcases.ProcedureContext
	if strings.TrimSpace(*procedurePath) != "" {
		// The same document admission the `tei business-procedure` entry
		// applies: a foreign schema and a foreign artifact role are named as
		// the refusals they are, not folded into one load error.
		fixture, err := readBusinessProcedureFixture(*procedurePath)
		if err != nil {
			if errors.Is(err, businessprocedure.ErrUnsupportedFixtureSchema) {
				return failTestCases(out, "PROCEDURE_SCHEMA_UNSUPPORTED", err.Error(), 2)
			}
			return failTestCases(out, "PROCEDURE_LOAD_FAILED", err.Error(), 2)
		}
		if fixture.SchemaVersion != businessprocedure.FixtureSchemaVersion {
			return failTestCases(out, "PROCEDURE_SCHEMA_UNSUPPORTED",
				fmt.Sprintf("procedure schemaVersion %q is not %q",
					fixture.SchemaVersion, businessprocedure.FixtureSchemaVersion), 2)
		}
		if fixture.ArtifactRole != businessprocedure.FixtureArtifactRole {
			return failTestCases(out, "PROCEDURE_ARTIFACT_ROLE_UNSUPPORTED",
				fmt.Sprintf("procedure artifactRole %q is not %q",
					fixture.ArtifactRole, businessprocedure.FixtureArtifactRole), 2)
		}
		declared, err := businessprocedure.DeclaredFromWorkspace(*workspacePath, loaded)
		if err != nil {
			return failTestCases(out, resultCodeSourceIndexFailed, err.Error(), 2)
		}
		projection := businessprocedure.Project(
			fixture,
			businessprocedure.Fingerprint(fixture),
			businessprocedure.NewResolver(declared),
		)
		procedures = append(procedures, procedureContextFromProjection(projection))
	}

	report, err := modelcases.GenerateWithProcedures(loaded, procedures)
	if err != nil {
		return failTestCases(out, "GENERATION_FAILED", err.Error(), 1)
	}
	identity := loaded.Identity()
	report.ModelID = identity.Name
	verification := &testCasesVerification{
		Agrees:       report.Verification.Agrees,
		Disagrees:    report.Verification.Disagrees,
		NotDerived:   report.Verification.NotDerived,
		NotEvaluated: report.Verification.NotEvaluated,
		Evaluated:    report.Verification.Evaluated,
	}
	// An optional hand-written fixed finite fixture is compared with the
	// generated candidates. The fixture's expectations are written beside the
	// rows, so this comparison is the P0-B shape rather than another reading of
	// the generator. A mismatch or a fixture that proves nothing is an error
	// finding and leaves the command at 1: the candidate comparison did not
	// finish whole.
	var fixedCandidates *testCasesFixedCandidates
	if strings.TrimSpace(*fixedCandidatesPath) != "" {
		fixture, err := modelcases.LoadFixedCandidateFixture(*fixedCandidatesPath)
		if err != nil {
			return failTestCases(out, "FIXED_CANDIDATE_FIXTURE_INVALID", err.Error(), 2)
		}
		comparison, comparisonFindings := modelcases.CompareFixedCandidates(report, fixture)
		report.Findings = append(report.Findings, comparisonFindings...)
		fixedCandidates = &testCasesFixedCandidates{
			SchemaVersion:       comparison.SchemaVersion,
			CasesExpected:       comparison.CasesExpected,
			SingleCasesFound:    comparison.SingleCasesFound,
			RelationCasesFound:  comparison.RelationCasesFound,
			ExpectationsChecked: comparison.ExpectationsChecked,
			CellChecks:          comparison.CellChecks,
			ViolationsChecked:   comparison.ViolationsChecked,
			Agrees:              comparison.Agrees,
			Mismatches:          comparison.Mismatches,
		}
	}

	// The candidate set was produced. That is what okScope says. The exit code
	// additionally reports whether the comparison it carries finished whole:
	// a disagreement (an error finding) or a derived answer nobody could ask
	// leaves the command at 1, so a caller that only reads the exit code does
	// not read silence as agreement.
	exit := 0
	if report.Verification.Disagrees > 0 || report.Verification.NotEvaluated > 0 {
		exit = 1
	}
	if fixedCandidates != nil {
		for _, finding := range report.Findings {
			if finding.Code == modelcases.FindingFixedCandidateMismatch ||
				finding.Code == modelcases.FindingFixedCandidateFixtureEmpty {
				exit = 1
			}
		}
	}
	return writeTestCasesJSON(out, testCasesResponse{
		SchemaVersion:   "tei.cli.model-test-cases/v0",
		OK:              true,
		OKScope:         modelcases.OKScopeCandidatesProducedOnly,
		Workspace:       workspaceIdentityPointer(loaded),
		Verification:    verification,
		Examples:        testCasesExampleSummary(report.Examples),
		FixedCandidates: fixedCandidates,
		Result:          &report,
	}, exit)
}

// procedureContextFromProjection maps the read-only procedure projection onto
// the part the case generator uses: the step identities, their realization, and
// the validation identities a step names. The procedure's meaning is not
// restated; statuses travel so the answer can state that a candidate meaning was
// not treated as accepted.
func procedureContextFromProjection(projection businessprocedure.Projection) modelcases.ProcedureContext {
	out := modelcases.ProcedureContext{
		ProcedureID:   projection.ProcedureID,
		Name:          projection.Name,
		Application:   projection.Application,
		TriggerStatus: string(projection.Trigger.State),
		ActorStatus:   string(projection.Actor.BusinessActorState),
		Steps:         []modelcases.ProcedureStepContext{},
	}
	for _, step := range projection.Steps {
		stepContext := modelcases.ProcedureStepContext{
			ID:          step.ID,
			Action:      step.Action,
			Realization: string(step.Realization),
		}
		// A step naming a rule connects the business procedure to the rule. Only
		// a resolved validation reference is carried: an unresolved one names no
		// target the World declares, and the projection already reports it.
		if step.Function != nil && step.Function.Kind == businessprocedure.ReferenceValidation {
			stepContext.RuleIDs = append(stepContext.RuleIDs, step.Function.ID)
		}
		out.Steps = append(out.Steps, stepContext)
	}
	for _, branch := range projection.Branches {
		out.Branches = append(out.Branches, modelcases.ProcedureBranchContext{
			ID:      branch.ID,
			Label:   branch.Label,
			OnStep:  branch.OnStep,
			Outcome: string(branch.Outcome),
		})
	}
	return out
}

// printTestCasesHelp describes this command's own grammar. The command is not
// part of the discovery catalogue (`tei commands`), which lists the read-only
// model commands; its help says so rather than pointing at a page that omits it.
func printTestCasesHelp(out io.Writer) {
	fmt.Fprintf(out, "usage: tei test-cases -workspace <dir> [-procedure <json>] [-fixed-candidates <json>]\n")
	fmt.Fprintf(out, "  -workspace path\n    \tTEI workspace directory whose declarations are read (required)\n")
	fmt.Fprintf(out, "  -procedure path\n    \tone-level business procedure reference JSON whose steps name rules (optional)\n")
	fmt.Fprintf(out, "  -fixed-candidates path\n    \thand-written finite fixture of candidates and their answers (optional)\n")
	fmt.Fprintf(out, "\n`test-cases` is a developer-support command and is not in `tei commands`.\n")
	fmt.Fprintf(out, "It derives candidate test cases (normal, boundary, abnormal, undecided) from the\n")
	fmt.Fprintf(out, "Workspace's Data elements and rules, asks the running evaluator about each derived\n")
	fmt.Fprintf(out, "answer, and names the declarations it could not turn into a case. With -procedure\n")
	fmt.Fprintf(out, "it names the procedure steps that use each derived rule's cases; that linkage is\n")
	fmt.Fprintf(out, "navigation, not execution. It writes no file and reads no database. The cases are\n")
	fmt.Fprintf(out, "candidates; they are not accepted business data, and agreeing with the evaluator\n")
	fmt.Fprintf(out, "does not mean the model is right. The Workspace's authored example tables are\n")
	fmt.Fprintf(out, "compared with the evaluator separately in result.examples; their disagreement is\n")
	fmt.Fprintf(out, "a warning and does not change the exit code, which reports the generated cases'\n")
	fmt.Fprintf(out, "verification only. -fixed-candidates compares the generated candidates with a\n")
	fmt.Fprintf(out, "hand-written finite fixture (the #4134 P0-B shape): a mismatch or an empty\n")
	fmt.Fprintf(out, "fixture is an error and leaves the command at exit 1. Rules that read every\n")
	fmt.Fprintf(out, "row of a relation are answered as row-set cases in result.relationDatasets;\n")
	fmt.Fprintf(out, "relation-unique, no-overlap and the shipped every-*/some-* operators are covered,\n")
	fmt.Fprintf(out, "while inputs read from other attributes and types no generator fills remain\n")
	fmt.Fprintf(out, "notCovered.\n")
}

// testCasesExampleSummary renders the authored-example baseline for the
// envelope. The caller's exit code reports the generated cases' verification
// only; the example counts are carried here so a caller that reads only the
// envelope still sees them.
func testCasesExampleSummary(baseline *modelcases.ExampleBaseline) *testCasesExamples {
	if baseline == nil {
		return nil
	}
	return &testCasesExamples{
		Files:        baseline.Files,
		Tables:       baseline.Tables,
		Expectations: baseline.Expectations,
		Agrees:       baseline.Agrees,
		Mismatches:   baseline.Mismatches,
		NotChecked:   baseline.NotChecked,
	}
}
