package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/targetgen"
)

// TestTheGeneratedApplicationAgreesWithTheViewOnARowComparison reads the same
// seeded order lines through `tei view` and through the generated application.
// The rule is the shipped every-at-most with one constant limit and
// `refutes on some rows`. The expected answers are written from the seed:
// 1001 holds 2, 0 and 5; 1002 holds 3 and 12; 1003 has no lines.
func TestTheGeneratedApplicationAgreesWithTheViewOnARowComparison(t *testing.T) {
	cliBinary, dsn := rowScopedProductFixture(t)
	root := rowScopedProductWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: code=%d stdout=%s stderr=%s",
			validated.code, validated.stdout, validated.stderr)
	}
	const ruleID = "sales.order.lines.quantity_at_most_5"

	for _, tc := range []struct {
		order, state string
	}{
		{"1001", "satisfied"},
		{"1002", "not-satisfied"},
		{"1003", "satisfied"},
	} {
		report, got := runRowScopedProductView(t, cliBinary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "complete" {
			t.Fatalf("order %s view coverage=%q, want complete", tc.order, read.Coverage)
		}
		if answer := read.PerRelation[ruleID]; answer != tc.state {
			t.Fatalf("order %s view %s=%q, independently expected %q",
				tc.order, ruleID, answer, tc.state)
		}
		if reason, held := read.PerRelationUndecided[ruleID]; held {
			t.Fatalf("order %s decided answer is also undecided (%q)", tc.order, reason)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{ruleID},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if app.Reader == nil || app.Reader.Coverage == nil || !app.Reader.Coverage.Complete {
		t.Fatalf("the reader does not carry a complete coverage: %+v", app.Reader)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        t.TempDir(),
		ModulePath: "example.com/row-comparison-agreement",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	binary := writeRowComparisonBinary(t, built.Binary)
	server := startGeneratedServer(t, binary, dsn)
	defer server.stop()

	for _, tc := range []struct {
		order, state string
	}{
		{"1001", "satisfied"},
		{"1002", "not-satisfied"},
		{"1003", "satisfied"},
	} {
		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s generated coverage=%q, want complete", tc.order, body.Coverage)
		}
		if body.Answers[ruleID] != tc.state {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, ruleID, body.Answers[ruleID], tc.state, body.Answers, body.Reasons)
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answer carries reasons: %v", tc.order, body.Reasons)
		}
	}
}

// writeRowComparisonBinary writes the built application where the server
// helper can start it.
func writeRowComparisonBinary(t *testing.T, data []byte) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "row-comparison-app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}
