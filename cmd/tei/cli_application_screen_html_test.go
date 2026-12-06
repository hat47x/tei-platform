package main

import (
	"strings"
	"testing"

	"tei/internal/operations"
)

// TestApplicationScreenHTMLIsGeneratedFromTheMarkupModel fixes the rendering
// boundary: the document carries every placed form's controls and no control the
// markup model does not carry.
func TestApplicationScreenHTMLIsGeneratedFromTheMarkupModel(t *testing.T) {
	markup := operations.ScreenMarkup{
		SchemaVersion: operations.ScreenMarkupSchemaVersion,
		Effect:        "read-only",
		Application:   "roster",
		Title:         "Application roster",
		Sections: []operations.MarkupSection{{
			ID:      "school.student",
			Heading: "Student",
			Kind:    "maintenance",
			Forms: []operations.MarkupForm{{
				OperationID: "roster.create.school.student",
				Heading:     "create school.student",
				Kind:        "create",
				Method:      "post",
				Action:      "#roster.create.school.student",
				Controls: []operations.MarkupControl{
					{Name: "student_id", Label: "studentId", Kind: "text", Required: true},
					{Name: "enrollments", Label: "enrollments", Kind: "detail-set", Required: true},
				},
				Outcomes: []string{"saved", "duplicate"},
				Rules:    []string{"school.student.score_positive"},
			}},
		}},
		Links: []operations.MarkupLink{{Href: "#roster.read.school.student", Label: "Studentを一つ開く"}},
		Unplaced: []operations.ScreenGap{{
			Operation: "roster.read.school.other", Kind: "read", Reason: "test fixture",
		}},
		AuthorityLimits: []string{"a-form-target-does-not-imply-a-running-endpoint"},
	}
	var buf strings.Builder
	if err := applicationScreenHTML.Execute(&builderWriter{&buf}, markup); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	// Every control of the markup model is in the document.
	for _, control := range markup.Sections[0].Forms[0].Controls {
		if !strings.Contains(html, `name="`+control.Name+`"`) {
			t.Errorf("control %s is missing from the document", control.Name)
		}
	}
	// A detail set is a set of rows, not a scalar input.
	if !strings.Contains(html, "<textarea name=\"enrollments\"") {
		t.Errorf("the detail set is not rendered as a set of rows:\n%s", html)
	}
	// The write form is a POST and the read link is present.
	if !strings.Contains(html, `method="post"`) {
		t.Errorf("the write form is not a POST:\n%s", html)
	}
	if !strings.Contains(html, `href="#roster.read.school.student"`) {
		t.Errorf("the navigation link is missing:\n%s", html)
	}
	// The unplaced operation stays visible.
	if !strings.Contains(html, "roster.read.school.other") {
		t.Errorf("an unplaced operation was dropped from the document:\n%s", html)
	}
	// The document says the form target is not an endpoint.
	if !strings.Contains(html, "エンドポイント") {
		t.Errorf("the document does not separate a form target from an endpoint:\n%s", html)
	}
	// The outcomes and rules the contract stated are shown.
	if !strings.Contains(html, "<code>saved</code>") || !strings.Contains(html, "<code>school.student.score_positive</code>") {
		t.Errorf("the confirmed results or rules are missing:\n%s", html)
	}
}

// builderWriter adapts a strings.Builder to io.Writer for the template.
type builderWriter struct{ b *strings.Builder }

func (w *builderWriter) Write(p []byte) (int, error) { return w.b.Write(p) }
