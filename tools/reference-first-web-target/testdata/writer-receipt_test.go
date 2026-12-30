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

func TestVerifiedHistoryRejectsPartialRestore(t *testing.T) {
	dir := t.TempDir()
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	latest := make(frontier)
	expect := func(prefix, scope string, n int, digest string, want bool) {
		t.Helper()
		in := fmt.Sprintf("%s%s\t%d\t%s\n", prefix, scope, n, digest)
		if got := latest.process(dir, strings.NewReader(in)); got != want {
			t.Fatalf("phase %q generation %d got %t", prefix, n, got)
		}
	}
	expect("", a, 1, a, true)
	expect("", a, 2, b, true)
	expect("", a, 3, a, true)
	expect("", b, 1, b, true)
	expect("!", a, 3, a, true)
	expect("!", a, 2, b, false)
	expect("!", a, 3, b, false)
	middle := filepath.Join(dir, a+"-2")
	if err := os.Remove(middle); err != nil {
		t.Fatal(err)
	}
	expect("?", a, 3, a, true)
	expect("!", a, 3, a, false)
	expect("!", b, 1, b, true)
	expect("", a, 4, b, false)
	if err := os.WriteFile(middle, []byte(a), 0600); err != nil {
		t.Fatal(err)
	}
	expect("!", a, 3, a, false)
	if err := os.WriteFile(middle, []byte(b), 0600); err != nil {
		t.Fatal(err)
	}
	expect("!", a, 3, a, true)
	if err := os.Remove(filepath.Join(dir, a+"-3")); err != nil {
		t.Fatal(err)
	}
	expect("!", a, 3, a, false)
	expect("!", a, 2, b, false)
	expect("", a, 3, a, false)
	expect("", a, 4, b, false)
}
