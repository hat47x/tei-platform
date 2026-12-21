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

// Every read refuses an Application the World does not declare. That refusal is
// the only thing a caller that mistyped the ID sees, so it must name the
// Applications the World does declare; otherwise the caller has to guess an ID
// it cannot derive from what it typed.
//
// The expectations are written from the fixture this test builds.
func TestAnUndeclaredApplicationNamesWhatTheWorldDeclares(t *testing.T) {
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID:   "stock",
			Data: []semantic.Data{{ID: "stock.item", Attributes: []semantic.Attribute{{ID: "stock.item.item_id", TypeRef: "std.identifier"}}}},
		}},
		Applications: []application.Application{
			{ID: "zeta_app", Patterns: []application.Pattern{{ID: "zeta.rows", Kind: application.PatternBrowse, Data: "stock.item"}}},
			{ID: "alpha_app", Patterns: []application.Pattern{{ID: "alpha.rows", Kind: application.PatternBrowse, Data: "stock.item"}}},
		},
	}
	const requested = core.CanonicalID("missing_app")

	for _, read := range []struct {
		name string
		err  func() error
	}{
		{"view", func() error { _, err := applicationview.Build(world, requested, "zeta.rows"); return err }},
		{"browse", func() error { _, err := applicationview.BuildBrowse(world, requested, "zeta.rows"); return err }},
		{"pattern kind", func() error { _, err := applicationview.PatternKind(world, requested, "zeta.rows"); return err }},
		{"header detail", func() error { _, err := applicationview.BuildHeaderDetail(world, requested, "zeta.rows"); return err }},
	} {
		t.Run(read.name, func(t *testing.T) {
			err := read.err()
			if err == nil {
				t.Fatalf("%s accepted an Application the World does not declare", read.name)
			}
			message := err.Error()
			if !strings.Contains(message, string(requested)) {
				t.Fatalf("%s does not name the Application that was asked for: %s", read.name, message)
			}
			// Both declared Applications are alternatives, sorted.
			for _, declared := range []string{"alpha_app", "zeta_app"} {
				if !strings.Contains(message, declared) {
					t.Fatalf("%s does not name the declared Application %s: %s", read.name, declared, message)
				}
			}
			// The declared order is alphabetical, so the message is stable.
			if strings.Index(message, "alpha_app") > strings.Index(message, "zeta_app") {
				t.Fatalf("%s lists the Applications out of order: %s", read.name, message)
			}
		})
	}
}

// A World with no Application cannot offer alternatives, so the refusal says
// that instead of printing an empty list.
func TestAWorldWithNoApplicationSaysSo(t *testing.T) {
	world := ir.World{}
	_, err := applicationview.BuildBrowse(world, "anything", "anything.rows")
	if err == nil {
		t.Fatal("a World with no Application accepted one")
	}
	if !strings.Contains(err.Error(), "workspaceはapplicationを宣言していません") {
		t.Fatalf("the refusal does not say the World declares no Application: %v", err)
	}
}
