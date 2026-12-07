package reportmedia_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// templateAssetFor is the asset the semantics tests read. Its fingerprint is
// computed from the bytes so the semantics and the bytes cannot drift apart.
func templateAssetFor(t *testing.T, content string) reportmedia.TemplateAsset {
	t.Helper()
	return reportmedia.TemplateAsset{
		Name:        "a4v1",
		Path:        "templates/a4v1.json",
		Fingerprint: reportmedia.FingerprintOf([]byte(content)),
		Format:      "json",
	}
}

// The semantics list the fields the asset shows, in the order the asset states
// them. A reader of the report can read the layout without opening the asset.
func TestTemplateSemanticsListTheFieldsInOrder(t *testing.T) {
	content := `{"fields":["orderId","customerId","status"],"required":["orderId"]}`
	asset := templateAssetFor(t, content)
	semantics, err := reportmedia.TemplateSemanticsOf(asset, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(semantics.Fields) != 3 {
		t.Fatalf("fields = %v", semantics.Fields)
	}
	if semantics.Fields[0] != "orderId" || semantics.Fields[1] != "customerId" || semantics.Fields[2] != "status" {
		t.Fatalf("fields out of order: %v", semantics.Fields)
	}
	if len(semantics.Required) != 1 || semantics.Required[0] != "orderId" {
		t.Fatalf("required = %v", semantics.Required)
	}
	if semantics.Fingerprint != asset.Fingerprint {
		t.Fatalf("fingerprint = %q, want %q", semantics.Fingerprint, asset.Fingerprint)
	}
}

// The semantics and the bytes cannot drift apart: reading semantics from bytes
// other than the ones the workspace recorded is refused.
func TestTemplateSemanticsRefuseBytesThatDoNotMatchTheFingerprint(t *testing.T) {
	asset := templateAssetFor(t, `{"fields":["orderId"]}`)
	other := []byte(`{"fields":["otherId"]}`)
	_, err := reportmedia.TemplateSemanticsOf(asset, other)
	if !errors.Is(err, reportmedia.ErrUnsupportedTemplate) {
		t.Fatalf("err = %v, want ErrUnsupportedTemplate", err)
	}
	if !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("the refusal does not name the fingerprint: %v", err)
	}
}

// An asset that requires a field it never shows would make the report
// impossible to fill, so it is refused rather than accepted.
func TestTemplateSemanticsRefuseARequiredFieldThatIsNeverShown(t *testing.T) {
	content := `{"fields":["orderId"],"required":["customerName"]}`
	asset := templateAssetFor(t, content)
	_, err := reportmedia.TemplateSemanticsOf(asset, []byte(content))
	if !errors.Is(err, reportmedia.ErrUnsupportedTemplate) {
		t.Fatalf("err = %v, want ErrUnsupportedTemplate", err)
	}
	if !strings.Contains(err.Error(), "never shows it") {
		t.Fatalf("the refusal does not name the impossible requirement: %v", err)
	}
}

// Bytes that are not a JSON object are refused rather than guessed at, and the
// refusal says the asset is not readable rather than that the report is empty.
func TestTemplateSemanticsRefuseBytesThatAreNotAJSONObject(t *testing.T) {
	content := "this is not json"
	asset := templateAssetFor(t, content)
	_, err := reportmedia.TemplateSemanticsOf(asset, []byte(content))
	if !errors.Is(err, reportmedia.ErrUnsupportedTemplate) {
		t.Fatalf("err = %v, want ErrUnsupportedTemplate", err)
	}
	if !strings.Contains(err.Error(), "not a JSON object") {
		t.Fatalf("the refusal does not name the format: %v", err)
	}
}

// An asset that states no fields still states something: the layout is not
// field-driven. That is accepted, not refused.
func TestTemplateSemanticsAcceptAnAssetWithoutFieldArrays(t *testing.T) {
	content := `{"page":"A4","orientation":"portrait"}`
	asset := templateAssetFor(t, content)
	semantics, err := reportmedia.TemplateSemanticsOf(asset, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(semantics.Fields) != 0 || len(semantics.Required) != 0 {
		t.Fatalf("semantics = %+v, want empty", semantics)
	}
}

// An array that carries a value that is not a name is refused: putting an
// invented name into the document would mislead the reader.
func TestTemplateSemanticsRefuseAnArrayWithANonName(t *testing.T) {
	content := `{"fields":["orderId",42]}`
	asset := templateAssetFor(t, content)
	_, err := reportmedia.TemplateSemanticsOf(asset, []byte(content))
	if !errors.Is(err, reportmedia.ErrUnsupportedTemplate) {
		t.Fatalf("err = %v, want ErrUnsupportedTemplate", err)
	}
	if !strings.Contains(err.Error(), "not a name") {
		t.Fatalf("the refusal does not name the non-name: %v", err)
	}
}
