package main

import (
	"bytes"
	"strings"
	"testing"

	"tei/internal/core"
)

// A read page is read on a telephone as often as on a desktop. Both of the
// pages `tei view -environment -format html` returns (a header-detail read and
// a browse read) must therefore:
//
//  1. tell the browser the layout is as wide as the device (`viewport`), so a
//     narrow window is not treated as a scaled-down desktop;
//  2. keep the page itself from growing when a table of answers is wider than
//     the screen: the table scrolls inside a wrapper, so the title and the
//     coverage statement stay where the reader left them;
//  3. tighten the spacing at a narrow width instead of leaving desktop padding.
//
// These are stated as literal strings the page must contain. The expected
// values come from that requirement, not from the template's current text: a
// template that dropped one of the three would fail here even if every other
// test still passed.
const (
	wantViewportMeta = `<meta name="viewport" content="width=device-width,initial-scale=1">`
	wantNarrowRule   = `@media (max-width:640px)`
	wantScrollWrap   = `class="scroll"`
)

// mobileReadPageChecks are the three properties, applied to one rendered page.
func mobileReadPageChecks(t *testing.T, name, page string) {
	t.Helper()
	for _, want := range []struct{ what, needle string }{
		{"a device-width viewport", wantViewportMeta},
		{"a narrow-width layout rule", wantNarrowRule},
		{"a scroll wrapper for a wide table", wantScrollWrap},
	} {
		if !strings.Contains(page, want.needle) {
			t.Errorf("%s: the page has no %s (missing %q)", name, want.what, want.needle)
		}
	}
	// The wrapper must contain the table, not sit beside it: a scroll
	// container that does not wrap the table leaves the page wide.
	open := strings.Index(page, `<div class="scroll">`)
	table := strings.Index(page, "<table>")
	close := strings.Index(page, "</table>")
	if open < 0 || table < 0 || close < 0 {
		t.Fatalf("%s: the page has no scroll wrapper around a table (open=%d table=%d close=%d)", name, open, table, close)
	}
	if !(open < table && table < close) {
		t.Errorf("%s: the scroll wrapper does not contain the table (open=%d table=%d close=%d)", name, open, table, close)
	}
}

func TestHeaderDetailReadHTMLIsReadableAtNarrowWidths(t *testing.T) {
	var out bytes.Buffer
	if code, err := writeDestinationReadHTML(&out, destinationReadFixture()); err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	mobileReadPageChecks(t, "header-detail read", out.String())
}

func browseReadFixture() browseRead {
	return browseRead{
		Application:   "stock_ledger",
		Pattern:       "stock_ledger.low_stock",
		Environment:   "development",
		Query:         "stock_ledger.low_stock",
		Data:          "stock.stock_item",
		Relation:      "stock.stock_item",
		KeyAttributes: []core.CanonicalID{"stock.stock_item.stock_item_id"},
		Coverage:      "partial",
		CoverageWhy:   "a browse Query may return only some rows",
		Rows: []destinationRow{
			{Key: `["11"]`},
			{Key: `["12"]`},
		},
		PerRow: map[string]map[string]string{
			`["11"]`: {"stock.stock_item.on_hand_non_negative": "satisfied"},
			`["12"]`: {"stock.stock_item.on_hand_non_negative": "not-satisfied"},
		},
	}
}

func TestBrowseReadHTMLIsReadableAtNarrowWidths(t *testing.T) {
	var out bytes.Buffer
	if code, err := writeBrowseReadHTML(&out, browseReadFixture()); err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	mobileReadPageChecks(t, "browse read", out.String())
}

// The browse page used to print a mojibake separator between the coverage
// verdict and its reason (U+7AB6 U+30FB, which is not a Japanese word). The
// page must carry a separator that reads as one.
func TestBrowseReadHTMLSeparatesTheCoverageVerdictWithADash(t *testing.T) {
	var out bytes.Buffer
	if code, err := writeBrowseReadHTML(&out, browseReadFixture()); err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	page := out.String()
	if strings.ContainsRune(page, '\u7ab6') || strings.ContainsRune(page, '\u30fb') {
		t.Fatalf("the coverage line still carries the mojibake separator: %q", coverageLine(page))
	}
	if !strings.Contains(page, "coverage: partial</strong> — ") {
		t.Fatalf("the coverage verdict and its reason are not separated by a dash: %q", coverageLine(page))
	}
}

// coverageLine returns the rendered coverage paragraph, so a failure shows the
// text a reader would see rather than the whole page.
func coverageLine(page string) string {
	start := strings.Index(page, `<div class="coverage">`)
	if start < 0 {
		return ""
	}
	end := strings.Index(page[start:], "</div>")
	if end < 0 {
		return page[start:]
	}
	return page[start : start+end+len("</div>")]
}
