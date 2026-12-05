package main

import (
	"bytes"
	"strings"
	"testing"

	"tei/internal/core"
)

// The row cap is about printing, not about reading. These tests fix the two
// facts a reader depends on: beyond the cap the report says how many rows were
// seen and not printed, and inside the cap it says nothing extra (a notice on
// every page would train the reader to ignore it).

func browseReadCapFixture(rowsRead, rowLimit int) browseRead {
	read := browseRead{
		Application:   "order_entry",
		Pattern:       "order_entry.recent_orders",
		Environment:   "development",
		Query:         "order_entry.recent_orders",
		Data:          "sales.order",
		Relation:      "sales.order",
		KeyAttributes: []core.CanonicalID{"sales.order.order_id"},
		Coverage:      "partial",
		CoverageWhy:   "a browse Query may restrict or limit the rows it returns",
		RowsRead:      rowsRead,
		RowLimit:      rowLimit,
		PerRow:        map[string]map[string]string{},
	}
	keep := rowsRead
	if rowLimit > 0 && rowLimit < keep {
		keep = rowLimit
	}
	for i := 0; i < keep; i++ {
		key := browseCapKey(i)
		read.Rows = append(read.Rows, destinationRow{Key: key})
		read.PerRow[key] = map[string]string{}
	}
	read.RowsPrinted = len(read.Rows)
	read.RowsOmitted = read.RowsRead - read.RowsPrinted
	return read
}

func browseCapKey(index int) string {
	digits := []byte("0000000")
	value := index + 1000
	for position := len(digits) - 1; position >= 0 && value > 0; position-- {
		digits[position] = byte('0' + value%10)
		value /= 10
	}
	return string(digits)
}

func TestBrowsePrintedCapacityNeverReservesMoreThanWasRead(t *testing.T) {
	cases := []struct {
		limit, read, want int
	}{
		{200, 3, 3},     // a short list does not allocate as if it were the cap
		{200, 500, 200}, // a long list does not allocate for rows it drops
		{0, 42, 42},     // no limit keeps everything that came back
		{5, 5, 5},       // exactly at the cap
	}
	for _, tc := range cases {
		if got := browsePrintedCapacity(tc.limit, tc.read); got != tc.want {
			t.Fatalf("browsePrintedCapacity(%d, %d) = %d, want %d", tc.limit, tc.read, got, tc.want)
		}
	}
}

func TestBrowseReadTextStatesTheCut(t *testing.T) {
	var out bytes.Buffer
	if _, err := writeBrowseReadText(&out, browseReadCapFixture(500, 200)); err != nil {
		t.Fatalf("err=%v", err)
	}
	text := out.String()
	// The numbers are derivable from the fixture: 500 read, 200 printed,
	// 300 omitted under a limit of 200.
	for _, want := range []string{
		"rows 500 read, 200 printed, 300 omitted (limit 200)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the text form is missing %q:\n%s", want, text)
		}
	}
}

func TestBrowseReadTextStaysQuietWhenNothingWasCut(t *testing.T) {
	var out bytes.Buffer
	if _, err := writeBrowseReadText(&out, browseReadCapFixture(3, 200)); err != nil {
		t.Fatalf("err=%v", err)
	}
	text := out.String()
	if !strings.Contains(text, "rows 3 read, 3 printed, 0 omitted (limit 200)") {
		t.Fatalf("the text form does not state the full row set:\n%s", text)
	}
	if strings.Contains(text, "omitted (") && strings.Contains(text, "300") {
		t.Fatalf("the text form names an omission that did not happen:\n%s", text)
	}
}

func TestBrowseReadHTMLStatesTheCut(t *testing.T) {
	var out bytes.Buffer
	if _, err := writeBrowseReadHTML(&out, browseReadCapFixture(500, 200)); err != nil {
		t.Fatalf("err=%v", err)
	}
	page := out.String()
	for _, want := range []string{
		`id="rows-omitted"`,
		"300 of 500 rows are not printed",
		"this page keeps 200 rows (limit 200)",
		"only their printing is capped",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page is missing %q", want)
		}
	}
	// The notice must come before the table: a reader who scrolls the rows
	// should already know they are a part of the list.
	notice := strings.Index(page, `id="rows-omitted"`)
	table := strings.Index(page, "<table>")
	if notice < 0 || table < 0 || notice > table {
		t.Fatalf("the omission notice is not before the table (notice=%d table=%d)", notice, table)
	}
}

func TestBrowseReadHTMLStaysQuietWhenNothingWasCut(t *testing.T) {
	var out bytes.Buffer
	if _, err := writeBrowseReadHTML(&out, browseReadCapFixture(3, 200)); err != nil {
		t.Fatalf("err=%v", err)
	}
	page := out.String()
	if strings.Contains(page, `id="rows-omitted"`) {
		t.Fatalf("the page warns about an omission that did not happen")
	}
	// The rows themselves must still be there: staying quiet is not the same as
	// hiding the list.
	if !strings.Contains(page, "<table>") || !strings.Contains(page, browseCapKey(0)) {
		t.Fatalf("the page lost the rows while staying quiet")
	}
}
