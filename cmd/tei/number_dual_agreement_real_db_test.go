package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/targetgen"
)

// TestTheGeneratedApplicationAgreesWithTheViewOnTheNumberDuals reads the same
// seeded amounts through `tei view` and through the generated application.
// The rules are the shipped existential operators some-below and some-above,
// both with one constant bound and `confirms on some rows`.
func TestTheGeneratedApplicationAgreesWithTheViewOnTheNumberDuals(t *testing.T) {
	cliBinary, dsn := numberDualFixture(t)
	root := numberDualWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: code=%d stdout=%s stderr=%s",
			validated.code, validated.stdout, validated.stderr)
	}
	const (
		someBelow = "sales.order.lines.some_amount_below_floor"
		someAbove = "sales.order.lines.some_amount_above_limit"
	)

	for _, tc := range []struct {
		order, below, above string
	}{
		{"1090", "satisfied", "satisfied"},
		{"1091", "not-satisfied", "satisfied"},
	} {
		report, got := runRowScopedProductView(t, cliBinary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "complete" {
			t.Fatalf("order %s view coverage=%q, want complete", tc.order, read.Coverage)
		}
		if answer := read.PerRelation[someBelow]; answer != tc.below {
			t.Fatalf("order %s view %s=%q, independently expected %q", tc.order, someBelow, answer, tc.below)
		}
		if answer := read.PerRelation[someAbove]; answer != tc.above {
			t.Fatalf("order %s view %s=%q, independently expected %q", tc.order, someAbove, answer, tc.above)
		}
		if len(read.PerRelationUndecided) != 0 {
			t.Fatalf("order %s complete read reported undecided relations: %v", tc.order, read.PerRelationUndecided)
		}
	}

	application := buildNumberDualApplication(t, root)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	for _, tc := range []struct {
		order, below, above string
	}{
		{"1090", "satisfied", "satisfied"},
		{"1091", "not-satisfied", "satisfied"},
	} {
		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s generated coverage=%q, want complete", tc.order, body.Coverage)
		}
		if body.Answers[someBelow] != tc.below {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, someBelow, body.Answers[someBelow], tc.below, body.Answers, body.Reasons)
		}
		if body.Answers[someAbove] != tc.above {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, someAbove, body.Answers[someAbove], tc.above, body.Answers, body.Reasons)
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answers carry reasons: %v", tc.order, body.Reasons)
		}
	}
}

// buildNumberDualApplication generates and builds the application for the dual
// workspace. attempt is only used to give the two builds different binary
// paths inside one test.
func buildNumberDualApplication(t *testing.T, root string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order.lines.some_amount_below_floor",
			"sales.order.lines.some_amount_above_limit",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate the number dual application: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/number-dual-agreement",
	})
	if err != nil {
		t.Fatalf("build the number dual application: %v", err)
	}
	return writeNumberDualBinary(t, built.Binary)
}

func writeNumberDualBinary(t *testing.T, data []byte) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "number-dual-app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}
