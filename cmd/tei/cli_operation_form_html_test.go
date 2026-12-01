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
			{Name: "locked", Control: "text", Values: []string{"open"}, ReadOnly: true},
			{Name: "flag", Control: "checkbox", ReadOnly: true},
			{Name: "rows", Control: "detail-set", ReadOnly: true, Values: []string{"not-scalar"}},
			{Name: "plain", Control: "text"},
		},
	}
	var buf bytes.Buffer
	if err := operationFormHTML.Execute(&buf, form); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<select name="status" required>`,
		`<option value="" selected disabled>`,
		`<option value="A&amp;B">A&amp;B</option>`,
		`<select name="locked" disabled>`,
		`<input name="flag" type="checkbox" disabled>`,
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
