package main

import (
	"bytes"
	"strings"
	"testing"

	"tei/internal/core"
)

// A list page that shows only the business key and the rule answers is a
// report about the rows, not the rows. A visitor of a public catalog came for
// the code, the name and the price, so the page must show the columns the
// Query selected, in the order the Query declared them.
//
// These expectations come from the requirement, not from the template: the
// page must carry the column names, the values, and the difference between a
// value the row does not hold and a value that is empty.

func browseColumnFixture() browseRead {
	return browseRead{
		Application: "shop_catalog",
		Pattern:     "shop_catalog.catalog",
		Environment: "development",
		Query:       "shop_catalog.catalog",
		Data:        "shop.product",
		Relation:    "shop.product",
		KeyAttributes: []core.CanonicalID{
			"shop.product.product_id",
		},
		Columns: []core.CanonicalID{
			"shop.product.code",
			"shop.product.name",
			"shop.product.price",
		},
		Coverage:    "partial",
		CoverageWhy: "a browse Query may restrict or limit the rows it returns",
		RowsRead:    2,
		RowsPrinted: 2,
		RowLimit:    200,
		Rows: []destinationRow{
			{
				Key: "101",
				Fields: map[string]destinationField{
					"shop.product.code":  {State: "present", Value: "P-101"},
					"shop.product.name":  {State: "present", Value: "缶コーヒー"},
					"shop.product.price": {State: "present", Value: "1200"},
				},
			},
			{
				Key: "102",
				Fields: map[string]destinationField{
					"shop.product.code":  {State: "present", Value: "P-102"},
					"shop.product.name":  {State: "present", Value: ""},
					"shop.product.price": {State: "null"},
				},
			},
		},
		PerRow: map[string]map[string]string{
			"101": {"shop.product.price_non_negative": "satisfied"},
			"102": {"shop.product.price_non_negative": "not-satisfied"},
		},
	}
}

func TestBrowseReadHTMLShowsTheColumnsTheQuerySelected(t *testing.T) {
	var out bytes.Buffer
	if code, err := writeBrowseReadHTML(&out, browseColumnFixture()); err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	page := out.String()

	for _, want := range []string{
		"shop.product.code",
		"shop.product.name",
		"shop.product.price",
		"P-101",
		"缶コーヒー",
		"1200",
		"P-102",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not show %q", want)
		}
	}

	// A row that holds no value and a row that was not fetched are two
	// different facts, and neither is the empty string.
	if !strings.Contains(page, "NULL") {
		t.Fatalf("the page does not mark a value the row does not hold as NULL")
	}
}

func TestBrowseReadTextShowsTheColumnsTheQuerySelected(t *testing.T) {
	var out bytes.Buffer
	// The text form answers with the number of characters it wrote.
	if wrote, err := writeBrowseReadText(&out, browseColumnFixture()); err != nil || wrote == 0 {
		t.Fatalf("wrote=%d err=%v", wrote, err)
	}
	text := out.String()
	for _, want := range []string{
		"shop.product.code",
		"shop.product.name",
		"shop.product.price",
		"P-101",
		"缶コーヒー",
		"1200",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the text form does not show %q:\n%s", want, text)
		}
	}
}
