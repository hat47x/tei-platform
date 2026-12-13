package targetgen_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// TestTheGeneratedApplicationAnswersRelationUnique decides the rows of a
// relation as a whole: the reference Workspace's order lines carry a
// line_number_unique rule, the generated application reads the declared SQL and
// answers it from every row the read returned. The rows are inserted by the
// test, and the expected answers come from the rule's meaning, not the output.
func TestTheGeneratedApplicationAnswersRelationUnique(t *testing.T) {
	db := realReaderDatabase(t)
	for _, statement := range []string{
		`drop table if exists public.order_lines`,
		`create table public.order_lines (
			order_line_id bigint primary key,
			order_id bigint not null,
			line_number bigint not null,
			item_code varchar not null,
			quantity numeric not null,
			unit_price numeric not null,
			shipped_on date
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	for _, row := range []struct {
		id, order, line int
		quantity, price string
	}{
		// order 1001 holds two rows with line number 1: a counterexample.
		{1, 1001, 1, "2", "100"},
		{2, 1001, 2, "0", "250"},
		{3, 1001, 1, "5", "300"},
		// order 1002 holds unique line numbers.
		{4, 1002, 1, "3", "100"},
		{5, 1002, 2, "12", "250"},
		// order 1003 has no lines: the relation is empty.
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values ($1, $2, $3, 'ITEM', $4, $5)`,
			row.id, row.order, row.line, row.quantity, row.price); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != readerRealDBName {
		t.Fatalf("database check: %q %v", actual, err)
	}

	root := filepath.Join("..", "..", "reference", "workspace")
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order.lines.line_number_unique",
			"sales.order_line.quantity_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, rule := range app.Rules {
		if rule.RelationUnique && (rule.Relation != "sales.order.lines" || rule.RelationKey != "sales.order_line.line_number") {
			t.Fatalf("unexpected relation rule: %+v", rule)
		}
	}
	if app.Reader == nil || app.Reader.Coverage == nil ||
		!app.Reader.Coverage.Complete || string(app.Reader.Coverage.Relation) != "sales.order.lines" {
		t.Fatalf("the reader does not carry a complete coverage of sales.order.lines: %+v", app.Reader)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/relation-unique-app",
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

	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the development server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the server did not answer: %v\n%s", err, stderr.String())
	}

	relationAnswers := func(order string) (string, string, map[string]string, map[string]string) {
		t.Helper()
		response, err := http.Get("http://" + addr + "/relations?order_id=" + order)
		if err != nil {
			t.Fatalf("GET /relations for order %s: %v", order, err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET /relations for order %s answered %d", order, response.StatusCode)
		}
		var body struct {
			Coverage string            `json:"coverage"`
			Why      string            `json:"why"`
			Answers  map[string]string `json:"answers"`
			Reasons  map[string]string `json:"reasons"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode /relations for order %s: %v", order, err)
		}
		return body.Coverage, body.Why, body.Answers, body.Reasons
	}
	// order 1001 has two rows with line number 1, so the rule is refuted even
	// though the read was complete.
	coverage, _, answers, reasons := relationAnswers("1001")
	if coverage != "complete" {
		t.Fatalf("order 1001 read is %q, expected complete", coverage)
	}
	if answers["sales.order.lines.line_number_unique"] != "not-satisfied" {
		t.Fatalf("order 1001 line_number_unique=%q, expected not-satisfied", answers["sales.order.lines.line_number_unique"])
	}
	if len(reasons) != 0 {
		t.Fatalf("a decided answer carries reasons: %v", reasons)
	}
	// order 1002 holds unique line numbers.
	coverage, _, answers, reasons = relationAnswers("1002")
	if coverage != "complete" {
		t.Fatalf("order 1002 read is %q, expected complete", coverage)
	}
	if answers["sales.order.lines.line_number_unique"] != "satisfied" {
		t.Fatalf("order 1002 line_number_unique=%q, expected satisfied", answers["sales.order.lines.line_number_unique"])
	}
	if len(reasons) != 0 {
		t.Fatalf("a decided answer carries reasons: %v", reasons)
	}
	// order 1003 has no rows: the relation is empty, and the rule holds.
	coverage, _, answers, reasons = relationAnswers("1003")
	if coverage != "complete" {
		t.Fatalf("order 1003 read is %q, expected complete", coverage)
	}
	if answers["sales.order.lines.line_number_unique"] != "satisfied" {
		t.Fatalf("order 1003 line_number_unique=%q, expected satisfied", answers["sales.order.lines.line_number_unique"])
	}
	if len(reasons) != 0 {
		t.Fatalf("a decided answer carries reasons: %v", reasons)
	}

	// The screen carries the relation answer as its own row, in its own cell:
	// a reader sees which rule speaks about the relation as a whole.
	for _, c := range []struct {
		order string
		state string
	}{
		{"1001", "not-satisfied"},
		{"1002", "satisfied"},
		{"1003", "satisfied"},
	} {
		response, err := http.Get("http://" + addr + "/?order_id=" + c.order)
		if err != nil {
			t.Fatalf("GET / for order %s: %v", c.order, err)
		}
		page, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatalf("read page for order %s: %v", c.order, err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET / for order %s answered %d", c.order, response.StatusCode)
		}
		want := "Rules about the relation as a whole"
		if !strings.Contains(string(page), want) {
			t.Fatalf("order %s page has no relation section:\n%s", c.order, page)
		}
		wantCell := "<td>sales.order.lines.line_number_unique</td><td class=\"answer-" + c.state + "\">" + c.state + "</td>"
		if !strings.Contains(string(page), wantCell) {
			t.Fatalf("order %s page does not show the relation answer %s in its own cell:\n%s", c.order, c.state, page)
		}
	}
	// The per-row path is unchanged: the generated /read still answers the row
	// rules of the same read.
	response, err := http.Get("http://" + addr + "/read?order_id=1001")
	if err != nil {
		t.Fatalf("GET /read: %v", err)
	}
	defer response.Body.Close()
	var rows []map[string]string
	if err := json.NewDecoder(response.Body).Decode(&rows); err != nil {
		t.Fatalf("decode /read: %v", err)
	}
	if len(rows) != 3 || rows[2]["sales.order_line.quantity_positive"] != "not-satisfied" {
		t.Fatalf("unexpected per-row answers: %v", rows)
	}
}
