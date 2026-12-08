package main

import (
	"os"
	"regexp"
	"strconv"
	"tei/internal/threeelement"
	"testing"
)

// `okScope` is a closed set published as package constants and read via
// OKScopes(). The documents that describe it state the COUNT in prose ("4値" or
// "5値"). When merge added `merge-proposed-only`, the guide and the CLI contract
// were updated to "5値" but the design document's two okScope sentences still said
// "4値" — a reader of the design doc was told the set was smaller than it is.
//
// These expectations tie the prose count to the accessor, so the next value added
// cannot leave a stale number behind.

// okScopeProseCount returns the count stated next to "値の閉集合" or "値（" in the
// given document, or -1 when the document states no count.
func okScopeProseCount(doc string) int {
	// The count must be attached to `okScope`, not to another closed set: the CLI
	// contract also says "crudConflictStatus（2値の閉集合 ...）", so an unanchored
	// "N値の閉集合" matched 2 first and reported a false mismatch.
	patterns := []*regexp.Regexp{
		regexp.MustCompile("`okScope`\\s*[はが]\\s*([0-9]+)値の閉集合"),
		regexp.MustCompile("`okScope`\\s*[はが]\\s*([0-9]+)値"),
	}
	for _, pattern := range patterns {
		if match := pattern.FindStringSubmatch(doc); match != nil {
			if value, err := strconv.Atoi(match[1]); err == nil {
				return value
			}
		}
	}
	return -1
}

// The design doc's okScope prose count equals the published set size.
func TestDesignDocOKScopeCountMatchesThePublishedSet(t *testing.T) {
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}

	got := okScopeProseCount(string(raw))
	if got < 0 {
		t.Fatalf("the design doc states no okScope count; a reader cannot check it")
	}
	want := len(threeelementOKScopes(t))
	if got != want {
		t.Fatalf("the design doc says %d okScope values; OKScopes() publishes %d", got, want)
	}
}

// The guide and the CLI contract state the same count as the design doc, so the
// three documents cannot disagree about the size of the set.
func TestAllDocumentsAgreeOnTheOKScopeCount(t *testing.T) {
	want := len(threeelementOKScopes(t))

	documents := []struct {
		name string
		raw  string
	}{
		{"design", readFileOrFail(t, designDocPath)},
		{"cli contract", readFileOrFail(t, cliContractPath)},
		{"guide", readGettingStarted(t)},
	}

	for _, document := range documents {
		got := okScopeProseCount(document.raw)
		if got < 0 {
			t.Errorf("%s states no okScope count", document.name)
			continue
		}
		if got != want {
			t.Errorf("%s says %d okScope values; OKScopes() publishes %d", document.name, got, want)
		}
	}
}

// threeelementOKScopes returns the published okScope values.
func threeelementOKScopes(t *testing.T) []string {
	t.Helper()
	return threeelement.OKScopes()
}

// readFileOrFail reads a path or fails the test.
func readFileOrFail(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}
