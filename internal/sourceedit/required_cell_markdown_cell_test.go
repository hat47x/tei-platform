package sourceedit

// RequiredMarkdownCell is exported and is what both PlanRequiredCell and the
// reference CLI's set-attribute-required call. Its own promise is narrow and
// worth an independent witness: it resolves one exact attribute inside one
// marked Data table, and never selects matching text in prose, examples or an
// unmarked table. The expectations below are that promise, not a recording of
// what the function happens to return.

import (
	"strings"
	"testing"
)

func TestRequiredMarkdownCellSelectsTheExactAttributeCell(t *testing.T) {
	cell, err := RequiredMarkdownCell(
		[]byte(testRequiredDataTable),
		"studio.inspection_response",
		"studio.inspection_response.snapshot_fingerprint",
	)
	if err != nil {
		t.Fatalf("the declared cell was not resolved: %v", err)
	}
	if cell.Text != "no" {
		t.Fatalf("cell.Text = %q, want the fixture's declared value", cell.Text)
	}
	// The anchor must be the cell's own byte range, not a position elsewhere
	// in the Source that happens to hold the same text.
	if start, end := cell.Anchor.Start.Offset, cell.Anchor.End.Offset; start < 0 || end <= start {
		t.Fatalf("cell has no usable byte range: %d..%d", start, end)
	} else if got := testRequiredDataTable[start:end]; got != cell.Text {
		t.Fatalf("anchor %d..%d holds %q, not the cell text %q", start, end, got, cell.Text)
	}
}

// A value that also appears in prose must not be selected: the reader names the
// Data and the attribute, so the answer comes from that table's column and
// nowhere else.
func TestRequiredMarkdownCellIgnoresProseAndUnmarkedTables(t *testing.T) {
	source := "# メモ: the word no appears here twice: no\n\n" +
		testRequiredDataTable +
		"\nUnmarked:\n| required | other |\n| --- | --- |\n| no | preserved |\n"
	cell, err := RequiredMarkdownCell(
		[]byte(source),
		"studio.inspection_response",
		"studio.inspection_response.snapshot_fingerprint",
	)
	if err != nil {
		t.Fatalf("the declared cell was not resolved: %v", err)
	}
	if start, end := cell.Anchor.Start.Offset, cell.Anchor.End.Offset; source[start:end] != cell.Text {
		t.Fatalf("the anchor does not sit in the marked table: %q", source[start:end])
	}
	// The cell must sit inside the marked table's own span: after the `data`
	// mark and before the unmarked table that repeats the same text.
	mark := strings.Index(source, "<!-- tei: data ")
	unmarked := strings.Index(source, "Unmarked:")
	if mark < 0 || unmarked < 0 {
		t.Fatalf("fixture lost its mark or its unmarked table")
	}
	if cell.Anchor.Start.Offset < mark || cell.Anchor.Start.Offset >= unmarked {
		t.Fatalf("the selected byte range %d is outside the marked table %d..%d",
			cell.Anchor.Start.Offset, mark, unmarked)
	}
}

// An attribute whose Data is unknown is refused, not guessed from a table that
// declares a look-alike attribute id.
func TestRequiredMarkdownCellRefusesAnUnknownData(t *testing.T) {
	if _, err := RequiredMarkdownCell(
		[]byte(testRequiredDataTable),
		"studio.other_response",
		"studio.inspection_response.snapshot_fingerprint",
	); err == nil {
		t.Fatal("a Data that the Source does not declare was accepted")
	}
}

// An attribute that the named Data does not declare is refused.
func TestRequiredMarkdownCellRefusesAnUndeclaredAttribute(t *testing.T) {
	if _, err := RequiredMarkdownCell(
		[]byte(testRequiredDataTable),
		"studio.inspection_response",
		"studio.inspection_response.absent_attribute",
	); err == nil {
		t.Fatal("an attribute that the Data does not declare was accepted")
	}
}
