package targetgen_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// screenAnswerPattern reads one answer cell of the generated page. The class
// carries the state and the text carries the same word, so a page that styled
// one state and printed another would be visible here.
var screenAnswerPattern = regexp.MustCompile(`<td class="answer-(satisfied|not-satisfied|undecided)">(satisfied|not-satisfied|undecided)</td>`)

// The generated application shows a page: the rows the declared SQL returns,
// with each generated Rule's answer beside them. The expected answers are
// decided from the rule text and from the rows this test inserted.
//
// The page and the JSON route must answer the same thing, because they read
// through the same evaluate: this test reads both and compares them, so a page
// that rendered its own answers would be caught.
func TestTheGeneratedScreenShowsRealRowsAndAnswers(t *testing.T) {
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
		t.Fatalf("create the table the declared SQL reads: %v", err)
	}
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, order_id)
		values (1, 1, 'A-100', 3, 100, 1001), (2, 2, 'B-200', 0, 250, 1001)`); err != nil {
		t.Fatalf("seed the rows: %v", err)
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
		ModulePath: "example.com/screen-app",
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

	// The page is HTML, not JSON.
	page, status := getScreen(t, "http://"+addr+"/?order_id=1001")
	if status != http.StatusOK {
		t.Fatalf("GET / answered %d: %s", status, page)
	}
	if !strings.Contains(page, "<!doctype html>") {
		t.Fatalf("GET / did not answer an HTML page: %s", page)
	}
	if !strings.Contains(page, `<meta name="viewport"`) {
		t.Fatalf("the page does not declare a viewport:\n%s", page)
	}
	// The page states what it does not claim, so a reader does not take the
	// table for a complete or accepted answer.
	if !strings.Contains(page, "coverage:") {
		t.Fatalf("the page carries no coverage statement:\n%s", page)
	}
	if !strings.Contains(page, "does not claim the list is complete") {
		t.Fatalf("the coverage statement does not say what it leaves open:\n%s", page)
	}
	// Both generated Rules are named as columns.
	for _, rule := range []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	} {
		if !strings.Contains(page, "<th>"+rule+"</th>") {
			t.Fatalf("the page does not name the rule %q as a column:\n%s", rule, page)
		}
	}

	// The expectation comes from the rule text (positive means greater than
	// zero) and from the two rows. Which column carries which Rule is read
	// from the page's own header, so the test does not assume the order the
	// generator happened to write.
	ruleColumns := screenRuleColumns(t, page)
	wantFor := map[string][]string{
		"sales.order_line.line_number_positive": {"satisfied", "satisfied"},     // line 1 and 2
		"sales.order_line.quantity_positive":    {"satisfied", "not-satisfied"}, // quantity 3 then 0
	}
	if len(ruleColumns) != len(wantFor) {
		t.Fatalf("the page carries %d rule column(s), want %d: %v", len(ruleColumns), len(wantFor), ruleColumns)
	}
	got := screenAnswers(t, page)
	if len(got) != 2 {
		t.Fatalf("the page shows %d row(s) of answers, the SQL returns 2:\n%s", len(got), page)
	}
	for row := range got {
		if len(got[row]) != len(ruleColumns) {
			t.Fatalf("row %d carries %d answer cell(s), want %d:\n%s", row+1, len(got[row]), len(ruleColumns), page)
		}
		for column, rule := range ruleColumns {
			if got[row][column] != wantFor[rule][row] {
				t.Fatalf("row %d column %q answers %q, want %q\n%s",
					row+1, rule, got[row][column], wantFor[rule][row], page)
			}
		}
	}
	// Every answer cell prints the same word its class carries.
	for _, match := range screenAnswerPattern.FindAllStringSubmatch(page, -1) {
		if match[1] != match[2] {
			t.Fatalf("an answer cell is styled %q but prints %q", match[1], match[2])
		}
	}

	// The JSON route answers the same thing, because both read through the
	// same evaluate. A page that rendered its own answers would diverge here.
	body, status := getScreen(t, "http://"+addr+"/read?order_id=1001")
	if status != http.StatusOK {
		t.Fatalf("GET /read answered %d: %s", status, body)
	}
	var jsonAnswers []map[string]string
	if err := json.Unmarshal([]byte(body), &jsonAnswers); err != nil {
		t.Fatalf("the JSON route is not JSON: %v\n%s", err, body)
	}
	for row := range got {
		for column, rule := range ruleColumns {
			if jsonAnswers[row][rule] != got[row][column] {
				t.Fatalf("row %d rule %q: the page shows %q and the JSON route says %q",
					row+1, rule, got[row][column], jsonAnswers[row][rule])
			}
		}
	}

	// A required input the request does not carry is refused, and the refusal
	// names it. The page must not read with a missing input and show fewer
	// rows as if that were the answer.
	_, status = getScreen(t, "http://"+addr+"/")
	if status != http.StatusBadRequest {
		t.Fatalf("GET / without the required input answered %d, want 400", status)
	}
	refusal, _ := getScreen(t, "http://"+addr+"/")
	if !strings.Contains(refusal, "order_id") {
		t.Fatalf("the refusal does not name the missing input: %s", refusal)
	}

	// A path other than / is not the page: the screen answers the page, not
	// every unknown path a browser asks for.
	_, status = getScreen(t, "http://"+addr+"/not-a-page")
	if status != http.StatusNotFound {
		t.Fatalf("an unknown path answered %d, want 404", status)
	}
}

// getScreen issues one GET and returns its body and status.
func getScreen(t *testing.T, url string) (string, int) {
	t.Helper()
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body), response.StatusCode
}

// screenAnswers returns the answer words of each body row, reading them out of
// the page rather than from the data the handler held.
func screenAnswers(t *testing.T, page string) [][]string {
	t.Helper()
	const bodyOpen = "<tbody>"
	at := strings.Index(page, bodyOpen)
	if at < 0 {
		t.Fatalf("the page has no table body:\n%s", page)
	}
	rest := page[at+len(bodyOpen):]
	var rows [][]string
	for _, row := range strings.Split(rest, "<tr>") {
		if !strings.Contains(row, `<td class="answer-`) {
			continue
		}
		var answers []string
		for _, match := range screenAnswerPattern.FindAllStringSubmatch(row, -1) {
			answers = append(answers, match[1])
		}
		rows = append(rows, answers)
	}
	return rows
}

// A generated application without a reader carries no page: there is nothing
// for it to show, and a screen that showed an empty table would read as "no
// rows" rather than "this application cannot read".
func TestAGeneratedApplicationWithoutAReaderCarriesNoScreen(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive"},
	})
	if err != nil {
		t.Skipf("the generation needs a reader choice: %v", err)
	}
	if app.Reader != nil {
		t.Skip("the generation chose a reader; this test needs one without")
	}
	for _, file := range app.Files {
		if strings.Contains(string(file.Content), "screenPage") {
			t.Fatalf("an application without a reader emits the screen handler in %s", file.Path)
		}
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/no-screen",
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
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the server did not answer: %v\n%s", err, stderr.String())
	}
	_, status := getScreen(t, "http://"+addr+"/")
	if status != http.StatusNotFound {
		t.Fatalf("an application without a reader answered / with %d, want 404", status)
	}
}

// screenRuleColumns returns the Rule IDs the page's header names as columns, in
// header order.
func screenRuleColumns(t *testing.T, page string) []string {
	t.Helper()
	const open, close = "<thead><tr>", "</tr></thead>"
	at := strings.Index(page, open)
	if at < 0 {
		t.Fatalf("the page has no header row:\n%s", page)
	}
	rest := page[at+len(open):]
	end := strings.Index(rest, close)
	if end < 0 {
		t.Fatalf("the page's header row is not closed:\n%s", page)
	}
	var columns []string
	for _, cell := range strings.Split(rest[:end], "<th>") {
		cell = strings.TrimSuffix(cell, "</th>")
		cell = strings.TrimSpace(cell)
		if cell == "" || cell == "row number" {
			continue
		}
		// A Rule column carries the generated Rule's canonical ID. The value
		// columns carry attribute IDs, which also contain a dot, so the Rule
		// columns are the ones whose ID names a generated Rule.
		if !strings.HasSuffix(cell, "_positive") {
			continue
		}
		columns = append(columns, cell)
	}
	if len(columns) == 0 {
		t.Fatalf("the page header names no Rule column:\n%s", page)
	}
	return columns
}
