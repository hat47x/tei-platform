package main

import (
	"os"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The self-description fixture (testdata/three-element/tei-self-model/model.json)
// describes the three-element subsystem with the three-element method. These
// expectations are written from the implementation's own contracts, not from the
// fixture's contents, so the fixture cannot drift into claiming something the
// code does not hold (method contract §33.4: expected values are made by hand,
// not generated from the thing under test).

const selfModelPath = "../../testdata/three-element/tei-self-model/model.json"

func loadSelfModel(t *testing.T) threeelement.ThreeElementModel {
	t.Helper()
	raw, err := os.ReadFile(selfModelPath)
	if err != nil {
		t.Fatalf("read self model: %v", err)
	}
	model, err := threeelement.DecodeModel(raw)
	if err != nil {
		t.Fatalf("self model is not admissible: %v", err)
	}
	return model
}

// subcommandID turns a subcommand name into the element id the fixture uses:
// the first word as written, later words capitalised, hyphens removed.
func subcommandID(name string) string {
	parts := strings.Split(name, "-")
	out := parts[0]
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		out += strings.ToUpper(part[:1]) + part[1:]
	}
	return out
}

// Every Function element must name a real subcommand, and every real subcommand
// must be described. The fixture may neither invent a command nor describe only
// the commands it happens to exercise: the subcommand table is the published
// surface of the subsystem.
func TestSelfModelFunctionsAreTheRealSubcommands(t *testing.T) {
	model := loadSelfModel(t)
	names := threeElementSubcommandNames()
	if len(names) == 0 {
		t.Fatalf("no subcommands were read from the dispatch table")
	}

	declared := map[string]bool{}
	for _, fn := range model.FunctionElements {
		declared[fn.ID] = true
	}
	wanted := map[string]bool{}
	for _, name := range names {
		wanted[subcommandID(name)] = true
	}
	for id := range wanted {
		if !declared[id] {
			t.Errorf("a subcommand has no Function element with id %q", id)
		}
	}
	for id := range declared {
		if !wanted[id] {
			t.Errorf("Function element %q is not a subcommand: invented command, or an internal function treated as a product surface", id)
		}
	}
}

// The fixture lists every subcommand as a Function an activity uses, so the
// report does not call the public surface unreferenced.
func TestSelfModelLeavesNoSubcommandUnreferenced(t *testing.T) {
	model := loadSelfModel(t)
	report := threeelement.ValidateModel(model)
	if len(report.UnreferencedFunctions) > 0 {
		t.Fatalf("subcommands are unreferenced: %v", report.UnreferencedFunctions)
	}
}

// A manual activity is legitimate, and the fixture uses it for the work a person
// does without the system. It must not be turned into a Function, and the report
// must not call it a missing mapping.
func TestSelfModelManualActivitiesAreNotReportedAsGaps(t *testing.T) {
	model := loadSelfModel(t)
	manual := 0
	for _, bus := range model.BusinessElements {
		for _, act := range bus.Activities {
			if !act.Manual {
				continue
			}
			manual++
			if len(act.FunctionIDs) > 0 {
				t.Errorf("activity %q is manual and also lists functions", act.ID)
			}
		}
	}
	if manual == 0 {
		t.Fatalf("the fixture declares no manual activity; the contract keeps manual steps as legitimate elements")
	}
	report := threeelement.ValidateModel(model)
	if len(report.MissingBusinessMapping) > 0 {
		t.Fatalf("manual activities were reported as missing function mappings: %v", report.MissingBusinessMapping)
	}
}

// The self-description asserts that Owner acceptance did not happen: no field or
// subcommand reports it. A fixture that claimed acceptance would be inventing a
// qualification, so neither the document nor its report may contain such a claim,
// and the field the model has for stating limits must say so.
func TestSelfModelDoesNotClaimOwnerAcceptance(t *testing.T) {
	model := loadSelfModel(t)
	raw, err := os.ReadFile(selfModelPath)
	if err != nil {
		t.Fatalf("read self model: %v", err)
	}
	lower := strings.ToLower(string(raw))
	for _, claim := range []string{"owner-accepted", "accepted-by-owner"} {
		if strings.Contains(lower, claim) {
			t.Fatalf("the fixture claims %q, which no field or subcommand can report", claim)
		}
	}
	found := false
	for _, limit := range model.AuthorityLimits {
		if strings.Contains(limit, "does-not-assert-owner-acceptance") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the fixture does not state that it asserts no acceptance: %v", model.AuthorityLimits)
	}
	// No Data attribute may name an acceptance: the implementation has no field
	// or subcommand that reports one, so a column for it would be invented.
	// Matching on the attribute ids and names (not the whole document) keeps
	// AuthorityLimits free to state the limit itself.
	for _, data := range model.DataElements {
		for _, attr := range data.Attributes {
			for _, field := range []string{attr.ID, attr.Name} {
				if strings.Contains(strings.ToLower(field), "accept") {
					t.Fatalf("data %q declares attribute %q, but acceptance is not a value any field or subcommand reports",
						data.ID, attr.ID)
				}
			}
		}
	}
}

// The fixture is a real model the CLI accepts, and it produces no finding: a
// self-description with a diagnostic would be describing itself wrongly.
func TestSelfModelValidatesWithoutFindings(t *testing.T) {
	model := loadSelfModel(t)
	report := threeelement.ValidateModel(model)
	if !report.OK || report.ErrorCount != 0 || report.WarningCount != 0 {
		t.Fatalf("self model report: ok=%v errors=%d warnings=%d %+v",
			report.OK, report.ErrorCount, report.WarningCount, report.Diagnostics)
	}
}

// The CRUD table derives from declared operations and CRUD definitions. Every row
// must name a declared Function and a declared Data element, and no row may claim
// a write: the subsystem is read-only, so a C, U or D row would be an invention.
func TestSelfModelCRUDTableIsReadOnlyAndResolves(t *testing.T) {
	model := loadSelfModel(t)
	dataByID, fnByID, _ := model.Index()

	table := threeelement.GenerateCRUDTable(model)
	if len(table) == 0 {
		t.Fatalf("no CRUD rows were derived")
	}
	for _, row := range table {
		if _, ok := fnByID[row.FunctionID]; !ok {
			t.Errorf("row names undeclared function %q", row.FunctionID)
		}
		if _, ok := dataByID[row.DataID]; !ok {
			t.Errorf("row names undeclared data %q", row.DataID)
		}
		if row.Create || row.Update || row.Delete {
			t.Errorf("row %s/%s claims a write operation in a read-only subsystem", row.FunctionID, row.DataID)
		}
	}
}

// The fixture stays inside the closed vocabularies and produces no unknown-kind
// diagnostic.
func TestSelfModelUsesTheClosedVocabularies(t *testing.T) {
	model := loadSelfModel(t)
	report := threeelement.ValidateModel(model)
	for _, diagnostic := range report.Diagnostics {
		switch diagnostic.Code {
		case "UNKNOWN_RELATION_KIND", "MISSING_RELATION_KIND", "UNKNOWN_CROSS_REF_KIND", "UNKNOWN_MODEL_EFFECT":
			t.Fatalf("the fixture is outside the closed vocabulary: %+v", diagnostic)
		}
	}
}

// Every cross reference end and every activity function must resolve, so the
// fixture cannot describe a reference the implementation's own index drops.
func TestSelfModelReferencesResolve(t *testing.T) {
	model := loadSelfModel(t)
	dataByID, fnByID, busByID := model.Index()
	kinds := map[string]map[string]bool{
		"data":     keysToSet(sortedKeysOf(dataByID)),
		"function": keysToSet(sortedKeysOf(fnByID)),
		"business": keysToSet(sortedKeysOf(busByID)),
	}
	for _, xref := range model.CrossReferences {
		if !kinds[xref.FromKind][xref.FromID] {
			t.Errorf("cross reference %q: from %s:%s does not resolve", xref.ID, xref.FromKind, xref.FromID)
		}
		if !kinds[xref.ToKind][xref.ToID] {
			t.Errorf("cross reference %q: to %s:%s does not resolve", xref.ID, xref.ToKind, xref.ToID)
		}
	}
	for _, bus := range model.BusinessElements {
		for _, act := range bus.Activities {
			for _, fid := range act.FunctionIDs {
				if _, ok := fnByID[fid]; !ok {
					t.Errorf("activity %q names undeclared function %q", act.ID, fid)
				}
			}
		}
	}
}

func sortedKeysOf[V any](items map[string]V) []string {
	out := make([]string, 0, len(items))
	for k := range items {
		out = append(out, k)
	}
	return out
}

func keysToSet(keys []string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// The REA subcommands decode external evidence; only rea-intake can optionally
// read a model. The fixture used to have all three REA functions reading the
// three-element model, which the implementation does not do: a self-description
// that claims a read the code never performs is the same class of error as an
// unread declaration (#6113).
func TestSelfModelREAFunctionsReadEvidenceNotTheModel(t *testing.T) {
	model := loadSelfModel(t)
	dataByID, fnByID, _ := model.Index()

	for _, id := range []string{"reaCandidates", "reaCompare"} {
		fn, ok := fnByID[id]
		if !ok {
			t.Fatalf("Function element %q missing", id)
		}
		for _, op := range fn.Operations {
			if op.DataID == "threeElementModel" {
				t.Errorf("%s claims to read the model document, but the subcommand decodes evidence only", id)
			}
		}
	}
	// Each of them must read at least one declared Data, so the claim is not
	// empty in the other direction.
	for _, id := range []string{"reaIntake", "reaCandidates", "reaCompare"} {
		fn, ok := fnByID[id]
		if !ok {
			t.Fatalf("Function element %q missing", id)
		}
		if len(fn.Operations) == 0 {
			t.Errorf("%s reads nothing; the subcommand decodes evidence", id)
		}
		for _, op := range fn.Operations {
			if _, ok := dataByID[op.DataID]; !ok {
				t.Errorf("%s reads undeclared data %q", id, op.DataID)
			}
		}
	}
}

// Only rea-compare reads a CandidateSet; rea-intake and rea-candidates WRITE one.
// The fixture claimed both of them read it, which is the same class of error as
// claiming a read that never happens (PR #6273). The distinction matters because
// a reader would take "R" as "this command consumes the artefact".
func TestSelfModelREAFunctionsDoNotClaimToReadTheCandidateSet(t *testing.T) {
	model := loadSelfModel(t)
	_, fnByID, _ := model.Index()

	for _, id := range []string{"reaIntake", "reaCandidates"} {
		fn, ok := fnByID[id]
		if !ok {
			t.Fatalf("Function element %q missing", id)
		}
		for _, op := range fn.Operations {
			if op.DataID == "candidateSet" {
				t.Errorf("%s claims to read a CandidateSet, but it writes one", id)
			}
		}
	}
	// rea-compare is the consumer of the two sets, so it must still say so.
	compare, ok := fnByID["reaCompare"]
	if !ok {
		t.Fatalf("Function element reaCompare missing")
	}
	readsSet := false
	for _, op := range compare.Operations {
		if op.DataID == "candidateSet" && strings.Contains(op.Operations, "R") {
			readsSet = true
		}
	}
	if !readsSet {
		t.Fatalf("reaCompare does not declare that it reads a CandidateSet")
	}
}

// No Data description may claim that "every subcommand" reads it: the REA
// subcommands decode external evidence, and rea-compare reads no model at all.
func TestSelfModelDoesNotClaimEverySubcommandReadsTheModel(t *testing.T) {
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		if strings.Contains(strings.ToLower(data.Description), "every subcommand") {
			t.Fatalf("data %q claims every subcommand reads it: %q", data.ID, data.Description)
		}
	}
	// Positive half: the description must still say which commands do read it,
	// so the field is not simply emptied.
	for _, data := range model.DataElements {
		if data.ID != "threeElementModel" {
			continue
		}
		if !strings.Contains(strings.ToLower(data.Description), "model-reading") {
			t.Fatalf("threeElementModel no longer says who reads it: %q", data.Description)
		}
	}
}

// The evidence attributes are nested objects, not text. Declaring them text
// would tell a reader that a provider is a string.
func TestSelfModelEvidenceAttributesAreDeclaredAsObjects(t *testing.T) {
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		if data.ID != "attemptEvidence" {
			continue
		}
		types := map[string]string{}
		for _, attr := range data.Attributes {
			types[attr.ID] = attr.Type
		}
		for _, field := range []string{"provider", "subject", "normalizedResult"} {
			if types[field] != "object" {
				t.Fatalf("attemptEvidence.%s type = %q, want object", field, types[field])
			}
		}
		// rootDigestAgreement is emitted on every attempt (no omitempty), so the
		// description must not leave it out.
		if _, ok := types["rootDigestAgreement"]; !ok {
			t.Fatalf("attemptEvidence does not declare rootDigestAgreement, which is always emitted")
		}
	}
}

// The three read-only subcommands that project their own output types must
// describe those types too. Before this, the self-description stopped at the
// model document: it described the input of crud-snapshot, crud-cell and
// cross-reference but not what those commands answer with (#6113).
func TestSelfModelDescribesTheProjectedOutputTypes(t *testing.T) {
	model := loadSelfModel(t)
	dataByID, fnByID, _ := model.Index()

	// Every Function must read at least one Data beyond the model document, so
	// the description is not "reads the model" repeated nine times.
	for _, fn := range model.FunctionElements {
		projected := 0
		for _, op := range fn.Operations {
			if op.DataID == "threeElementModel" {
				continue
			}
			if _, ok := dataByID[op.DataID]; !ok {
				t.Errorf("%s reads undeclared data %q", fn.ID, op.DataID)
			}
			projected++
		}
		if projected == 0 {
			t.Errorf("%s describes no projected output type", fn.ID)
		}
	}

	// The three projection-heavy commands must name their own types.
	for _, tc := range []struct {
		command string
		types   []string
	}{
		{"crudSnapshot", []string{"crudSnapshotProjection", "crudTableRow", "crudCellOrigin"}},
		{"crudCell", []string{"crudCellInspection", "crudFactOccurrence"}},
		{"crossReference", []string{
			"businessFunctionCrossReference", "functionDataCrossReference",
			"businessDataCrossReference", "dataDataCrossReference"}},
	} {
		fn, ok := fnByID[tc.command]
		if !ok {
			t.Fatalf("Function element %q missing", tc.command)
		}
		reads := map[string]bool{}
		for _, op := range fn.Operations {
			reads[op.DataID] = true
		}
		for _, want := range tc.types {
			if !reads[want] {
				t.Errorf("%s does not describe its output type %q", tc.command, want)
			}
		}
	}
}

// The parallel-relation guarantee must survive in the description: the relation
// id is what keeps two relations that agree on endpoints apart.
func TestSelfModelDataDataCrossReferenceNamesTheRelationID(t *testing.T) {
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		if data.ID != "dataDataCrossReference" {
			continue
		}
		ids := map[string]bool{}
		for _, attr := range data.Attributes {
			ids[attr.ID] = true
		}
		for _, want := range []string{"sourceId", "relationId", "targetId"} {
			if !ids[want] {
				t.Fatalf("dataDataCrossReference does not declare %q, so parallel relations cannot be told apart", want)
			}
		}
		if !strings.Contains(strings.ToLower(data.Description), "relationid") {
			t.Fatalf("the description does not explain the relation id")
		}
		return
	}
	t.Fatalf("dataDataCrossReference is not described")
}

// The CLI adds fields around the projection structs: crud-cell's result embeds
// CRUDCellInspection and adds structuralOk and crudConflictStatus, and
// crud-snapshot repeats the schema version beside rows and origins. A
// self-description that names only the struct describes the internal type, not
// what the command answers with (#6113).
func TestSelfModelDescribesTheCLICellWrapper(t *testing.T) {
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		if data.ID != "crudCellInspection" {
			continue
		}
		ids := map[string]bool{}
		for _, attr := range data.Attributes {
			ids[attr.ID] = true
		}
		// The two wrapper fields come from ValidateModel on the same snapshot.
		for _, want := range []string{"structuralOk", "crudConflictStatus"} {
			if !ids[want] {
				t.Fatalf("crudCellInspection does not describe the CLI wrapper field %q", want)
			}
		}
		// The embedded struct's own fields must still be there: the wrapper is an
		// addition, not a replacement.
		for _, want := range []string{"modelFingerprint", "functionId", "dataId", "row", "facts", "sourceQualification"} {
			if !ids[want] {
				t.Fatalf("crudCellInspection lost the embedded field %q", want)
			}
		}
		return
	}
	t.Fatalf("crudCellInspection is not described")
}

// crud-snapshot's result repeats the schema version beside the projection, and it
// also carries the same two verdicts crud-cell does. An earlier round asserted the
// opposite from reading the projection type alone, without running the command;
// the measured response has all three fields at the result level.
func TestSelfModelDescribesTheSnapshotWrapper(t *testing.T) {
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		if data.ID != "crudSnapshotProjection" {
			continue
		}
		ids := map[string]bool{}
		for _, attr := range data.Attributes {
			ids[attr.ID] = true
		}
		for _, want := range []string{"schemaVersion", "structuralOk", "crudConflictStatus"} {
			if !ids[want] {
				t.Fatalf("crudSnapshotProjection does not describe the CLI wrapper field %q", want)
			}
		}
		// The projection's own fields must still be there: the wrapper adds, it does
		// not replace.
		for _, want := range []string{"modelFingerprint", "rows", "origins"} {
			if !ids[want] {
				t.Fatalf("crudSnapshotProjection lost the embedded field %q", want)
			}
		}
		return
	}
	t.Fatalf("crudSnapshotProjection is not described")
}
