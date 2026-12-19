package main

import (
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// Each `tei three-element` subcommand parses its own FlagSet. These builders are
// the single definition of those grammars: the subcommand parses through them,
// its `-h` listing is printed from them, and the discovery table is checked
// against them (cli_three_element_discovery_test.go). Keeping the listing next
// to the parsing is what the help dispatch already promised for rea-intake
// (#2332); before this file, every other subcommand's `-h` printed a hand-written
// `-model` line even when the command required four flags (#6113).

// threeElementCRUDCellArgs is the grammar of `tei three-element crud-cell`.
type threeElementCRUDCellArgs struct {
	model               string
	expectedFingerprint string
	functionID          string
	dataID              string
}

// threeElementDiffArgs is the grammar of `tei three-element diff`.
type threeElementDiffArgs struct {
	before string
	after  string
}

// threeElementMergeArgs is the grammar of `tei three-element merge`.
type threeElementMergeArgs struct {
	base                    string
	ours                    string
	theirs                  string
	expectedBaseFingerprint string
	inputs                  string
	gate                    bool
}

// threeElementMergeCurrentnessArgs is the grammar of
// `tei three-element merge-currentness`.
type threeElementMergeCurrentnessArgs struct {
	proposal string
	base     string
	ours     string
	theirs   string
}

// threeElementReviewResolveArgs is the grammar of
// `tei three-element review-resolve`.
type threeElementReviewResolveArgs struct {
	merge   string
	ours    string
	theirs  string
	reviews repeatedStrings
}

// threeElementREACandidatesArgs is the grammar of `tei three-element rea-candidates`.
type threeElementREACandidatesArgs struct {
	evidence   string
	output     string
	relationID string
}

// threeElementREACompareArgs is the grammar of `tei three-element rea-compare`.
type threeElementREACompareArgs struct {
	before string
	after  string
}

// threeElementImpactArgs is the grammar of `tei three-element impact`.
type threeElementImpactArgs struct {
	model       string
	subjectID   string
	subjectKind string
}

// threeElementModelFlagSet is the grammar of the subcommands whose only input is
// one model file.
func threeElementModelFlagSet(command string, modelPath *string) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(modelPath, "model", "", "path to three-element model JSON")
	return fs
}

// threeElementCRUDCellFlagSet binds the four inputs a cell inspection needs.
func threeElementCRUDCellFlagSet(command string, a *threeElementCRUDCellArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.model, "model", "", "path to three-element model JSON")
	fs.StringVar(&a.expectedFingerprint, "expected-fingerprint", "", "fingerprint from the previous CRUD snapshot")
	fs.StringVar(&a.functionID, "function", "", "exact Function ID")
	fs.StringVar(&a.dataID, "data", "", "exact Data ID")
	return fs
}

// threeElementDiffFlagSet binds the two models a diff compares.
func threeElementDiffFlagSet(command string, a *threeElementDiffArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.before, "before", "", "path to before model JSON")
	fs.StringVar(&a.after, "after", "", "path to after model JSON")
	return fs
}

// threeElementMergeFlagSet binds the three models a merge reads. A caller
// names the three files, or names a directory with -inputs and lets the
// resolver find base.json / ours.json / theirs.json.
func threeElementMergeFlagSet(command string, a *threeElementMergeArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.base, "base", "", "path to the common ancestor model JSON")
	fs.StringVar(&a.ours, "ours", "", "path to our model JSON")
	fs.StringVar(&a.theirs, "theirs", "", "path to their model JSON")
	fs.StringVar(&a.expectedBaseFingerprint, "expected-base-fingerprint", "",
		"fingerprint of the base version the caller read; a moved base is refused")
	fs.StringVar(&a.inputs, "inputs", "",
		"directory holding base.json / ours.json / theirs.json; resolves the three sides instead of -base/-ours/-theirs")
	fs.BoolVar(&a.gate, "gate", false, "exit 3 for structural errors in a conflict-free merged model")
	return fs
}

// threeElementMergeCurrentnessFlagSet binds the saved proposal and the three
// models as they are now.
func threeElementMergeCurrentnessFlagSet(command string, a *threeElementMergeCurrentnessArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.proposal, "proposal", "", "path to the saved merge proposal JSON (response envelope or bare result)")
	fs.StringVar(&a.base, "base", "", "path to the current common ancestor model JSON")
	fs.StringVar(&a.ours, "ours", "", "path to the current our model JSON")
	fs.StringVar(&a.theirs, "theirs", "", "path to the current their model JSON")
	return fs
}

// threeElementReviewResolveFlagSet binds the saved merge, the two sides and the
// reviews of the conflicts.
func threeElementReviewResolveFlagSet(command string, a *threeElementReviewResolveArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.merge, "merge", "", "path to the saved merge proposal JSON (response envelope or bare result)")
	fs.StringVar(&a.ours, "ours", "", "path to our model JSON")
	fs.StringVar(&a.theirs, "theirs", "", "path to their model JSON")
	fs.Var(&a.reviews, "review", "path to one reviewer's review JSON; repeat for each reviewer")
	return fs
}

// threeElementREACandidatesFlagSet binds the saved-evidence reader.
func threeElementREACandidatesFlagSet(command string, a *threeElementREACandidatesArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.evidence, "evidence", "", "saved external REA JSON analysis document")
	fs.StringVar(&a.output, "output", "", "new path for typed CandidateSet/v0 JSON (never overwrites)")
	fs.StringVar(&a.relationID, "relation-id", "", "producer edge occurrence ID for one read-only relation question (does not infer a Function)")
	return fs
}

// threeElementREACompareFlagSet binds the two typed candidate sets a comparison
// reads.
func threeElementREACompareFlagSet(command string, a *threeElementREACompareArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.before, "before", "", "previous typed REA CandidateSet/v0 JSON")
	fs.StringVar(&a.after, "after", "", "current typed REA CandidateSet/v0 JSON")
	return fs
}

// threeElementImpactFlagSet binds the model and the subject one impact question
// is about.
func threeElementImpactFlagSet(command string, a *threeElementImpactArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.model, "model", "", "path to three-element model JSON")
	fs.StringVar(&a.subjectID, "subject-id", "", "exact ID of the element that would change")
	fs.StringVar(&a.subjectKind, "subject-kind", "", "one of "+strings.Join(threeelement.ImpactSubjectKinds(), "|"))
	return fs
}

// threeElementTestDataArgs is the grammar of `tei three-element test-data`.
type threeElementTestDataArgs struct {
	model string
	rows  string
}

// threeElementTestDataFlagSet binds the model and the row count.
func threeElementTestDataFlagSet(command string, a *threeElementTestDataArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.model, "model", "", "path to three-element model JSON")
	fs.StringVar(&a.rows, "rows", "3", "how many candidate rows per Data element")
	return fs
}

// threeElementCheckRowsArgs is the grammar of `tei three-element check-rows`. It
// carries one flag test-data does not: `-rows-file`, the way to check data the
// developer wrote rather than data this package generated.
type threeElementCheckRowsArgs struct {
	model    string
	rows     string
	rowsFile string
	rowsDSN  string
	dbLimit  string
	persist  string
}

// threeElementCheckRowsFlagSet binds the model, the row count and the row set path.
func threeElementCheckRowsFlagSet(command string, a *threeElementCheckRowsArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.model, "model", "", "path to three-element model JSON")
	fs.StringVar(&a.rows, "rows", "3", "how many candidate rows per Data element to generate and check")
	fs.StringVar(&a.rowsFile, "rows-file", "", "path to a row set JSON to check instead of generating one")
	fs.StringVar(&a.rowsDSN, "rows-dsn", "",
		"read rows from this PostgreSQL DSN using the mapping the model declares")
	fs.StringVar(&a.dbLimit, "db-limit", "100",
		"most rows read per mapped element from the database (0 = no limit)")
	fs.StringVar(&a.persist, "persist", "",
		"path to a TEI .tei file holding a persist declaration to take the mapping from")
	return fs
}

// threeElementDevCheckArgs is the grammar of `tei three-element dev-check`. It adds
// one flag the plain projections do not have: -gate, which turns the command into
// something CI can fail on.
type threeElementDevCheckArgs struct {
	model    string
	rows     string
	rowsFile string
	rowsDSN  string
	dbLimit  string
	persist  string
	gates    bool
}

// threeElementDevCheckFlagSet binds the model, the row count, the row set path and the
// gate switch. It must accept exactly what the command parses, because the discovery
// table's advertised flags are compared against this FlagSet.
func threeElementDevCheckFlagSet(command string, a *threeElementDevCheckArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.model, "model", "", "path to three-element model JSON")
	fs.StringVar(&a.rows, "rows", "3", "how many candidate rows per Data element to generate and check")
	fs.StringVar(&a.rowsFile, "rows-file", "", "path to a row set JSON to check instead of generating one")
	fs.StringVar(&a.rowsDSN, "rows-dsn", "",
		"read rows from this PostgreSQL DSN using the mapping the model declares")
	fs.StringVar(&a.dbLimit, "db-limit", "100",
		"most rows read per mapped element from the database (0 = no limit)")
	fs.StringVar(&a.persist, "persist", "",
		"path to a TEI .tei file holding a persist declaration to take the mapping from")
	fs.BoolVar(&a.gates, "gate", false, "exit non-zero when the model is merge-blocking")
	return fs
}

// threeElementRegressionArgs is the grammar of
// `tei three-element obligation-regression`.
type threeElementRegressionArgs struct {
	before string
	after  string
	gates  bool
}

// threeElementRegressionFlagSet binds the two models and the gate switch.
func threeElementRegressionFlagSet(command string, a *threeElementRegressionArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.before, "before", "", "path to the before model JSON")
	fs.StringVar(&a.after, "after", "", "path to the after model JSON")
	fs.BoolVar(&a.gates, "gate", false, "exit non-zero when the change removed a verification obligation")
	return fs
}

// threeElementPersistenceArgs is the grammar of `tei three-element persistence`.
type threeElementPersistenceArgs struct {
	model   string
	persist string
}

// threeElementPersistenceFlagSet binds the model and the optional TEI declaration.
func threeElementPersistenceFlagSet(command string, a *threeElementPersistenceArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.model, "model", "", "path to three-element model JSON")
	fs.StringVar(&a.persist, "persist", "",
		"path to a TEI .tei file holding a persist declaration to copy the mapping from")
	return fs
}

// threeElementSubcommandFlagSet returns the FlagSet a subcommand parses, so a
// caller that needs the grammar (help, discovery) reads the same declaration
// the command reads. It returns nil for a name that is not a subcommand.
func threeElementSubcommandFlagSet(subcommand string) *flag.FlagSet {
	switch subcommand {
	case "diagnose-progress":
		var args threeElementDiffArgs
		return threeElementDiffFlagSet("three-element diagnose-progress", &args)
	case "diagnose":
		var modelPath string
		return threeElementModelFlagSet("three-element diagnose", &modelPath)
	case "check-rows":
		var args threeElementCheckRowsArgs
		return threeElementCheckRowsFlagSet("three-element check-rows", &args)
	case "persistence":
		var args threeElementPersistenceArgs
		return threeElementPersistenceFlagSet("three-element persistence", &args)
	case "dev-check":
		var args threeElementDevCheckArgs
		return threeElementDevCheckFlagSet("three-element dev-check", &args)
	case "test-data":
		var args threeElementTestDataArgs
		return threeElementTestDataFlagSet("three-element test-data", &args)
	case "validate", "crud", "crud-snapshot", "crud-gaps", "cross-reference":
		var modelPath string
		return threeElementModelFlagSet("three-element "+subcommand, &modelPath)
	case "crud-cell":
		var args threeElementCRUDCellArgs
		return threeElementCRUDCellFlagSet("three-element crud-cell", &args)
	case "diff":
		var args threeElementDiffArgs
		return threeElementDiffFlagSet("three-element diff", &args)
	case "obligation-regression":
		var args threeElementRegressionArgs
		return threeElementRegressionFlagSet("three-element obligation-regression", &args)
	case "obligations":
		var modelPath string
		return threeElementModelFlagSet("three-element obligations", &modelPath)
	case "impact":
		var args threeElementImpactArgs
		return threeElementImpactFlagSet("three-element impact", &args)
	case "merge":
		var args threeElementMergeArgs
		return threeElementMergeFlagSet("three-element merge", &args)
	case "merge-currentness":
		var args threeElementMergeCurrentnessArgs
		return threeElementMergeCurrentnessFlagSet("three-element merge-currentness", &args)
	case "review-resolve":
		var args threeElementReviewResolveArgs
		return threeElementReviewResolveFlagSet("three-element review-resolve", &args)
	case "claims":
		var mergePath string
		var scopePaths repeatedStrings
		return threeElementClaimsFlagSet(&mergePath, &scopePaths)
	case "history":
		var models repeatedStrings
		return threeElementHistoryFlagSet(&models)
	case "review-aggregate":
		var mergePath string
		var reviewPaths repeatedStrings
		return threeElementReviewAggregateFlagSet(&mergePath, &reviewPaths)
	case "rea-intake":
		var args reaIntakeArgs
		return reaIntakeFlagSet(&args)
	case "rea-candidates":
		var args threeElementREACandidatesArgs
		return threeElementREACandidatesFlagSet("three-element rea-candidates", &args)
	case "rea-compare":
		var args threeElementREACompareArgs
		return threeElementREACompareFlagSet("three-element rea-compare", &args)
	}
	return nil
}
