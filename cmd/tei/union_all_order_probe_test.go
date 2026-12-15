package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// UNION ALL repeats each detail. The product first qualifies the read as
// partial, then refuses the repeated key while collecting the rows. Generated
// readers must also refuse the read before reporting a conflict between two details.
func TestAUnionAllReadIsPartialAndStopsOnTheRepeatedKey(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapUnionAllWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying UNION ALL did not validate: %s%s", validated.stdout, validated.stderr)
	}
	// The read cannot be reported at all: the CLI fails while collecting rows,
	// because the Query returned one key twice. What this test can state is the
	// failure's shape: it names the repeated key, which means the rows were
	// returned and keyed, so the coverage had already been accepted as partial
	// rather than refused.
	report, got := runRowScopedProductView(t, binary, root, "1202")
	if got.code == 0 {
		t.Fatalf("UNION ALL returned each key twice but the CLI succeeded: %+v", report.Result)
	}
	body := got.stdout
	if !strings.Contains(body, "two rows with the key") {
		t.Fatalf("the failure does not name the repeated key, so it is not the key rule that stopped it:\n%s", body)
	}

	// 1202's two lines have different numbers and disjoint periods. A
	// second occurrence of either line cannot contradict either rule.
	const reader = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	const quantity = "sales.order_line.quantity_positive"
	for _, rules := range [][]string{{noOverlapRuleID, quantity}, {relationUniqueRuleID}} {
		server := startGeneratedServer(t, buildNoOverlapApplication(t, root, reader, rules...), dsn)
		defer server.stop()
		checkDetailReadError(t, server, "1202", repeatedDetailKey)
	}

	// A row rule still answers each occurrence independently.
	rows := startGeneratedServer(t, buildNoOverlapApplication(t, root, reader, quantity), dsn)
	defer rows.stop()
	answers := decodeReadAnswers(t, rows.get(t, "/read?order_id=1202"))
	if len(answers) != 4 {
		t.Fatalf("expected four row answers, got %v", answers)
	}
	for _, row := range answers {
		if row[quantity] != "satisfied" {
			t.Errorf("a positive quantity lost its answer: %v", row)
		}
	}
	checkCompositeDetailKeys(t, binary, dsn, reader)
	t.Run("decimal identity", func(t *testing.T) { checkDecimalDetailKeys(t, binary, dsn, reader) })
}

const repeatedDetailKey = "the Contract Query returned two rows with the same key"

func checkDetailReadError(t *testing.T, server *generatedServer, order, want string) {
	t.Helper()
	// A mixed application serves the same read to the relation, rows and
	// screen. A failed read must not leak the key through any of them.
	client := &http.Client{Timeout: 20 * time.Second}
	for _, path := range []string{"/relations", "/read", "/"} {
		resp, err := client.Get(server.url + path + "?order_id=" + order)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusBadGateway || strings.TrimSpace(string(body)) != want {
			t.Errorf("order %s %s: expected a redacted read error %q, got %d %s", order, path, want, resp.StatusCode, body)
		}
	}
}

// Use the same period and the same order_line_id throughout. Identity comes
// from the declared key (line_number, period_group, item_code), not an ID
// guessed from a column name, a group, or the period values.
func checkCompositeDetailKeys(t *testing.T, binary, dsn, reader string) {
	t.Helper()
	root := noOverlapNullGroupWorkspace(t)
	base := filepath.Join(root, "databases", "sales-core")
	mapping := filepath.Join(base, "persistence", "order-line.tei")
	editDetailKeyFile(t, mapping, "period_group storage varchar optional", "period_group storage varchar required")
	editDetailKeyFile(t, mapping, "    primary-key sales.order_line.order_line_id", `    primary-key sales.order_line.line_number
    primary-key sales.order_line.period_group
    primary-key sales.order_line.item_code`)
	sqlPath := filepath.Join(base, "query-realizations", "order-line-find-by-order.sql")
	editDetailKeyFile(t, sqlPath, "FROM public.order_lines", "FROM public.order_lines JOIN (VALUES (1),(2)) AS copies(n) ON n = 1 OR order_id = 1212")

	db := openIsolatedDatabase(t, dsn, noOverlapDatabase)
	if _, err := db.Exec(`update public.order_lines set period_group = 'seed-' || order_line_id;
		alter table public.order_lines drop constraint order_lines_pkey,
			add primary key (line_number, period_group, item_code);
		insert into public.order_lines (order_line_id, order_id, line_number, period_group,
			item_code, quantity, unit_price, period_start, period_end)
		select 21, parent, line, grp, item, 1, 10, date '2026-04-01', date '2026-04-30'
		from (values (1210,1,'group','A'), (1210,1,'group','B'),
		             (1211,1,'a/b','c'), (1211,1,'a','b/c'),
		             (1212,1,'private','private'),
		             (1213,1,'other','C'), (1213,2,'other','C'),
		             (1214,1,'north','D'), (1214,1,'south','D')) as fixture(parent,line,grp,item)`); err != nil {
		t.Fatal(err)
	}
	server := startGeneratedServer(t, buildNoOverlapApplication(t, root, reader, noOverlapRuleID, relationUniqueRuleID), dsn)
	defer server.stop()
	for _, tc := range []struct{ order, periods, numbers string }{
		{"1210", "not-satisfied", "not-satisfied"}, // last key component differs
		{"1211", "undecided", "not-satisfied"},     // slash-joined keys would collide
		{"1213", "not-satisfied", "undecided"},     // first component differs
		{"1214", "undecided", "not-satisfied"},     // middle component differs
		{"1215", "undecided", "undecided"},         // no rows in a partial read
	} {
		report, got := runRowScopedProductView(t, binary, root, tc.order)
		body := fetchRelationAnswers(t, server, tc.order)
		if got.code != 0 || report.Result == nil || report.Result.Coverage != "partial" || body.Coverage != "partial" {
			t.Fatalf("order %s: expected a partial read, view=%s generated=%+v", tc.order, got.stdout, body)
		}
		for rule, want := range map[string]string{noOverlapRuleID: tc.periods, relationUniqueRuleID: tc.numbers} {
			if report.Result.PerRelation[rule] != want || body.Answers[rule] != want {
				t.Errorf("order %s %s: expected %s, view=%s generated=%+v", tc.order, rule, want, got.stdout, body)
			}
		}
	}
	report, got := runRowScopedProductView(t, binary, root, "1212")
	if got.code == 0 || report.Error == nil || !strings.Contains(report.Error.Message, "two rows with the key") {
		t.Fatalf("the view must refuse a repeated composite key, got %s", got.stdout)
	}
	checkDetailReadError(t, server, "1212", repeatedDetailKey)

	// A second column named line_number must not hide the repeated key
	// behind the two different copy numbers.
	editDetailKeyFile(t, sqlPath, "    line_number,", "    line_number, copies.n AS line_number,")
	editDetailKeyFile(t, sqlPath, "ORDER BY line_number,", "ORDER BY public.order_lines.line_number,")
	ambiguous := startGeneratedServer(t, buildNoOverlapApplication(t, root, reader, noOverlapRuleID), dsn)
	defer ambiguous.stop()
	checkDetailReadError(t, ambiguous, "1212", "the Contract Query returned a repeated column name")
}

func editDetailKeyFile(t *testing.T, path, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(replaceOnce(t, string(data), old, replacement)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The same physical identifier can return at two scales. The code in the
// other key position is text even when it looks like a number.
func checkDecimalDetailKeys(t *testing.T, binary, dsn, reader string) {
	t.Helper()
	root := noOverlapWorkspace(t)
	base := filepath.Join(root, "databases", "sales-core")
	mapping := filepath.Join(base, "persistence", "order-line.tei")
	editDetailKeyFile(t, mapping, "order_line_id storage int64", "order_line_id storage decimal")
	editDetailKeyFile(t, mapping, "    primary-key sales.order_line.order_line_id", `    primary-key sales.order_line.item_code
    primary-key sales.order_line.order_line_id`)
	query := filepath.Join(base, "query-realizations", "order-line-find-by-order.sql")
	const projection = "    CASE WHEN n = 2 THEN order_line_id::numeric(38,2) ELSE order_line_id END AS order_line_id,"
	editDetailKeyFile(t, query, "    order_line_id,", projection)
	editDetailKeyFile(t, query, "FROM public.order_lines", "FROM public.order_lines JOIN (VALUES (1),(2)) AS copies(n) ON n = 1 OR order_id IN (1220,1223)")
	if v := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); v.code != 0 {
		t.Fatalf("decimal key did not validate: %s%s", v.stdout, v.stderr)
	}
	db := openIsolatedDatabase(t, dsn, noOverlapDatabase)
	createOrderLinesTable(t, db, orderLinesTableSpec{Extra: []string{"period_start date", "period_end date"}})
	if _, err := db.Exec(`alter table public.order_lines drop constraint order_lines_pkey;
		alter table public.order_lines alter column order_line_id type numeric;
		alter table public.order_lines add primary key (item_code, order_line_id);
		insert into public.order_lines (order_id, item_code, order_line_id, line_number,
			quantity, unit_price, period_start, period_end)
		select parent, code, id, 1, 1, 10, date '2026-04-01', date '2026-04-30'
		from (values (1220,'A',1.0), (1221,'A',0.1), (1221,'A',0.1000000000000000000001),
		             (1222,'007',7), (1222,'7',7), (1223,'A',2.00)) as fixture(parent,code,id)`); err != nil {
		t.Fatal(err)
	}
	server := startGeneratedServer(t, buildNoOverlapApplication(t, root, reader, noOverlapRuleID, relationUniqueRuleID), dsn)
	defer server.stop()
	// Reject both 1.0/1.00 and 2.00/2.00 without exposing the key.
	for _, order := range []string{"1220", "1223"} {
		report, got := runRowScopedProductView(t, binary, root, order)
		if got.code == 0 || report.Error == nil || report.Error.Message != repeatedDetailKey {
			t.Fatalf("order %s: the view must refuse a repeated decimal key: %s", order, got.stdout)
		}
		checkDetailReadError(t, server, order, repeatedDetailKey)
	}
	for _, tc := range []struct{ order, first, second, periods string }{
		{"1221", `["A","0.1"]`, `["A","0.1000000000000000000001"]`, "not-satisfied"},
		{"1222", `["007","7"]`, `["7","7"]`, "undecided"},
	} {
		view, got := runRowScopedProductView(t, binary, root, tc.order)
		body := fetchRelationAnswers(t, server, tc.order)
		if got.code != 0 || view.Result == nil || len(view.Result.Rows) != 2 ||
			view.Result.Coverage != "partial" || body.Coverage != "partial" ||
			view.Result.PerRelation[noOverlapRuleID] != tc.periods || body.Answers[noOverlapRuleID] != tc.periods ||
			view.Result.PerRelation[relationUniqueRuleID] != "not-satisfied" || body.Answers[relationUniqueRuleID] != "not-satisfied" {
			t.Fatalf("order %s: two distinct details, view=%s generated=%+v", tc.order, got.stdout, body)
		}
		for _, label := range []string{tc.first, tc.second} {
			if _, ok := view.Result.PerRow[label]; !ok {
				t.Errorf("order %s lost original key %s: %v", tc.order, label, view.Result.Rows)
			}
		}
	}
}
