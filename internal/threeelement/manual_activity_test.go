package threeelement

import (
	"strings"
	"testing"
)

// `manual` and `functionIds` contradict: a manual activity is performed without the
// system, so it cannot also map to Functions. The method contract states this (§35.1:
// 「人の判断は manual: true の活動とし、Function に対応させない」), but a model
// asserting both at once was accepted with ok=true and no diagnostic.
//
// These expectations pin the rejection and its boundary.

func modelWithManualActivity(manual bool, functionIDs []string) ThreeElementModel {
	return ThreeElementModel{
		ModelID: "manual-probe",
		Name:    "Manual probe",
		FunctionElements: []FunctionElement{
			{ID: "f1", Name: "Function one", Description: "a function"},
		},
		BusinessElements: []BusinessElement{
			{ID: "b1", Name: "Author", Role: "actor",
				Activities: []BusinessActivity{
					{ID: "a1", Name: "Activity one", Manual: manual, FunctionIDs: functionIDs},
				}},
		},
	}
}

// A manual activity that names Functions is refused.
func TestManualActivityNamingFunctionsIsAnError(t *testing.T) {
	model := modelWithManualActivity(true, []string{"f1"})
	report := ValidateModel(model)

	if report.OK {
		t.Fatalf("a manual activity naming a Function validated as ok; the two claims contradict")
	}
	code := ""
	for _, diag := range report.Diagnostics {
		if diag.Code == "MANUAL_ACTIVITY_NAMES_FUNCTIONS" {
			code = diag.Code
			if diag.Severity != SeverityError {
				t.Errorf("the diagnostic has severity %q; a contradiction between two claims must be an error", diag.Severity)
			}
			if !strings.Contains(diag.Message, "a1") {
				t.Errorf("the diagnostic does not name the activity: %q", diag.Message)
			}
		}
	}
	if code == "" {
		t.Fatalf("no MANUAL_ACTIVITY_NAMES_FUNCTIONS diagnostic; got %+v", report.Diagnostics)
	}
}

// The two legitimate shapes stay clean: manual with no Functions, and non-manual with
// Functions.
func TestManualAndFunctionMappingShapesStayValid(t *testing.T) {
	for _, tc := range []struct {
		name        string
		manual      bool
		functionIDs []string
	}{
		{"manual without functions", true, nil},
		{"mapped without manual", false, []string{"f1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := ValidateModel(modelWithManualActivity(tc.manual, tc.functionIDs))
			for _, diag := range report.Diagnostics {
				if diag.Code == "MANUAL_ACTIVITY_NAMES_FUNCTIONS" {
					t.Fatalf("%s produced the contradiction diagnostic: %q", tc.name, diag.Message)
				}
			}
		})
	}
}

// An empty functionIds slice is the absent declaration, not a contradiction.
func TestManualActivityWithEmptyFunctionListIsFine(t *testing.T) {
	report := ValidateModel(modelWithManualActivity(true, []string{}))
	if !report.OK {
		t.Fatalf("a manual activity with an empty functionIds was refused: %+v", report.Diagnostics)
	}
}
