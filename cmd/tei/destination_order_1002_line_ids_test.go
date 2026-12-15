package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Order 1002 owns the order lines with ids 4 and 5. The real-PostgreSQL tests
// rely on that, and read the expected answers by line id; this test pins it
// without a database. The expectation is written by hand from seed.sql and
// docs/first-change.md ("| 1002 | 4・5 |"), not computed from a generated
// application: line 4 is line_number 1, quantity 3, unit_price 100 of A-100,
// line 5 is line_number 2, quantity 12, unit_price 250 of B-200.
func TestOrder1002LineIDsAgreeAcrossSeedExpectationsAndGuide(t *testing.T) {
	fixtures := filepath.Join("..", "..", "testdata", "destination-order-change")

	seed, err := os.ReadFile(filepath.Join(fixtures, "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile(`\((\d+), (\d+), (\d+), '([^']+)', (\d+), (\d+)\)`)
	var got []string
	for _, m := range row.FindAllStringSubmatch(string(seed), -1) {
		if m[2] == "1002" {
			got = append(got, strings.Join(append([]string{m[1]}, m[3:]...), "/"))
		}
	}
	want := []string{"4/1/A-100/3/100", "5/2/B-200/12/250"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("seed.sql lines of order 1002 (id/line_number/item/quantity/unit_price)=%v, want %v", got, want)
	}

	for _, file := range []string{"expected-before.json", "expected-after.json", "expected-rewrite-after.json"} {
		raw, err := os.ReadFile(filepath.Join(fixtures, file))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Orders map[string]struct {
				PerLine map[string]json.RawMessage `json:"perLine"`
			} `json:"orders"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		var ids []string
		for id := range doc.Orders["1002"].PerLine {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		if strings.Join(ids, ",") != "4,5" {
			t.Fatalf("%s: line ids of order 1002=%v, want [4 5]", file, ids)
		}
	}

	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "first-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(guide), "| 1002 | 4・5 |") {
		t.Fatal("docs/first-change.md no longer says order 1002 holds line ids 4 and 5")
	}
}
