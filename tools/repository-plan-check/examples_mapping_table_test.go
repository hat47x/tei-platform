package plancheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// exampleProjectionMappingHeading introduces the table that says which example
// demonstrates which read-only projection. The table is prose, and the smoke test
// in internal/operations asserts its own copy of the mapping, so the two can
// drift apart without either failing.
const exampleProjectionMappingHeading = "## 投影コマンドを実演する例"

// backtickedPath finds a workspace or document path written in backticks inside
// the mapping table. Paths in that table are one of two shapes: a directory name
// such as `stock-ledger/`, or a parent-relative path such as
// `../reference/workspace`.
var backtickedPath = regexp.MustCompile("`([^`]+)`")

// mappingTablePaths returns the paths the mapping table names, resolved against
// the examples directory. Only entries that look like paths are returned: a
// command name such as `tei operation-api` or a JSON field such as `postgres` is
// skipped, because the table also writes those in backticks.
func mappingTablePaths(root string) ([]string, error) {
	body, err := os.ReadFile(filepath.Join(root, "examples", "README.md"))
	if err != nil {
		return nil, err
	}
	text := string(body)

	start := strings.Index(text, exampleProjectionMappingHeading)
	if start < 0 {
		return nil, nil
	}
	// The table ends at the next heading.
	rest := text[start:]
	if next := strings.Index(rest[len(exampleProjectionMappingHeading):], "\n## "); next >= 0 {
		rest = rest[:len(exampleProjectionMappingHeading)+next]
	}

	examplesDir := filepath.Join(root, "examples")
	var out []string
	for _, match := range backtickedPath.FindAllStringSubmatch(rest, -1) {
		entry := match[1]
		// A path either ends in a separator or starts with a parent reference.
		isDir := strings.HasSuffix(entry, "/")
		isParent := strings.HasPrefix(entry, "../")
		if !isDir && !isParent {
			continue
		}
		// The document fixture is named without a trailing separator; keep it
		// because it is the only non-directory path the table needs.
		resolved := filepath.Join(examplesDir, filepath.FromSlash(entry))
		out = append(out, resolved)
	}
	return out, nil
}

// TestExamplesMappingTableNamesRealPaths pins that every path the mapping table
// names exists on disk.
//
// The table tells a reader where to run each projection. A stale or renamed path
// would send them somewhere that is not there, and nothing else checks the table:
// the smoke test asserts its own copy of the mapping, so the two can disagree
// silently. This check notices a table that points at nothing.
func TestExamplesMappingTableNamesRealPaths(t *testing.T) {
	root := repositoryRoot(t)
	paths, err := mappingTablePaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("the examples mapping table names no path; either the heading moved " +
			"or the table was removed, and either way a reader lost the mapping")
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("the examples mapping table names %q, which does not exist: %v",
				path, err)
		}
	}
}

// TestExamplesMappingTableCoversEveryProjection pins that the table names all
// seven projections. A projection missing from the table is one a reader cannot
// find an example for.
func TestExamplesMappingTableCoversEveryProjection(t *testing.T) {
	root := repositoryRoot(t)
	body, err := os.ReadFile(filepath.Join(root, "examples", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)

	start := strings.Index(text, exampleProjectionMappingHeading)
	if start < 0 {
		t.Fatalf("examples/README.md has no %q section", exampleProjectionMappingHeading)
	}
	table := text[start:]

	for _, command := range readOnlyProjectionCommands {
		if !strings.Contains(table, "tei "+command) {
			t.Errorf("the examples mapping table does not name `tei %s`, so a reader "+
				"cannot find which example demonstrates it", command)
		}
	}
}
