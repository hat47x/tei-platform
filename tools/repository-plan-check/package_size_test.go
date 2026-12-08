// This file checks the package-size ratchet declared in package_size.go.
package plancheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNoPackageCrossesTheFileLimit reports two things:
//
//   - a package with more production files than the limit that is not in the
//     allowlist, which means it grew past the limit without a decision, and
//   - an allowlist entry that is no longer over the limit, which means the
//     package was split and the entry must be removed so the list keeps
//     meaning "still over the limit".
func TestNoPackageCrossesTheFileLimit(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	packages, err := measurePackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) == 0 {
		t.Fatal("no package was found; the measurement is wrong")
	}

	allowed := map[string]bool{}
	for _, rel := range packageAllowlist {
		allowed[rel] = true
	}

	var overLimit []string
	for _, pkg := range packages {
		if pkg.prodFiles <= packageFileLimit {
			continue
		}
		overLimit = append(overLimit, pkg.rel)
		if !allowed[pkg.rel] {
			t.Errorf("limit (%d files) を超えたパッケージが許可リストにありません: %s (%d files)。分割するか、理由を添えて許可リストへ入れてください",
				packageFileLimit, pkg.rel, pkg.prodFiles)
		}
	}

	for _, rel := range packageAllowlist {
		found := false
		for _, pkg := range packages {
			if pkg.rel == rel {
				found = true
				if pkg.prodFiles <= packageFileLimit {
					t.Errorf("許可リストの %s はもう上限以下です（%d files）。分割したなら許可リストから外してください",
						rel, pkg.prodFiles)
				}
				break
			}
		}
		if !found {
			t.Errorf("許可リストの %s は実在しません。パッケージを移したか消したなら許可リストから外してください", rel)
		}
	}

	if t.Failed() {
		sort.Strings(overLimit)
		t.Logf("現在上限を超えているパッケージ (%d 件): %s", len(overLimit), strings.Join(overLimit, ", "))
	}
}

// TestPackageSizeLimitIsMeasured keeps the limit from being changed without the
// measurement being re-run: the allowlist must be non-empty while any package is
// over the limit, so an edit that empties the list without splitting fails here
// instead of silently disabling the check.
func TestPackageSizeLimitIsMeasured(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	packages, err := measurePackages(root)
	if err != nil {
		t.Fatal(err)
	}
	over := 0
	for _, pkg := range packages {
		if pkg.prodFiles > packageFileLimit {
			over++
		}
	}
	if over > 0 && len(packageAllowlist) == 0 {
		t.Fatalf("%d パッケージが上限を超えているのに許可リストが空です; 検査が無効化されています", over)
	}
}

// A new package that crosses the limit must be reported. Without this control
// the check above could pass by never looking.
func TestPackageSizeReportsANewPackage(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "internal", "big")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= packageFileLimit; i++ {
		name := filepath.Join(pkg, "f"+itoa(i)+".go")
		if err := os.WriteFile(name, []byte("package big\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := measurePackages(dir)
	if err != nil {
		t.Fatal(err)
	}
	var big *packageSize
	for i := range packages {
		if packages[i].rel == "internal/big" {
			big = &packages[i]
			break
		}
	}
	if big == nil {
		t.Fatalf("the new package was not measured: %v", packages)
	}
	if big.prodFiles != packageFileLimit+1 {
		t.Fatalf("prodFiles = %d, want %d", big.prodFiles, packageFileLimit+1)
	}
}

// Test packages are counted apart from production files, because a package's
// tests can move to a _test package without changing the API. A package whose
// production files are under the limit but whose tests are not must not be
// reported as over.
func TestPackageSizeCountsTestsSeparately(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "internal", "manytests")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "one.go"), []byte("package manytests\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < packageFileLimit*2; i++ {
		name := filepath.Join(pkg, "t"+itoa(i)+"_test.go")
		if err := os.WriteFile(name, []byte("package manytests\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := measurePackages(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range packages {
		if got.rel != "internal/manytests" {
			continue
		}
		if got.prodFiles != 1 || got.testFiles != packageFileLimit*2 {
			t.Fatalf("prodFiles=%d testFiles=%d, want 1 and %d",
				got.prodFiles, got.testFiles, packageFileLimit*2)
		}
		return
	}
	t.Fatal("the package was not measured")
}

// TestNoPackageHoldsTooManyTestFiles reports two things, the same way the
// production-file check does:
//
//   - a package with more _test.go files than the limit that is not in the
//     allowlist, and
//   - an allowlist entry that is no longer over the limit.
//
// It exists because test breadth is a separate overload from production breadth:
// the production limit is 40 and the test limit is 100, so a package can be fine
// on one axis and over on the other.
func TestNoPackageHoldsTooManyTestFiles(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	packages, err := measurePackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) == 0 {
		t.Fatal("no package was found; the measurement is wrong")
	}

	allowed := map[string]bool{}
	for _, rel := range packageTestAllowlist {
		allowed[rel] = true
	}

	for _, pkg := range packages {
		if pkg.testFiles <= packageTestFileLimit {
			continue
		}
		if !allowed[pkg.rel] {
			t.Errorf("limit (%d test files) を超えたパッケージが許可リストにありません: %s (%d test files)。分割するか、理由を添えて許可リストへ入れてください",
				packageTestFileLimit, pkg.rel, pkg.testFiles)
		}
	}

	for _, rel := range packageTestAllowlist {
		found := false
		for _, pkg := range packages {
			if pkg.rel != rel {
				continue
			}
			found = true
			if pkg.testFiles <= packageTestFileLimit {
				t.Errorf("許可リストの %s はもう上限以下です（%d test files）。分割したなら許可リストから外してください",
					rel, pkg.testFiles)
			}
			break
		}
		if !found {
			t.Errorf("許可リストの %s は実在しません。パッケージを移したか消したなら許可リストから外してください", rel)
		}
	}
}

// A package whose production files are under the limit but whose tests are not
// must be reported by the test check and not by the production check. This pins
// that the two limits are applied to their own axis instead of to a total.
func TestPackageTestLimitUsesItsOwnAxis(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "internal", "testheavy")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "one.go"), []byte("package testheavy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= packageTestFileLimit; i++ {
		name := filepath.Join(pkg, "t"+itoa(i)+"_test.go")
		if err := os.WriteFile(name, []byte("package testheavy\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := measurePackages(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range packages {
		if got.rel != "internal/testheavy" {
			continue
		}
		if got.prodFiles > packageFileLimit {
			t.Fatalf("prodFiles = %d, want it under the production limit", got.prodFiles)
		}
		if got.testFiles <= packageTestFileLimit {
			t.Fatalf("testFiles = %d, want it over the test limit", got.testFiles)
		}
		return
	}
	t.Fatal("the package was not measured")
}
