// This file keeps the largest Go packages from growing further without anyone
// noticing. It is the code counterpart of large_document_test.go: that one
// bounds a document by size, this one bounds a package by how many source files
// a reader has to hold at once.
//
// A package is the unit a Go reader navigates: every file in it shares one
// namespace, so a package with a hundred files means a hundred declarations in
// one scope. The measurement below counts production files only. Test files are
// counted separately in the report, because a package with many tests is a
// different problem: the tests can be split by moving them to a _test package
// without touching the API.
package plancheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// packageFileLimit is the number of production .go files above which a package
// needs a decision. 40 is where a reader stops being able to keep the package's
// declarations in mind; the four packages above it are listed below.
const packageFileLimit = 40

// packageAllowlist names the packages that are already over the limit. Each
// entry is a decision to defer the split, not a claim that the package is fine
// as it is. Remove an entry when the package is split; never add one without a
// stated reason beside it.
var packageAllowlist = []string{
	// cmd/tei is the CLI: one command per file, and the command set is what the
	// CLI contract advertises. Splitting it means moving commands to
	// subpackages, which changes the package the contract tests build against.
	"cmd/tei",
	// A reference tool that exercises one end-to-end path; its files are the
	// stages of that path.
	"tools/reference-first-web-target",
	// One file per operation kind; the kinds are the product surface.
	"internal/operations",
	// One file per independent validator; each states one check the product
	// reports, and the set of checks is the surface an author sees.
	"internal/validation",
	// One file per workspace concern (load, validate, index, reachability).
	"internal/workspace",
}

// packageTestFileLimit is the number of _test.go files above which a package
// needs a decision. It is higher than the production limit because a test file
// is smaller and narrower in scope: one test file per behaviour is a reasonable
// shape, while 100 production files in one namespace is not. 100 is where
// finding one test starts to mean scanning instead of looking.
const packageTestFileLimit = 100

// packageTestAllowlist names the packages that are already over the test limit.
// Each entry is a decision to defer the split, not a claim that the package is
// fine as it is. Remove an entry when the tests are split (usually by moving
// them to a _test package); never add one without a stated reason.
var packageTestAllowlist = []string{
	// cmd/tei: one test file per CLI behaviour, and the CLI surface is what the
	// contract tests cover. Splitting means moving tests to a _test package or
	// grouping them by command family; both are worth doing but neither is done.
	"cmd/tei",
	// One test file per procedure shape the tool reads.
	"tools/reference-business-procedure-check",
	// One test file per operation kind, mirroring the production layout.
	"internal/operations",
	// One test file per workspace concern, mirroring the production layout.
	"internal/workspace",
	// One test file per grammar construct, mirroring the parser.
	"internal/syntax",
	// One test file per validation rule family.
	"internal/validation",
}

// packageSize is one package and how many files it holds.
type packageSize struct {
	rel       string
	prodFiles int
	testFiles int
}

// measurePackages counts production and test .go files per package directory.
//
// testdata/ is skipped (its files are fixtures, not part of a package), and so
// are .git, node_modules and .local.
func measurePackages(root string) ([]packageSize, error) {
	counts := map[string]*packageSize{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			slash := filepath.ToSlash(rel)
			if entry.Name() == ".git" || entry.Name() == "node_modules" || slash == ".local" ||
				slash == "testdata" || strings.HasSuffix(slash, "/testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		size, ok := counts[dir]
		if !ok {
			size = &packageSize{rel: dir}
			counts[dir] = size
		}
		if strings.HasSuffix(entry.Name(), "_test.go") {
			size.testFiles++
		} else {
			size.prodFiles++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]packageSize, 0, len(counts))
	for _, size := range counts {
		out = append(out, *size)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].prodFiles != out[j].prodFiles {
			return out[i].prodFiles > out[j].prodFiles
		}
		return out[i].rel < out[j].rel
	})
	return out, nil
}
