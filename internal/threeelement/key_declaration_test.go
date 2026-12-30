package threeelement

import (
	"slices"
	"testing"
)

// The severity of each way compositeKey and the attribute key flags can
// disagree, and the declarations that must stay clean (#5844).
func TestKeyDeclarationDiagnostics(t *testing.T) {
	text := func(id string, key, nullable bool) DataAttribute {
		return DataAttribute{ID: id, Name: id, Type: "text", Key: key, Nullable: nullable}
	}
	for _, probe := range []struct {
		name       string
		attributes []DataAttribute
		composite  []string
		ok         bool
		want       []string
	}{
		{"duplicate member", []DataAttribute{text("a", false, false)}, []string{"a", "a"}, false, []string{"error:COMPOSITE_KEY_DUPLICATE_ATTRIBUTE"}},
		{"different sets", []DataAttribute{text("a", true, false), text("b", false, false)}, []string{"a", "b"}, true, []string{"warning:KEY_DECLARATION_MISMATCH"}},
		{"nullable member of compositeKey", []DataAttribute{text("a", false, true)}, []string{"a"}, true, []string{"warning:NULLABLE_KEY_ATTRIBUTE"}},
		{"flags only", []DataAttribute{text("a", true, false)}, nil, true, nil},
		{"compositeKey only", []DataAttribute{text("a", false, false)}, []string{"a"}, true, nil},
		{"same set, other order", []DataAttribute{text("a", true, false), text("b", true, false)}, []string{"b", "a"}, true, nil},
	} {
		m := NewThreeElementModel("probe", "Probe")
		m.DataElements = []DataElement{{ID: "d1", Name: "D1", Attributes: probe.attributes, CompositeKey: probe.composite}}
		report := ValidateModel(m)
		var got []string
		for _, diagnostic := range report.Diagnostics {
			got = append(got, diagnostic.Severity+":"+diagnostic.Code)
		}
		if report.OK != probe.ok || !slices.Equal(got, probe.want) {
			t.Errorf("%s: ok=%v %v, want ok=%v %v", probe.name, report.OK, got, probe.ok, probe.want)
		}
	}
}
