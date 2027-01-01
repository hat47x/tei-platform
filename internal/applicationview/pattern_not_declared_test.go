package applicationview_test

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// A caller that mistypes a Pattern ID gets "not found". That message alone does
// not let it recover: the ID is not derivable from what it typed. Every read
// must therefore name the Patterns the Application declares — and only that
// Application's, because the World may hold other Applications' Patterns whose
// IDs look equally plausible.
//
// The expectations are written from the fixture in this package, not from the
// reference Workspace's current declarations.
func TestAnUndeclaredPatternNamesWhatTheApplicationDeclares(t *testing.T) {
	world := browseAndDetailWorld()
	// A second Application with a plausible-looking Pattern: naming it would
	// send the caller to an ID it cannot use.
	world.Applications = append(world.Applications, application.Application{
		ID: "other_app",
		Patterns: []application.Pattern{
			{ID: "other.items_from_day", Kind: application.PatternBrowse, Data: "stock.item"},
		},
	})
	world.Semantics = append(world.Semantics, semantic.Namespace{
		ID:   "other",
		Data: []semantic.Data{{ID: "other.item", Attributes: []semantic.Attribute{{ID: "other.item.item_id", TypeRef: "std.identifier"}}}},
	})

	const requested = core.CanonicalID("stock.items_from_day")
	const app = core.CanonicalID("stock_app")

	for _, read := range []struct {
		name string
		err  func() error
	}{
		{"view", func() error { _, err := applicationview.Build(world, app, requested); return err }},
		{"browse", func() error { _, err := applicationview.BuildBrowse(world, app, requested); return err }},
		{"pattern kind", func() error { _, err := applicationview.PatternKind(world, app, requested); return err }},
		{"header detail", func() error { _, err := applicationview.BuildHeaderDetail(world, app, requested); return err }},
	} {
		t.Run(read.name, func(t *testing.T) {
			err := read.err()
			if err == nil {
				t.Fatalf("%s accepted a Pattern the Application does not declare", read.name)
			}
			message := err.Error()
			if !strings.Contains(message, string(requested)) {
				t.Fatalf("%s does not name the Pattern that was asked for: %s", read.name, message)
			}
			// The Application's own Patterns are the alternatives.
			for _, declared := range []string{"stock.item_detail", "stock.items"} {
				if !strings.Contains(message, declared) {
					t.Fatalf("%s does not name the declared Pattern %s: %s", read.name, declared, message)
				}
			}
			// Another Application's Pattern is not an alternative for this caller.
			if strings.Contains(message, "other.items_from_day") {
				t.Fatalf("%s names another Application's Pattern: %s", read.name, message)
			}
			if !strings.Contains(message, string(app)) {
				t.Fatalf("%s does not say which Application was asked: %s", read.name, message)
			}
		})
	}
}

// An Application that declares no Pattern cannot offer alternatives, so the
// message says that instead of printing an empty list.
func TestAnApplicationWithNoPatternSaysSo(t *testing.T) {
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID:   "stock",
			Data: []semantic.Data{{ID: "stock.item", Attributes: []semantic.Attribute{{ID: "stock.item.item_id", TypeRef: "std.identifier"}}}},
		}},
		Applications: []application.Application{{ID: "empty_app"}},
	}
	_, err := applicationview.BuildBrowse(world, "empty_app", "empty_app.rows")
	if err == nil {
		t.Fatal("an Application with no Pattern accepted one")
	}
	if !strings.Contains(err.Error(), "patternを宣言していません") {
		t.Fatalf("the refusal does not say the Application declares no Pattern: %v", err)
	}
	if !strings.Contains(err.Error(), "empty_app") {
		t.Fatalf("the refusal does not name the Application: %v", err)
	}
}
