//go:build !tei_order_only && !tei_repair_only

package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The fixed candidate fixture (testdata/model-test-cases/fixed-candidates/
// order-entry-order-line.json, blob bc6111363f8ae50f0c50d6457cbb03900526d9cb)
// is the independent Expected of the model-derived candidates. This file
// answers the SAME fixture's cases on rows a real PostgreSQL table returned,
// through the product path (`tei view`): perRow for the single-record cases,
// perRelation for the relation-unique cases, perRowUndecided for the undecided
// ones, and a row-limited read for the partial-coverage ones.
//
// A case the physical table cannot hold is not evaluated and not claimed: the
// NOT NULL constraint on line_number refuses the NULL-line seeds, and the
// refusal is recorded as the fact it is — the rule was never asked. The
// database's refusal and the rule's evaluation stay separate, as the review
// requires.
//
// The expectations are read from the fixture file, which is hashed before and
// after the run; the connection must not move the independent Expected.
const fixedCandidatesDatabase = "tei_destination_order_e2e"

const fixedCandidatesFixturePath = "../../testdata/model-test-cases/fixed-candidates/order-entry-order-line.json"

type fixedCandidatesFixture struct {
	GeneratedData string `json:"generatedData"`
	SingleRecord  []struct {
		CaseID string            `json:"caseId"`
		Class  string            `json:"class"`
		Expect map[string]string `json:"expect"`
		Cells  []struct {
			Attribute string `json:"attribute"`
			State     string `json:"state"`
			Value     string `json:"value,omitempty"`
		} `json:"cells"`
	} `json:"singleRecordCases"`
	Relation []struct {
		CaseID     string            `json:"caseId"`
		RelationID string            `json:"relationId"`
		Subject    string            `json:"subject"`
		Class      string            `json:"class"`
		Coverage   string            `json:"coverage"`
		Expect     map[string]string `json:"expect"`
		Rows       []struct {
			Cells []struct {
				Attribute string `json:"attribute"`
				State     string `json:"state"`
				Value     string `json:"value,omitempty"`
			} `json:"cells"`
		} `json:"rows"`
	} `json:"relationCases"`
}

// fixedCandidatesCaseOrder maps the fixture's single-record cases to the
// orders this test seeds, one line per order, so the business keys the CLI
// reports are the rows the case describes.
type fixedCandidatesSeed struct {
	caseID     string
	order      string
	lineID     int64
	lineNumber string // "" means NULL
	quantity   string // "" means NULL
}

// fixedCandidatesView is the part of the product view report the fixture
// comparison reads, including perRowUndecided which the shared report type
// does not carry.
type fixedCandidatesView struct {
	Coverage             string                       `json:"coverage"`
	Rows                 []json.RawMessage            `json:"rows"`
	PerRow               map[string]map[string]string `json:"perRow"`
	PerRowUndecided      map[string]map[string]string `json:"perRowUndecided"`
	PerRelation          map[string]string            `json:"perRelation"`
	PerRelationUndecided map[string]string            `json:"perRelationUndecided"`
}

func TestTheFixedCandidateFixtureAnswersRealPostgresRows(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL fixed-candidate read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != fixedCandidatesDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", fixedCandidatesDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != fixedCandidatesDatabase {
		t.Fatalf("expected %q, got %q: %v", fixedCandidatesDatabase, actual, err)
	}

	fixtureBytes, err := os.ReadFile(fixedCandidatesFixturePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(fixtureBytes)
	fixtureHashBefore := hex.EncodeToString(sum[:])
	var fixture fixedCandidatesFixture
	if err := json.Unmarshal(fixtureBytes, &fixture); err != nil {
		t.Fatalf("decode the fixed candidate fixture: %v", err)
	}
	if fixture.GeneratedData != "sales.order_line" || len(fixture.SingleRecord) != 7 || len(fixture.Relation) != 6 {
		t.Fatalf("the fixture shape moved: data=%s single=%d relation=%d", fixture.GeneratedData, len(fixture.SingleRecord), len(fixture.Relation))
	}
	byCase := func(caseID string) (map[string]string, bool) {
		for _, c := range fixture.SingleRecord {
			if c.CaseID == caseID {
				return c.Expect, true
			}
		}
		for _, c := range fixture.Relation {
			if c.CaseID == caseID {
				return c.Expect, true
			}
		}
		return nil, false
	}

	// The table holds what the cases need: quantity is nullable (the
	// undecided-quantity case), line_number is NOT NULL (the physical fact the
	// NULL-line cases run into).
	createOrderLinesTable(t, db, orderLinesTableSpec{QuantityNullable: true})

	// The workspace is the shipped reference, as-is: the three validations the
	// application registers are the ones the fixture's rules name.
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the reference Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// Copies carrying row-limited Queries for the partial-coverage cases: a
	// LIMIT makes the read partial (the shipped row-limit decision). The
	// partial-distinct case reads one of three rows (no pair seen, undecided);
	// the partial-duplicate case reads both duplicate rows (the counterexample
	// was seen, so the partial read does not hide it).
	limited := map[string]string{}
	for _, limit := range []string{"1", "2"} {
		root := filepath.Join(t.TempDir(), "limited"+limit, "workspace")
		copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
		sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
		sqlText, err := os.ReadFile(sqlPath)
		if err != nil {
			t.Fatal(err)
		}
		const tail = "ORDER BY line_number, order_line_id;"
		if strings.Count(string(sqlText), tail) != 1 {
			t.Fatalf("unexpected Query tail: %s", sqlText)
		}
		if err := os.WriteFile(sqlPath, []byte(strings.Replace(string(sqlText), tail, "ORDER BY line_number, order_line_id LIMIT "+limit+";", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
			t.Fatalf("the row-limited Workspace did not validate: %s%s", validated.stdout, validated.stderr)
		}
		limited[limit] = root
	}

	// nullify turns the fixture's empty cell into the SQL NULL it means: an
	// attribute the record does not hold, not a zero or an empty text.
	nullify := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	insertLine := func(lineID int64, order string, lineNumber, quantity string) error {
		_, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, $4, $5, $6)`,
			lineID, order, nullify(lineNumber), "A-100", nullify(quantity), "100")
		return err
	}

	// Single-record cases: one order, one line each. The perRow answers are
	// compared with the fixture's expectations for exactly the rules the case
	// states; the rule set the CLI answers beyond that is recorded, not judged.
	type singleSeed struct {
		caseID string
		order  string
		lineID int64
		line   string
		qty    string
	}
	singles := []singleSeed{
		{caseID: "order_line.normal", order: "1180", lineID: 1, line: "6", qty: "0.06"},
		{caseID: "order_line.boundary.sales-order_line-line_number_positive-1", order: "1181", lineID: 2, line: "0", qty: "0.06"},
		{caseID: "order_line.boundary.sales-order_line-line_number_positive-2", order: "1182", lineID: 3, line: "1", qty: "0.06"},
		{caseID: "order_line.boundary.sales-order_line-quantity_positive-1", order: "1183", lineID: 4, line: "6", qty: "0.00"},
		{caseID: "order_line.boundary.sales-order_line-quantity_positive-2", order: "1184", lineID: 5, line: "6", qty: "0.01"},
		// The undecided-quantity case: the column is nullable, so the row can
		// hold no value and the rule cannot be decided from it.
		{caseID: "order_line.undecided.sales-order_line-quantity_positive-3", order: "1185", lineID: 6, line: "6", qty: ""},
	}
	for _, seed := range singles {
		if err := insertLine(seed.lineID, seed.order, seed.line, seed.qty); err != nil {
			t.Fatalf("case %s: cannot seed the line: %v", seed.caseID, err)
		}
	}

	// The NULL-line cases run into the physical constraint: line_number is NOT
	// NULL, so the row the case describes cannot exist in this table. The seed
	// is refused and the rule is never asked — recorded, not claimed.
	refusedCases := []string{
		"order_line.undecided.sales-order_line-line_number_positive-3",
		"order_line.undecided.sales-order-lines-line_number_unique-4",
	}
	for _, caseID := range refusedCases {
		err := insertLine(7, "1186", "", "0.06")
		if err == nil {
			t.Fatalf("case %s: the NOT NULL constraint accepted a NULL line_number; the refusal this slice records does not exist", caseID)
		}
		if !strings.Contains(err.Error(), "23502") { // SQLSTATE 23502: not-null violation, locale-independent
			t.Fatalf("case %s: the seed failed for another reason: %v", caseID, err)
		}
		t.Logf("case %s: not-run — the physical table refuses the NULL line (not-null violation), so the rule was never asked", caseID)
	}

	// Relation cases: one order holds the lines the case describes. Case 9's
	// order holds no lines at all.
	relationLines := map[string][]struct {
		id   int64
		line string
	}{
		"1188": {{8, "1"}, {9, "2"}, {10, "3"}},
		"1190": {{14, "1"}, {15, "1"}},
		"1191": {{16, "1"}, {17, "2"}, {18, "3"}},
		"1192": {{19, "1"}, {20, "1"}},
	}
	for order, lines := range relationLines {
		for _, line := range lines {
			if err := insertLine(line.id, order, line.line, "0.06"); err != nil {
				t.Fatalf("order %s: cannot seed the line: %v", order, err)
			}
		}
	}

	// PerRow for every seeded order: the fixture's subset must match.
	expectOf := func(caseID string) map[string]string {
		expect, ok := byCase(caseID)
		if !ok {
			t.Fatalf("the fixture states no case %s", caseID)
		}
		return expect
	}
	view := func(workspace, order string) fixedCandidatesView {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace, "-application", "order_entry",
			"-pattern", "order_entry.order_lines", "-environment", "development",
			"-input", "order_id="+order, "-format", "json")
		if got.code != 0 {
			t.Fatalf("view failed for order %s: %s%s", order, got.stdout, got.stderr)
		}
		var report struct {
			OK     bool                 `json:"ok"`
			Result *fixedCandidatesView `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK || report.Result == nil {
			t.Fatalf("cannot read the report for order %s: %v %s", order, err, got.stdout)
		}
		return *report.Result
	}

	for _, seed := range singles {
		read := view(root, seed.order)
		expect := expectOf(seed.caseID)
		key := fmt.Sprintf("%d", seed.lineID)
		answers, present := read.PerRow[key]
		if !present {
			t.Fatalf("case %s: the read has no row %s: %+v", seed.caseID, key, read.PerRow)
		}
		for rule, want := range expect {
			got := answers[rule]
			if want == "undecided" {
				reason, held := read.PerRowUndecided[key][rule]
				if !held {
					t.Fatalf("case %s: rule %s answered %q, but the fixture expects undecided and perRowUndecided holds none for row %s", seed.caseID, rule, got, key)
				}
				t.Logf("case %s: rule %s undecided (%s), as the fixture expects", seed.caseID, rule, reason)
				continue
			}
			if got != want {
				t.Fatalf("case %s: rule %s answered %q, the fixed fixture expects %q", seed.caseID, rule, got, want)
			}
		}
		t.Logf("case %s: %v (fixture subset matches)", seed.caseID, answers)
	}

	// Relation cases: perRelation carries the row-set answer.
	relationExpectations := map[string]struct {
		order    string
		coverage string
		limited  string // which row-limited Workspace answers this case; "" is the unlimited one
	}{
		"order_line.normal.sales-order-lines-line_number_unique-1":    {order: "1188", coverage: "complete"},
		"order_line.boundary.sales-order-lines-line_number_unique-2":  {order: "1189", coverage: "complete"},
		"order_line.abnormal.sales-order-lines-line_number_unique-3":  {order: "1190", coverage: "complete"},
		"order_line.undecided.sales-order-lines-line_number_unique-5": {order: "1191", coverage: "partial", limited: "1"},
		"order_line.abnormal.sales-order-lines-line_number_unique-6":  {order: "1192", coverage: "partial", limited: "2"},
	}
	// Order 1189 holds no lines: the empty relation is read completely.
	for caseID, seed := range relationExpectations {
		workspace := root
		if seed.limited != "" {
			workspace = limited[seed.limited]
		}
		read := view(workspace, seed.order)
		if read.Coverage != seed.coverage {
			t.Fatalf("case %s: coverage=%q, want %q", caseID, read.Coverage, seed.coverage)
		}
		expect := expectOf(caseID)
		for rule, want := range expect {
			if want == "undecided" {
				reason, held := read.PerRelationUndecided[rule]
				if !held {
					t.Fatalf("case %s: rule %s answered %q, but the fixture expects undecided and perRelationUndecided holds none", caseID, rule, read.PerRelation[rule])
				}
				if !strings.HasPrefix(reason, "relation-partially-read") {
					t.Fatalf("case %s: the undecided reason is %q, want relation-partially-read", caseID, reason)
				}
				t.Logf("case %s: rule %s undecided (%s), as the fixture expects", caseID, rule, reason)
				continue
			}
			gotAnswer := read.PerRelation[rule]
			if gotAnswer != want {
				t.Fatalf("case %s: rule %s answered %q, the fixed fixture expects %q", caseID, rule, gotAnswer, want)
			}
		}
		t.Logf("case %s: perRelation=%v perRelationUndecided=%v (fixture subset matches)", caseID, read.PerRelation, read.PerRelationUndecided)
	}

	// The independent Expected moved nowhere.
	after, err := os.ReadFile(fixedCandidatesFixturePath)
	if err != nil {
		t.Fatal(err)
	}
	sumAfter := sha256.Sum256(after)
	if hex.EncodeToString(sumAfter[:]) != fixtureHashBefore {
		t.Fatal("the fixed fixture file changed during the real-PostgreSQL runs")
	}
}
