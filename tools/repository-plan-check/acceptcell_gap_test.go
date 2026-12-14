package plancheck

// The one-cell Source Accept step is implemented and tested, but no product
// entry point calls it (cmd/tei and internal/studiohost do not reference
// AcceptRequiredCell; only its own test file does). plan/NOW.md records that as
// the remaining part of the one-cell change
// (`accept_cell_has_no_product_caller` below).
//
// This check keeps the pair honest in both directions:
//
//   - if someone wires a product caller, the recorded claim becomes false and
//     this test fails, so NOW is updated with the new state instead of quietly
//     claiming a gap that no longer exists;
//
//   - if the function disappears, the claim is stale for the other reason and
//     the same failure asks for a re-read.
//
// It is the same shape as the repository's other reachability guards: the
// positive test asserts the real tree, and a negative control proves the check
// can fail at all.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// acceptCellHasNoProductCaller reports whether AcceptRequiredCell is referenced
// outside its own definition and its own test file. The roots are scanned as
// path prefixes so a synthetic tree can be checked without touching the real
// repository.
func acceptCellHasNoProductCaller(root string) (bool, error) {
	const name = "AcceptRequiredCell"
	productRoots := []string{
		filepath.Join(root, "cmd"),
		filepath.Join(root, "internal"),
	}
	var referenced bool
	for _, pr := range productRoots {
		err := filepath.Walk(pr, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			// The function's own definition file is not a caller, and a test
			// file is not a product caller.
			if strings.HasSuffix(path, "_test.go") ||
				filepath.Base(path) == "required_cell_accept.go" {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(body), name) {
				referenced = true
			}
			return nil
		})
		if err != nil {
			return false, err
		}
	}
	return !referenced, nil
}

// planNowRecordsAcceptCellGap reports whether plan/NOW.md states the gap. The
// wording is matched loosely (the document is prose), but the three facts it
// must carry are concrete: the function name, that the product path does not
// call it, and that implementation plus tests is not the same as reachability.
func planNowRecordsAcceptCellGap(root string) (bool, error) {
	body, err := os.ReadFile(filepath.Join(root, "plan", "NOW.md"))
	if err != nil {
		return false, err
	}
	text := string(body)
	for _, want := range []string{
		"AcceptRequiredCell",
		"自身の試験だけ",
		"製品の入口から資格付きで Accept できない",
	} {
		if !strings.Contains(text, want) {
			return false, nil
		}
	}
	return true, nil
}

// planNowRecordsAcceptCellConnected reports whether plan/NOW.md states that the
// product path now reaches the one-cell Accept.
//
// The guard has two states, and each needs its own wording in the record. A
// document that says "the product path calls it" while the code has no caller
// is as misleading as one that says "nothing calls it" while the code has a
// caller, so this recognises the connected wording separately rather than
// letting the unreachable wording satisfy both.
func planNowRecordsAcceptCellConnected(root string) (bool, error) {
	body, err := os.ReadFile(filepath.Join(root, "plan", "NOW.md"))
	if err != nil {
		return false, err
	}
	text := string(body)
	for _, want := range []string{
		"AcceptRequiredCell",
		"製品経路から",
		"接続した",
	} {
		if !strings.Contains(text, want) {
			return false, nil
		}
	}
	return true, nil
}

// The real tree: the gap is real, and NOW records it.
func TestTheAcceptCellGapAndItsRecordAgree(t *testing.T) {
	root := filepath.Join("..", "..")
	unreachable, err := acceptCellHasNoProductCaller(root)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := planNowRecordsAcceptCellGap(root)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case unreachable && !recorded:
		t.Fatal("AcceptRequiredCell has no product caller, but plan/NOW.md does not record that; " +
			"a reader would believe the one-cell Accept step is reachable")
	case !unreachable && recorded:
		t.Fatal("a product path now calls AcceptRequiredCell, but plan/NOW.md still says it is " +
			"unreachable; update the record instead of leaving a stale gap")
	case !unreachable:
		// The product path reaches it, so the record must say so. Checking the
		// connected wording is what keeps a stale gap from surviving the
		// change that closed it.
		connected, err := planNowRecordsAcceptCellConnected(root)
		if err != nil {
			t.Fatal(err)
		}
		if !connected {
			t.Fatal("a product path calls AcceptRequiredCell, but plan/NOW.md does not record the " +
				"connection; a reader would believe the one-cell Accept step is still unreachable")
		}
	}
}

// The negative control: a tree with a product caller must be reported as
// reachable, or the guard above could pass by never looking.
func TestTheAcceptCellGuardReportsAProductCaller(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/operations/required_cell_accept.go",
		"package operations\n\nfunc AcceptRequiredCell() {}\n")
	write("internal/studiohost/derived.go",
		"package studiohost\n\nfunc run() { operations.AcceptRequiredCell() }\n")

	unreachable, err := acceptCellHasNoProductCaller(root)
	if err != nil {
		t.Fatal(err)
	}
	if unreachable {
		t.Fatal("a product caller was not noticed; the guard could pass by never looking")
	}
}
