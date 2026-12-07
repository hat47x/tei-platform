package reportmedia_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// applyDocument is a document whose field and table column a template could
// require.
func applyDocument() reportmedia.Document {
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "apply",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header", Fields: []reportmedia.Field{
				{Label: "orderId", Value: reportmedia.Value("1001")},
			}},
			{Heading: "Detail", Table: &reportmedia.Table{
				Columns: []string{"itemCode"},
			}},
		},
	}
}

// A document that carries every required field satisfies its template, and the
// satisfied list names them.
func TestCheckTemplateSatisfiesTheRequiredFields(t *testing.T) {
	semantics := reportmedia.TemplateSemantics{
		Name:     "a4v1",
		Required: []string{"orderId", "itemCode"},
	}
	check := reportmedia.CheckTemplate(applyDocument(), semantics)
	if !check.OK() {
		t.Fatalf("check = %+v", check)
	}
	if len(check.Satisfied) != 2 {
		t.Fatalf("satisfied = %v", check.Satisfied)
	}
	if len(check.Missing) != 0 {
		t.Fatalf("missing = %v", check.Missing)
	}
	if err := reportmedia.AssertTemplate(applyDocument(), semantics); err != nil {
		t.Fatal(err)
	}
}

// A document that lacks a required field does not satisfy its template, and
// the refusal names the field. A reader would otherwise see a required item
// printed as missing without knowing whether the business had no value or the
// report forgot to fetch one.
func TestCheckTemplateNamesTheMissingField(t *testing.T) {
	semantics := reportmedia.TemplateSemantics{
		Name:     "a4v1",
		Required: []string{"orderId", "customerName"},
	}
	check := reportmedia.CheckTemplate(applyDocument(), semantics)
	if check.OK() {
		t.Fatal("a document missing a required field satisfied the template")
	}
	if len(check.Missing) != 1 || check.Missing[0] != "customerName" {
		t.Fatalf("missing = %v", check.Missing)
	}
	err := reportmedia.AssertTemplate(applyDocument(), semantics)
	if !errors.Is(err, reportmedia.ErrTemplateNotSatisfied) {
		t.Fatalf("err = %v, want ErrTemplateNotSatisfied", err)
	}
	if !contains(err.Error(), "customerName") {
		t.Fatalf("the refusal does not name the field: %v", err)
	}
}

// A field the asset shows that the document does not carry is reported as
// unknown, because the layout naming it is a fact the reader should see. It is
// not a refusal, because the field is not required.
func TestCheckTemplateReportsUnknownShownFields(t *testing.T) {
	semantics := reportmedia.TemplateSemantics{
		Name:   "a4v1",
		Fields: []string{"orderId", "shippedOn"},
	}
	check := reportmedia.CheckTemplate(applyDocument(), semantics)
	if len(check.Unknown) != 1 || check.Unknown[0] != "shippedOn" {
		t.Fatalf("unknown = %v", check.Unknown)
	}
}

// A field that is both shown and required and carried appears as satisfied, not
// as unknown.
func TestCheckTemplateDoesNotDoubleCountACarriedRequiredField(t *testing.T) {
	semantics := reportmedia.TemplateSemantics{
		Name:     "a4v1",
		Fields:   []string{"orderId"},
		Required: []string{"orderId"},
	}
	check := reportmedia.CheckTemplate(applyDocument(), semantics)
	if !check.OK() {
		t.Fatalf("check = %+v", check)
	}
	if len(check.Satisfied) != 1 || len(check.Unknown) != 0 {
		t.Fatalf("check = %+v", check)
	}
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}

// A field the document carried that the layout does not show is a loss. The
// reader sees fewer items than the report carried, so the loss is named rather
// than left to be discovered by comparing the report with the data.
func TestCheckTemplateNamesALostField(t *testing.T) {
	document := applyDocument()
	// The document carries a second field the template does not show.
	document.Sections[0].Fields = append(document.Sections[0].Fields,
		reportmedia.Field{Label: "externalId", Value: reportmedia.Value("X-1")})
	semantics := reportmedia.TemplateSemantics{
		Name:   "a4v1",
		Fields: []string{"orderId", "itemCode"},
	}
	check := reportmedia.CheckTemplate(document, semantics)
	if len(check.Lost) != 1 || check.Lost[0] != "externalId" {
		t.Fatalf("lost = %v", check.Lost)
	}
	// The lost field is not reported as unknown: unknown is what the layout
	// names that the document does not carry, which is the other direction.
	for _, name := range check.Unknown {
		if name == "externalId" {
			t.Fatalf("a lost field was also reported as unknown: %v", check.Unknown)
		}
	}
	if err := reportmedia.AssertTemplate(document, semantics); err != nil {
		t.Fatal(err)
	}
}

// A loss is named once, even when the same label appears in a field and a
// table column.
func TestCheckTemplateNamesALostFieldOnce(t *testing.T) {
	document := applyDocument()
	document.Sections[0].Fields = append(document.Sections[0].Fields,
		reportmedia.Field{Label: "externalId", Value: reportmedia.Value("X-1")})
	document.Sections[1].Table.Columns = append(document.Sections[1].Table.Columns, "externalId")
	semantics := reportmedia.TemplateSemantics{
		Name:   "a4v1",
		Fields: []string{"orderId", "itemCode"},
	}
	check := reportmedia.CheckTemplate(document, semantics)
	if len(check.Lost) != 1 {
		t.Fatalf("lost = %v, want one entry", check.Lost)
	}
}
