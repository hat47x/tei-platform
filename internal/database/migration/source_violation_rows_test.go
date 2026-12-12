package migration_test

import (
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/syntax"
)

// A violations declaration must survive the render round trip: the rendered
// Source is what a person keeps and edits, so dropping the declaration would
// turn a row-existence check into an unstated one.
func TestRenderSourceKeepsAViolationRowsDeclaration(t *testing.T) {
	src := `migration 20261212_110 {
    database sales_core
    recovery forward-fix
    schema sql postgres {
        CREATE TABLE public.orders (id text primary key, note text)
    }
    verify sql postgres violations {
        SELECT id FROM public.orders WHERE note IS NULL
    }
}`
	definition, err := syntax.NewParser(src).ParseMigration()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	rendered, err := migration.RenderSource(definition)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(rendered, "verify sql postgres violations {") {
		t.Fatalf("the rendered Source dropped the violations declaration:\n%s", rendered)
	}
	roundTripped, err := syntax.NewParser(rendered).ParseMigration()
	if err != nil {
		t.Fatalf("parse the rendered Source: %v", err)
	}
	if len(roundTripped.Steps) != len(definition.Steps) {
		t.Fatalf("rendered Source has %d step(s), the definition %d", len(roundTripped.Steps), len(definition.Steps))
	}
	for i := range definition.Steps {
		if roundTripped.Steps[i].Kind != definition.Steps[i].Kind ||
			roundTripped.Steps[i].Description != definition.Steps[i].Description {
			t.Fatalf("step %d round-tripped as %q/%q, was %q/%q", i+1,
				roundTripped.Steps[i].Kind, roundTripped.Steps[i].Description,
				definition.Steps[i].Kind, definition.Steps[i].Description)
		}
	}
}
