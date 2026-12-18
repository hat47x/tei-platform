package jobflow

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSamePathRespectsHostCaseSemantics(t *testing.T) {
	directory := t.TempDir()
	lower := filepath.Join(directory, "result.txt")
	upper := filepath.Join(directory, "Result.txt")
	if err := os.WriteFile(lower, []byte("lower"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upper, []byte("upper"), 0o600); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("host filesystem does not permit distinct case-only paths: %v", err)
		}
		t.Fatal(err)
	}

	firstInfo, err := os.Stat(lower)
	if err != nil {
		t.Fatal(err)
	}
	secondInfo, err := os.Stat(upper)
	if err != nil {
		t.Fatal(err)
	}
	wantEqual := os.SameFile(firstInfo, secondInfo)
	if got := samePath(lower, upper); got != wantEqual {
		t.Fatalf("samePath(%q, %q)=%t; want %t on %s", lower, upper, got, wantEqual, runtime.GOOS)
	}
	if !wantEqual {
		first, err := os.ReadFile(lower)
		if err != nil {
			t.Fatal(err)
		}
		second, err := os.ReadFile(upper)
		if err != nil {
			t.Fatal(err)
		}
		if string(first) == string(second) {
			t.Fatal("case-only paths unexpectedly refer to the same content on a case-sensitive host")
		}
	}
}
