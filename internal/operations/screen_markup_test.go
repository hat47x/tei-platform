package operations

import (
	"strings"
	"testing"
)

// TestScreenMarkupIsGeneratedFromFormsOnly fixes U8's generation step: the markup
// model carries every placed form with a method and action decided by its kind,
// and nothing that no operation form states.
func TestScreenMarkupIsGeneratedFromFormsOnly(t *testing.T) {
	screen, err := BuildApplicationScreen(collectionTestWorld(true), "order_entry")
	if err != nil {
		t.Fatalf("build the application screen: %v", err)
	}
	markup := BuildScreenMarkup(screen)
	if markup.SchemaVersion != "tei.operations.screen-markup/v0" {
		t.Fatalf("schemaVersion=%q", markup.SchemaVersion)
	}
	if markup.Effect != "read-only" {
		t.Fatalf("effect=%q", markup.Effect)
	}
	if len(markup.Sections) != len(screen.Screens) {
		t.Fatalf("sections=%d screens=%d", len(markup.Sections), len(screen.Screens))
	}
	for i, section := range markup.Sections {
		if len(section.Forms) != len(screen.Screens[i].Operations) {
			t.Fatalf("section %d forms=%d", i, len(section.Forms))
		}
		for _, form := range section.Forms {
			if form.OperationID == "" || form.Heading == "" {
				t.Fatalf("a form has no identity: %+v", form)
			}
			// A write form is a POST; a read is a GET. Nothing else is assumed.
			wantMethod := "get"
			switch form.Kind {
			case "create", "update", "save_collection":
				wantMethod = "post"
			}
			if form.Method != wantMethod {
				t.Fatalf("%s (%s) method=%q, want %q", form.OperationID, form.Kind, form.Method, wantMethod)
			}
			if form.Action == "" {
				t.Fatalf("%s has no action", form.OperationID)
			}
			for _, control := range form.Controls {
				if control.Name == "" || control.Label == "" || control.Kind == "" {
					t.Fatalf("%s has an incomplete control: %+v", form.OperationID, control)
				}
			}
		}
	}
	// The markup states that a form target is not a running endpoint.
	found := false
	for _, limit := range markup.AuthorityLimits {
		if limit == "a-form-target-does-not-imply-a-running-endpoint" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the markup does not separate a form target from an endpoint: %v", markup.AuthorityLimits)
	}
}

// TestScreenMarkupKeepsUnplacedOperationsVisible fixes the fail-closed side: an
// operation the placement could not place stays visible in the generated markup.
func TestScreenMarkupKeepsUnplacedOperationsVisible(t *testing.T) {
	screen := ApplicationScreen{
		SchemaVersion: ApplicationScreenSchemaVersion,
		Effect:        "read-only",
		Application:   "order_entry",
		Screens:       []DataScreen{},
		Unplaced: []ScreenGap{{
			Operation: "order_entry.read.sales.order",
			Kind:      "read",
			Reason:    "test fixture",
		}},
	}
	markup := BuildScreenMarkup(screen)
	if len(markup.Unplaced) != 1 || markup.Unplaced[0].Operation != "order_entry.read.sales.order" {
		t.Fatalf("an unplaced operation was dropped: %+v", markup.Unplaced)
	}
	if len(markup.Sections) != 0 {
		t.Fatalf("an empty placement produced sections: %+v", markup.Sections)
	}
}

// TestScreenMarkupLinksComeFromTransitions fixes the other mapping: generated links
// are the derived transitions, not a second guess at navigation.
func TestScreenMarkupLinksComeFromTransitions(t *testing.T) {
	screen, err := BuildApplicationScreen(collectionTestWorld(true), "order_entry")
	if err != nil {
		t.Fatalf("build the application screen: %v", err)
	}
	markup := BuildScreenMarkup(screen)
	if len(markup.Links) != len(screen.Navigation) {
		t.Fatalf("links=%d navigation=%d", len(markup.Links), len(screen.Navigation))
	}
	for _, link := range markup.Links {
		if !strings.HasPrefix(link.Href, "#") {
			t.Fatalf("link href=%q does not point at an operation anchor", link.Href)
		}
		if link.Label == "" {
			t.Fatalf("link %q has no label", link.Href)
		}
	}
}
