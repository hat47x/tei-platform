package plancheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// docs/status.md is the implementation-status document other sessions read to
// see what works. The standard-recipe projection therefore needs its own row
// there, and that row has to keep two claims true: it names the rule version the
// implementation actually has, and the evidence records it points at exist. A
// status row that names an older rule, or links to a record nobody kept, tells a
// reader something other than what runs.
//
// The check reads the narrowest thing that can express those claims: the row
// line itself (located by its first cell), one version token on that line, and
// every relative markdown link on that line. A rewrite of the prose cannot
// break it.

const recipeStatusRowMarker = "標準Recipeの構成状態の投影"

var (
	recipeStatusRowVersion = regexp.MustCompile(`規則(v[0-9]+)`)
	relativeLinkTarget     = regexp.MustCompile(`\]\(([^)]+)\)`)
)

func TestStatusDocNamesTheCurrentRecipeRuleVersionAndItsEvidence(t *testing.T) {
	root := repositoryRoot(t)

	implSrc, err := os.ReadFile(filepath.Join(root, "internal", "operations", "recipe.go"))
	if err != nil {
		t.Fatal(err)
	}
	impl := recipeRuleVersionImpl.FindStringSubmatch(string(implSrc))
	if len(impl) != 2 {
		t.Fatalf("could not read the rule version from internal/operations/recipe.go; the pattern needs updating")
	}

	statusSrc, err := os.ReadFile(filepath.Join(root, "docs", "status.md"))
	if err != nil {
		t.Fatal(err)
	}

	// The row is the one table line whose first cell carries the marker. Exactly
	// one such row keeps the document from growing several partial descriptions.
	var rows []string
	for _, line := range strings.Split(string(statusSrc), "\n") {
		if strings.HasPrefix(line, "| ") && strings.Contains(line, recipeStatusRowMarker) {
			rows = append(rows, line)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("docs/status.md has %d rows for %q, want exactly one", len(rows), recipeStatusRowMarker)
	}
	row := rows[0]

	doc := recipeStatusRowVersion.FindStringSubmatch(row)
	if len(doc) != 2 {
		t.Fatalf("the standard-recipe row does not name any rule version; the pattern needs updating")
	}
	if doc[1] != impl[1] {
		t.Fatalf("the standard-recipe row names rule %s and the implementation has %s", doc[1], impl[1])
	}

	// Every relative link on the row resolves. The row points at the evidence
	// records, so a link to a missing directory is a claim the document cannot
	// honour.
	evidenceLinked := false
	for _, match := range relativeLinkTarget.FindAllStringSubmatch(row, -1) {
		target := match[1]
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "#") {
			continue
		}
		// Links in docs/status.md are written relative to docs/.
		resolved := filepath.Join(root, "docs", filepath.FromSlash(target))
		if _, err := os.Stat(resolved); err != nil {
			t.Errorf("the standard-recipe row links to %q, which does not resolve: %v", target, err)
			continue
		}
		if strings.Contains(target, "plan/evidence/") {
			evidenceLinked = true
		}
	}
	if !evidenceLinked {
		t.Errorf("the standard-recipe row links to no plan/evidence record; the row states observations without pointing at them")
	}
}
