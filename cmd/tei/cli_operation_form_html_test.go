package main

import (
	"bytes"
	"strings"
	"testing"

	"tei/internal/operations"
)

func TestOperationFormHTMLDeclaredChoices(t *testing.T) {
	form := operations.OperationForm{
		Fields: []operations.FormField{
			{Name: "status", Control: "text", Values: []string{"A&B", "closed"}, Required: true},
			{Name: "optional", Control: "text", Values: []string{"open"}},
			{Name: "locked", Control: "text", Values: []string{"open"}, ReadOnly: true},
			{Name: "flag", Control: "checkbox", ReadOnly: true},
			{Name: "required_flag", Control: "checkbox", Required: true}, // unchecked is the value false
			{Name: "required_text", Control: "text", Required: true},
			{Name: "rows", Control: "detail-set", ReadOnly: true, Values: []string{"not-scalar"}},
			{Name: "plain", Control: "text"},
		},
	}
	var buf bytes.Buffer
	if err := operationFormHTML.Execute(&buf, form); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<select name="status" required><option value="" selected disabled>`,
		`<select name="optional"><option value="" selected>`,
		`<option value="A&amp;B">A&amp;B</option>`,
		`<select name="locked" disabled>`,
		`<input name="flag" type="checkbox" disabled>`,
		`<input name="required_flag" type="checkbox">`,
		`<input name="required_text" type="text" required>`,
		`<textarea name="rows" rows="4" readonly>`,
		`<input name="plain" type="text">`,
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(buf.String(), "not-scalar") {
		t.Error("detail-set must not render scalar choices")
	}
}
