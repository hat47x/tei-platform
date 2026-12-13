package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/semantic"
)

// Every attribute option the native grammar states is lowered and written back.
// The product Loader must read the same Attribute values from the projection.
func TestAttributeModifiersRoundTripThroughTheProductLoader(t *testing.T) {
	src := `namespace sales
type OrderId from std.identifier
data OrderLine
  attribute orderLineId std.integer description "明細ID" display "明細" value "0" required immutable role key max-length 20
  attribute quantity std.decimal
`
	w, err := lowerSource(t, src)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}

	temp := t.TempDir()
	manifest := "workspace: p04_modifiers\nformatVersion: 1\nsources:\n  - semantic\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	product, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	a, _ := json.Marshal(w.Namespace.Data)
	b, _ := json.Marshal(product.Namespace.Data)
	if string(a) != string(b) {
		t.Fatalf("attribute modifiers differ:\n surface: %s\n product: %s", a, b)
	}
	if len(w.Namespace.Data) != 1 || len(w.Namespace.Data[0].Attributes) == 0 {
		t.Fatalf("data = %+v", w.Namespace.Data)
	}
	var first semantic.Attribute
	for _, attr := range w.Namespace.Data[0].Attributes {
		if attr.Symbol == "orderLineId" {
			first = attr
		}
	}
	if first.Value == nil || *first.Value != "0" || first.Role != "key" || !first.Immutable || first.MaxLength == nil || *first.MaxLength != 20 {
		t.Fatalf("modifiers = %+v", first)
	}
	if first.Description != "明細ID" || first.Display != "明細" {
		t.Fatalf("text modifiers = %+v", first)
	}
}
