package dslsurface

import (
	"fmt"
	"strconv"
	"strings"

	"tei/internal/semantic"
)

// ProjectNativeTEI writes the types and Data of one Workspace in the native
// `.tei` grammar. The authoring Markdown carries operators and rules; this
// file carries the declarations the product's authoring surface does not
// express (Type, Data, Attribute, Relation). Together they let a DSL source be
// read as a product Workspace.
//
// A declaration whose identity would change when written as a symbol is
// refused: the native grammar derives the ID from the namespace and the
// symbol, so writing a different symbol would silently rename it.
func ProjectNativeTEI(w *Workspace) (string, error) {
	var b strings.Builder
	ns := string(w.Namespace.ID)
	if ns == "" {
		return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_NAMESPACE", Message: "cannot project a source without a namespace"}}}
	}
	fmt.Fprintf(&b, "namespace %s\n", ns)

	for _, typ := range w.Namespace.Types {
		if typ.Symbol == "" || string(typ.Underlying) == "" {
			return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_TYPE", Message: fmt.Sprintf("type %s has no symbol or underlying type to project", typ.ID)}}}
		}
		if want := ns + "." + mustSegmentOr(typ.Symbol); string(typ.ID) != want {
			return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_TYPE", Message: fmt.Sprintf("type %s would be written as %s; its identity would change", typ.ID, want)}}}
		}
		fmt.Fprintf(&b, "\ntype %s from %s\n", typ.Symbol, typ.Underlying)
		if len(typ.Values) > 0 {
			quoted := make([]string, 0, len(typ.Values))
			for _, value := range typ.Values {
				quoted = append(quoted, fmt.Sprintf("%q", value))
			}
			fmt.Fprintf(&b, "  values {%s}\n", strings.Join(quoted, " "))
		}
	}

	for _, data := range w.Namespace.Data {
		if data.Symbol == "" {
			return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_DATA", Message: fmt.Sprintf("data %s has no symbol to project", data.ID)}}}
		}
		if want := ns + "." + mustSegmentOr(data.Symbol); string(data.ID) != want {
			return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_DATA", Message: fmt.Sprintf("data %s would be written as %s; its identity would change", data.ID, want)}}}
		}
		fmt.Fprintf(&b, "\ndata %s {\n", data.Symbol)
		if data.Description != "" {
			fmt.Fprintf(&b, "  description %q\n", data.Description)
		}
		if data.Display != "" {
			fmt.Fprintf(&b, "  display %q\n", data.Display)
		}
		if data.Script != "" {
			fmt.Fprintf(&b, "  script %q\n", data.Script)
		}
		for _, attr := range data.Attributes {
			line, err := projectAttribute(data, attr)
			if err != nil {
				return "", err
			}
			b.WriteString("  " + line + "\n")
		}
		for _, rel := range data.Relations {
			line, err := projectRelation(ns, data, rel)
			if err != nil {
				return "", err
			}
			b.WriteString("  " + line + "\n")
			for _, key := range rel.Keys {
				fmt.Fprintf(&b, "    key %s -> %s\n", key.SourceAttribute, key.TargetAttribute)
			}
		}
		for _, key := range data.CandidateKeys {
			fmt.Fprintf(&b, "  candidate-key %s {\n", key.Symbol)
			for _, attr := range key.Attributes {
				fmt.Fprintf(&b, "    field %s\n", attr)
			}
			fmt.Fprintf(&b, "  }\n")
		}
		for _, fd := range data.FunctionalDependencies {
			fmt.Fprintf(&b, "  functional-dependency %s {\n", fd.Symbol)
			for _, attr := range fd.Determinants {
				fmt.Fprintf(&b, "    determinant %s\n", attr)
			}
			for _, attr := range fd.Dependents {
				fmt.Fprintf(&b, "    dependent %s\n", attr)
			}
			fmt.Fprintf(&b, "  }\n")
		}
		b.WriteString("}\n")
	}
	return b.String(), nil
}

func projectAttribute(data semantic.Data, attr semantic.Attribute) (string, error) {
	if attr.Symbol == "" || string(attr.TypeRef) == "" {
		return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_ATTRIBUTE", Message: fmt.Sprintf("attribute %s has no symbol or type to project", attr.ID)}}}
	}
	if want := string(data.ID) + "." + mustSegmentOr(attr.Symbol); string(attr.ID) != want {
		return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_ATTRIBUTE", Message: fmt.Sprintf("attribute %s would be written as %s; its identity would change", attr.ID, want)}}}
	}
	line := fmt.Sprintf("attribute %s type %s", attr.Symbol, attr.TypeRef)
	if attr.Description != "" {
		line += " description " + strconv.Quote(attr.Description)
	}
	if attr.Display != "" {
		line += " display " + strconv.Quote(attr.Display)
	}
	if attr.Value != nil {
		line += " value " + strconv.Quote(*attr.Value)
	}
	if attr.Required {
		line += " required"
	}
	if attr.Immutable {
		line += " immutable"
	}
	if attr.Role != "" {
		line += " role " + attr.Role
	}
	if attr.MaxLength != nil {
		line += fmt.Sprintf(" max-length %d", *attr.MaxLength)
	}
	return line, nil
}

func projectRelation(namespace string, data semantic.Data, rel semantic.Relation) (string, error) {
	if rel.Symbol == "" || string(rel.Target) == "" || rel.Cardinality == "" {
		return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_RELATION", Message: fmt.Sprintf("relation %s has no symbol, target or cardinality to project", rel.ID)}}}
	}
	if want := string(data.ID) + "." + mustSegmentOr(rel.Symbol); string(rel.ID) != want {
		return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_RELATION", Message: fmt.Sprintf("relation %s would be written as %s; its identity would change", rel.ID, want)}}}
	}
	_ = namespace
	if rel.OnDelete != "" {
		return "", &Diagnostics{Items: []Diagnostic{{Code: "E_PROJECT_RELATION", Message: fmt.Sprintf("relation %s declares on-delete %q, which the native writer does not state", rel.ID, rel.OnDelete)}}}
	}
	return fmt.Sprintf("relation %s to %s %s", rel.Symbol, rel.Target, rel.Cardinality), nil
}
