package dslsurface

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"tei/internal/stdlib"
)

// Fixture attribute types must be types the product validates: a std.* name
// from the product standard library, or a type the same source declares. The
// surface once used `std.truth` for truth-bearing attributes, which the product
// does not know (truth is `std.boolean`), so a projected Workspace was refused
// by tei validate. This test keeps the fixture vocabulary aligned with the
// product stdlib.
func TestFixtureAttributeTypesAreProductTypes(t *testing.T) {
	stdTypes := map[string]bool{}
	for _, typ := range stdlib.SemanticNamespace().Types {
		stdTypes[string(typ.ID)] = true
	}

	attributeLine := regexp.MustCompile(`\battribute ([A-Za-z0-9_]+) ([A-Za-z0-9_.]+)`)
	typeLine := regexp.MustCompile(`\btype ([A-Za-z0-9_]+) from`)

	entries, err := os.ReadDir(filepath.Join("fixtures"))
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".dsl" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("fixtures", entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		declared := map[string]bool{}
		for _, match := range typeLine.FindAllStringSubmatch(string(raw), -1) {
			declared["demo."+strings.ToLower(match[1])] = true
		}
		var unknown []string
		for _, match := range attributeLine.FindAllStringSubmatch(string(raw), -1) {
			ref := match[2]
			if stdTypes[ref] || declared[ref] {
				continue
			}
			// A type declared in another fixture cannot be checked here.
			if strings.HasPrefix(ref, "std.") {
				unknown = append(unknown, entry.Name()+": "+ref+" (attribute "+match[1]+")")
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			t.Fatalf("fixture attribute types the product does not know:\n%s", strings.Join(unknown, "\n"))
		}
	}
}
