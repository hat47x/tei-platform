package dslsurface

import (
	"fmt"
)

// ValidateReferences checks the references a declaration states inside this
// Workspace: a Relation target in the same namespace must name a declared Data,
// and an Attribute's type reference in the same namespace must name a declared
// Type. `std.*` is the standard type namespace and is not declared per
// Workspace. A reference into another namespace is not checked: a Workspace may
// declare it in a source this caller did not pass, and the product Loader
// resolves it across sources. Rule subjects are checked by the product Loader,
// not here, because a rules-only source is a legitimate partial view.
func ValidateReferences(w *Workspace) []Diagnostic {
	var diags []Diagnostic
	types := map[string]bool{}
	for _, t := range w.Namespace.Types {
		types[string(t.ID)] = true
	}
	for _, data := range w.Namespace.Data {
		for _, rel := range data.Relations {
			if namespaceOf(string(rel.Target)) != string(w.Namespace.ID) {
				continue
			}
			if w.dataByID(string(rel.Target)) == nil {
				diags = append(diags, Diagnostic{Code: "E_RELATION_TARGET", Message: fmt.Sprintf("relation %s targets %s, which is not a declared Data", rel.ID, rel.Target)})
			}
		}
		for _, attr := range data.Attributes {
			if namespaceOf(string(attr.TypeRef)) != string(w.Namespace.ID) {
				continue
			}
			if !types[string(attr.TypeRef)] {
				diags = append(diags, Diagnostic{Code: "E_TYPE_UNKNOWN", Message: fmt.Sprintf("attribute %s has type %s, which is not a declared Type", attr.ID, attr.TypeRef)})
			}
		}
	}
	return diags
}

func namespaceOf(id string) string {
	for i := 0; i < len(id); i++ {
		if id[i] == '.' {
			return id[:i]
		}
	}
	return ""
}
