package dslsurface

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// The surface is not a second meaning source: for the same projected native
// source, the declarations this package lowers and the declarations the product
// parser reads must agree. Rules are projected separately (as authoring
// Markdown) and are compared by TestLoweredRulesMatchTheProductWorkspaceLoader,
// so here the declaration level (types, data, attributes, relations, keys) is
// compared.
func TestDeclarationsAgreeWithTheProductParser(t *testing.T) {
	definitionPath := filepath.Join("fixtures", "workspace-one-concept", "semantic", "demo", "definitions.tei")
	native, err := os.ReadFile(definitionPath)
	if err != nil {
		t.Fatalf("read definitions: %v", err)
	}
	parsed, err := syntax.NewParser(string(native)).ParseSemanticFile()
	if err != nil {
		t.Fatalf("product parser: %v", err)
	}

	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	assertSameDeclarations(t, w.Namespace, parsed)
}

// The integration fixture uses a macro-generated Data, so the same agreement is
// checked there too: what the macro expands to and what the product parser reads
// from the projection must be the same declarations.
func TestIntegrationDeclarationsAgreeWithTheProductParser(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "integration.demo.dsl"))
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("native: %v", err)
	}
	parsed, err := syntax.NewParser(native).ParseSemanticFile()
	if err != nil {
		t.Fatalf("product parser: %v", err)
	}
	assertSameDeclarations(t, w.Namespace, parsed)
}

func assertSameDeclarations(t *testing.T, surface, product semantic.Namespace) {
	t.Helper()
	surfaceFacts := declarationFacts(t, surface)
	productFacts := declarationFacts(t, product)
	if strings.Join(surfaceFacts, "\n") != strings.Join(productFacts, "\n") {
		t.Fatalf("declarations differ:\n--- surface ---\n%s\n--- product ---\n%s",
			strings.Join(surfaceFacts, "\n"), strings.Join(productFacts, "\n"))
	}
}

// declarationFacts renders the declaration-level facts in one canonical,
// order-independent form so two readings can be compared as text.
func declarationFacts(t *testing.T, ns semantic.Namespace) []string {
	t.Helper()
	var facts []string
	for _, typ := range ns.Types {
		facts = append(facts, "type "+string(typ.ID)+" values="+strings.Join(typ.Values, ","))
	}
	for _, data := range ns.Data {
		facts = append(facts, "data "+string(data.ID))
		for _, attr := range data.Attributes {
			facts = append(facts, "attribute "+string(attr.ID)+" type="+string(attr.TypeRef))
		}
		for _, rel := range data.Relations {
			facts = append(facts, "relation "+string(rel.ID)+" target="+string(rel.Target)+" cardinality="+string(rel.Cardinality))
		}
		for _, key := range data.CandidateKeys {
			var attrs []string
			for _, attr := range key.Attributes {
				attrs = append(attrs, string(attr))
			}
			sort.Strings(attrs)
			facts = append(facts, "key "+string(key.ID)+" attributes="+strings.Join(attrs, ","))
		}
	}
	sort.Strings(facts)
	return facts
}
