package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLatestReceiptSurvivesVolumeRestore(t *testing.T) {
	dir := t.TempDir()
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	record := func(scope string, n int, digest string) string {
		return fmt.Sprintf("%s\t%d\t%s\n", scope, n, digest)
	}
	latest := make(frontier)
	expect := func(in string, want bool) {
		t.Helper()
		if got := latest.process(dir, strings.NewReader(in)); got != want {
			t.Fatalf("process(%q) = %v", in, got)
		}
	}
	first, second, peer := record(a, 1, a), record(a, 2, b), record(b, 1, b)
	expect("?"+first, false)
	expect(second, false)
	expect(first, true)
	expect(peer, true)
	expect("?"+first, true)
	expect("?"+record(a, 1, b), false)
	expect("?"+second, false)
	expect(second, true)
	if err := os.Remove(filepath.Join(dir, a+"-2")); err != nil {
		t.Fatal(err)
	}
	expect("?"+first, false)
	expect("?"+record(a, 2, a), false)
	expect("?"+second, true)
	expect("?"+peer, true)
	expect(second, false)
	expect(record(a, 2, a), false)
	expect(record(a, 4, a), false)
	expect("?"+second+first, false)
	if _, err := os.Stat(filepath.Join(dir, a+"-2")); !os.IsNotExist(err) {
		t.Fatal("check or stale publication recreated retired slot")
	}
	latest = make(frontier)
	expect("?"+first, false)
	expect("?"+second, false)
	expect(first, false)
	expect("?"+first, false)
}
