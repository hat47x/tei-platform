package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheGeneratedApplicationAgreesWithTheViewOnPartialExistentialReads removes
// the `covers` declaration so the same Query returns the same rows without
// stating that they are every line. The view and the generated application must
// then agree on the two behaviours of `confirms on some rows`:
//
//   - a witness that was read settles the rule however much was read;
//   - no witness and a partial read cannot say none exists: undecided,
//     relation-partially-read, about the subject attribute.
//
// The seed is the number-dual one: 1090 holds 10, 0 and 20; 1091 holds 10 and
// 20. The bounds are floor 5 and limit 15, so 1090 has a witness for both
// questions and 1091 only for "above".
func TestTheGeneratedApplicationAgreesWithTheViewOnPartialExistentialReads(t *testing.T) {
	cliBinary, dsn := numberDualFixture(t)
	root := numberDualWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: code=%d stdout=%s stderr=%s",
			validated.code, validated.stdout, validated.stderr)
	}

	// Removing the declaration is the only change: the Query, the rows and the
	// rules stay exactly as they were.
	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const declaration = "    covers sales.order.lines\n"
	if strings.Count(string(binding), declaration) != 1 {
		t.Fatalf("unexpected reference binding: %s", binding)
	}
	if err := os.WriteFile(bindingPath, []byte(strings.Replace(string(binding), declaration, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	const (
		someBelow = "sales.order.lines.some_amount_below_floor"
		someAbove = "sales.order.lines.some_amount_above_limit"
		subject   = "sales.order_line.unit_price"
	)
	for _, tc := range []struct {
		order, below, above string
		belowUndecided      bool
	}{
		{"1090", "satisfied", "satisfied", false},
		{"1091", "undecided", "satisfied", true},
	} {
		report, got := runRowScopedProductView(t, cliBinary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "partial" {
			t.Fatalf("order %s view coverage=%q, want partial (the covers declaration was removed)", tc.order, read.Coverage)
		}
		if answer := read.PerRelation[someAbove]; answer != tc.above {
			t.Fatalf("order %s view %s=%q, independently expected %q", tc.order, someAbove, answer, tc.above)
		}
		if tc.belowUndecided {
			reason, undecided := read.PerRelationUndecided[someBelow]
			if !undecided || !strings.Contains(reason, "relation-partially-read") {
				t.Fatalf("order %s view %s reason=(%q,%t), independently expected undecided relation-partially-read",
					tc.order, someBelow, reason, undecided)
			}
		} else if answer := read.PerRelation[someBelow]; answer != tc.below {
			t.Fatalf("order %s view %s=%q, independently expected %q", tc.order, someBelow, answer, tc.below)
		}
	}

	application := buildNumberDualApplication(t, root)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	for _, tc := range []struct {
		order, below, above string
		belowUndecided      bool
	}{
		{"1090", "satisfied", "satisfied", false},
		{"1091", "undecided", "satisfied", true},
	} {
		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "partial" {
			t.Fatalf("order %s generated coverage=%q, want partial", tc.order, body.Coverage)
		}
		if body.Answers[someAbove] != tc.above {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, someAbove, body.Answers[someAbove], tc.above, body.Answers, body.Reasons)
		}
		if body.Answers[someBelow] != tc.below {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, someBelow, body.Answers[someBelow], tc.below, body.Answers, body.Reasons)
		}
		if tc.belowUndecided {
			if body.Reasons[someBelow] != "relation-partially-read (relation sales.order.lines / attribute sales.order_line.unit_price)" {
				t.Fatalf("order %s generated %s reason=%q, independently expected relation-partially-read",
					tc.order, someBelow, body.Reasons[someBelow])
			}
			if body.Abouts[someBelow] != subject {
				t.Fatalf("order %s generated %s about=%q, independently expected %q",
					tc.order, someBelow, body.Abouts[someBelow], subject)
			}
		} else if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answers carry reasons: %v", tc.order, body.Reasons)
		}
	}
}
