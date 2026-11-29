package syntax_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/syntax"
)

// The reader must not skip a definition region without saying so. Each case
// below is a counterexample from issue #5145: before the fix the document
// loaded, nothing was reported, and a definition the author wrote was silently
// unread.
//
// The design record (plan/design/TEI_MD_RULE_READER_AND_CORE_STRUCTURE_DECISION_2026-11.md)
// says a near miss is an error rather than a skipped block, so each case now
// expects a ParseError whose position points at the construct that was wrong.

func requireRefused(t *testing.T, src, at, message string) {
	t.Helper()
	_, err := syntax.ScanTEIMarkdownDocument(src)
	var parseErr *syntax.ParseError
	if !errors.As(err, &parseErr) {
		t.Fatalf("accepted without a diagnostic: %v", err)
	}
	if !strings.Contains(parseErr.Msg, message) {
		t.Fatalf("message=%q, want %q", parseErr.Msg, message)
	}
	if want := strings.Index(src, at); want >= 0 && parseErr.Pos.Offset != want {
		t.Fatalf("error offset=%d, want %d (at %q)", parseErr.Pos.Offset, want, at)
	}
}

// 1. A fence inside a list item used to have its closing backticks read as the
// opening of a new fence, which swallowed the `tei` fence that followed. Both
// regions must now be read: refusing would also be honest, but the authored
// document is unambiguous, so reading it is the better answer.
func TestFenceInsideListItemDoesNotHideTheFollowingRegion(t *testing.T) {
	src := "# title\n" +
		"\n" +
		"```tei\n" +
		"namespace organization\n" +
		"\n" +
		"rule organization.transfer_request.allocation_positive:\n" +
		"  organization.transfer_request.allocation is positive\n" +
		"```\n" +
		"\n" +
		"- ```text\n" +
		"  example\n" +
		"  ```\n" +
		"\n" +
		"```tei\n" +
		"namespace organization\n" +
		"\n" +
		"rule organization.transfer_request.allocation_again:\n" +
		"  organization.transfer_request.allocation is positive\n" +
		"```\n"
	document, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		t.Fatalf("the document is unambiguous, but the reader refused it: %v", err)
	}
	if len(document.Regions) != 2 {
		t.Fatalf("regions=%d, want 2: a region after the list was lost without a diagnostic", len(document.Regions))
	}
	for i, want := range []string{"allocation_positive", "allocation_again"} {
		content := src[document.Regions[i].Content.Start.Offset:document.Regions[i].Content.End.Offset]
		if !strings.Contains(content, want) {
			t.Fatalf("region %d content=%q, want it to contain %q", i, content, want)
		}
	}
}

// 2. A `tei` fence written on a list item line is refused, as it already is
// inside a quotation.
func TestTEIFenceIndentedIntoAListItemLineIsRefused(t *testing.T) {
	src := "# title\n" +
		"\n" +
		"- ```tei\n" +
		"  namespace organization\n" +
		"  ```\n"
	requireRefused(t, src, "```tei", "tei fence")
}

// 3. A row that renders as a table row but has no leading pipe used to end the
// table silently. CommonMark renders it, so it is now read.
func TestMarkedTableRowWithoutLeadingPipeIsRead(t *testing.T) {
	src := "# title\n" +
		"\n" +
		"<!-- tei: data Ghost in organization -->\n" +
		"| attribute | type | required | display | description |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| ghostId | std.identifier | yes | ghost | |\n" +
		"ghostName | std.text | no | name | |\n" +
		"\n" +
		"```tei\n" +
		"namespace organization\n" +
		"```\n"
	document, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		t.Fatalf("the row is rendered as part of the table, but the reader refused it: %v", err)
	}
	if len(document.Tables) != 1 {
		t.Fatalf("tables=%d, want 1", len(document.Tables))
	}
	rows := document.Tables[0].Rows
	if len(rows) != 2 {
		t.Fatalf("rows=%d, want 2: the row without a leading pipe was dropped without a diagnostic", len(rows))
	}
	if rows[1][0].Text != "ghostName" {
		t.Fatalf("second row starts with %q, want ghostName", rows[1][0].Text)
	}
}

// 3b. A blank line inside the table ends it; the row behind the blank line is
// refused rather than dropped.
func TestMarkedTableBlankLineInsideIsRefused(t *testing.T) {
	src := "# title\n" +
		"\n" +
		"<!-- tei: data Ghost in organization -->\n" +
		"| attribute | type | required | display | description |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| ghostId | std.identifier | yes | ghost | |\n" +
		"\n" +
		"| ghostName | std.text | no | name | |\n" +
		"\n" +
		"```tei\n" +
		"namespace organization\n" +
		"```\n"
	requireRefused(t, src, "| ghostName", "separated from its marked table by a blank line")
}

func TestMarkedCasesBlankLineInsideIsRefused(t *testing.T) {
	src := "<!-- tei: cases of organization.non_negative -->\n" +
		"| value | expect | note |\n" +
		"| --- | --- | --- |\n" +
		"| 1 | satisfied | |\n\n\n" +
		"5 | satisfied | |\n"
	requireRefused(t, src, "5 | satisfied", "separated from its marked table by a blank line")
}

// 3c. The row that follows the blank line can also start with characters the
// table reader treats as a block start. `-1 | violated | |` is a row whose
// first cell is a negative number, not a list item, and a row holding an
// escaped pipe is one row with a pipe inside a cell. Both used to be dropped
// without a diagnostic because only the leading-pipe form was checked.
func TestMarkedTableRefusalsCoverTheOtherRowSpellings(t *testing.T) {
	prefix := "<!-- tei: cases of organization.non_negative -->\n" +
		"| value | expect | note |\n" +
		"| --- | --- | --- |\n" +
		"| 1 | satisfied | |\n\n"
	for _, line := range []string{
		"-1 | violated | |\n",
		"| 2 | satisfied | A \\| B |\n",
	} {
		requireRefused(t, prefix+line, strings.Split(line, " | ")[0], "separated from its marked table by a blank line")
	}
}

// 3d. A numbered list item after the blank line is documentation: `1. Choose A
// | B | C` has the column count of the table but starts a list, so refusing it
// would make a correct document fail. The list marker is the same one the
// region scanner strips.
func TestMarkedTableMayBeFollowedByAListItem(t *testing.T) {
	src := "<!-- tei: cases of organization.non_negative -->\n" +
		"| value | expect | note |\n" +
		"| --- | --- | --- |\n" +
		"| 1 | satisfied | |\n\n" +
		"1. Choose A | B | C\n"
	if _, err := syntax.ScanTEIMarkdownDocument(src); err != nil {
		t.Fatalf("a numbered list after the table was refused: %v", err)
	}
}

func TestMarkedTableMayBeFollowedByDocumentation(t *testing.T) {
	prefix := "<!-- tei: data Ghost in organization -->\n" +
		"| attribute | type | required | display | description |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| ghostId | std.identifier | yes | ghost | |\n\n"
	for _, suffix := range []string{
		"Ordinary prose with a pipe | in it.\n",
		"| a | b | c | d | e |\n| --- | --- | --- | --- | --- |\n| 1 | 2 | 3 | 4 | 5 |\n",
		"| a | b | c | d | e |\n--- | --- | --- | --- | ---\n| 1 | 2 | 3 | 4 | 5 |\n",
		"<!-- tei: data Other in organization -->\n| attribute | type | required | display | description |\n| --- | --- | --- | --- | --- |\n| otherId | std.identifier | yes | other | |\n",
	} {
		doc, err := syntax.ScanTEIMarkdownDocument(prefix + suffix)
		if err != nil {
			t.Fatalf("valid following content refused: %v", err)
		}
		want := 1
		if strings.HasPrefix(suffix, "<!-- tei:") {
			want = 2
		}
		if len(doc.Tables) != want || len(doc.Tables[0].Rows) != 1 {
			t.Fatalf("unexpected definition tables: %+v", doc.Tables)
		}
	}
}

// 4. A mark written after another comment, in upper case, or with an extra
// dash used to be accepted and then ignored, so its table stayed documentation.
func TestMarkSpellingsAreRefused(t *testing.T) {
	for _, mark := range []string{
		"<!-- note --> <!-- tei: data Ghost in organization -->",
		"<!-- TEI: data Ghost in organization -->",
		"<!--- tei: data Ghost in organization -->",
	} {
		t.Run(mark, func(t *testing.T) {
			src := "# title\n" +
				"\n" +
				mark + "\n" +
				"| attribute | type | required | display | description |\n" +
				"| --- | --- | --- | --- | --- |\n" +
				"| ghostId | std.identifier | yes | ghost | |\n" +
				"\n" +
				"```tei\n" +
				"namespace organization\n" +
				"```\n"
			document, err := syntax.ScanTEIMarkdownDocument(src)
			if err != nil {
				return // refused with a diagnostic
			}
			// `<!--- tei: ...` is a valid mark whose body starts with a dash,
			// so it is read. The other two must not reach here.
			if len(document.Tables) == 0 {
				t.Fatalf("mark %q was accepted but its table was not read, and nothing was reported", mark)
			}
		})
	}
}

// 5. A mark inside a raw HTML block is not rendered as a table, so reading it
// would invent a definition. It is refused instead.
func TestMarkInsideRawHTMLBlockIsRefused(t *testing.T) {
	src := "# title\n" +
		"\n" +
		"<pre>\n" +
		"<!-- tei: data Ghost in organization -->\n" +
		"| attribute | type | required | display | description |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| ghostId | std.identifier | yes | ghost | |\n" +
		"</pre>\n" +
		"\n" +
		"```tei\n" +
		"namespace organization\n" +
		"```\n"
	document, err := syntax.ScanTEIMarkdownDocument(src)
	if err != nil {
		return // refused
	}
	if len(document.Tables) > 0 {
		t.Fatal("a mark inside a raw HTML block was read as a definition, but CommonMark does not render a table there")
	}
}
