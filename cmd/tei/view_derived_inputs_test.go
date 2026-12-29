package main

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/decisiontable"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// The declared derivation, the value of the same name the Query returns, and
// what the read says when it does not use the first (#8141).
func TestViewDerivedInputsNeverReplacesADeclaredDerivationSilently(t *testing.T) {
	loaded, err := workspace.Load(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	var table workspace.DecisionTable
	for _, candidate := range loaded.DecisionTables {
		if candidate.Operator == "governance.exception_coverage" {
			table = candidate
		}
	}
	var relation semantic.Relation
	var target semantic.Data
	for _, namespace := range loaded.World.Semantics {
		for index := range namespace.Data {
			data := &namespace.Data[index]
			if data.ID == "governance.exception" {
				// The example's Query returns no item named as the input, so this
				// test adds one to the Data to state what such a Query is read as.
				data.Attributes = append(data.Attributes, semantic.Attribute{
					ID: "governance.exception.exception_in_period", Symbol: "exception_in_period", TypeRef: "std.boolean"})
			}
			if data.ID == "governance.exception" {
				target = *data
			}
			for _, candidate := range data.Relations {
				if candidate.Target == "governance.exception" {
					relation = candidate
				}
			}
		}
	}
	const prefix = "governance.exception."
	period := func(changes map[string]any) map[core.CanonicalID]any {
		row := map[core.CanonicalID]any{
			prefix + "valid_from": "2026-04-01", prefix + "valid_to": "2026-09-30", prefix + "evaluated_on": "2026-06-01",
		}
		for name, value := range changes {
			row[core.CanonicalID(prefix+name)] = value
		}
		return row
	}
	without := func(row map[core.CanonicalID]any, name string) map[core.CanonicalID]any {
		row = maps.Clone(row)
		delete(row, core.CanonicalID(prefix+name))
		return row
	}
	derive := func(t *testing.T, rows ...map[core.CanonicalID]any) ([]decisiontable.DecisionInputValue, []decisionDerivedReport, string) {
		t.Helper()
		var read []driver.ContractQueryRow
		for _, row := range rows {
			read = append(read, driver.ContractQueryRow{Attributes: row})
		}
		detail, err := validationread.NewDetail(loaded.World.Semantics, relation, target, read, validationeval.CoverageComplete)
		if err != nil {
			t.Fatal(err)
		}
		values, reports, notUsed, err := viewDerivedInputs(loaded, detail, table, nil)
		if err != nil {
			t.Fatal(err)
		}
		var ofPeriod []decisionDerivedReport
		for _, row := range reports {
			for _, input := range row {
				if input.Input == "exception_in_period" {
					ofPeriod = append(ofPeriod, input)
				}
			}
		}
		return values["exception_in_period"], ofPeriod, notUsed["exception_in_period"]
	}

	for _, test := range []struct {
		name      string
		row       map[core.CanonicalID]any
		value     string
		undecided string
	}{
		{"derived", period(nil), "true", ""},
		{"out of period", period(map[string]any{"evaluated_on": "2026-10-01"}), "false", ""},
		{"the Query agrees", period(map[string]any{"exception_in_period": true}), "true", ""},
		{"the Query says otherwise", period(map[string]any{"exception_in_period": false}), "", "derive true, but the Query returns false in governance.exception.exception_in_period"},
		{"the Query says NULL", period(map[string]any{"exception_in_period": nil}), "", "derive true, but the Query returns NULL"},
		{"a rule reads NULL", period(map[string]any{"valid_to": nil, "exception_in_period": true}), "", "evaluated_on_not_after_valid_to is undecided"},
		{"an item was not returned", without(period(nil), "evaluated_on"), "", "is undecided"},
	} {
		t.Run(test.name, func(t *testing.T) {
			// A second row must not change what the read makes of the first.
			second := maps.Clone(test.row)
			second[prefix+"valid_from"] = nil
			for _, rows := range [][]map[core.CanonicalID]any{{test.row}, {test.row, second}} {
				values, reports, notUsed := derive(t, rows...)
				if notUsed != "" || len(values) != len(rows) || len(reports) != len(rows) {
					t.Fatalf("%d rows: values=%v reports=%v notUsed=%q", len(rows), values, reports, notUsed)
				}
				if len(reports[0].EvaluatedRules) == 0 {
					t.Errorf("%d rows: %+v names no evaluated rule", len(rows), reports[0])
				}
				if reports[0].Value != test.value || !strings.Contains(reports[0].Undecided, test.undecided) || (test.undecided == "") != (reports[0].Undecided == "") {
					t.Errorf("%d rows: %+v, want value %q, undecided %q", len(rows), reports[0], test.value, test.undecided)
				}
				if decided := values[0].State == decisiontable.DecisionValuePresent; decided != (test.value != "") || values[0].Truth != (test.value == "true") {
					t.Errorf("%d rows: the decision reads %+v, want %q", len(rows), values[0], test.value)
				}
			}
		})
	}

	// The Query returns the input but not every item the rules read: the value it
	// returns does not stand in, and the input is undecided.
	values, reports, notUsed := derive(t, without(period(map[string]any{"exception_in_period": false}), "evaluated_on"))
	if notUsed != "" || len(values) != 1 || values[0].State != decisiontable.DecisionValueNotFetched ||
		len(reports) != 1 || reports[0].Value != "" || !strings.Contains(reports[0].Undecided, "is undecided") || len(reports[0].UndecidedReasons) == 0 {
		t.Errorf("values=%v reports=%+v notUsed=%q", values, reports, notUsed)
	}
	// A rule that needs more than the row leaves the input undecided, and the
	// read says whether it needs another Data or every row: the two are repaired differently.
	namespaces := slices.Clone(loaded.World.Semantics)
	namespaces[0].Validations = append(slices.Clone(namespaces[0].Validations),
		semantic.Validation{ID: "governance.other_data", Kind: semantic.ValidationNotAfter, Attribute: "governance.approval.approved_on", Compared: "governance.approval.revoked_on"},
		semantic.Validation{ID: "governance.every_row", Kind: semantic.ValidationRelationUnique, Attribute: prefix + "valid_from", Relation: relation.ID})
	extended := loaded
	extended.World.Semantics = namespaces
	detail, err := validationread.NewDetail(namespaces, relation, target, []driver.ContractQueryRow{{Attributes: period(nil)}}, validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	for rule, want := range map[core.CanonicalID]string{
		"governance.other_data": "rule governance.other_data reads governance.approval.approved_on, which is not an item of governance.exception",
		"governance.every_row":  "rule governance.every_row reads every row of governance.regulation.exceptions",
	} {
		one := table
		one.Derivations = slices.Clone(table.Derivations)
		for index := range one.Derivations {
			one.Derivations[index].Rules = []core.CanonicalID{rule}
		}
		values, reports, notUsed, err := viewDerivedInputs(extended, detail, one, nil)
		if err != nil {
			t.Fatal(err)
		}
		// Only the input an item is named after is decided about here; the other
		// stays with the caller.
		of := values["exception_in_period"]
		if len(values) != 1 || len(of) != 1 || of[0].State != decisiontable.DecisionValueNotFetched ||
			len(reports[0]) != 1 || reports[0][0].Undecided != want ||
			reports[0][0].EvaluatedRules == nil || len(reports[0][0].EvaluatedRules) != 0 || notUsed["exception_in_period"] != "" || notUsed["exception_granted"] != want {
			t.Errorf("%s: values=%v reports=%+v notUsed=%v, want %q", rule, values, reports, notUsed, want)
		}
	}
	// Without a row nothing was read or derived, so no source is claimed.
	empty, err := validationread.NewDetail(loaded.World.Semantics, relation, target, nil, validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	if input := viewDecisionInputOf(empty, table, "exception_in_period", nil, nil); input.Item != "" || input.DerivedFrom != nil {
		t.Errorf("a read of no row states a source: %+v", input)
	}
	const fedBy = "the earlier decision sales.a supplies it"
	read := destinationReadFixture()
	read.DecisionTables = []destinationDecisionTable{{Operator: "governance.exception_coverage", Inputs: []destinationDecisionInput{{Name: "exception_in_period", DerivationNotUsed: fedBy}}}}
	read.DecisionPerRow = map[string]map[string]destinationDecisionAnswer{`["1001"]`: {
		"sales.a": {Outcome: "matched", Rows: []int{1}, Derived: []decisionDerivedReport{{Input: "x", Rules: []string{"sales.r1", "sales.r2"}, Value: "true"}}},
		"sales.b": {Outcome: "undecided", Unread: []string{"band", "y"}, Derived: []decisionDerivedReport{{Input: "y", Undecided: "rule sales.r3 is undecided"}}},
	}}
	var page strings.Builder
	if _, err := writeDestinationReadHTML(&page, read); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<td>rows 1; x = true by sales.r1, sales.r2</td>",
		"<td>not read: band; y not derived: rule sales.r3 is undecided</td>",
		"<li><code>governance.exception_coverage</code> の <code>exception_in_period</code>: " + fedBy + "</li>",
	} {
		if !strings.Contains(page.String(), want) {
			t.Errorf("the page does not say %s", want)
		}
	}
}
