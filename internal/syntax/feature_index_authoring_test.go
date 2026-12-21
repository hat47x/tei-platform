package syntax

import (
	"strings"
	"testing"
)

func featureIndexDocument(mark string, rows ...string) string {
	return mark + "\n| item | value |\n| --- | --- |\n" + strings.Join(rows, "\n") + "\n"
}

func parseFeatureIndex(t *testing.T, src string) (FeatureIndexAuthoring, error) {
	t.Helper()
	document, err := ScanTEIMarkdownDocument(src)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(document.Tables) != 1 {
		t.Fatalf("tables=%d, want one", len(document.Tables))
	}
	return ParseFeatureIndexTable(document.Tables[0])
}

// The item names are the closed vocabulary the parser accepts. Naming each
// constant here keeps the exported set and the words a document may write from
// drifting apart, and makes an added item fail this test first.
func TestFeatureIndexItemNamesAreTheAcceptedSet(t *testing.T) {
	items := []FeatureIndexItem{
		FeatureIndexItemTitle, FeatureIndexItemSummary, FeatureIndexItemParent,
		FeatureIndexItemEntry, FeatureIndexItemRequires,
	}
	want := []string{"title", "summary", "parent", "entry", "requires"}
	if len(items) != len(want) {
		t.Fatalf("an item was added or dropped: %d values", len(items))
	}
	for i, item := range items {
		if string(item) != want[i] {
			t.Fatalf("items[%d]=%q want %q", i, item, want[i])
		}
	}
}

func TestFeatureIndexReadsTheMinimumFirstTimeReaderIndex(t *testing.T) {
	parsed, err := parseFeatureIndex(t, featureIndexDocument("<!-- tei: feature sales -->",
		"| title | 販売 |",
		"| summary | 受注と出荷の意味をまとめる。 |"))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ID != "sales" {
		t.Fatalf("id=%q", parsed.ID)
	}
	if parsed.Title != "販売" {
		t.Fatalf("title=%q", parsed.Title)
	}
	if parsed.Summary != "受注と出荷の意味をまとめる。" {
		t.Fatalf("summary=%q", parsed.Summary)
	}
	if parsed.HasParent || len(parsed.Entries) != 0 || len(parsed.Requires) != 0 {
		t.Fatalf("unexpected optional rows: %+v", parsed)
	}
}

func TestFeatureIndexKeepsRowOrderAndSemanticParent(t *testing.T) {
	parsed, err := parseFeatureIndex(t, featureIndexDocument("<!-- tei: feature sales.order -->",
		"| title | 受注 |",
		"| summary | 受注の意味と規則。 |",
		"| parent | commerce |",
		"| entry | order.tei.md |",
		"| entry | rules/validation.tei.md |",
		"| requires | customer.customer |",
		"| requires | sales.order_line.unit_price |"))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ID != "sales.order" || parsed.Parent != "commerce" || !parsed.HasParent {
		t.Fatalf("id=%q parent=%q hasParent=%v", parsed.ID, parsed.Parent, parsed.HasParent)
	}
	if len(parsed.Entries) != 2 || parsed.Entries[0].Path != "order.tei.md" || parsed.Entries[1].Path != "rules/validation.tei.md" {
		t.Fatalf("entries=%+v", parsed.Entries)
	}
	if len(parsed.Requires) != 2 || parsed.Requires[0].ID != "customer.customer" || parsed.Requires[1].ID != "sales.order_line.unit_price" {
		t.Fatalf("requires=%+v", parsed.Requires)
	}
}

func TestFeatureIndexRejectsUnreadableOrUnstatedRows(t *testing.T) {
	cases := []struct {
		name     string
		mark     string
		rows     []string
		wantText string
	}{
		{name: "unknown item", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| owner | team |"}, wantText: "unknown feature index item"},
		{name: "empty value", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| entry |  |"}, wantText: "empty value"},
		{name: "duplicate title", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| title | 販売2 |", "| summary | 説明 |"}, wantText: "written more than once"},
		{name: "duplicate parent", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| parent | a |", "| parent | b |"}, wantText: "written more than once"},
		{name: "missing title", mark: "<!-- tei: feature sales -->", rows: []string{"| summary | 説明 |"}, wantText: "title"},
		{name: "missing summary", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |"}, wantText: "summary"},
		{name: "bad feature id", mark: "<!-- tei: feature Sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |"}, wantText: "canonical id"},
		{name: "extra mark words", mark: "<!-- tei: feature sales owner=team -->", rows: []string{"| title | 販売 |", "| summary | 説明 |"}, wantText: "exactly a feature id"},
		{name: "bad parent", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| parent | a..b |"}, wantText: "parent"},
		{name: "bad requires", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| requires | Customer.Customer |"}, wantText: "requirement"},
		{name: "absolute entry", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| entry | /semantic/sales/order.tei.md |"}, wantText: "absolute"},
		{name: "entry leaves the feature", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| entry | ../customer/customer.tei.md |"}, wantText: "leaves the feature"},
		{name: "backslash entry", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| entry | rules\\order.tei.md |"}, wantText: "backslash"},
		{name: "empty path segment", mark: "<!-- tei: feature sales -->", rows: []string{"| title | 販売 |", "| summary | 説明 |", "| entry | rules//order.tei.md |"}, wantText: "empty path segment"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseFeatureIndex(t, featureIndexDocument(tc.mark, tc.rows...))
			if err == nil || !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("error=%v, want text %q", err, tc.wantText)
			}
		})
	}
}

func TestFeatureIndexTableMustUseItemAndValueColumns(t *testing.T) {
	for _, header := range []string{
		"| item | note |\n| --- | --- |\n| title | 販売 |\n| summary | 説明 |\n",
		"| item | value | extra |\n| --- | --- | --- |\n| title | 販売 | x |\n",
		"| Item | value |\n| --- | --- |\n| title | 販売 |\n",
	} {
		src := "<!-- tei: feature sales -->\n" + header
		document, err := ScanTEIMarkdownDocument(src)
		if err != nil {
			t.Fatalf("scan %q: %v", header, err)
		}
		if _, err := ParseFeatureIndexTable(document.Tables[0]); err == nil || !strings.Contains(err.Error(), `columns "item" and "value"`) {
			t.Fatalf("header %q error=%v", header, err)
		}
	}
}
