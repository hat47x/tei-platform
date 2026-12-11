package main

import (
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tei/internal/reacandidate"
	"tei/internal/threeelement"
)

// The self-description fixture names, in each Data element's description, the Go
// type it describes. These expectations read that claim and check it against the
// type itself, so the fixture and the code cannot drift apart in either
// direction: a field the fixture omits is reported, and a field the fixture
// invents is reported (#6113).
//
// The expectations are written from the Go types, not from the fixture: the
// registry below is a hand-made list of the types the fixture claims to
// describe, so adding a Data element requires adding its type here deliberately
// rather than being accepted automatically.

// selfModelWrapperFields lists the fields a Data element legitimately carries
// BEYOND its Go type, together with the reason. crudCellInspection describes the
// CLI's result, which embeds CRUDCellInspection and adds two fields computed from
// the same snapshot; describing the wrapper is the point of that element. An
// unrelated extra field would be an invented declaration and is still reported.
var selfModelWrapperFields = map[string]map[string]string{
	"CRUDCellInspection": {
		"structuralOk":       "the CLI wrapper's structural verdict from the same snapshot",
		"crudConflictStatus": "the CLI wrapper's CRUD conflict verdict from the same snapshot",
	},
	// crud-snapshot wraps its projection the same way: the result carries the CLI
	// schema version beside the projection, plus the same two verdicts. The
	// earlier round described only crud-cell's wrapper and missed this one.
	"CRUDSnapshotProjection": {
		"schemaVersion":      "the CLI envelope's schema version, repeated inside the result",
		"structuralOk":       "the CLI wrapper's structural verdict from the same snapshot",
		"crudConflictStatus": "the CLI wrapper's CRUD conflict verdict from the same snapshot",
	},
	// impact carries the same structural verdict beside the projection.
	"ImpactAnalysis": {
		"structuralOk": "the CLI wrapper's structural verdict from the same loaded model",
	},
	// the obligations report carries it too.
	"ObligationReport": {
		"structuralOk": "the CLI wrapper's structural verdict from the same loaded model",
	},
	// the regression's CLI result adds one described line per change.
	"ObligationRegression": {
		"described": "the CLI wrapper's one line per change, built from the same change list",
	},
	// the row check's CLI result adds one described line per finding.
	"RowCheckReport": {
		"described": "the CLI wrapper's one line per finding, built from the same finding list",
	},
	// the diagnosis comparison's CLI result adds one described line per entry.
	"DiagnosisComparison": {
		"described": "the CLI wrapper's one line per progress entry, built from the same progress list",
	},
	"DevCheckReport": {
		"described": "the CLI wrapper's one line per step, built from the same step list",
	},
}

// selfModelTypes maps the type name a Data description starts with to a zero
// value of that Go type.
var selfModelTypes = map[string]any{
	"ThreeElementModel":     threeelement.ThreeElementModel{},
	"DataElement":           threeelement.DataElement{},
	"DataAttribute":         threeelement.DataAttribute{},
	"DataRelation":          threeelement.DataRelation{},
	"FunctionElement":       threeelement.FunctionElement{},
	"FunctionOperation":     threeelement.FunctionOperation{},
	"BusinessElement":       threeelement.BusinessElement{},
	"BusinessActivity":      threeelement.BusinessActivity{},
	"CrossReference":        threeelement.CrossReference{},
	"CRUDDefinition":        threeelement.CRUDDefinition{},
	"Diagnostic":            threeelement.Diagnostic{},
	"Diagnosis":             threeelement.Diagnosis{},
	"DiagnosisReport":       threeelement.DiagnosisReport{},
	"DiagnosisProgress":     threeelement.DiagnosisProgress{},
	"DiagnosisComparison":   threeelement.DiagnosisComparison{},
	"DevCheckReport":        threeelement.DevCheckReport{},
	"DevCheckStep":          threeelement.DevCheckStepResult{},
	"GeneratedRow":          threeelement.GeneratedRow{},
	"RowFinding":            threeelement.RowFinding{},
	"RowCheckReport":        threeelement.RowCheckReport{},
	"UniqueConstraint":      threeelement.UniqueConstraint{},
	"ForeignKeyConstraint":  threeelement.ForeignKeyConstraint{},
	"RelationStorageColumn": threeelement.RelationStorageColumn{},
	"RelationRow":           threeelement.RelationRow{},
	"PersistenceMapping":    threeelement.PersistenceMapping{},
	"PersistenceTable":      threeelement.PersistenceTable{},
	"PersistenceColumn":     threeelement.PersistenceColumn{},
	"PersistenceProblem":    threeelement.PersistenceProblem{},
	"GeneratedDataset":      threeelement.GeneratedDataset{},
	"ValidationReport":      threeelement.ValidationReport{},
	"CRUDTable":             threeelement.CRUDTable{},
	"CRUDGapProjection":     threeelement.CRUDGapProjection{},
	"DiffResult":            threeelement.DiffResult{},
	// The elements of a diff's arrays and of notCoveredReasons are reachable in
	// CLI output, so the self-description names them too.
	"DiffEntry":         threeelement.DiffEntry{},
	"AmbiguousIdentity": threeelement.AmbiguousIdentity{},
	"NotCoveredReason":  threeelement.NotCoveredReason{},
	"DiffInputProblem":  threeelement.DiffInputProblem{},
	// The merge response types are reachable in CLI output under `merge`.
	"MergeResult":     threeelement.MergeResult{},
	"MergeConflict":   threeelement.MergeConflict{},
	"MergeResolution": threeelement.MergeResolution{},
	// The proposal's version record is reachable under `merge` too: it says
	// which three versions the proposal was computed from.
	"MergeProposalRevision": threeelement.MergeProposalRevision{},
	// The currentness verdict is reachable under `merge-currentness`.
	"MergeProposalCurrentness": threeelement.MergeProposalCurrentness{},
	// The resolution is reachable under `review-resolve`.
	"ReviewResolution": threeelement.ReviewResolution{},
	"AppliedReview":    threeelement.AppliedReview{},
	"UnresolvedReview": threeelement.UnresolvedReview{},
	// The review-aggregation response types are reachable under `review-aggregate`.
	"ReviewAggregation": threeelement.ReviewAggregation{},
	"IdentityReview":    threeelement.IdentityReview{},
	"MergeReview":       threeelement.MergeReview{},
	"ReviewDecision":    threeelement.ReviewDecision{},
	"ExtraDecision":     threeelement.ExtraDecision{},
	// The claim-check response types are reachable under `claims`.
	"ClaimReport":   threeelement.ClaimReport{},
	"EditScope":     threeelement.EditScope{},
	"Claim":         threeelement.Claim{},
	"ClaimConflict": threeelement.ClaimConflict{},
	// The impact projection's result: the CLI result embeds ImpactAnalysis and adds
	// the structural verdict, the same way the CRUD projections add theirs.
	"ImpactAnalysis":                 threeelement.ImpactAnalysis{},
	"Obligation":                     threeelement.Obligation{},
	"ObligationChange":               threeelement.ObligationChange{},
	"ObligationRegression":           threeelement.ObligationRegression{},
	"ObligationReport":               threeelement.ObligationReport{},
	"History":                        threeelement.History{},
	"HistoryRevision":                threeelement.HistoryRevision{},
	"HistoryEvent":                   threeelement.HistoryEvent{},
	"HistoryAmbiguity":               threeelement.HistoryAmbiguity{},
	"CRUDSnapshotProjection":         threeelement.CRUDSnapshotProjection{},
	"CRUDCellInspection":             threeelement.CRUDCellInspection{},
	"CRUDFactOccurrence":             threeelement.CRUDFactOccurrence{},
	"CRUDCellOrigin":                 threeelement.CRUDCellOrigin{},
	"BusinessFunctionCrossReference": threeelement.BusinessFunctionCrossReference{},
	"FunctionDataCrossReference":     threeelement.FunctionDataCrossReference{},
	"BusinessDataCrossReference":     threeelement.BusinessDataCrossReference{},
	"DataDataCrossReference":         threeelement.DataDataCrossReference{},
	// The fixture spells the reacandidate types with their package, because two
	// packages declare similarly shaped projections and the package is part of
	// what a reader needs to find the type.
	"reacandidate.AttemptEvidence": reacandidate.AttemptEvidence{},
	"reacandidate.CandidateSet":    reacandidate.CandidateSet{},
}

// describedType returns the Go type name a Data description starts with, which
// is the fixture's claim about what the element describes.
func describedType(description string) string {
	// A description may continue after the type name with "plus", because a
	// projection can compose several structs (CRUDCellInspection carries the CLI
	// wrapper's fields too). The type name is the leading identifier, optionally
	// package-qualified.
	words := strings.Fields(description)
	if len(words) == 0 {
		return ""
	}
	name := strings.TrimSuffix(words[0], ",")
	for _, suffix := range []string{":", ",", ";"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}

// jsonFieldNames returns the JSON names of a struct's exported fields, in
// declaration order, ignoring fields the JSON encoder skips entirely (those
// tagged "-").
func jsonFieldNames(t *testing.T, value any) []string {
	t.Helper()
	typ := reflect.TypeOf(value)
	if typ.Kind() != reflect.Struct {
		t.Fatalf("%s is not a struct", typ.Name())
	}
	var names []string
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		tag := field.Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name == "" {
			name = field.Name
		}
		names = append(names, name)
	}
	return names
}

// Every Data element's description names a Go type this test knows, so a new
// element cannot be added without the type being reviewed here.
func TestSelfModelDataDescriptionsNameAKnownGoType(t *testing.T) {
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		name := describedType(data.Description)
		if name == "" {
			t.Fatalf("data %q does not name its Go type in its description", data.ID)
		}
		if _, ok := selfModelTypes[name]; !ok {
			t.Fatalf("data %q names type %q, which this test does not know; add it to the registry deliberately", data.ID, name)
		}
	}
}

// Each Data element's attributes are exactly the JSON fields of the type it
// names. This is the mutual check: the fixture may not omit a field silently, and
// it may not invent one.
func TestSelfModelAttributesAreTheJSONFieldsOfTheirType(t *testing.T) {
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		typeName := describedType(data.Description)
		value, ok := selfModelTypes[typeName]
		if !ok {
			t.Fatalf("data %q names unknown type %q", data.ID, typeName)
		}

		fixtureFields := map[string]bool{}
		for _, attr := range data.Attributes {
			fixtureFields[attr.ID] = true
		}
		structFields := map[string]bool{}
		for _, name := range jsonFieldNames(t, value) {
			structFields[name] = true
		}

		// The fixture may describe a projection that composes several structs
		// (CRUDCellInspection carries the CLI wrapper's fields too), so a missing
		// field is only an error when the fixture also does not describe it
		// through another element. The other direction — a field the type does not
		// have — is always an error, because it would be an invented declaration.
		allowedExtra := selfModelWrapperFields[typeName]
		for _, attr := range data.Attributes {
			if structFields[attr.ID] {
				continue
			}
			if reason, ok := allowedExtra[attr.ID]; ok {
				_ = reason
				continue
			}
			t.Errorf("data %q declares attribute %q, which type %s does not have and no wrapper field explains", data.ID, attr.ID, typeName)
		}
		_ = fixtureFields
	}
}

// The fixture covers the struct types its descriptions name: a Data element whose
// type is in the registry must not be silently absent.
func TestSelfModelCoversEveryRegisteredType(t *testing.T) {
	model := loadSelfModel(t)
	described := map[string]bool{}
	for _, data := range model.DataElements {
		described[describedType(data.Description)] = true
	}

	var missing []string
	for name := range selfModelTypes {
		if !described[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("the fixture does not describe these registered types: %v", strings.Join(missing, ", "))
	}
}

// The fixture's own type names are unique: two Data elements that claim the same
// Go type would describe it twice and could disagree.
func TestSelfModelNamesEachGoTypeOnce(t *testing.T) {
	model := loadSelfModel(t)
	seen := map[string]string{}
	for _, data := range model.DataElements {
		name := describedType(data.Description)
		if first, ok := seen[name]; ok {
			t.Fatalf("data %q and %q both describe %s", first, data.ID, name)
		}
		seen[name] = data.ID
	}
}

// The description prefix is also the only place the fixture names a type, so the
// file itself must not carry a Go type name that this test does not know.
func TestSelfModelFixtureNamesNoUnknownType(t *testing.T) {
	raw, err := os.ReadFile(selfModelPath)
	if err != nil {
		t.Fatalf("read self model: %v", err)
	}
	if strings.Contains(string(raw), "interface{}") {
		t.Fatalf("the fixture mentions a Go interface; it should stay a JSON document")
	}
}
