package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/screenhtml"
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
	rendered, renderErr := screenhtml.Render(markup)
	if renderErr != nil {
		t.Fatalf("render: %v", renderErr)
	}
	html := string(rendered)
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

// The generated screen must preserve the operation-form choices and read-only
// controls. In particular, a required choice must not be silently selected.
func TestApplicationScreenHTMLDeclaredChoices(t *testing.T) {
	markup := sampleMarkup()
	markup.Sections[0].Forms[1].Controls = []operations.MarkupControl{
		{Name: "status", Kind: "text", Values: []string{"A&B", "closed"}, Required: true},
		{Name: "optional", Kind: "text", Values: []string{"open"}},
		{Name: "locked", Kind: "text", Values: []string{"open"}, ReadOnly: true},
		{Name: "flag", Kind: "checkbox", ReadOnly: true},
		{Name: "editable_flag", Kind: "checkbox"},
		{Name: "required_flag", Kind: "checkbox", Required: true}, // unchecked is the value false
		{Name: "required_text", Kind: "text", Required: true},
		{Name: "rows", Kind: "detail-set", ReadOnly: true, Values: []string{"not-scalar"}},
		{Name: "plain", Kind: "text"},
		{Name: "locked_text", Kind: "text", ReadOnly: true},
	}
	rendered, err := screenhtml.Render(markup)
	if err != nil {
		t.Fatal(err)
	}
	html := string(rendered)
	for _, want := range []string{
		`<select name="status" required><option value="" selected disabled>`,
		`<select name="optional"><option value="" selected>`,
		`<option value="A&amp;B">A&amp;B</option>`,
		`<select name="locked" disabled>`,
		`<input name="flag" type="checkbox" disabled>`,
		`<input name="editable_flag" type="checkbox">`,
		`<input name="required_flag" type="checkbox">`,
		`<input name="required_text" type="text" required>`,
		`<textarea name="rows" rows="4" readonly>`,
		`<input name="plain" type="text">`,
		`<input name="locked_text" type="text" readonly>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(html, "not-scalar") {
		t.Error("detail-set must not render scalar choices")
	}
}

// builderWriter adapts a strings.Builder to io.Writer for the template.
type builderWriter struct{ b *strings.Builder }

func (w *builderWriter) Write(p []byte) (int, error) { return w.b.Write(p) }

// sampleMarkup is the smallest markup that carries both a read form and a write
// form, used by the command-base tests.
func sampleMarkup() operations.ScreenMarkup {
	return operations.ScreenMarkup{
		SchemaVersion: operations.ScreenMarkupSchemaVersion,
		Effect:        "read-only",
		Application:   "roster",
		Title:         "Application roster",
		Sections: []operations.MarkupSection{{
			ID:      "school.course",
			Heading: "Course",
			Kind:    "maintenance",
			Forms: []operations.MarkupForm{
				{OperationID: "roster.read.school.course", Method: "get", Action: "#roster.read.school.course"},
				{OperationID: "roster.save_collection.school.course", Method: "post", Action: "#roster.save_collection.school.course"},
			},
		}},
		AuthorityLimits: []string{"a-form-target-does-not-imply-a-running-endpoint"},
	}
}

// TestCommandBaseRewritesFormTargetsAndKeepsTheAuthorityLimit fixes the address
// rewrite: a deployment-supplied base replaces the operation anchors, and the
// document still says a form target is not a running endpoint.
func TestCommandBaseRewritesFormTargetsAndKeepsTheAuthorityLimit(t *testing.T) {
	markup := sampleMarkup()
	rewritten := operations.WithCommandBase(markup, "https://host.example/command/")

	for _, form := range rewritten.Sections[0].Forms {
		want := "https://host.example/command/" + form.OperationID
		if form.Action != want {
			t.Fatalf("form %s action=%q, want %q", form.OperationID, form.Action, want)
		}
	}
	// The input is not mutated: a caller that keeps the anchor document still has it.
	for _, form := range markup.Sections[0].Forms {
		if form.Action != "#"+form.OperationID {
			t.Fatalf("applyCommandBase mutated its input: %q", form.Action)
		}
	}
	if len(rewritten.AuthorityLimits) != 1 ||
		rewritten.AuthorityLimits[0] != "a-form-target-does-not-imply-a-running-endpoint" {
		t.Fatalf("the authority limit was dropped by the rewrite: %v", rewritten.AuthorityLimits)
	}
}

// TestCommandBaseAbsentKeepsTheOperationAnchors fixes the no-deployment shape:
// without a base the document is the one a reader opens with no server.
func TestCommandBaseAbsentKeepsTheOperationAnchors(t *testing.T) {
	markup := sampleMarkup()
	for _, base := range []string{"", "/"} {
		kept := operations.WithCommandBase(markup, base)
		for _, form := range kept.Sections[0].Forms {
			if form.Action != "#"+form.OperationID {
				t.Fatalf("base %q rewrote the action to %q", base, form.Action)
			}
		}
	}
}

// TestApplicationScreenCLICommandBaseReachesTheGeneratedDocument fixes the CLI
// flag end to end: -command-base changes every form action in the written
// document, and the same invocation without it writes the anchors.
func TestApplicationScreenCLICommandBaseReachesTheGeneratedDocument(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace")

	withBase := filepath.Join(t.TempDir(), "screen-base.html")
	if err := runApplicationScreenCommand(workspace, "roster", "html", withBase, "https://deploy.example/command"); err != nil {
		t.Fatalf("html with command base: %v", err)
	}
	withBytes, err := os.ReadFile(withBase)
	if err != nil {
		t.Fatal(err)
	}
	action := regexp.MustCompile(`action="([^"]+)"`)
	ids := regexp.MustCompile(`<form method="[a-z]+" action="[^"]+" id="([^"]+)"`)
	formIDs := ids.FindAllStringSubmatch(string(withBytes), -1)
	if len(formIDs) == 0 {
		t.Fatalf("the document carries no form")
	}
	actions := action.FindAllStringSubmatch(string(withBytes), -1)
	if len(actions) != len(formIDs) {
		t.Fatalf("every form must have one action: %d actions, %d forms", len(actions), len(formIDs))
	}
	for i, match := range actions {
		want := "https://deploy.example/command/" + formIDs[i][1]
		if match[1] != want {
			t.Fatalf("form %d action=%q, want %q", i, match[1], want)
		}
	}

	withoutBase := filepath.Join(t.TempDir(), "screen-anchor.html")
	if err := runApplicationScreenCommand(workspace, "roster", "html", withoutBase, ""); err != nil {
		t.Fatalf("html without command base: %v", err)
	}
	withoutBytes, err := os.ReadFile(withoutBase)
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range action.FindAllStringSubmatch(string(withoutBytes), -1) {
		if !strings.HasPrefix(match[1], "#") {
			t.Fatalf("without a base the action must stay an anchor: %q", match[1])
		}
	}
}
