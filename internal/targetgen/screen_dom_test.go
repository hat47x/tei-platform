package targetgen_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// screenDOMObservation is what the browser adapter reports about the page.
type screenDOMObservation struct {
	MetaViewport string   `json:"metaViewport"`
	CoverageText string   `json:"coverageText"`
	Title        string   `json:"title"`
	PageErrors   []any    `json:"pageErrors"`
	Headers      []string `json:"headers"`
	Rows         []struct {
		Key      string   `json:"key"`
		Position string   `json:"position"`
		Values   []string `json:"values"`
		Answers  []string `json:"answers"`
	} `json:"rows"`
}

// The page a person opens is checked in a real browser, not only as the bytes
// the server wrote: the answers a person sees are the ones the DOM holds, and a
// page that renders the wrong text is not a page that shows the right answer.
//
// The adapter is the same one the product's own browse page is observed with,
// because both screens follow one DOM contract: a header row, a first cell, answer
// cells carrying answer-<state>, and a coverage statement.
func TestTheGeneratedScreenShowsItsAnswersInARealBrowser(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; the generated screen was not observed in a browser")
	}
	browser := screenBrowserBinary(t)
	if browser == "" {
		t.Skip("no browser binary; the generated screen was not observed in a browser")
	}

	db := realReaderDatabase(t)
	if _, err := db.Exec(`drop table if exists public.order_lines`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint not null primary key,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric not null,
		unit_price numeric not null,
		shipped_on date,
		order_id bigint not null
	)`); err != nil {
		t.Fatalf("create the table: %v", err)
	}
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, order_id)
		values (41, 7, 'A-100', 3, 100, 1001), (53, 9, 'B-200', 0, 250, 1001)`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/screen-dom-app",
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
		t.Fatalf("start the server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the server did not answer: %v\n%s", err, stderr.String())
	}

	observed := observeScreenInBrowser(t, browser, playwrightRoot,
		"http://"+addr+"/?order_id=1001", 1100, 900)

	// The browser saw the page, not an error page: a page that failed to parse
	// or script would report its errors here.
	if len(observed.PageErrors) != 0 {
		t.Fatalf("the page raised script errors: %+v", observed.PageErrors)
	}
	// The answers in the DOM are the ones the rule text and the rows decide.
	// Which column carries which Rule is read from the DOM's own header.
	ruleColumns := screenDOMRuleColumns(t, observed.Headers)
	wantFor := map[string][]string{
		"sales.order_line.line_number_positive": {"satisfied", "satisfied"},
		"sales.order_line.quantity_positive":    {"satisfied", "not-satisfied"},
	}
	if len(observed.Rows) != 2 {
		t.Fatalf("the browser holds %d row(s), the SQL returns 2: %+v", len(observed.Rows), observed.Rows)
	}
	// The page names each row by the key the persistence mapping declares and
	// keeps the display position beside it. This seed makes the two differ: the
	// keys are 41 and 53 while the positions are 1 and 2, and neither key is the
	// line number (7, 9). A page that showed only the position would let a
	// reader take 1 and 2 for the row's identity.
	if len(observed.Headers) == 0 || observed.Headers[1] != "row number" ||
		observed.Headers[0] != "sales.order_line.order_line_id" {
		t.Fatalf("expected the key column before the result position: %+v", observed.Headers)
	}
	if observed.Rows[0].Key != "41" || observed.Rows[1].Key != "53" {
		t.Fatalf("the page does not name the rows by their keys 41 and 53: %+v", observed.Rows)
	}
	if observed.Rows[0].Position != "1" || observed.Rows[1].Position != "2" {
		t.Fatalf("the page does not keep the display positions 1 and 2: %+v", observed.Rows)
	}
	for row := range observed.Rows {
		if len(observed.Rows[row].Answers) != len(ruleColumns) {
			t.Fatalf("row %d holds %d answer(s), want %d: %+v",
				row+1, len(observed.Rows[row].Answers), len(ruleColumns), observed.Rows[row])
		}
		for column, rule := range ruleColumns {
			if got := observed.Rows[row].Answers[column]; got != wantFor[rule][row] {
				t.Fatalf("row %d rule %q: the browser shows %q, want %q (%+v)",
					row+1, rule, got, wantFor[rule][row], observed.Rows[row])
			}
		}
	}
	// The page states its limit in the browser, not only in the bytes.
	if !strings.Contains(observed.CoverageText, "does not claim") {
		t.Fatalf("the browser's coverage statement does not say what it leaves open: %q", observed.CoverageText)
	}
	if observed.MetaViewport == "" {
		t.Fatal("the browser does not see a viewport declaration")
	}
}

// screenBrowserBinary returns a browser the adapter can launch. A caller that
// names one in TEI_VIEW_BROWSER_BINARY decides, so CI's provisioned browser is
// the one used rather than whichever binary happens to be installed.
func screenBrowserBinary(t *testing.T) string {
	t.Helper()
	if named := strings.TrimSpace(os.Getenv("TEI_VIEW_BROWSER_BINARY")); named != "" {
		if path, err := exec.LookPath(named); err == nil {
			return path
		}
		if info, err := os.Stat(named); err == nil && !info.IsDir() {
			return named
		}
		t.Fatalf("TEI_VIEW_BROWSER_BINARY names %q, which is not on PATH and is not a file", named)
	}
	for _, candidate := range []string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`/usr/bin/google-chrome`,
		`/usr/bin/chromium`,
		`/usr/bin/chromium-browser`,
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// observeScreenInBrowser opens the served page in a real browser through the
// adapter and returns what the browser saw.
func observeScreenInBrowser(t *testing.T, browser, playwrightRoot, pageURL string, width, height int) screenDOMObservation {
	t.Helper()
	adapter := filepath.Join("..", "..", "tools", "reference-browse-read-dom", "browse_read_dom.mjs")
	command := exec.Command("node", adapter, browser, pageURL, playwrightRoot,
		strconv.Itoa(width), strconv.Itoa(height))
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("the browser adapter failed: %v\nstdout:\n%s\nstderr:\n%s",
			err, stdout.String(), stderr.String())
	}
	var observed screenDOMObservation
	if err := json.Unmarshal([]byte(stdout.String()), &observed); err != nil {
		t.Fatalf("the adapter did not write one JSON object: %v\n%s", err, stdout.String())
	}
	return observed
}

// screenDOMRuleColumns returns the Rule IDs the header names, in header order.
func screenDOMRuleColumns(t *testing.T, headers []string) []string {
	t.Helper()
	var columns []string
	for _, header := range headers {
		header = strings.TrimSpace(header)
		if strings.HasSuffix(header, "_positive") {
			columns = append(columns, header)
		}
	}
	if len(columns) == 0 {
		t.Fatalf("the header names no Rule column: %v", headers)
	}
	return columns
}
