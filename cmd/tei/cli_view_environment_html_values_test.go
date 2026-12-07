package main

import (
	"bytes"
	"strings"
	"testing"

	"tei/internal/core"
)

// A header-detail page that shows only the rule answers is a report about the
// rows, not the rows. A customer came for the order's lines, so the page must
// show the values the read carried, beside the answers about them.

func destinationReadValuesFixture() destinationRead {
	return destinationRead{
		Application:   "shop_catalog",
		Pattern:       "shop_catalog.order_record",
		Environment:   "development",
		Relation:      "shop.order.lines",
		KeyAttributes: []core.CanonicalID{"shop.order_line.order_line_id"},
		Coverage:      "partial",
		Rows: []destinationRow{
			{
				Key: "9001",
				Fields: map[string]destinationField{
					"shop.order_line.product_code": {State: "present", Value: "P-101"},
					"shop.order_line.quantity":     {State: "present", Value: "2"},
					"shop.order_line.unit_price":   {State: "null"},
				},
			},
		},
		PerRow: map[string]map[string]string{
			"9001": {"shop.order_line.quantity_positive": "satisfied"},
		},
	}
}

func TestDestinationReadHTMLShowsTheRowValues(t *testing.T) {
	var out bytes.Buffer
	if code, err := writeDestinationReadHTML(&out, destinationReadValuesFixture()); err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	page := out.String()
	for _, want := range []string{
		"shop.order_line.product_code",
		"P-101",
		"2",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not show %q", want)
		}
	}
	// A field the row holds no value for is NULL, not an empty cell.
	if !strings.Contains(page, "NULL") {
		t.Fatal("the page does not mark an absent value as NULL")
	}
}

func TestDestinationReadHTMLEmptyRowShowsNoValuesBlock(t *testing.T) {
	read := destinationReadValuesFixture()
	read.Rows = nil
	var out bytes.Buffer
	if code, err := writeDestinationReadHTML(&out, read); err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	// No rows means no values section; the page says so plainly.
	if strings.Contains(out.String(), "行ごとの値と答え") {
		t.Fatal("the page shows a values section with no rows")
	}
}
