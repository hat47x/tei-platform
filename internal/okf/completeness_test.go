package okf

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// 深さ 65 の有効な Concept は読み落とされるので、完全な Bundle として見せてはならない。
func TestDepthLimitYieldsIncompleteBundle(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/top.md", "---\ntype: Top\n---\n\nbody\n")
	deep := dir + "/" + strings.Repeat("d/", maxScanDepth+1)
	if err := osMkdirAll(deep); err != nil {
		t.Fatal(err)
	}
	writeFile(t, deep+"deep.md", "---\ntype: Deep\n---\n\nbody\n")

	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Completeness.Complete || bundle.Revision.Scope != "partial" {
		t.Fatalf("completeness = %+v, scope = %s; a depth-limited read must be incomplete", bundle.Completeness, bundle.Revision.Scope)
	}
	if !hasCode(bundle.Completeness.Reasons, CodeWalkDepthExceeded) {
		t.Fatalf("reasons = %v, want %s", codes(bundle.Completeness.Reasons), CodeWalkDepthExceeded)
	}
	// F0 の判定自体は変えない（打切りを F0 不適合へ短絡しない）。
	if !bundle.Format.Conformant {
		t.Fatalf("depth limit must not turn into an F0 error: %+v", bundle.Format.FormatErrors)
	}
}

// 完全に読めた Bundle は complete で、未知 type や壊れたリンクでは不完全にならない。
func TestFixtureIsComplete(t *testing.T) {
	bundle := readFixture(t)
	if !bundle.Completeness.Complete || bundle.Revision.Scope != "complete" {
		t.Fatalf("fixture completeness = %+v", bundle.Completeness)
	}
}

// 上限超過で読み飛ばしたファイルがあれば不完全で、Revision も complete と別値になる。
func TestSkippedFileMakesRevisionPartial(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/a.md", "---\ntype: A\n---\n\nbody\n")
	full, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir+"/big.md", "---\ntype: B\n---\n\n"+strings.Repeat("x", 200))
	part, err := Read(dir, Options{MaxFileBytes: 100})
	if err != nil {
		t.Fatal(err)
	}
	if part.Completeness.Complete || !hasCode(part.Completeness.Reasons, CodeFileTooLarge) {
		t.Fatalf("completeness = %+v", part.Completeness)
	}
	if part.Revision.Value == full.Revision.Value {
		t.Fatal("a partial revision must not equal the revision of the readable subset")
	}
}

// 呼び出し側の root 実パスは結果にも誤りにも出さない。
func TestRootPathIsNotExposed(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/a.md", "---\ntype: A\n---\n\nbody\n")
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(bundle)
	if strings.Contains(string(raw), filepath.Base(dir)) || strings.Contains(string(raw), `"root"`) {
		t.Fatalf("result leaks the root path: %s", raw)
	}

	for _, root := range []string{filepath.Join(dir, "absent-secret-dir"), dir + "/a.md"} {
		_, err := Read(root, Options{})
		if !errors.Is(err, ErrInvalidRoot) {
			t.Fatalf("err = %v, want ErrInvalidRoot", err)
		}
		if strings.Contains(err.Error(), "absent-secret-dir") || strings.Contains(err.Error(), filepath.Base(dir)) {
			t.Fatalf("error leaks a path: %v", err)
		}
	}
}
