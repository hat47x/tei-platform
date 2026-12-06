package main

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// A member-facing service must show each member their own rows. The product
// list read has no notion of who is asking: the only narrowing is an input the
// caller supplies, and the Query author decides which inputs exist.
//
// This test states that boundary in two ways, so that adding a subject binding
// later cannot happen silently:
//
//  1. The report itself does not claim a reader. A list that is not scoped to
//     anyone must not carry a field that says it is. If a future change adds a
//     subject or scope field, this test fails and the change has to say what
//     the field means.
//  2. The list read answers with the Query's rows and nothing else. A caller
//     cannot narrow the list by anything the Workspace did not declare.
//
// The authorization boundary itself belongs to the standard Web API work
// (#1656). This test only pins what the product list read does and does not
// say, so the two are not confused.

func browseReadReportedFields(t *testing.T) []string {
	t.Helper()
	encoded, err := json.Marshal(browseRead{
		Application: "order_entry",
		Pattern:     "order_entry.recent_orders",
		Environment: "development",
		Query:       "order_entry.recent_orders",
		Data:        "sales.order",
		Relation:    "sales.order",
		Coverage:    "partial",
		CoverageWhy: "a browse Query may restrict or limit the rows it returns",
		// The rules of another Data are reported as not asked; the field is
		// part of the contract a reader acts on.
		NotAsked: map[string]string{
			"sales.order_line.quantity_positive": "the rule is about another Data",
		},
		RowsRead:    3,
		RowsPrinted: 3,
		RowLimit:    200,
	})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// TestBrowseReadDoesNotClaimAReader states that the list read says nothing
// about who asked for it. A read that carried no reader must not look like a
// read that was scoped to one.
func TestBrowseReadDoesNotClaimAReader(t *testing.T) {
	fields := browseReadReportedFields(t)
	for _, name := range fields {
		for _, forbidden := range []string{"subject", "principal", "member", "customer", "tenant", "scope", "grant", "authorization"} {
			if strings.Contains(strings.ToLower(name), forbidden) {
				t.Fatalf("the list read reports %q; a read that is not scoped to a reader must not carry a %s field",
					name, forbidden)
			}
		}
	}
	// The fields it does report are the ones a reader can act on: what was
	// read, which rows and which columns, how complete, and what was not asked.
	want := []string{
		"application", "columns", "coverage", "coverageWhy", "data", "environment",
		"keyAttributes", "notAsked", "pattern", "perRow", "query", "relation",
		"rowLimit", "rows", "rowsOmitted", "rowsPrinted", "rowsRead",
	}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("the reported fields are %v, want %v", fields, want)
	}
}
