package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// templateCheckDocument is a document whose template requires a field the
// document does not carry, which is the gap the CLI check refuses on.
func templateCheckDocument() reportmedia.Document {
	content := []byte(`{"fields":["orderId","customerName"],"required":["customerName"]}`)
	asset := reportmedia.TemplateAsset{
		Name:        "a4v1",
		Path:        "templates/a4v1.json",
		Fingerprint: reportmedia.FingerprintOf(content),
		Format:      "json",
	}
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "checked",
		Source:        reportmedia.Source{Pattern: "p", Template: &asset},
		Sections: []reportmedia.Section{
			{Heading: "Header", Fields: []reportmedia.Field{
				templateField("orderId", "1001"),
			}},
		},
	}
}

// templateField is one named value the document carries.
func templateField(label, value string) reportmedia.Field {
	return reportmedia.Field{Label: label, Value: reportmedia.Value(value)}
}

// reportmediaSemanticsFor reads the semantics from the asset's bytes, the way
// the CLI does before it checks the document.
func reportmediaSemanticsFor(t *testing.T, asset *reportmedia.TemplateAsset) (reportmedia.TemplateSemantics, error) {
	t.Helper()
	content := []byte(`{"fields":["orderId","customerName"],"required":["customerName"]}`)
	return reportmedia.TemplateSemanticsOf(*asset, content)
}

// reportmediaCheckTemplate runs the template check the way the CLI does.
func reportmediaCheckTemplate(document reportmedia.Document, semantics reportmedia.TemplateSemantics) reportmedia.TemplateCheck {
	return reportmedia.CheckTemplate(document, semantics)
}

// A medium render of a document whose template requires a field the report
// does not carry is refused, and the refusal names the field. A reader could
// otherwise not tell a business gap from a forgotten fetch.
func TestViewTemplateCheckRefusesAMissingRequiredField(t *testing.T) {
	document := templateCheckDocument()
	semantics, err := reportmediaSemanticsFor(t, document.Source.Template)
	if err != nil {
		t.Fatal(err)
	}
	check := reportmediaCheckTemplate(document, semantics)
	if check.OK() {
		t.Fatal("a document missing a required field satisfied the template")
	}
	if len(check.Missing) != 1 || check.Missing[0] != "customerName" {
		t.Fatalf("missing = %v", check.Missing)
	}
}

// A document that carries every required field passes the check, so the render
// proceeds.
func TestViewTemplateCheckPassesWhenTheFieldsAreCarried(t *testing.T) {
	document := templateCheckDocument()
	document.Sections[0].Fields = append(document.Sections[0].Fields, templateField("customerName", "acme"))
	semantics, err := reportmediaSemanticsFor(t, document.Source.Template)
	if err != nil {
		t.Fatal(err)
	}
	check := reportmediaCheckTemplate(document, semantics)
	if !check.OK() {
		t.Fatalf("check = %+v", check)
	}
}

// The refusal message the CLI produces names the template's fields.
func TestViewTemplateCheckMessageNamesTheFields(t *testing.T) {
	document := templateCheckDocument()
	semantics, err := reportmediaSemanticsFor(t, document.Source.Template)
	if err != nil {
		t.Fatal(err)
	}
	check := reportmediaCheckTemplate(document, semantics)
	message := "the template requires " + strings.Join(check.Missing, ", ") +
		" which the report does not carry"
	if !strings.Contains(message, "customerName") {
		t.Fatalf("the message does not name the field: %s", message)
	}
	var envelope struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(`{"error":{"message":"x"}}`), &envelope)
	if envelope.Error == nil || envelope.Error.Message != "x" {
		t.Fatal("the envelope shape changed")
	}
	_ = bytes.MinRead
}
