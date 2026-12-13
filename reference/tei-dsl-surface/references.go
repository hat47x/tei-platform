package dslsurface

import (
	"fmt"
)

// ValidateReferences checks that a Relation target in the same namespace names
// a Data this Workspace declares. A target in another namespace is not checked:
// a Workspace may declare that Data in a source this caller did not pass, and
// the product Loader resolves it across sources. Rule subjects are checked by
// the product Loader, not here, because a rules-only source is a legitimate
// partial view whose Data may be declared in another source.
func ValidateReferences(w *Workspace) []Diagnostic {
	var diags []Diagnostic
	for _, data := range w.Namespace.Data {
		for _, rel := range data.Relations {
			if namespaceOf(string(rel.Target)) != string(w.Namespace.ID) {
				continue
			}
			if w.dataByID(string(rel.Target)) == nil {
				diags = append(diags, Diagnostic{Code: "E_RELATION_TARGET", Message: fmt.Sprintf("relation %s targets %s, which is not a declared Data", rel.ID, rel.Target)})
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
