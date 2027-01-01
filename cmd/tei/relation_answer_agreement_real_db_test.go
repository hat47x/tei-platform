package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// TestTheGeneratedApplicationAgreesWithTheViewOnNoOverlap reads the same rows
// through the product's `tei view` and through the generated application, and
// compares the answers, the undecided reasons and the coverage. The expected
// states are written from the seeded periods and the rule's meaning; neither
// side is used as the other's expectation.
func TestTheGeneratedApplicationAgreesWithTheViewOnNoOverlap(t *testing.T) {
	cliBinary, dsn := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the no-overlap rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	// The hand-written expectation for the seeded orders. The view and the
	// generated application must both answer this, and they must agree with
	// each other on the open reason.
	viewReasons := map[string]string{}
	for _, tc := range []struct {
		order, state, reason string
	}{
		{"1200", "not-satisfied", ""},
		{"1201", "not-satisfied", ""},
		{"1202", "satisfied", ""},
		{"1203", "undecided", "value-null"},
		{"1204", "undecided", "value-null"},
		{"1205", "undecided", "value-null"},
		{"1206", "satisfied", ""},
		{"1207", "not-satisfied", ""},
	} {
		report, got := runRowScopedProductView(t, cliBinary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "complete" {
			t.Fatalf("order %s view coverage=%q, want complete", tc.order, read.Coverage)
		}
		viewAnswer, present := read.PerRelation[noOverlapRuleID]
		if !present || viewAnswer != tc.state {
			t.Fatalf("order %s view %s=%q (present=%t), independently expected %q",
				tc.order, noOverlapRuleID, viewAnswer, present, tc.state)
		}
		reason, held := read.PerRelationUndecided[noOverlapRuleID]
		viewReasons[tc.order] = reason
		if held != (tc.reason != "") || (held && !strings.HasPrefix(reason, tc.reason)) {
			t.Fatalf("order %s view reason=(%q,%t), expected %q", tc.order, reason, held, tc.reason)
		}
	}

	application := buildNoOverlapApplication(t, root,
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
		noOverlapRuleID)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	for _, tc := range []struct {
		order, state, reason, about string
	}{
		{"1200", "not-satisfied", "", ""},
		{"1201", "not-satisfied", "", ""},
		{"1202", "satisfied", "", ""},
		{"1203", "undecided", "value-null", noOverlapEndAttribute},
		{"1204", "undecided", "value-null", noOverlapEndAttribute},
		{"1205", "undecided", "value-null", noOverlapEndAttribute},
		{"1206", "satisfied", "", ""},
		{"1207", "not-satisfied", "", ""},
	} {
		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s generated coverage=%q, want complete", tc.order, body.Coverage)
		}
		if body.Answers[noOverlapRuleID] != tc.state {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, noOverlapRuleID, body.Answers[noOverlapRuleID], tc.state, body.Answers, body.Reasons)
		}
		if tc.reason == "" && (len(body.Reasons) != 0 || len(body.Abouts) != 0) {
			t.Fatalf("order %s decided answer carries reasons/abouts: %v %v", tc.order, body.Reasons, body.Abouts)
		}
		if tc.reason != "" && body.Reasons[noOverlapRuleID] != viewReasons[tc.order] {
			t.Fatalf("order %s generated reason=%q, the view reports %q; the two reads must say the same sentence",
				tc.order, body.Reasons[noOverlapRuleID], viewReasons[tc.order])
		}
		if tc.about != "" && body.Abouts[noOverlapRuleID] != tc.about {
			t.Fatalf("order %s generated about=%q, independently expected %q", tc.order, body.Abouts[noOverlapRuleID], tc.about)
		}
	}

	checkPeriodDayReading(t, cliBinary, root, dsn, server)

	// The partly read relation. Without the `covers` declaration the Query
	// still runs, but the view and the generated application both report
	// partial; an overlap that was seen still refutes, and a read that saw
	// none cannot say none exists.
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
	partialApp := buildNoOverlapApplication(t, root,
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
		noOverlapRuleID)
	partialServer := startGeneratedServer(t, partialApp, dsn)
	defer partialServer.stop()

	for _, tc := range []struct {
		order, state, reason, about string
	}{
		{"1200", "not-satisfied", "", ""},
		{"1202", "undecided", "relation-partially-read", noOverlapStartAttribute},
	} {
		report, got := runRowScopedProductView(t, cliBinary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("partial view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "partial" {
			t.Fatalf("order %s partial view coverage=%q, want partial", tc.order, read.Coverage)
		}
		if read.PerRelation[noOverlapRuleID] != tc.state {
			t.Fatalf("order %s partial view %s=%q, independently expected %q",
				tc.order, noOverlapRuleID, read.PerRelation[noOverlapRuleID], tc.state)
		}
		if tc.reason != "" && !strings.HasPrefix(read.PerRelationUndecided[noOverlapRuleID], tc.reason) {
			t.Fatalf("order %s partial view reason=%q, independently expected %q",
				tc.order, read.PerRelationUndecided[noOverlapRuleID], tc.reason)
		}

		body := fetchRelationAnswers(t, partialServer, tc.order)
		if body.Coverage != "partial" {
			t.Fatalf("order %s generated partial coverage=%q, want partial", tc.order, body.Coverage)
		}
		if body.Answers[noOverlapRuleID] != tc.state {
			t.Fatalf("order %s generated partial %s=%q, independently expected %q",
				tc.order, noOverlapRuleID, body.Answers[noOverlapRuleID], tc.state)
		}
		if tc.reason != "" && body.Reasons[noOverlapRuleID] != read.PerRelationUndecided[noOverlapRuleID] {
			t.Fatalf("order %s generated partial reason=%q, the view reports %q; the two reads must say the same sentence",
				tc.order, body.Reasons[noOverlapRuleID], read.PerRelationUndecided[noOverlapRuleID])
		}
		if tc.about != "" && body.Abouts[noOverlapRuleID] != tc.about {
			t.Fatalf("order %s generated partial about=%q, independently expected %q",
				tc.order, body.Abouts[noOverlapRuleID], tc.about)
		}
	}
}

// A driver can represent a date as a timestamp at midnight. Keep the same
// rows, query and generated binary, but give one start in each of orders 1201
// and 1202 a time of day. Dropping the time would invent opposite answers
// (overlapping and apart); neither is a valid reading of a calendar day.
func checkPeriodDayReading(t *testing.T, cli, root, dsn string, server *generatedServer) {
	t.Helper()
	db := openIsolatedDatabase(t, dsn, noOverlapDatabase)
	if _, err := db.Exec(`alter table public.order_lines alter column period_start
		type timestamp without time zone using period_start + case order_line_id
			when 4 then time '12:00:00'
			when 6 then time '00:00:00.000001'
			else time '00:00:00'
		end`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(`alter table public.order_lines alter column period_start
			type date using period_start::date`); err != nil {
			t.Errorf("restore the date column: %v", err)
		}
	}()

	// Both starts of order 1200 are still whole days. The periods share April 15.
	report, got := runRowScopedProductView(t, cli, root, "1200")
	body := fetchRelationAnswers(t, server, "1200")
	if got.code != 0 || report.Result == nil || report.Result.PerRelation[noOverlapRuleID] != "not-satisfied" ||
		body.Coverage != "complete" || body.Answers[noOverlapRuleID] != "not-satisfied" {
		t.Fatalf("midnight must still name its own day: view=%s generated=%+v", got.stdout, body)
	}

	for _, order := range []string{"1201", "1202"} {
		report, got := runRowScopedProductView(t, cli, root, order)
		if got.code == 0 || report.Error == nil || report.Error.Code != "VIEW_EXECUTION_FAILED" ||
			!strings.Contains(report.Error.Message, noOverlapStartAttribute) || !strings.Contains(report.Error.Message, "has a time of day") {
			t.Errorf("order %s: expected the view to refuse a start with a time of day, got %s", order, got.stdout)
		}
		body := fetchRelationAnswers(t, server, order)
		answer := body.Answers[noOverlapRuleID]
		if body.Coverage != "complete" || !strings.HasPrefix(answer, "error:") || !strings.Contains(answer, "has a time of day") {
			t.Errorf("order %s: a complete read cannot turn a time into a day, got %+v", order, body)
		}
	}
}

// noOverlapStartAttribute is the Attribute the seeded period starts with.
const noOverlapStartAttribute = "sales.order_line.period_start"

const noOverlapEndAttribute = "sales.order_line.period_end"

type relationAnswerBody struct {
	Coverage string            `json:"coverage"`
	Why      string            `json:"why"`
	Answers  map[string]string `json:"answers"`
	Reasons  map[string]string `json:"reasons"`
	Abouts   map[string]string `json:"abouts"`
}

func fetchRelationAnswers(t *testing.T, server *generatedServer, order string) relationAnswerBody {
	t.Helper()
	raw := server.get(t, "/relations?order_id="+order)
	var body relationAnswerBody
	decoder := json.NewDecoder(strings.NewReader(raw))
	if err := decoder.Decode(&body); err != nil {
		t.Fatalf("decode /relations for order %s: %v (%s)", order, err, raw)
	}
	return body
}

// buildNoOverlapApplication generates and builds the application for the
// period workspace with the given reader, without going through the CLI: the
// agreement is between the generated artifact and the view, so neither has to
// be produced by the other's command path.
func buildNoOverlapApplication(t *testing.T, root, readerID string, rules ...string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: rules, ReaderID: readerID})
	if err != nil {
		t.Fatalf("generate the no-overlap application: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/no-overlap-agreement",
	})
	if err != nil {
		t.Fatalf("build the no-overlap application: %v", err)
	}
	binary := filepath.Join(t.TempDir(), fmt.Sprintf("app-%d", time.Now().UnixNano()))
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}
