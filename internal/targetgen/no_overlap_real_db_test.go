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

// installPeriodWorkspace copies the reference Workspace and adds the two dates
// of a period, a reader column, a no-overlap rule and the Application's use of
// it. The rule's meaning is written in the authoring document: within one item
// code, the periods of the order's lines do not share a day.
func installPeriodWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute shippedOn type std.date\n"
	edited := strings.Replace(string(data), attributes,
		attributes+"    attribute periodEnd type std.date\n", 1)
	if edited == string(data) {
		t.Fatalf("%s has no anchored shippedOn attribute", dataPath)
	}
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	persistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	persistence, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    primary-key sales.order_line.order_line_id\n"
	edited = strings.Replace(string(persistence), anchor,
		anchor+"    column sales.order_line.period_end -> period_end storage date optional\n", 1)
	if edited == string(persistence) {
		t.Fatalf("%s has no anchored primary key", persistencePath)
	}
	if err := os.WriteFile(persistencePath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	editedSQL := strings.Replace(string(sqlText), "    shipped_on\n", "    shipped_on,\n    period_end\n", 1)
	if editedSQL == string(sqlText) {
		t.Fatalf("%s has no anchored shipped_on column", sqlPath)
	}
	if err := os.WriteFile(sqlPath, []byte(editedSQL), 0o644); err != nil {
		t.Fatal(err)
	}

	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const resultAnchor = "        column shipped_on -> sales.order_line.shipped_on\n"
	edited = strings.Replace(string(realization), resultAnchor,
		resultAnchor+"        column period_end -> sales.order_line.period_end\n", 1)
	if edited == string(realization) {
		t.Fatalf("%s has no anchored result column", realizationPath)
	}
	if err := os.WriteFile(realizationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	document := "# 期間\n\n" +
		"同じ品目の明細では、期間が重ならない。期間は開始日から終了日までで、両端を含む。\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"rule sales.order.lines.periods_apart:\n" +
		"  sales.order_line.shipped_on until sales.order_line.period_end\n" +
		"    is not overlapping per sales.order.lines\n" +
		"    for each sales.order_line.item_code\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-period-overlap.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}

	applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	application, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	const usesAnchor = "    uses validation sales.order_line.quantity_positive\n"
	edited = strings.Replace(string(application), usesAnchor,
		usesAnchor+"    uses validation sales.order.lines.periods_apart\n", 1)
	if edited == string(application) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// copyTree copies one directory below another, preserving the file modes.
func copyTree(t *testing.T, source, target string) {
	t.Helper()
	if err := filepath.Walk(source, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil || rel == "." {
			return err
		}
		dst := filepath.Join(target, rel)
		if info.IsDir() {
			return os.MkdirAll(dst, 0o700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, info.Mode())
	}); err != nil {
		t.Fatalf("copy the reference Workspace: %v", err)
	}
}

// TestTheGeneratedApplicationAnswersNoOverlap reads the periods of the order's
// lines from PostgreSQL and answers the no-overlap rule from every row: 1300
// shares a day inside one item code, 1301 does not, 1302 has no rows.
func TestTheGeneratedApplicationAnswersNoOverlap(t *testing.T) {
	root := installPeriodWorkspace(t)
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
			shipped_on date,
			period_end date
		)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	for _, row := range []struct {
		id, order, line  int
		item, start, end string
	}{
		// 1300: the same item code, 04-01..04-30 and 04-15..05-31 share days.
		{1, 1300, 1, "M-100", "2026-04-01", "2026-04-30"},
		{2, 1300, 2, "M-100", "2026-04-15", "2026-05-31"},
		// 1301: the same item code, 04-01..04-30 and 05-01..05-31 share none.
		{3, 1301, 1, "M-100", "2026-04-01", "2026-04-30"},
		{4, 1301, 2, "M-100", "2026-05-01", "2026-05-31"},
	} {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on, period_end)
			values ($1, $2, $3, $4, 1, 10, $5, $6)`,
			row.id, row.order, row.line, row.item, row.start, row.end); err != nil {
			t.Fatalf("insert order_line %d: %v", row.id, err)
		}
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{"sales.order.lines.periods_apart"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var found bool
	for _, rule := range app.Rules {
		if rule.ID == "sales.order.lines.periods_apart" {
			found = rule.NoOverlap && rule.Relation == "sales.order.lines" &&
				rule.OverlapStart == "sales.order_line.shipped_on" &&
				rule.OverlapEnd == "sales.order_line.period_end" &&
				rule.OverlapGroup == "sales.order_line.item_code" &&
				rule.Grouped
			if !found {
				t.Fatalf("the no-overlap rule was lowered with the wrong content: %+v", rule)
			}
		}
	}
	if !found {
		t.Fatalf("the no-overlap rule was not lowered: %v", app.Rules)
	}
	if app.Reader == nil || app.Reader.Coverage == nil || !app.Reader.Coverage.Complete {
		t.Fatalf("the reader does not carry a complete coverage: %+v", app.Reader)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/no-overlap-app",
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

	for _, c := range []struct {
		order, state string
	}{
		{"1300", "not-satisfied"},
		{"1301", "satisfied"},
		{"1302", "satisfied"},
	} {
		response, err := http.Get("http://" + addr + "/relations?order_id=" + c.order)
		if err != nil {
			t.Fatalf("GET /relations for order %s: %v", c.order, err)
		}
		var body struct {
			Coverage string            `json:"coverage"`
			Answers  map[string]string `json:"answers"`
			Reasons  map[string]string `json:"reasons"`
			Abouts   map[string]string `json:"abouts"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			response.Body.Close()
			t.Fatalf("decode /relations for order %s: %v", c.order, err)
		}
		response.Body.Close()
		if body.Coverage != "complete" {
			t.Fatalf("order %s read is %q, expected complete", c.order, body.Coverage)
		}
		if body.Answers["sales.order.lines.periods_apart"] != c.state {
			t.Fatalf("order %s periods_apart=%q, expected %s (answers=%v reasons=%v)",
				c.order, body.Answers["sales.order.lines.periods_apart"], c.state, body.Answers, body.Reasons)
		}
	}

	// The screen carries the no-overlap answer as its own relation row and cell.
	page, err := http.Get("http://" + addr + "/?order_id=1300")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	html, err := io.ReadAll(page.Body)
	page.Body.Close()
	if err != nil {
		t.Fatalf("read the page: %v", err)
	}
	if page.StatusCode != http.StatusOK {
		t.Fatalf("GET / answered %d", page.StatusCode)
	}
	if !strings.Contains(string(html), "<td>sales.order.lines.periods_apart</td><td class=\"answer-not-satisfied\">not-satisfied</td>") {
		t.Fatalf("the screen does not show the no-overlap answer in its own cell:\n%s", html)
	}
}
