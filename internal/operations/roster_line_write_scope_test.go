package operations_test

import (
	"path/filepath"
	"testing"

	"tei/internal/operations"
	"tei/internal/workspace"
)

// RQ-011 (#6091): the existing school workspace exposes roster lines for
// reading, but its course contract only declares course_name writable.
// Neither the read-write datasource nor the grade rule grants a grade edit.
// This is a read-model regression, not evidence of runtime write rejection.
func TestRosterLineUpdateScopeRequiresItsOwnWriteContract(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load reference workspace: %v", err)
	}

	// A write declaration for another Data in the same datasource is not
	// permission to edit roster_line. Keep it as a positive control.
	course, err := operations.BuildOperationContract(loaded.World, "courses", "courses.update.school.course")
	if err != nil {
		t.Fatalf("derive course control contract: %v", err)
	}
	if course.UpdateScope == nil || !course.UpdateScope.Derived ||
		len(course.UpdateScope.Attributes) != 1 ||
		course.UpdateScope.Attributes[0] != "school.course.course_name" {
		t.Fatalf("course control scope = %+v", course.UpdateScope)
	}

	// The grade is present in the typed read model. The missing write scope
	// must not be explained away by a missing attribute or persistence mapping.
	read, err := operations.BuildOperationContract(loaded.World, "courses", "courses.read.school.roster_line")
	if err != nil {
		t.Fatalf("derive roster line read contract: %v", err)
	}
	gradeFound := false
	for _, field := range read.Outputs {
		if field.Attribute == "school.roster_line.grade" {
			if field.Type != "std.decimal" {
				t.Fatalf("unexpected grade type: %+v", field)
			}
			gradeFound = true
		}
	}
	if !gradeFound {
		t.Fatal("read contract lost the grade attribute")
	}

	const operation = "courses.update.school.roster_line"
	contract, err := operations.BuildOperationContract(loaded.World, "courses", operation)
	if err != nil {
		t.Fatalf("derive roster line update contract: %v", err)
	}
	if contract.Target != "school.roster_line" || contract.Kind != "update" ||
		contract.Effect != "read-only" || contract.Concurrency != "expected-state" {
		t.Fatalf("unexpected roster line contract: %+v", contract)
	}
	if contract.UpdateScope == nil || contract.UpdateScope.Derived ||
		len(contract.UpdateScope.Attributes) != 0 || contract.UpdateScope.Reason == "" {
		t.Fatalf("roster line must have an explicit underived scope: %+v", contract.UpdateScope)
	}
	if len(contract.BusinessKey) != 1 ||
		contract.BusinessKey[0].Attribute != "school.roster_line.roster_line_id" {
		t.Fatalf("unexpected roster line business key: %+v", contract.BusinessKey)
	}

	form, err := operations.BuildOperationForm(loaded.World, "courses", operation)
	if err != nil {
		t.Fatalf("derive roster line update form: %v", err)
	}
	if form.Effect != "read-only" || form.UpdateScope == nil ||
		form.UpdateScope.Derived || len(form.UpdateScope.Attributes) != 0 {
		t.Fatalf("form grants an undeclared update scope: %+v", form)
	}
	keyFound := false
	for _, field := range form.Fields {
		if !field.ReadOnly {
			t.Errorf("undeclared editable field: %+v", field)
		}
		if field.Name == "roster_line_id" && field.Key {
			keyFound = true
		}
	}
	if !keyFound {
		t.Fatal("form lost the roster line identifier")
	}
}
