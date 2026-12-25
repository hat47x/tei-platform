package targetgen_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"html"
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

// The generated screen can be the place a person chooses a row and then sends
// the operation for that row. The operation's key, expected values and
// expectedVersion are the values shown on the selected page; the screen does
// not read the row again to replace them. A stale displayed version therefore
// reaches the existing Host and is refused there. The screen only makes the
// request material; the existing operation route and Host remain the only
// save path (and their authentication, route, result policy, and re-read are
// not this test's subject).
func TestTheGeneratedScreenCarriesOperationMaterialFromTheSelectedRow(t *testing.T) {
	db := realReaderDatabase(t)
	versionedLineTables(t, db)
	for _, statement := range []string{
		`update public.order_lines set unit_price = 100, row_version = 11 where order_line_id = 1`,
		`update public.order_lines set unit_price = 2, row_version = 7 where order_line_id = 2`,
		`update public.order_lines set unit_price = 5, row_version = 3 where order_line_id = 3`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed the screen operation fixture: %v", err)
		}
	}
	root := screenOperationMaterialWorkspace(t)
	host := startDeclaredHost(t, db, root)
	app := startScreenOperationMaterialApp(t, root, host.URL)

	// No selected row means no operation material is offered. An unknown or
	// incomplete selection token also does not select another row or emit it.
	for _, path := range []string{
		"/?order_id=1001",
		"/?order_id=1001&selected=" + url.QueryEscape(`{"sales.order_line.order_line_id":"999"}`),
		"/?order_id=1001&selected=" + url.QueryEscape(`{"sales.order_line.line_number":"1"}`),
	} {
		page, status := getScreen(t, "http://"+app+path)
		if status != http.StatusOK {
			t.Fatalf("GET %s answered %d: %s", path, status, page)
		}
		if strings.Contains(page, `<form class="operation"`) {
			t.Fatalf("a page without a selected row emitted operation material:\n%s", page)
		}
	}

	selectURL := func(line string) string {
		t.Helper()
		token, err := json.Marshal(map[string]string{"sales.order_line.order_line_id": line})
		if err != nil {
			t.Fatal(err)
		}
		query := url.Values{"order_id": {"1001"}, "selected": {string(token)}}
		return "/?" + query.Encode()
	}

	page, status := getScreen(t, "http://"+app+selectURL("3"))
	if status != http.StatusOK {
		t.Fatalf("selected line 3 answered %d: %s", status, page)
	}
	if got := screenMaterialSelectedKey(t, page); got != "3" {
		t.Fatalf("the selected row is %q, want 3:\n%s", got, page)
	}
	form := singleScreenOperationForm(t, page)
	if form.ID != "order_entry.update.sales.order_line" {
		t.Fatalf("operation id=%q, want the declared update", form.ID)
	}
	if form.Route != host.Route {
		t.Fatalf("operation route=%q, want the declared route %q", form.Route, host.Route)
	}
	wantBody := map[string]any{
		"order_line_id":   "3",
		"unit_price":      "5",
		"expected":        map[string]any{"unit_price": "5"},
		"expectedVersion": "3",
	}
	assertScreenOperationBody(t, form.Body, wantBody)
	if form.Inputs["unit_price"] != "5" {
		t.Fatalf("the editable unit_price control is %q, want the displayed value 5: %v", form.Inputs["unit_price"], form.Inputs)
	}
	if _, offered := form.Body["expectedVersion"]; !offered {
		t.Fatalf("the operation material omits the displayed version: %v", form.Body)
	}
	if _, offered := form.Body["expectedVersion"]; offered && fmtAny(form.Body["expectedVersion"]) != "3" {
		t.Fatalf("the version material is %v, want 3", form.Body["expectedVersion"])
	}

	// The detail screen is the same generated screen template. Selecting its
	// row by the displayed key offers the same operation material.
	detailHref := screenMaterialDetailHref(t, page)
	detailQuery, err := url.Parse(detailHref)
	if err != nil {
		t.Fatalf("parse the detail href %q: %v", detailHref, err)
	}
	detailToken, _ := json.Marshal(map[string]string{"sales.order_line.order_line_id": "3"})
	q := detailQuery.Query()
	q.Set("selected", string(detailToken))
	detailQuery.RawQuery = q.Encode()
	detailPage, status := getScreen(t, "http://"+app+detailQuery.RequestURI())
	if status != http.StatusOK {
		t.Fatalf("the selected detail screen answered %d: %s", status, detailPage)
	}
	detailForm := singleScreenOperationForm(t, detailPage)
	assertScreenOperationBody(t, detailForm.Body, wantBody)

	// A different selected row carries its own key and display-time version,
	// not the previous row's.
	otherPage, status := getScreen(t, "http://"+app+selectURL("1"))
	if status != http.StatusOK {
		t.Fatalf("selected line 1 answered %d: %s", status, otherPage)
	}
	other := singleScreenOperationForm(t, otherPage)
	assertScreenOperationBody(t, other.Body, map[string]any{
		"order_line_id":   "1",
		"unit_price":      "100",
		"expected":        map[string]any{"unit_price": "100"},
		"expectedVersion": "11",
	})

	// Reordering the list (line 2 moves after line 3) must keep line 3 selected
	// by its key, and its material must still be line 3's displayed values.
	if _, err := db.Exec(`update public.order_lines set unit_price = 20 where order_line_id = 2`); err != nil {
		t.Fatalf("change line 2 to move it in the list: %v", err)
	}
	reordered, status := getScreen(t, "http://"+app+selectURL("3"))
	if status != http.StatusOK {
		t.Fatalf("the reordered selected screen answered %d: %s", status, reordered)
	}
	if got := screenMaterialKeys(t, reordered); strings.Join(got, ",") != "3,2,1" {
		t.Fatalf("the list order after the change is %v, want 3,2,1:\n%s", got, reordered)
	}
	if got := screenMaterialSelectedKey(t, reordered); got != "3" {
		t.Fatalf("the reordered list selected %q, want 3 by key:\n%s", got, reordered)
	}
	reorderedForm := singleScreenOperationForm(t, reordered)
	assertScreenOperationBody(t, reorderedForm.Body, wantBody)

	// The displayed version is what is sent. A later write moves the row to
	// version 4; posting the material from the already displayed page must be
	// refused by the Host, not silently refreshed to version 4 by the screen.
	displayedBody := cloneScreenBody(t, form.Body)
	displayedBody["unit_price"] = "25"
	if _, err := db.Exec(`update public.order_lines set row_version = 4 where order_line_id = 3`); err != nil {
		t.Fatalf("move the row after display: %v", err)
	}
	status, answer := host.save(t, app, hostCall{Subject: "editor"}, marshalScreenBody(t, displayedBody))
	if status != http.StatusConflict || answer.Status != "rejected" || answer.Code != "SAVE_EXPECTED_STATE_CONFLICT" || answer.Conflict != "row-version" {
		t.Fatalf("the stale displayed version answered %d %+v, want 409 SAVE_EXPECTED_STATE_CONFLICT/row-version", status, answer)
	}
	assertScreenOperationDB(t, db, 3, "5", 4)

	// Re-reading the selected page now displays the new version. The submitted
	// material uses that new displayed version and changes the row through the
	// existing route and Host.
	currentPage, status := getScreen(t, "http://"+app+selectURL("3"))
	if status != http.StatusOK {
		t.Fatalf("the current selected screen answered %d: %s", status, currentPage)
	}
	current := singleScreenOperationForm(t, currentPage)
	assertScreenOperationBody(t, current.Body, map[string]any{
		"order_line_id":   "3",
		"unit_price":      "5",
		"expected":        map[string]any{"unit_price": "5"},
		"expectedVersion": "4",
	})
	currentBody := cloneScreenBody(t, current.Body)
	currentBody["unit_price"] = "25"
	status, answer = host.save(t, app, hostCall{Subject: "editor"}, marshalScreenBody(t, currentBody))
	if status != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("the selected-row material answered %d %+v, want 200 applied", status, answer)
	}
	assertScreenOperationDB(t, db, 3, "25", 5)

	// The selected line leaves the list's own condition: the old selected URL
	// selects nothing and offers no material, rather than offering it for a
	// different row.
	if _, err := db.Exec(`update public.order_lines set unit_price = 0 where order_line_id = 3`); err != nil {
		t.Fatalf("move line 3 out of the list condition: %v", err)
	}
	goneFromList, status := getScreen(t, "http://"+app+selectURL("3"))
	if status != http.StatusOK {
		t.Fatalf("the condition-out selected screen answered %d: %s", status, goneFromList)
	}
	if strings.Contains(goneFromList, `<form class="operation"`) {
		t.Fatalf("a row outside the list condition still offered operation material:\n%s", goneFromList)
	}
	if !strings.Contains(goneFromList, "The selected key is not in this result.") {
		t.Fatalf("the condition-out screen did not report the selected key missing:\n%s", goneFromList)
	}

	// Deleting a selected row also removes the material for the old URL; it
	// does not fall through to a neighbouring row.
	lineOne, status := getScreen(t, "http://"+app+selectURL("1"))
	if status != http.StatusOK || screenMaterialSelectedKey(t, lineOne) != "1" {
		t.Fatalf("line 1 was not selectable before deletion: status=%d\n%s", status, lineOne)
	}
	if strings.Count(lineOne, `<form class="operation"`) != 1 {
		t.Fatalf("the selected line 1 did not offer one operation form:\n%s", lineOne)
	}
	if _, err := db.Exec(`delete from public.order_lines where order_line_id = 1`); err != nil {
		t.Fatalf("delete the selected line: %v", err)
	}
	afterDelete, status := getScreen(t, "http://"+app+selectURL("1"))
	if status != http.StatusOK {
		t.Fatalf("the deleted selected screen answered %d: %s", status, afterDelete)
	}
	if strings.Contains(afterDelete, `<form class="operation"`) {
		t.Fatalf("a deleted row still offered operation material:\n%s", afterDelete)
	}
	if !strings.Contains(afterDelete, "The selected key is not in this result.") {
		t.Fatalf("the deleted selected screen did not report the selected key missing:\n%s", afterDelete)
	}
}

func fmtAny(value any) string {
	if stringValue, ok := value.(string); ok {
		return stringValue
	}
	return ""
}

func screenOperationMaterialWorkspace(t *testing.T) string {
	t.Helper()
	root := declaredLineSaveWorkspace(t, "ORDER BY unit_price, order_line_id")
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	raw, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	const where = "WHERE order_id = :order_id\nORDER BY unit_price, order_line_id;"
	if strings.Count(text, where) != 1 {
		t.Fatalf("the copied SQL does not hold the where clause exactly once:\n%s", text)
	}
	const selectHead = "SELECT\n    order_line_id,\n    line_number,"
	if strings.Count(text, selectHead) != 1 {
		t.Fatalf("the copied SQL does not hold the select head exactly once:\n%s", text)
	}
	text = strings.Replace(text, selectHead, "SELECT\n    order_line_id,\n    order_id,\n    line_number,", 1)
	text = strings.Replace(text,
		where, "WHERE order_id = :order_id\n  AND unit_price > 0\nORDER BY unit_price, order_line_id;", 1)
	if err := os.WriteFile(sqlPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	semanticPath := filepath.Join(root, "semantic", "sales", "order.tei")
	raw, err = os.ReadFile(semanticPath)
	if err != nil {
		t.Fatal(err)
	}
	const orderLineTail = "    attribute version type std.integer\n}"
	if strings.Count(string(raw), orderLineTail) != 1 {
		t.Fatalf("the OrderLine data does not hold the version attribute tail once:\n%s", raw)
	}
	raw = []byte(strings.Replace(string(raw), orderLineTail,
		"    attribute version type std.integer\n    attribute order_header type std.integer\n}", 1))
	if err := os.WriteFile(semanticPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	raw, err = os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const lineIdResult = "        column order_line_id -> sales.order_line.order_line_id\n"
	if strings.Count(string(raw), lineIdResult) != 1 {
		t.Fatalf("the realization does not map order_line_id once:\n%s", raw)
	}
	raw = []byte(strings.Replace(string(raw), lineIdResult,
		lineIdResult+"        column order_id -> sales.order_line.order_header\n", 1))
	if err := os.WriteFile(realizationPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func startScreenOperationMaterialApp(t *testing.T, root, hostURL string) string {
	t.Helper()
	return startScreenOperationAppWithOperations(t, root, hostURL, []string{"order_entry.update.sales.order_line"})
}

func startScreenOperationAppWithOperations(t *testing.T, root, hostURL string, operationIDs []string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{
		Root:           root,
		ReaderID:       "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		DetailReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		DetailInputFromRow: map[string]string{
			"order_id": "sales.order_line.order_header",
		},
		OperationIDs: operationIDs,
	})
	if err != nil {
		t.Fatalf("generate the screen operation app: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/screen-operation-material",
	})
	if err != nil {
		t.Fatalf("build the screen operation app: %v", err)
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
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL="+hostURL)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the screen operation app: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the screen operation app did not answer: %v\n%s", err, stderr.String())
	}
	return addr
}

type screenOperationMaterialForm struct {
	ID     string
	Route  string
	Body   map[string]any
	Inputs map[string]string
}

var (
	screenOperationFormPattern  = regexp.MustCompile(`(?s)<form class="operation"[^>]*>.*?</form>`)
	screenOperationIdPattern    = regexp.MustCompile(`data-operation-id="([^"]*)"`)
	screenOperationRoutePattern = regexp.MustCompile(`action="([^"]*)"`)
	screenOperationBodyPattern  = regexp.MustCompile(`data-body="([^"]*)"`)
	screenOperationInputPattern = regexp.MustCompile(`<input name="([^"]*)" value="([^"]*)">`)
	screenMaterialRowPattern    = regexp.MustCompile(`(?s)<tr( class="selected")?><td class="key">([^<]*)</td>`)
	screenMaterialDetailPattern = regexp.MustCompile(`<a href="(/detail\?[^"]*)">Detail</a>`)
)

func singleScreenOperationForm(t *testing.T, page string) screenOperationMaterialForm {
	t.Helper()
	forms := screenOperationFormPattern.FindAllString(page, -1)
	if len(forms) != 1 {
		t.Fatalf("the selected page has %d operation forms, want 1:\n%s", len(forms), page)
	}
	block := forms[0]
	value := func(pattern *regexp.Regexp) string {
		match := pattern.FindStringSubmatch(block)
		if match == nil {
			t.Fatalf("the operation form does not carry %s:\n%s", pattern.String(), block)
		}
		return html.UnescapeString(match[1])
	}
	id := value(screenOperationIdPattern)
	route := value(screenOperationRoutePattern)
	rawBody := value(screenOperationBodyPattern)
	var body map[string]any
	if err := json.Unmarshal([]byte(rawBody), &body); err != nil {
		t.Fatalf("the operation data-body is not JSON: %v\n%s", err, rawBody)
	}
	inputs := map[string]string{}
	for _, match := range screenOperationInputPattern.FindAllStringSubmatch(block, -1) {
		inputs[html.UnescapeString(match[1])] = html.UnescapeString(match[2])
	}
	return screenOperationMaterialForm{ID: id, Route: route, Body: body, Inputs: inputs}
}

func assertScreenOperationBody(t *testing.T, got, want map[string]any) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("operation body has %d fields, want %d: got %v want %v", len(got), len(want), got, want)
	}
	for key, wanted := range want {
		if actual, ok := got[key]; !ok || !screenJSONEquals(actual, wanted) {
			t.Fatalf("operation body %s=%v, want %v (body=%v)", key, actual, wanted, got)
		}
	}
}

func screenJSONEquals(a, b any) bool {
	rawA, _ := json.Marshal(a)
	rawB, _ := json.Marshal(b)
	return bytes.Equal(rawA, rawB)
}

func cloneScreenBody(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func marshalScreenBody(t *testing.T, body map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func screenMaterialRows(t *testing.T, page string) []struct {
	key      string
	selected bool
} {
	t.Helper()
	var out []struct {
		key      string
		selected bool
	}
	for _, match := range screenMaterialRowPattern.FindAllStringSubmatch(page, -1) {
		out = append(out, struct {
			key      string
			selected bool
		}{html.UnescapeString(match[2]), match[1] != ""})
	}
	return out
}

func screenMaterialKeys(t *testing.T, page string) []string {
	t.Helper()
	var out []string
	for _, row := range screenMaterialRows(t, page) {
		out = append(out, row.key)
	}
	return out
}

func screenMaterialSelectedKey(t *testing.T, page string) string {
	t.Helper()
	for _, row := range screenMaterialRows(t, page) {
		if row.selected {
			return row.key
		}
	}
	return ""
}

func screenMaterialDetailHref(t *testing.T, page string) string {
	t.Helper()
	match := screenMaterialDetailPattern.FindStringSubmatch(page)
	if match == nil {
		t.Fatalf("the list screen carries no detail href:\n%s", page)
	}
	return html.UnescapeString(match[1])
}

func assertScreenOperationDB(t *testing.T, db *sql.DB, line int64, wantPrice string, wantVersion int) {
	t.Helper()
	var gotPrice string
	var gotVersion int
	if err := db.QueryRow(`select unit_price::text, row_version from public.order_lines where order_line_id = $1`, line).
		Scan(&gotPrice, &gotVersion); err != nil {
		t.Fatalf("read order line %d: %v", line, err)
	}
	if gotPrice != wantPrice || gotVersion != wantVersion {
		t.Fatalf("order line %d is unit_price=%q row_version=%d, want %q and %d", line, gotPrice, gotVersion, wantPrice, wantVersion)
	}
}
