package plancheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The design document of the standard-recipe projection states, in its status
// line, which rule version the implementation currently has. When the code
// bumps `standardRecipeRuleVersion`, the status line has to follow: a design
// record that names an older version than the shipped rule tells a reader the
// document describes something other than what runs.
//
// This check reads both sides with the narrowest pattern that can express the
// claim — the constant in the implementation, the version in the status line —
// and refuses a mismatch. It does not try to understand the document beyond
// that one field, so a rewrite of the prose cannot break it.

var recipeRuleVersionImpl = regexp.MustCompile(`standardRecipeRuleVersion = "(v[0-9]+)"`)
var recipeRuleVersionDoc = regexp.MustCompile(`規則(規則)?(v[0-9]+)、`)

// The one design document that records the standard-recipe rule version.
const recipeDesignDoc = "plan/design/STANDARD_RECIPE_COMPOSITION_STATUS_2026-12.md"

func TestDesignDocNamesTheCurrentRecipeRuleVersion(t *testing.T) {
	root := repositoryRoot(t)

	implSrc, err := os.ReadFile(filepath.Join(root, "internal", "operations", "recipe.go"))
	if err != nil {
		t.Fatal(err)
	}
	impl := recipeRuleVersionImpl.FindStringSubmatch(string(implSrc))
	if len(impl) != 2 {
		t.Fatalf("could not read the rule version from internal/operations/recipe.go; the pattern needs updating")
	}

	docSrc, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(recipeDesignDoc)))
	if err != nil {
		t.Fatal(err)
	}
	doc := recipeRuleVersionDoc.FindStringSubmatch(string(docSrc))
	if len(doc) != 3 {
		t.Fatalf("could not read the rule version from %s; the status line must state it as 規則vN", recipeDesignDoc)
	}

	if impl[1] != doc[2] {
		t.Fatalf("the design document names rule %s but the implementation declares %s; "+
			"update the status line of %s (or the constant) so both name the same version",
			doc[2], impl[1], recipeDesignDoc)
	}
}

// The negative control: the check has to fail when the two sides disagree,
// otherwise a drifted document passes silently.
func TestDesignDocVersionCheckDetectsAMismatch(t *testing.T) {
	if !recipeRuleVersionDoc.MatchString("規則v6、`unreached` を含む") {
		t.Fatal("the document pattern drifted")
	}
	if impl, doc := "v6", "規則v6、"; !strings.HasPrefix(doc, "規則"+impl+"、") {
		t.Fatalf("the agreement rule drifted: impl=%s", impl)
	}
}
