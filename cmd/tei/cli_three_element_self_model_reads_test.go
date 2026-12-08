package main

import (
	"sort"
	"strings"
	"testing"
)

// The self-model's Function records declare which Data each subcommand reads.
// Two element types reachable in a response were declared inconsistently: validate
// declared notCoveredReason (the element of notCoveredReasons) but not
// diagnosticDeclaration (the element of diagnostics[]), even though it emits both.
// A reader could conclude that validate does not produce diagnostics.
//
// These expectations check the read declarations against what each subcommand
// produces, so an element type cannot be left undeclared again.

// subcommandResultData maps each subcommand to the fixture Data ids describing what
// its result emits. The mapping is stated here deliberately: the self-model has no
// "output" edge, and the element types are what a consumer of the response reads.
var subcommandResultData = map[string][]string{
	"check-rows":            {"rowCheckReport", "rowFinding", "relationRowDeclaration"},
	"persistence":           {"persistenceMapping", "persistenceTable", "persistenceColumn", "persistenceProblem", "uniqueConstraintDeclaration", "foreignKeyConstraintDeclaration", "relationStorageColumnDeclaration"},
	"test-data":             {"generatedDataset", "generatedRow"},
	"diagnose":              {"diagnosisReport", "diagnosis"},
	"diagnose-progress":     {"diagnosisComparison", "diagnosisProgress"},
	"dev-check":             {"devCheckReport", "devCheckStep"},
	"validate":              {"validationReport", "notCoveredReason", "diagnosticDeclaration"},
	"crud":                  {"crudTableRow"},
	"crud-gaps":             {"crudGapProjection"},
	"crud-snapshot":         {"crudSnapshotProjection", "crudTableRow", "crudCellOrigin", "crudFactOccurrence"},
	"crud-cell":             {"crudCellInspection", "crudTableRow", "crudFactOccurrence"},
	"cross-reference":       {"businessFunctionCrossReference", "functionDataCrossReference", "businessDataCrossReference", "dataDataCrossReference"},
	"diff":                  {"diffResult", "diffEntry", "ambiguousIdentity", "diffInputProblem"},
	"obligation-regression": {"obligationRegressionReport", "obligationChange"},
	"obligations":           {"obligationReport", "obligationDeclaration"},
	"impact":                {"changeImpact"},
	"merge":                 {"mergeResult", "mergeConflict", "mergeResolution", "mergeProposalRevision", "ambiguousIdentity", "diffInputProblem", "threeElementModel"},
	"merge-currentness":     {"mergeProposalCurrentness", "mergeProposalRevision", "mergeResult"},
	"review-aggregate":      {"reviewAggregation", "identityReview", "mergeReview", "reviewDecision", "extraReviewDecision", "mergeResult"},
	"review-resolve":        {"reviewResolution", "appliedReview", "unresolvedReview", "mergeReview", "reviewDecision", "mergeResult"},
	"history":               {"history", "historyRevision", "historyEvent", "historyAmbiguity"},
	"claims":                {"claimReport", "editScope", "claim", "claimConflict", "mergeResult"},
	"rea-intake":            {"attemptEvidence"},
	"rea-candidates":        {"attemptEvidence"},
	"rea-compare":           {"candidateSet"},
}

// functionIDForSubcommand turns a subcommand name into the fixture's Function id.
func functionIDForSubcommand(subcommand string) string {
	parts := strings.Split(subcommand, "-")
	out := parts[0]
	for _, part := range parts[1:] {
		out += strings.ToUpper(part[:1]) + part[1:]
	}
	return out
}

// Every reported Data type is declared as read by the subcommand that emits it.
func TestSelfModelDeclaresEachReportedElementTypeAsRead(t *testing.T) {
	model := loadSelfModel(t)

	readBy := map[string]map[string]bool{}
	for _, function := range model.FunctionElements {
		read := map[string]bool{}
		for _, op := range function.Operations {
			read[op.DataID] = true
		}
		readBy[function.ID] = read
	}

	for subcommand, dataIDs := range subcommandResultData {
		functionID := functionIDForSubcommand(subcommand)
		read, ok := readBy[functionID]
		if !ok {
			t.Errorf("the fixture has no Function %q for subcommand %q", functionID, subcommand)
			continue
		}
		for _, dataID := range dataIDs {
			if !read[dataID] {
				t.Errorf("%s emits %q but does not declare reading it", subcommand, dataID)
			}
		}
	}
}

// The reverse direction: a declared read is either emitted or is an input the
// projection derives from. A read that is neither is a claim nothing honours.
func TestSelfModelDeclaredReadsAreEmittedOrAreInputs(t *testing.T) {
	model := loadSelfModel(t)

	inputs := map[string]bool{
		"threeElementModel":         true, // the document every model-reading command parses
		"crudDefinitionDeclaration": true, // explicit declarations the CRUD projections read
		"crossReferenceDeclaration": true, // declared cross-references the projection reads
	}
	// The check is per function: a Data emitted by SOME OTHER subcommand is not
	// evidence that this function emits it. Checking against a global set let a
	// mutation through (crud claiming to read diffResult passed), because diff
	// emits diffResult.
	emittedBy := map[string]map[string]bool{}
	for subcommand, dataIDs := range subcommandResultData {
		emitted := map[string]bool{}
		for _, dataID := range dataIDs {
			emitted[dataID] = true
		}
		emittedBy[functionIDForSubcommand(subcommand)] = emitted
	}

	for _, function := range model.FunctionElements {
		emitted := emittedBy[function.ID]
		for _, op := range function.Operations {
			if inputs[op.DataID] || emitted[op.DataID] {
				continue
			}
			t.Errorf("%s declares reading %q, but neither emits it nor is it an input", function.ID, op.DataID)
		}
	}
}

// diagnosticDeclaration exists as a Data and validate emits diagnostics. The fixture
// connected the two only by a relation, which UnusedData counts but a read
// declaration does not; both paths now agree.
func TestDiagnosticDeclarationIsADeclaredRead(t *testing.T) {
	model := loadSelfModel(t)
	for _, function := range model.FunctionElements {
		if function.ID != "validate" {
			continue
		}
		for _, op := range function.Operations {
			if op.DataID == "diagnosticDeclaration" && strings.Contains(op.Operations, "R") {
				return
			}
		}
		t.Fatalf("validate emits diagnostics[] but does not declare reading diagnosticDeclaration")
	}
	t.Fatalf("the fixture has no validate Function")
}

// Guard: the map covers every dispatched subcommand, so a new subcommand cannot be
// added without listing the element types it reports.
func TestSubcommandResultDataCoversEverySubcommand(t *testing.T) {
	var listed []string
	for subcommand := range subcommandResultData {
		listed = append(listed, subcommand)
	}
	sort.Strings(listed)

	var dispatched []string
	for _, sub := range threeElementSubcommands {
		dispatched = append(dispatched, sub.Name)
	}
	sort.Strings(dispatched)

	if strings.Join(listed, ",") != strings.Join(dispatched, ",") {
		t.Fatalf("the result-data map lists %v; the CLI dispatches %v", listed, dispatched)
	}
}
