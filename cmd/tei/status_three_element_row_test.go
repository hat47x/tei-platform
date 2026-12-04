package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// docs/status.md is the implementation-status page. Its three-element row named the
// subcommands and the corpus test count, both by hand. A session added `merge` as a
// tenth subcommand and the row kept saying "9 subcommands" and "21 tests" while the
// design doc measured 77 across 24 files. A reader of the status page was told the
// product surface and the test coverage were smaller than they are.
//
// These expectations read both numbers from the discovery/live sources rather than
// restating them, so the row cannot drift again.

// advertisedSubcommandCount is how many subcommands `tei commands` publishes.
func advertisedSubcommandCount(t *testing.T) int {
	t.Helper()
	return len(advertisedSubcommands(t))
}

// The status row names every subcommand the CLI dispatches.
func TestStatusNamesEveryThreeElementSubcommand(t *testing.T) {
	doc := readStatusDoc(t)

	for _, sub := range advertisedSubcommands(t) {
		if !strings.Contains(doc, "`"+sub.Name+"`") {
			t.Errorf("the status page does not name the %q subcommand; a reader is told the surface is smaller than it is", sub.Name)
		}
	}
}

// The status row's "N subcommands" agrees with the discovery record.
func TestStatusSubcommandCountMatchesDiscovery(t *testing.T) {
	doc := readStatusDoc(t)

	claim := regexp.MustCompile("の([0-9]+)サブコマンド")
	match := claim.FindStringSubmatch(doc)
	if match == nil {
		t.Fatalf("the status page does not state a subcommand count")
	}
	want := advertisedSubcommandCount(t)
	if match[1] != strconv.Itoa(want) {
		t.Fatalf("the status page says %s subcommands; `tei commands` publishes %d", match[1], want)
	}
}

// The status row's test count agrees with the design doc's measured count.
func TestStatusTestCountMatchesTheDesignDoc(t *testing.T) {
	status := readStatusDoc(t)

	designRaw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	design := string(designRaw)

	statusClaim := regexp.MustCompile("突き合わせる([0-9]+)件のテスト").FindStringSubmatch(status)
	if statusClaim == nil {
		t.Fatalf("the status page does not state a corpus test count")
	}
	designClaim := regexp.MustCompile("次の([0-9]+)ファイルの\\*\\*([0-9]+)件\\*\\*").FindStringSubmatch(design)
	if designClaim == nil {
		t.Fatalf("the design doc does not state the file and test counts")
	}
	if statusClaim[1] != designClaim[2] {
		t.Fatalf("the status page says %s tests; the design doc measures %s", statusClaim[1], designClaim[2])
	}
	if !strings.Contains(status, designClaim[1]+"ファイル") {
		t.Fatalf("the status page says a different file count than the design doc's %s", designClaim[1])
	}
}

// readStatusDoc returns the implementation-status page.
func readStatusDoc(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "status.md"))
	if err != nil {
		t.Fatalf("read docs/status.md: %v", err)
	}
	return string(raw)
}
