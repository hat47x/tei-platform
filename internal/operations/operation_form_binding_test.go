package operations_test

import (
	"path/filepath"
	"testing"

	"tei/internal/operations"
	"tei/internal/workspace"
)

// TestTheOperationFormCarriesTheExecutionBinding fixes that a screen can tell a
// write it may offer to run from one with no executor.
//
// Without the binding in the form, the renderer would have to offer a run
// control for every derived write and let the Host refuse the unbound ones.
// That reads to a user as "the button is broken" rather than "this operation has
// no executor", so the binding belongs in the projection.
//
// The expectation comes from the reference fixture's own declarations:
// `reference/model-driven-pattern/workspace` realizes
// `school.student.register` and `school.student.save` with custom go, so the
// derived create and update carry those capability identities.
func TestTheOperationFormCarriesTheExecutionBinding(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}

	// The create is bound, so its form names the capability that would run it.
	create, err := operations.BuildOperationForm(loaded.World, "roster", "roster.create.school.student")
	if err != nil {
		t.Fatalf("build the create form: %v", err)
	}
	if create.Binding != "school.student.register" {
		t.Fatalf("create binding=%q, want school.student.register", create.Binding)
	}

	// The update is bound to another capability; the form names that one.
	update, err := operations.BuildOperationForm(loaded.World, "roster", "roster.update.school.student")
	if err != nil {
		t.Fatalf("build the update form: %v", err)
	}
	if update.Binding != "school.student.save" {
		t.Fatalf("update binding=%q, want school.student.save", update.Binding)
	}

	// A READ carries no binding: it is a projection and has no executor.
	read, err := operations.BuildOperationForm(loaded.World, "roster", "roster.read.school.student")
	if err != nil {
		t.Fatalf("build the read form: %v", err)
	}
	if read.Binding != "" {
		t.Fatalf("read binding=%q; a read has no executor", read.Binding)
	}
}

// TestTheBindingDoesNotWidenWhatTheFormOffers fixes that a binding says who
// WOULD run the operation, not what may be edited. The scope rules stay as the
// contract derived them.
func TestTheBindingDoesNotWidenWhatTheFormOffers(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the reference workspace: %v", err)
	}

	// `courses.update.school.student` is bound to the same capability as
	// roster's, but its contract derives NO writable scope. The form must keep
	// every field read-only; the binding does not make it editable.
	courses, err := operations.BuildOperationForm(loaded.World, "courses", "courses.update.school.student")
	if err != nil {
		t.Fatalf("build the courses update form: %v", err)
	}
	if courses.Binding != "school.student.save" {
		t.Fatalf("courses update binding=%q, want school.student.save", courses.Binding)
	}
	if courses.UpdateScope != nil && courses.UpdateScope.Derived {
		t.Fatalf("the courses update scope is derived; the fixture says it is not: %+v", courses.UpdateScope)
	}
	for _, field := range courses.Fields {
		if !field.ReadOnly {
			t.Fatalf("field %s is editable although the contract derived no scope", field.Name)
		}
	}
}
