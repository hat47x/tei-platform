package saveunit_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
)

// TestTransitionGuardNullExpectationAndVersionShareUpdateCondition pins that
// the existing SaveUnit expected-state, NULL-expectation and version predicates
// are one UPDATE condition. A guard read that is included as an expectation
// therefore cannot change between its read and the save without the UPDATE
// matching zero rows; a separate pre-save Validation hook does not provide
// that same-transaction comparison.
func TestTransitionGuardNullExpectationAndVersionShareUpdateCondition(t *testing.T) {
	mapping := orderMapping()
	mapping.Mapping.Columns = append(mapping.Mapping.Columns, persistence.ColumnMapping{
		Attribute: "sales.order.row_version", Column: "row_version",
		Storage: persistence.StorageInt64, Nullability: persistence.Required,
	})
	mapping.Mapping.VersionAttribute = "sales.order.row_version"

	expectedStatus := "open"
	version := "1"
	nextStatus := "closed"
	change := saveunit.EntityChange{
		Data: "sales.order", Kind: saveunit.ChangeKindUpdate, Key: orderKey("1"),
		Fields: saveunit.PatchSet{
			"sales.order.status": {Value: &nextStatus},
		},
		ExpectedState:     map[core.CanonicalID]string{"sales.order.status": expectedStatus},
		ExpectedNullState: map[core.CanonicalID]bool{"sales.order.customer": true},
		ExpectedVersion:   &version,
	}

	_, statements := applyOne(t, &refusalDB{}, mapping, change)
	var update string
	for _, statement := range statements {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(statement)), "update ") {
			update = statement
			break
		}
	}
	if update == "" {
		t.Fatalf("no UPDATE was sent; statements=%q", statements)
	}
	_, where, found := strings.Cut(update, " where ")
	if !found {
		t.Fatalf("the UPDATE has no WHERE clause: %q", update)
	}
	for _, want := range []string{`"status" = $`, `"customer" is null`, `"row_version" = $`} {
		if !strings.Contains(where, want) {
			t.Fatalf("the same UPDATE WHERE lacks %q: %q", want, update)
		}
	}
	if !strings.Contains(update, `"row_version" = "row_version" + 1`) {
		t.Fatalf("the UPDATE does not advance the version beside the guard predicates: %q", update)
	}
}
