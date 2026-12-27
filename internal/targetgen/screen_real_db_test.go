package targetgen_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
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
		order_id varchar not null
	)`); err != nil {
		t.Fatalf("create the table the declared SQL reads: %v", err)
	}
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, order_id)
		values (1, 1, 'A-100', 3, 100, '1001'), (2, 2, 'B-200', 0, 250, '1001')`); err != nil {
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

	// A page request with no query parameters is the initial unsearched page:
	// it shows the search form and no rows, and it did not read the database.
	initial, status := getScreen(t, "http://"+addr+"/")
	if status != http.StatusOK {
		t.Fatalf("the initial page answered %d, want 200: %s", status, initial)
	}
	if !strings.Contains(initial, "Not searched yet") || !strings.Contains(initial, `name="order_id"`) {
		t.Fatalf("the initial page does not show the unsearched state and search form: %s", initial)
	}
	if strings.Contains(initial, "No rows.") {
		t.Fatalf("the unsearched page was shown as an empty successful search: %s", initial)
	}

	// The JSON read route still refuses a missing required input and names it;
	// the initial page above is an unsearched page, not a successful zero.
	refusalBody, refusalStatus := getScreen(t, "http://"+addr+"/read")
	if refusalStatus == http.StatusOK || !strings.Contains(refusalBody, "order_id") {
		t.Fatalf("GET /read without the required input answered %d: %s", refusalStatus, refusalBody)
	}

	// A path other than / is not the page: the screen answers the page, not
	// every unknown path a browser asks for.
	_, status = getScreen(t, "http://"+addr+"/not-a-page")
	if status != http.StatusNotFound {
		t.Fatalf("an unknown path answered %d, want 404", status)
	}

	// The same generated screen reads the date-filtered detail Query.
	// The rows below are independent of the Query: A/R-701 has two lines
	// (71, 72) on the boundary day, and B/R-702 has line 81 on the day before.
	// The Query owns the boundary comparison, so our expectation is written
	// from the seeded days, not from the screen.
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, shipped_on, order_id) values
		(71, 1, 'A-100', 1, 140, '2031-03-15', 'R-701'),
		(72, 2, 'B-200', 1, 270, '2031-03-15', 'R-701'),
		(81, 1, 'B-200', 1, 260, '2031-03-14', 'R-702'),
		(91, 1, 'C-300', 1, 330, '2031-04-20', 'R-703'),
		(101, 1, 'D-400', 1, 210, '2031-05-01', 'R-704')`); err != nil {
		t.Fatalf("seed the boundary-day rows: %v", err)
	}
	dated, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{"sales.order_line.quantity_positive"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate the date-filtered screen: %v", err)
	}
	datedBuild, err := targetgen.Build(targetgen.BuildOptions{
		Generation: dated,
		Dir:        filepath.Join(t.TempDir(), "dated-build"),
		ModulePath: "example.com/dated-screen-app",
	})
	if err != nil {
		t.Fatalf("build the date-filtered screen: %v", err)
	}
	datedBinary := filepath.Join(t.TempDir(), "dated-app")
	if runtime.GOOS == "windows" {
		datedBinary += ".exe"
	}
	if err := os.WriteFile(datedBinary, datedBuild.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	datedAddr := freeAddress(t)
	datedCmd := exec.Command(datedBinary, "-serve")
	datedCmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+datedAddr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var datedStderr bytes.Buffer
	datedCmd.Stderr = &datedStderr
	if err := datedCmd.Start(); err != nil {
		t.Fatalf("start the date-filtered screen: %v", err)
	}
	t.Cleanup(func() {
		_ = datedCmd.Process.Kill()
		_, _ = datedCmd.Process.Wait()
	})
	if err := waitForServer(datedAddr, 20*time.Second); err != nil {
		t.Fatalf("the date-filtered screen did not answer: %v\n%s", err, datedStderr.String())
	}

	// The boundary day is included, the day before is not. The page names the
	// rows by their persistence key 71 and 72, not by the display positions.
	boundary, status := getScreen(t, "http://"+datedAddr+"/?order_id=R-701&ordered_on=2031-03-15")
	if status != http.StatusOK {
		t.Fatalf("the boundary-day screen answered %d: %s", status, boundary)
	}
	for _, want := range []string{`<td class="key">71</td>`, `<td class="key">72</td>`} {
		if !strings.Contains(boundary, want) {
			t.Fatalf("the boundary-day screen does not name %q:\n%s", want, boundary)
		}
	}
	if strings.Contains(boundary, `<td class="key">81</td>`) {
		t.Fatalf("the boundary-day screen included the day-before line 81:\n%s", boundary)
	}
	if got := screenAnswers(t, boundary); len(got) != 2 {
		t.Fatalf("the boundary-day screen shows %d answer rows, want 2:\n%s", len(got), boundary)
	}
	// This standalone build has only quantity_positive lowered, so its visible
	// columns remain the Rule-declared ones. Amounts are read through the later
	// list application's optional detail screen, not by adding every reader
	// column to every primary screen.
	if !strings.Contains(boundary, `<th>sales.order_line.quantity</th>`) {
		t.Fatalf("the standalone detail screen lost its Rule-declared display column:\n%s", boundary)
	}
	if strings.Contains(boundary, `<th>sales.order_line.unit_price</th>`) {
		t.Fatalf("a reader-only attribute leaked into the standalone screen columns:\n%s", boundary)
	}

	// An explicit search after the boundary is a successful empty page, not a
	// missing read: the Query answered and this is its zero.
	empty, status := getScreen(t, "http://"+datedAddr+"/?order_id=R-701&ordered_on=2031-03-16")
	if status != http.StatusOK || !strings.Contains(empty, "No rows.") {
		t.Fatalf("the empty search answered %d without a zero-row page: %s", status, empty)
	}
	if !strings.Contains(empty, "coverage:") {
		t.Fatalf("the zero-row page does not state its coverage: %s", empty)
	}

	// A missing required input is refused before the read; it is neither the
	// explicit zero above nor an unsearched list page. This is the current
	// contract, and the initial-unsearched screen is still a gap recorded for
	// the generated-list work.
	_, status = getScreen(t, "http://"+datedAddr+"/?order_id=R-701")
	if status != http.StatusBadRequest {
		t.Fatalf("a missing date input answered %d, want 400", status)
	}

	// The generated list screen reads the provisional filtered-order Query. It
	// has no header-detail binding, so before this work its key column was
	// absent; the key now comes from the Query's result Data and persistence.
	if _, err := db.Exec(`drop table if exists public.orders cascade`); err != nil {
		t.Fatalf("cannot reset the orders table: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.orders cascade`) })
	if _, err := db.Exec(`create table public.orders (
		order_id varchar not null primary key,
		customer_id bigint not null,
		ordered_at timestamptz not null,
		status varchar not null,
		total_amount numeric not null,
		external_id varchar,
		ordered_on date,
		row_version bigint not null
	)`); err != nil {
		t.Fatalf("cannot create the orders table: %v", err)
	}
	if _, err := db.Exec(`insert into public.orders
		(order_id, customer_id, ordered_at, status, total_amount, ordered_on, row_version) values
		('R-701', 11, '2031-03-15T09:00:00Z', 'open', 12500.00, '2031-03-15', 17),
		('R-702', 12, '2031-03-14T23:59:59Z', 'open', 8300.00, '2031-03-14', 5),
		('R-703', 13, '2031-04-20T00:00:00Z', 'closed', 6200.00, '2031-04-20', 9)`); err != nil {
		t.Fatalf("cannot seed the open orders: %v", err)
	}
	listRoot := provisionalOrderListWorkspace(t)
	listApp, err := targetgen.Generate(targetgen.Options{
		Root:           listRoot,
		ReaderID:       "sales_core/sales_core.order/find_open/sql/postgres",
		DetailReaderID: "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres",
		DetailInputFromRow: map[string]string{
			"order_id":   "sales.order.order_id",
			"ordered_on": "sales.order.ordered_on",
		},
	})
	if err != nil {
		t.Fatalf("generate the list screen: %v", err)
	}
	listBuild, err := targetgen.Build(targetgen.BuildOptions{
		Generation: listApp,
		Dir:        filepath.Join(t.TempDir(), "list-build"),
		ModulePath: "example.com/list-screen-app",
	})
	if err != nil {
		t.Fatalf("build the list screen: %v", err)
	}
	listBinary := filepath.Join(t.TempDir(), "list-app")
	if runtime.GOOS == "windows" {
		listBinary += ".exe"
	}
	if err := os.WriteFile(listBinary, listBuild.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	listAddr := freeAddress(t)
	listCmd := exec.Command(listBinary, "-serve")
	listCmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+listAddr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var listStderr bytes.Buffer
	listCmd.Stderr = &listStderr
	if err := listCmd.Start(); err != nil {
		t.Fatalf("start the list screen: %v", err)
	}
	t.Cleanup(func() {
		_ = listCmd.Process.Kill()
		_, _ = listCmd.Process.Wait()
	})
	if err := waitForServer(listAddr, 20*time.Second); err != nil {
		t.Fatalf("the list screen did not answer: %v\n%s", err, listStderr.String())
	}

	listed, status := getScreen(t, "http://"+listAddr+"/?from=2031-03-15")
	if status != http.StatusOK {
		t.Fatalf("the list screen answered %d: %s", status, listed)
	}
	if !strings.Contains(listed, `<th class="key">sales.order.order_id</th>`) {
		t.Fatalf("the list screen does not name the business key column:\n%s", listed)
	}
	if !strings.Contains(listed, `<td class="key">R-701</td>`) {
		t.Fatalf("the list screen does not show A by key R-701:\n%s", listed)
	}
	for _, excluded := range []string{`<td class="key">R-702</td>`, `<td class="key">R-703</td>`} {
		if strings.Contains(listed, excluded) {
			t.Fatalf("the list screen included an excluded order %q:\n%s", excluded, listed)
		}
	}
	// Visible columns stay the Rule-declared display columns. The typed
	// version is internal projection, so it must not add a table column just
	// because the Query selected it.
	if !strings.Contains(listed, `<th>sales.order.total</th>`) {
		t.Fatalf("the list screen lost its Rule-declared display column:\n%s", listed)
	}
	if strings.Contains(listed, `<th>sales.order.version</th>`) {
		t.Fatalf("the internal version projection leaked into the visible table columns:\n%s", listed)
	}
	if !strings.Contains(listed, `<td class="key">R-701</td>`) {
		t.Fatalf("A's row with key R-701 is absent:\n%s", listed)
	}

	// The row exposes the detail link in the same generated application. Its
	// target is built only from explicit bindings to the list row's key and
	// ordered_on value, not from the display position.
	if !strings.Contains(listed, `<th>detail</th>`) {
		t.Fatalf("the list screen does not name the detail column:\n%s", listed)
	}
	listDetailLink := strings.Index(listed, `<a href="/detail?`)
	if listDetailLink < 0 {
		t.Fatalf("the list screen exposes no detail link:\n%s", listed)
	}
	hrefStart := listDetailLink + len(`<a href="`)
	hrefEnd := strings.Index(listed[hrefStart:], `"`)
	if hrefEnd < 0 {
		t.Fatalf("the detail link has no closing quote:\n%s", listed)
	}
	detailHref := strings.ReplaceAll(listed[hrefStart:hrefStart+hrefEnd], "&amp;", "&")
	if !strings.Contains(detailHref, "order_id=R-701") || !strings.Contains(detailHref, "ordered_on=2031-03-15") {
		t.Fatalf("the detail link is not bound to A's key and ordered_on: %q", detailHref)
	}
	linkedDetail, status := getScreen(t, "http://"+listAddr+detailHref)
	if status != http.StatusOK {
		t.Fatalf("following the list's detail link answered %d: %s", status, linkedDetail)
	}
	for _, want := range []string{`<td class="key">71</td>`, `<td class="key">72</td>`, `>140</td>`, `>270</td>`} {
		if !strings.Contains(linkedDetail, want) {
			t.Fatalf("the detail opened from the list link does not contain %q:\n%s", want, linkedDetail)
		}
	}

	// The typed identity route carries the same key and version as typed
	// Attribute values. It is not the display position and it is not inferred
	// from the HTML table.
	identityBody, status := getScreen(t, "http://"+listAddr+"/identity?from=2031-03-15")
	if status != http.StatusOK {
		t.Fatalf("the identity read answered %d: %s", status, identityBody)
	}
	var identity struct {
		Reader        string   `json:"reader"`
		KeyAttributes []string `json:"keyAttributes"`
		RowCount      int      `json:"rowCount"`
		Rows          []struct {
			Position string `json:"position"`
			Key      []struct {
				Attribute string  `json:"attribute"`
				Value     *string `json:"value"`
			} `json:"key"`
			Values []struct {
				Attribute string  `json:"attribute"`
				Value     *string `json:"value"`
			} `json:"values"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(identityBody), &identity); err != nil {
		t.Fatalf("the identity read is not JSON: %v\n%s", err, identityBody)
	}
	if identity.RowCount != 1 || len(identity.Rows) != 1 || len(identity.Rows[0].Key) != 1 ||
		identity.Rows[0].Key[0].Attribute != "sales.order.order_id" ||
		identity.Rows[0].Key[0].Value == nil || *identity.Rows[0].Key[0].Value != "R-701" {
		t.Fatalf("the identity read does not carry A's typed key: %s", identityBody)
	}
	if len(identity.KeyAttributes) != 1 || identity.KeyAttributes[0] != "sales.order.order_id" {
		t.Fatalf("identity keyAttributes=%v, want the typed order key", identity.KeyAttributes)
	}
	foundVersion := false
	for _, value := range identity.Rows[0].Values {
		if value.Attribute == "sales.order.version" && value.Value != nil && *value.Value == "17" {
			foundVersion = true
		}
	}
	if !foundVersion {
		t.Fatalf("the identity read does not carry A's typed version 17: %s", identityBody)
	}
	_, status = getScreen(t, "http://"+listAddr+"/identity")
	if status != http.StatusBadRequest {
		t.Fatalf("the identity read without a required input answered %d, want 400", status)
	}

	// Selection is by the typed business key, not by the display position.
	// There is no implicit selection when the query returns rows, and a row
	// carries a normal anchor so pointer activation and Enter on the focused
	// link both submit the same selection URL.
	if strings.Contains(listed, `class="selected"`) || strings.Contains(listed, "Selected row") {
		t.Fatalf("a list with no selected key marked a row as selected:\n%s", listed)
	}
	selectedA := url.QueryEscape(`{"sales.order.order_id":"R-701"}`)
	selectedPage, status := getScreen(t, "http://"+listAddr+"/?from=2031-03-15&selected="+selectedA)
	if status != http.StatusOK || strings.Count(selectedPage, `class="selected"`) != 1 ||
		!strings.Contains(selectedPage, "Selected row") || !strings.Contains(selectedPage, "R-701") {
		t.Fatalf("selecting A by key did not mark its row: %s", selectedPage)
	}
	if strings.Count(selectedPage, `<a href="/?`) != 1 {
		t.Fatalf("the selected list does not expose the row selection link:\n%s", selectedPage)
	}
	missingSelection := url.QueryEscape(`{"sales.order.order_id":"P-999"}`)
	missingPage, status := getScreen(t, "http://"+listAddr+"/?from=2031-03-15&selected="+missingSelection)
	if status != http.StatusOK || strings.Contains(missingPage, `class="selected"`) ||
		!strings.Contains(missingPage, "The selected key is not in this result.") {
		t.Fatalf("a selected key outside the result selected another row: %s", missingPage)
	}

	// The same generated application exposes its optional second reader under
	// /detail. Opening A by its full key reads the two lines and their typed
	// values; the detail page has its own inputs and does not reuse the list
	// selection state.
	detailPage, status := getScreen(t, "http://"+listAddr+"/detail?order_id=R-701&ordered_on=2031-03-15")
	if status != http.StatusOK {
		t.Fatalf("the detail page answered %d: %s", status, detailPage)
	}
	for _, key := range []string{"71", "72"} {
		if !strings.Contains(detailPage, `<td class="key">`+key+`</td>`) {
			t.Fatalf("the detail page does not name line %s:\n%s", key, detailPage)
		}
	}
	for _, amount := range []string{"140", "270"} {
		if !strings.Contains(detailPage, ">"+amount+"</td>") {
			t.Fatalf("the detail page does not show amount %s:\n%s", amount, detailPage)
		}
	}
	detailIdentity, status := getScreen(t, "http://"+listAddr+"/detail/identity?order_id=R-701&ordered_on=2031-03-15")
	if status != http.StatusOK ||
		!strings.Contains(detailIdentity, `"attribute":"sales.order_line.order_line_id","value":"71"`) ||
		!strings.Contains(detailIdentity, `"attribute":"sales.order_line.order_line_id","value":"72"`) ||
		!strings.Contains(detailIdentity, `"attribute":"sales.order_line.unit_price","value":"140"`) ||
		!strings.Contains(detailIdentity, `"attribute":"sales.order_line.unit_price","value":"270"`) {
		t.Fatalf("the detail identity route does not carry typed line keys and values: %s", detailIdentity)
	}
	detailInitial, status := getScreen(t, "http://"+listAddr+"/detail")
	if status != http.StatusOK || !strings.Contains(detailInitial, "Not searched yet") {
		t.Fatalf("the detail page did not offer its initial unsearched state: %s", detailInitial)
	}

	// An explicit search after the boundary is a successful empty result, not
	// a missing read: the same Query answered and no seeded row qualifies.
	emptyList, status := getScreen(t, "http://"+listAddr+"/?from=2031-03-16")
	if status != http.StatusOK || !strings.Contains(emptyList, "No rows.") {
		t.Fatalf("the empty list search answered %d without a zero-row page: %s", status, emptyList)
	}

	// D/R-704 is the separate selection-accident control: newer than A and
	// still open, so on this reread it is first. A's key and version remain
	// A's, and the list does not silently select D.
	if _, err := db.Exec(`insert into public.orders
		(order_id, customer_id, ordered_at, status, total_amount, ordered_on, row_version) values
		('R-704', 14, '2031-05-01T08:00:00Z', 'open', 100.00, '2031-05-01', 11)`); err != nil {
		t.Fatalf("cannot add the list control row: %v", err)
	}
	withControl, status := getScreen(t, "http://"+listAddr+"/?from=2031-03-15")
	if status != http.StatusOK {
		t.Fatalf("the reread list answered %d: %s", status, withControl)
	}
	first, second := strings.Index(withControl, `<td class="key">R-704</td>`), strings.Index(withControl, `<td class="key">R-701</td>`)
	if first < 0 || second < 0 || first > second {
		t.Fatalf("the reread list does not put D/R-704 before A/R-701:\n%s", withControl)
	}
	if !strings.Contains(withControl, `<td class="key">R-701</td>`) {
		t.Fatalf("the reread lost A's key R-701:\n%s", withControl)
	}
	// Rereading with D first keeps A selected by its key, not by position 1.
	// The selection also carries A's seen version 17, not D's version 11.
	rereadSelected, status := getScreen(t, "http://"+listAddr+"/?from=2031-03-15&selected="+selectedA)
	if status != http.StatusOK || strings.Count(rereadSelected, `class="selected"`) != 1 ||
		!strings.Contains(rereadSelected, "Selected row") ||
		!strings.Contains(rereadSelected, `<td class="key">R-701</td>`) {
		t.Fatalf("the reread did not keep A selected by key after D moved to the front: %s", rereadSelected)
	}
	if strings.Count(rereadSelected, `<a href="/?`) != 2 {
		t.Fatalf("the reread does not expose both row selection links:\n%s", rereadSelected)
	}
	selectedBlockStart := strings.Index(rereadSelected, "Selected row")
	if selectedBlockStart < 0 {
		t.Fatalf("the reread has no selected row block: %s", rereadSelected)
	}
	selectedBlockEnd := strings.Index(rereadSelected[selectedBlockStart:], "</div>")
	if selectedBlockEnd < 0 ||
		!strings.Contains(rereadSelected[selectedBlockStart:selectedBlockStart+selectedBlockEnd],
			"<dt>sales.order.version</dt><dd>17</dd>") ||
		strings.Contains(rereadSelected[selectedBlockStart:selectedBlockStart+selectedBlockEnd],
			"<dt>sales.order.version</dt><dd>11</dd>") {
		t.Fatalf("the reread selected A but showed D's version instead: %s", rereadSelected)
	}

	initialList, status := getScreen(t, "http://"+listAddr+"/")
	if status != http.StatusOK || !strings.Contains(initialList, "Not searched yet") {
		t.Fatalf("the initial list screen answered %d without the unsearched state: %s", status, initialList)
	}
	if strings.Contains(initialList, "No rows.") {
		t.Fatalf("the initial list screen was shown as an empty successful search: %s", initialList)
	}

	// Every screen read above was a read: A's two lines and the four orders
	// are still the rows this test seeded.
	var detailLines, orderRows int
	if err := db.QueryRow(`select count(*) from public.order_lines where order_id = 'R-701'`).Scan(&detailLines); err != nil {
		t.Fatalf("cannot count A's lines after the screen reads: %v", err)
	}
	if err := db.QueryRow(`select count(*) from public.orders`).Scan(&orderRows); err != nil {
		t.Fatalf("cannot count orders after the screen reads: %v", err)
	}
	if detailLines != 2 || orderRows != 4 {
		t.Fatalf("the screen reads changed the fixture: A lines=%d orders=%d, want 2 and 4", detailLines, orderRows)
	}

	// PostgreSQL repeats a value it cannot read in its message; the page does not.
	refusedDetail, status := getScreen(t, "http://"+datedAddr+"/?order_id=R-701&ordered_on=marker-day")
	if status != http.StatusBadGateway || strings.Contains(refusedDetail, "marker-day") {
		t.Fatalf("a day the database cannot read answered %d: %s", status, refusedDetail)
	}

	// A failed read is a fetch failure, not an empty successful page. Removing
	// each table makes the same query fail at the database boundary.
	if _, err := db.Exec(`drop table public.order_lines`); err != nil {
		t.Fatalf("cannot remove order_lines for the failure control: %v", err)
	}
	failedDetail, status := getScreen(t, "http://"+datedAddr+"/?order_id=R-701&ordered_on=2031-03-15")
	if status != http.StatusBadGateway || strings.Contains(failedDetail, "No rows.") || strings.Contains(failedDetail, "SQLSTATE") {
		t.Fatalf("the failed detail read answered %d as an empty page or with the database's text: %s", status, failedDetail)
	}
	if _, err := db.Exec(`drop table public.orders`); err != nil {
		t.Fatalf("cannot remove orders for the failure control: %v", err)
	}
	failedList, status := getScreen(t, "http://"+listAddr+"/?from=2031-03-15")
	if status != http.StatusBadGateway || strings.Contains(failedList, "No rows.") || strings.Contains(failedList, "SQLSTATE") {
		t.Fatalf("the failed list read answered %d as an empty page or with the database's text: %s", status, failedList)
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
