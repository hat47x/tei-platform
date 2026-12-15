package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The generated screen used to name each row only by its display position: the
// order the row landed in this search. The command line names the same row by
// its business key. For order 1001 the two happen to agree (keys 1, 2, 3 at
// positions 1, 2, 3), so a first-time user comparing them sees no problem; for
// order 1002 the keys are 4 and 5 while the positions stay 1 and 2, and there
// the two paths look like they read different rows.
//
// The screen must state the key beside the position. The expectations below are
// written from the seed and from the command line's own documented key output,
// not from the page's markup.
func TestTheGeneratedScreenNamesEachRowByItsKey(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the generated screen's key column is not checked against PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var connected string
	if err := db.QueryRow("select current_database()").Scan(&connected); err != nil {
		t.Fatalf("cannot name the database this test is connected to: %v", err)
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != connected {
		t.Fatalf("refusing to modify database %q without the confirmation %q in TEI_VIEW_PG_CONFIRM_ISOLATED", connected, connected)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric not null,
		unit_price numeric not null,
		shipped_on date
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	// Order 1002 holds two rows. The keys are chosen so that they cannot be
	// mistaken for the display positions: the first row of this search is key 4
	// and the second is key 5.
	for _, row := range []struct {
		id, order, line int
	}{
		{4, 1002, 1},
		{5, 1002, 2},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, 'M-100', 3, 100)`, row.id, row.order, row.line); err != nil {
			t.Fatalf("cannot insert order_line %d: %v", row.id, err)
		}
	}

	root := t.TempDir()
	if err := copyTree(filepath.Join("..", "..", "reference", "workspace"), root); err != nil {
		t.Fatalf("cannot copy the reference Workspace: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{"sales.order_line.quantity_positive"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if app.Reader == nil || app.Reader.Coverage == nil {
		t.Fatal("the generation carries no reader coverage")
	}
	// The generation itself must know the keys the mapping names; the screen
	// cannot show a key this build did not resolve.
	if len(app.Reader.Coverage.KeyAttributes) != 1 ||
		string(app.Reader.Coverage.KeyAttributes[0]) != "sales.order_line.order_line_id" {
		t.Fatalf("resolved key attributes=%v, want the mapping's primary key sales.order_line.order_line_id",
			app.Reader.Coverage.KeyAttributes)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/screen-key-app",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	server := startGeneratedServer(t, binary, dsn)
	defer server.stop()

	// The command line names the rows by key. Read them the same way so the two
	// paths are compared on the same fact.
	rows := readRowKeysFromCLI(t, root, "1002")
	if len(rows) != 2 || rows[0] != "4" || rows[1] != "5" {
		t.Fatalf("the command line names the rows by key %v, want [4 5]", rows)
	}

	page := server.get(t, "/?order_id=1002")
	headers, cells := screenTableFor(t, page)
	// The key column is the first header the page shows, named with the
	// Attribute the mapping declares.
	if len(headers) == 0 || headers[0] != "sales.order_line.order_line_id" {
		t.Fatalf("the screen's first column is %v, want the key sales.order_line.order_line_id", headers)
	}
	positionIndex := -1
	for i, header := range headers {
		if header == "row number" {
			positionIndex = i
		}
	}
	if positionIndex < 0 {
		t.Fatalf("the screen no longer states the display position: %v", headers)
	}
	if len(cells) != 2 {
		t.Fatalf("the screen shows %d rows, want 2: %v", len(cells), cells)
	}
	for i, want := range []struct{ key, position string }{
		{"4", "1"},
		{"5", "2"},
	} {
		if got := cells[i][0]; got != want.key {
			t.Fatalf("screen row %d key=%q, want %q (the key the command line prints for that row)", i+1, got, want.key)
		}
		if got := cells[i][positionIndex]; got != want.position {
			t.Fatalf("screen row %d position=%q, want %q", i+1, got, want.position)
		}
	}
	// The two differ on this order, which is what makes the column necessary.
	if cells[0][0] == cells[0][positionIndex] {
		t.Fatalf("this seed no longer distinguishes the key from the position (both %q)", cells[0][0])
	}
}

// readRowKeysFromCLI reads the same rows through the product view and returns
// the keys it names, in the order it lists them.
func readRowKeysFromCLI(t *testing.T, root, order string) []string {
	t.Helper()
	binary := buildCLIForLifecycle(t)
	out := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id="+order, "-format", "json")
	if out.code != 0 {
		t.Fatalf("view failed: code=%d stdout=%s stderr=%s", out.code, out.stdout, out.stderr)
	}
	var report struct {
		Result struct {
			Rows []struct {
				Key string `json:"key"`
			} `json:"rows"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out.stdout), &report); err != nil {
		t.Fatalf("the view did not answer JSON: %v", err)
	}
	keys := make([]string, 0, len(report.Result.Rows))
	for _, row := range report.Result.Rows {
		keys = append(keys, row.Key)
	}
	return keys
}

// screenTableFor reads the first table of a generated page: its headers and one
// row of cells per body row.
func screenTableFor(t *testing.T, page string) ([]string, [][]string) {
	t.Helper()
	start := strings.Index(page, "<table>")
	if start < 0 {
		t.Fatalf("the page carries no table:\n%s", page)
	}
	end := strings.Index(page[start:], "</table>")
	if end < 0 {
		t.Fatalf("the page's table is not closed:\n%s", page)
	}
	table := page[start : start+end]
	rowExpression := regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	cellExpression := regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	rows := rowExpression.FindAllStringSubmatch(table, -1)
	if len(rows) < 2 {
		t.Fatalf("the page's table has no body row:\n%s", table)
	}
	headerExpression := regexp.MustCompile(`(?s)<th[^>]*>(.*?)</th>`)
	headers := make([]string, 0)
	for _, match := range headerExpression.FindAllStringSubmatch(rows[0][1], -1) {
		headers = append(headers, screenCellText(match[1]))
	}
	var cells [][]string
	for _, row := range rows[1:] {
		var cell []string
		for _, match := range cellExpression.FindAllStringSubmatch(row[1], -1) {
			cell = append(cell, screenCellText(match[1]))
		}
		if len(cell) == 0 {
			continue
		}
		cells = append(cells, cell)
	}
	return headers, cells
}

func screenCellText(raw string) string {
	return strings.TrimSpace(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(raw, ""))
}
