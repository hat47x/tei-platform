package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"tei/internal/threeelement"
)

type threeElementResponse struct {
	SchemaVersion string                `json:"schemaVersion"`
	OK            bool                  `json:"ok"`
	OKScope       string                `json:"okScope,omitempty"`
	Result        interface{}           `json:"result,omitempty"`
	Error         *cliInspectionFailure `json:"error,omitempty"`
}

func writeThreeElementResponse(out io.Writer, response threeElementResponse, exit int) (int, error) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(response); err != nil {
		return 2, err
	}
	return exit, nil
}

func runThreeElementCommand(args []string, out io.Writer) (int, error) {
	if len(args) == 0 {
		return failThreeElement(resultCodeInvalidArgument, "three-element requires a subcommand: "+strings.Join(threeElementSubcommandNames(), "|"), 2, out)
	}
	sub := args[0]
	if sub == "-h" || sub == "-help" || sub == "--help" {
		// The parent's listing is the subcommand names: it has no flag grammar
		// of its own, and printing one subcommand's flags here would describe
		// the wrong command.
		fmt.Fprintf(out, "usage: tei three-element <%s> [options]\n", strings.Join(threeElementSubcommandNames(), "|"))
		for _, name := range threeElementSubcommandNames() {
			fmt.Fprintf(out, "  %s\n", name)
		}
		return 0, nil
	}
	switch sub {
	case "dev-check":
		// One command that runs the whole development-support cycle.
		return runThreeElementDevCheck(args[1:], out)
	case "check-rows":
		// Generate a candidate set, then judge it against the key obligations.
		return runThreeElementCheckRows(args[1:], out)
	case "persistence":
		// Which table and columns the model declares for its Data elements, and where
		// it declares none. This reads no database.
		return runThreeElementPersistence(args[1:], out)
	case "test-data":
		// Candidate rows from the declared attribute types only.
		return runThreeElementTestData(args[1:], out)
	case "diagnose-progress":
		// Which findings an edit fixed, left and introduced.
		return runThreeElementDiagnoseProgress(args[1:], out)
	case "diagnose":
		// Each finding with the declarations it is about and the field to look at.
		return runThreeElementDiagnose(args[1:], out)
	case "validate":
		return runThreeElementValidate(args[1:], out)
	case "crud":
		return runThreeElementCRUD(args[1:], out)
	case "crud-snapshot":
		return runThreeElementCRUDSnapshot(args[1:], out)
	case "crud-gaps":
		// The cells that exist are already listed by crud; this reports the
		// cells a declared reference implies and no CRUD covers.
		return runThreeElementCRUDGaps(args[1:], out)
	case "crud-cell":
		return runThreeElementCRUDCell(args[1:], out)
	case "cross-reference":
		return runThreeElementCrossReference(args[1:], out)
	case "diff":
		return runThreeElementDiff(args[1:], out)
	case "obligation-regression":
		// #4134: which obligations a model change adds, removes or re-statuses.
		return runThreeElementObligationRegression(args[1:], out)
	case "obligations":
		// #4134 P0-A: the verification obligations one model states.
		return runThreeElementObligations(args[1:], out)
	case "impact":
		// The package's AnalyzeImpact had no caller at all (#6113, §35.3). This
		// subcommand projects the declared edges that name one subject.
		return runThreeElementImpact(args[1:], out)
	case "merge":
		// Three-way merge of two parallel edits against their ancestor.
		return runThreeElementMerge(args[1:], out)
	case "merge-currentness":
		// Whether a saved merge proposal still stands on the versions it names.
		return runThreeElementMergeCurrentness(args[1:], out)
	case "history":
		// Ordered snapshots; one event per identity change between neighbours.
		return runThreeElementHistory(args[1:], out)
	case "claims":
		// Declared edit scopes, checked for overlap before anything is written.
		return runThreeElementClaims(args[1:], out)
	case "review-aggregate":
		// Several reviews of one merge proposal, aggregated without resolving it.
		return runThreeElementReviewAggregate(args[1:], out)
	case "review-resolve":
		// The unanimously reviewed identities of one merge proposal, applied to
		// a candidate model.
		return runThreeElementReviewResolve(args[1:], out)
	case "rea-intake":
		// The legacy intake remains independent and fails closed on -before.
		return runThreeElementReaIntake(args[1:], out)
	case "rea-candidates":
		// Decode the external attempt using the existing typed REA reader.
		return runThreeElementREACandidates(args[1:], out)
	case "rea-compare":
		// Only typed read-only CandidateSet/v0 JSON reaches the comparator.
		return runThreeElementREACompare(args[1:], out)
	default:
		return failThreeElement(resultCodeInvalidArgument, fmt.Sprintf("unknown three-element subcommand %q", sub), 2, out)
	}
}

func failThreeElement(code, message string, exit int, out io.Writer) (int, error) {
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element/v0",
		Error: &cliInspectionFailure{
			Code:    code,
			Message: message,
		},
	}
	return writeThreeElementResponse(out, response, exit)
}

func parseThreeElementModelPath(args []string) (string, error) {
	var modelPath string
	fs := threeElementModelFlagSet("three-element", &modelPath)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", nil
		}
		return "", err
	}
	if strings.TrimSpace(modelPath) == "" {
		return "", fmt.Errorf("three-element requires -model")
	}
	return modelPath, nil
}

func loadThreeElementModel(path string) (threeelement.ThreeElementModel, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return threeelement.ThreeElementModel{}, err
	}
	// The admission rules live in the package, not here: every reader (this
	// CLI and the document draft) must refuse the same documents, or a model
	// one command accepts is silently reinterpreted by another (#6113).
	model, err := threeelement.DecodeModel(raw)
	if err != nil {
		return threeelement.ThreeElementModel{}, err
	}
	model.ModelFingerprint = threeelement.ModelFingerprint(model)
	return model, nil
}

func runThreeElementValidate(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		printHelp(out, threeElementSubcommandFlagSet("validate"), "three-element validate")
		return 0, nil
	}
	path, err := parseThreeElementModelPath(args)
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if path == "" {
		printHelp(out, threeElementSubcommandFlagSet("validate"), "three-element validate")
		return 0, nil
	}
	model, err := loadThreeElementModel(path)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	report := threeelement.ValidateModel(model)
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.validate/v0",
		OK:            report.OK,
		OKScope:       report.OKScope,
		Result:        report,
	}
	return writeThreeElementResponse(out, response, 0)
}

func runThreeElementCRUD(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		printHelp(out, threeElementSubcommandFlagSet("crud"), "three-element crud")
		return 0, nil
	}
	path, err := parseThreeElementModelPath(args)
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if path == "" {
		printHelp(out, threeElementSubcommandFlagSet("crud"), "three-element crud")
		return 0, nil
	}
	model, err := loadThreeElementModel(path)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	rows := threeelement.GenerateCRUDTable(model)
	report := threeelement.ValidateModel(model)
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.crud/v0",
		// This boolean reports completion of the read-only projection.
		// It does not attest CRUD consistency or Owner meaning acceptance.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			SchemaVersion                string                        `json:"schemaVersion"`
			Rows                         []threeelement.CRUDTable      `json:"rows"`
			StructuralOK                 bool                          `json:"structuralOk"`
			CRUDConflictStatus           string                        `json:"crudConflictStatus"`
			ContradictoryCRUDDefinitions []threeelement.CRUDDefinition `json:"contradictoryCrudDefinitions,omitempty"`
		}{
			SchemaVersion:                "tei.three-element.crud/v0",
			Rows:                         rows,
			StructuralOK:                 report.OK,
			CRUDConflictStatus:           report.CRUDConflictStatus,
			ContradictoryCRUDDefinitions: report.ContradictoryCRUDs,
		},
	}
	return writeThreeElementResponse(out, response, 0)
}

func runThreeElementCrossReference(args []string, out io.Writer) (int, error) {
	if requestedHelp(args) {
		printHelp(out, threeElementSubcommandFlagSet("cross-reference"), "three-element cross-reference")
		return 0, nil
	}
	path, err := parseThreeElementModelPath(args)
	if err != nil {
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if path == "" {
		printHelp(out, threeElementSubcommandFlagSet("cross-reference"), "three-element cross-reference")
		return 0, nil
	}
	model, err := loadThreeElementModel(path)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	report := threeelement.ValidateModel(model)
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.cross-reference/v0",
		// This boolean reports completion of the read-only projection.
		// It does not attest that declared and derived CRUD agree, nor that
		// any cross-reference has been accepted as business meaning.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			SchemaVersion      string                                        `json:"schemaVersion"`
			BusinessFunction   []threeelement.BusinessFunctionCrossReference `json:"businessFunction"`
			FunctionData       []threeelement.FunctionDataCrossReference     `json:"functionData"`
			BusinessData       []threeelement.BusinessDataCrossReference     `json:"businessData"`
			DataData           []threeelement.DataDataCrossReference         `json:"dataData"`
			CRUDConflictStatus string                                        `json:"crudConflictStatus"`
		}{
			SchemaVersion:      "tei.three-element.cross-reference/v0",
			BusinessFunction:   threeelement.GenerateBusinessFunctionCrossReference(model),
			FunctionData:       threeelement.GenerateFunctionDataCrossReference(model),
			BusinessData:       threeelement.GenerateBusinessDataCrossReference(model),
			DataData:           threeelement.GenerateDataDataCrossReference(model),
			CRUDConflictStatus: report.CRUDConflictStatus,
		},
	}
	return writeThreeElementResponse(out, response, 0)
}

func runThreeElementDiff(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("three-element diff", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	before := fs.String("before", "", "path to before model JSON")
	after := fs.String("after", "", "path to after model JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element diff")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(*before) == "" || strings.TrimSpace(*after) == "" {
		return failThreeElement(resultCodeInvalidArgument, "three-element diff requires -before and -after", 2, out)
	}
	beforeModel, err := loadThreeElementModel(*before)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	afterModel, err := loadThreeElementModel(*after)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	diff := threeelement.DiffModels(beforeModel, afterModel)
	// ok says the comparison was produced, not that its inputs are sound: an
	// invalid model still compares, and result.inputProblems names it (#6369).
	response := threeElementResponse{
		SchemaVersion: "tei.cli.three-element.diff/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeComparisonProducedOnly,
		Result:        diff,
	}
	return writeThreeElementResponse(out, response, 0)
}
