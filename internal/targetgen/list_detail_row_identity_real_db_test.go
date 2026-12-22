package targetgen_test

import (
	"bytes"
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

// The row a person chooses in the list and the detail that opens are the same
// business row. The key is composite: T (D-100, 1), U (D-200, 1) and V
// (D&30+0%, 1) share the line number and the item name, so only the whole key
// tells them apart, and only side_note tells T from U on the detail page.
//
// The test follows the links and the search form the served pages carry. The
// expected keys, orders and notes are written here from the seeded rows, not
// read back from a page. Every change to the rows goes through the test's own
// connection; the application only reads.
func TestTheChosenCompositeKeyRowStaysTheSameRowFromListToDetail(t *testing.T) {
	db := realReaderDatabase(t)
	if _, err := db.Exec(`drop table if exists public.delivery_lines`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.delivery_lines`) })
	mutate := func(statement string) {
		t.Helper()
		result, err := db.Exec(statement)
		if err != nil {
			t.Fatalf("change the fixture: %v", err)
		}
		if changed, err := result.RowsAffected(); err != nil || changed == 0 {
			t.Fatalf("the fixture change touched %d rows (%v): %s", changed, err, statement)
		}
	}
	if _, err := db.Exec(`create table public.delivery_lines (
		delivery_no varchar not null,
		line_no bigint not null,
		item_name varchar not null,
		quantity numeric not null,
		side_note varchar not null,
		due_on date not null,
		status varchar not null,
		row_version bigint not null,
		primary key (delivery_no, line_no)
	)`); err != nil {
		t.Fatalf("create the table the declared SQL reads: %v", err)
	}
	mutate(`insert into public.delivery_lines
		(delivery_no, line_no, item_name, quantity, side_note, due_on, status, row_version) values
		('D-100', 1, 'Blue box', 5, 'note-T', '2031-03-20', 'open', 3),
		('D-200', 1, 'Blue box', 8, 'note-U', '2031-03-18', 'open', 7),
		('D&30+0%', 1, 'Blue box', 2, 'note-V', '2031-03-16', 'open', 1),
		('D-300', 2, 'Red box', 4, 'note-W', '2031-03-10', 'open', 1)`)

	app, err := targetgen.Generate(targetgen.Options{
		Root: deliveryLineWorkspace(t),
		Rules: []string{
			"sales.delivery_line.quantity_positive",
			"sales.delivery_line.item_name_required",
		},
		ReaderID:       "sales_core/sales_core.delivery_line/find_due/sql/postgres",
		DetailReaderID: "sales_core/sales_core.delivery_line/find_line/sql/postgres",
		DetailInputFromRow: map[string]string{
			"delivery_no": "sales.delivery_line.delivery_no",
			"line_no":     "sales.delivery_line.line_no",
		},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/row-identity-app",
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
	open := func(path string) string {
		t.Helper()
		page, status := getScreen(t, "http://"+addr+path)
		if status != http.StatusOK {
			t.Fatalf("GET %s answered %d: %s", path, status, page)
		}
		return page
	}

	keyT := [2]string{"D-100", "1"}
	keyU := [2]string{"D-200", "1"}
	keyV := [2]string{"D&30+0%", "1"}
	notes := map[[2]string]string{keyT: "note-T", keyU: "note-U", keyV: "note-V"}

	// C0: the first search, then each row chosen by its own link and opened.
	first := open("/?from=2031-03-15")
	wantListed(t, first, keyT, keyU, keyV)
	wantNoSelection(t, first)
	for _, key := range [][2]string{keyT, keyU, keyV} {
		selected := open(listedRow(t, first, key).selectHref)
		wantOnlySelected(t, selected, key)
		for _, page := range []string{first, selected} {
			wantDetail(t, open(listedRow(t, page, key).detailHref), key, notes[key])
		}
	}

	// C5: an incomplete or foreign selection token selects no row, and a detail
	// request with part of the key opens none.
	for _, token := range []string{
		`{"sales.delivery_line.delivery_no":"D-100"}`,
		`{"sales.delivery_line.line_no":"1"}`,
		`1`,
		`Blue box`,
		`{"sales.delivery_line.delivery_no":"D-100","sales.delivery_line.line_no":"1","sales.delivery_line.item_name":"Blue box"}`,
	} {
		page := open("/?" + url.Values{"from": {"2031-03-15"}, "selected": {token}}.Encode())
		wantListed(t, page, keyT, keyU, keyV)
		wantNoSelection(t, page)
	}
	for _, path := range []string{"/detail?line_no=1", "/detail?delivery_no=D-100"} {
		page, status := getScreen(t, "http://"+addr+path)
		if status != http.StatusBadRequest || strings.Contains(page, "note-") {
			t.Fatalf("GET %s with part of the key answered %d: %s", path, status, page)
		}
	}

	// T is chosen; this page stays "open" across every change below.
	chosen := open(listedRow(t, first, keyT).selectHref)
	oldDetail := listedRow(t, chosen, keyT).detailHref

	// C1: U moves ahead of T. The page's own Search button keeps the selection.
	mutate(`update public.delivery_lines set due_on = '2031-03-25', row_version = 8 where delivery_no = 'D-200' and line_no = 1`)
	reordered := open(searchAgain(t, chosen))
	wantListed(t, reordered, keyU, keyT, keyV)
	wantOnlySelected(t, reordered, keyT)
	wantDetail(t, open(listedRow(t, reordered, keyT).detailHref), keyT, "note-T")
	wantDetail(t, open(oldDetail), keyT, "note-T")

	// C2: T itself changes. The Selected row shows the version of this read.
	mutate(`update public.delivery_lines set quantity = 6, row_version = 4 where delivery_no = 'D-100' and line_no = 1`)
	changed := open(searchAgain(t, reordered))
	wantOnlySelected(t, changed, keyT)
	if got := selectedValue(t, changed, "sales.delivery_line.row_version"); got != "4" {
		t.Fatalf("the Selected row shows version %q after the change, want 4:\n%s", got, changed)
	}
	current := open(listedRow(t, changed, keyT).detailHref)
	wantDetail(t, current, keyT, "note-T")
	if version, quantity := detailCell(t, current, "sales.delivery_line.row_version"), detailCell(t, current, "sales.delivery_line.quantity"); version != "4" || quantity != "6" {
		t.Fatalf("the detail shows version %q and quantity %q after the change, want 4 and 6:\n%s", version, quantity, current)
	}

	// C3: T leaves the search conditions. Nothing else becomes selected, and
	// the link the old page carried still opens T.
	mutate(`update public.delivery_lines set due_on = '2031-03-01', row_version = 5 where delivery_no = 'D-100' and line_no = 1`)
	left := open(searchAgain(t, changed))
	wantListed(t, left, keyU, keyV)
	wantNoSelection(t, left)
	const absent = `<p class="selected-missing">The selected key is not in this result.</p>`
	if !strings.Contains(left, absent) {
		t.Fatalf("the list does not say the chosen key is not in this result:\n%s", left)
	}
	outside := open(oldDetail)
	wantDetail(t, outside, keyT, "note-T")
	if detailCell(t, outside, "sales.delivery_line.row_version") != "5" {
		t.Fatalf("the detail of the row outside the conditions does not show version 5:\n%s", outside)
	}

	// C4: T is deleted. The list says the same thing as in C3, and the old
	// detail link answers no row rather than another one.
	mutate(`delete from public.delivery_lines where delivery_no = 'D-100' and line_no = 1`)
	deleted := open(searchAgain(t, left))
	wantListed(t, deleted, keyU, keyV)
	wantNoSelection(t, deleted)
	if !strings.Contains(deleted, absent) {
		t.Fatalf("the list does not say the deleted key is not in this result:\n%s", deleted)
	}
	gone := open(oldDetail)
	if !strings.Contains(gone, "No rows.") || strings.Contains(gone, "note-") {
		t.Fatalf("the detail of the deleted row does not answer no rows:\n%s", gone)
	}
}

// deliveryLineWorkspace copies the reference Workspace and adds, in new files
// only, a delivery-line Data with a composite primary key, two Rules and the
// read Queries. find_by_line_no reads by part of the key and is not used here.
func deliveryLineWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(repositoryRoot(t), "reference", "workspace"), root)
	const columns = `        column delivery_no -> sales.delivery_line.delivery_no
        column line_no -> sales.delivery_line.line_no
        column item_name -> sales.delivery_line.item_name
        column quantity -> sales.delivery_line.quantity
        column side_note -> sales.delivery_line.side_note
        column due_on -> sales.delivery_line.due_on
        column status -> sales.delivery_line.status
        column row_version -> sales.delivery_line.row_version
`
	const selectRows = `SELECT d.delivery_no, d.line_no, d.item_name, d.quantity, d.side_note, d.due_on, d.status, d.row_version
FROM public.delivery_lines AS d
`
	realization := func(query, file string, inputs ...string) string {
		text := "contract-query-sql-realization {\n    database sales_core\n    contract sales_core.delivery_line\n    query " +
			query + "\n    sql postgres file \"" + file + "\"\n"
		for _, input := range inputs {
			text += "    input " + input + " -> " + input + "\n"
		}
		return text + "    result {\n" + columns + "    }\n}\n"
	}
	files := map[string]string{
		"semantic/sales/delivery-line.tei": `namespace sales

data DeliveryLine {
    attribute deliveryNo type std.text
    attribute lineNo type std.integer
    attribute itemName type std.text
    attribute quantity type std.decimal
    attribute sideNote type std.text
    attribute dueOn type std.date
    attribute status type std.code
    attribute rowVersion type std.integer
}

validation sales.delivery_line.quantity_positive positive {
    attribute sales.delivery_line.quantity
}
`,
		"semantic/sales/delivery-line-rules.tei.md": "# Delivery line rules\n\n```tei\nnamespace sales\n\n" +
			"rule sales.delivery_line.item_name_required:\n" +
			"  sales.delivery_line.item_name is required if sales.delivery_line.quantity\n```\n",
		"databases/sales-core/persistence/delivery-line.tei": `persist sales_core.delivery_line {
    database sales_core
    semantic sales.delivery_line
    table public.delivery_lines

    column sales.delivery_line.delivery_no -> delivery_no storage varchar required
    column sales.delivery_line.line_no -> line_no storage int64 required
    column sales.delivery_line.item_name -> item_name storage varchar required
    column sales.delivery_line.quantity -> quantity storage decimal required
    column sales.delivery_line.side_note -> side_note storage varchar required
    column sales.delivery_line.due_on -> due_on storage date required
    column sales.delivery_line.status -> status storage varchar required
    column sales.delivery_line.row_version -> row_version storage int64 required

    primary-key sales.delivery_line.delivery_no
    primary-key sales.delivery_line.line_no
}
`,
		"databases/sales-core/contracts/delivery-line.tei": `contract sales_core.delivery_line v1.0 {
    read sales.delivery_line
    query find_due {
        input from type std.date
        result sales.delivery_line many
    }
    query find_line {
        input delivery_no type std.text
        input line_no type std.integer
        result sales.delivery_line many
    }
    query find_by_line_no {
        input line_no type std.integer
        result sales.delivery_line many
    }
}
`,
		"databases/sales-core/query-realizations/delivery-line-find-due.tei":        realization("find_due", "delivery-line-find-due.sql", "from"),
		"databases/sales-core/query-realizations/delivery-line-find-line.tei":       realization("find_line", "delivery-line-find-line.sql", "delivery_no", "line_no"),
		"databases/sales-core/query-realizations/delivery-line-find-by-line-no.tei": realization("find_by_line_no", "delivery-line-find-by-line-no.sql", "line_no"),
		"databases/sales-core/query-realizations/delivery-line-find-due.sql": selectRows + `WHERE d.due_on >= :from
  AND d.status = 'open'
ORDER BY d.due_on DESC, d.delivery_no ASC, d.line_no ASC
`,
		"databases/sales-core/query-realizations/delivery-line-find-line.sql": selectRows + `WHERE d.delivery_no = :delivery_no
  AND d.line_no = :line_no
`,
		"databases/sales-core/query-realizations/delivery-line-find-by-line-no.sql": selectRows + `WHERE d.line_no = :line_no
ORDER BY d.delivery_no ASC
`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

var (
	identityRowPattern   = regexp.MustCompile(`(?s)<tr( class="selected")?><td class="key">([^<]*)</td><td class="key">([^<]*)</td>(.*?)</tr>`)
	identitySelectLink   = regexp.MustCompile(`<a href="(/\?[^"]*)">`)
	identityDetailLink   = regexp.MustCompile(`<a href="(/detail\?[^"]*)">Detail</a>`)
	identityCell         = regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	identityHeader       = regexp.MustCompile(`<th[^>]*>([^<]*)</th>`)
	identityHiddenChoice = regexp.MustCompile(`<input type="hidden" name="selected" value="([^"]*)">`)
	identitySearchInput  = regexp.MustCompile(`<label>[^<]* <input name="([^"]*)" value="([^"]*)"`)
)

type identityListRow struct {
	key        [2]string
	selected   bool
	selectHref string
	detailHref string
}

// identityRows reads the table rows of a list or detail page, with the key
// cells and links as a browser would see them.
func identityRows(page string) []identityListRow {
	var rows []identityListRow
	for _, match := range identityRowPattern.FindAllStringSubmatch(page, -1) {
		row := identityListRow{
			key:      [2]string{html.UnescapeString(match[2]), html.UnescapeString(match[3])},
			selected: match[1] != "",
		}
		if link := identitySelectLink.FindStringSubmatch(match[4]); link != nil {
			row.selectHref = html.UnescapeString(link[1])
		}
		if link := identityDetailLink.FindStringSubmatch(match[4]); link != nil {
			row.detailHref = html.UnescapeString(link[1])
		}
		rows = append(rows, row)
	}
	return rows
}

func listedRow(t *testing.T, page string, key [2]string) identityListRow {
	t.Helper()
	for _, row := range identityRows(page) {
		if row.key == key && row.selectHref != "" && row.detailHref != "" {
			return row
		}
	}
	t.Fatalf("the list carries no row %v with a selection and a detail link:\n%s", key, page)
	return identityListRow{}
}

func wantListed(t *testing.T, page string, keys ...[2]string) {
	t.Helper()
	rows := identityRows(page)
	if len(rows) != len(keys) {
		t.Fatalf("the list shows %d rows, want %v:\n%s", len(rows), keys, page)
	}
	for i := range keys {
		if rows[i].key != keys[i] {
			t.Fatalf("row %d of the list is %v, want %v:\n%s", i+1, rows[i].key, keys[i], page)
		}
	}
}

func wantNoSelection(t *testing.T, page string) {
	t.Helper()
	if strings.Contains(page, `class="selected"`) || strings.Contains(page, `class="selected-row"`) {
		t.Fatalf("the page selected a row, want none:\n%s", page)
	}
}

func wantOnlySelected(t *testing.T, page string, key [2]string) {
	t.Helper()
	var selected [][2]string
	for _, row := range identityRows(page) {
		if row.selected {
			selected = append(selected, row.key)
		}
	}
	if len(selected) != 1 || selected[0] != key {
		t.Fatalf("selected rows are %v, want only %v:\n%s", selected, key, page)
	}
	if got := selectedValue(t, page, "sales.delivery_line.delivery_no"); got != key[0] {
		t.Fatalf("the Selected row names %q, want %q:\n%s", got, key[0], page)
	}
}

func selectedValue(t *testing.T, page, attribute string) string {
	t.Helper()
	match := regexp.MustCompile("<dt>" + regexp.QuoteMeta(attribute) + "</dt><dd>([^<]*)</dd>").FindStringSubmatch(page)
	if match == nil {
		t.Fatalf("the Selected row does not carry %s:\n%s", attribute, page)
	}
	return html.UnescapeString(match[1])
}

// searchAgain is what the page's Search button sends: the form's own inputs,
// including the hidden selection.
func searchAgain(t *testing.T, page string) string {
	t.Helper()
	form := url.Values{}
	for _, input := range identitySearchInput.FindAllStringSubmatch(page, -1) {
		form.Set(input[1], html.UnescapeString(input[2]))
	}
	choice := identityHiddenChoice.FindStringSubmatch(page)
	if len(form) == 0 || choice == nil {
		t.Fatalf("the search form does not carry its inputs and the selection:\n%s", page)
	}
	form.Set("selected", html.UnescapeString(choice[1]))
	return "/?" + form.Encode()
}

// wantDetail holds the detail page to exactly one row: the given key and note,
// and no other row's note anywhere on the page.
func wantDetail(t *testing.T, page string, key [2]string, note string) {
	t.Helper()
	rows := identityRows(page)
	if len(rows) != 1 || rows[0].key != key {
		t.Fatalf("the detail shows %v, want only %v:\n%s", rows, key, page)
	}
	if strings.Count(page, "note-") != 1 {
		t.Fatalf("the detail carries another row's note:\n%s", page)
	}
	if got := detailCell(t, page, "sales.delivery_line.side_note"); got != note {
		t.Fatalf("the detail of %v shows note %q, want %q:\n%s", key, got, note, page)
	}
}

// detailCell reads one column of the detail page's only row, found by the
// column's header.
func detailCell(t *testing.T, page, column string) string {
	t.Helper()
	cells := identityCell.FindAllStringSubmatch(identityRowPattern.FindString(page), -1)
	head := page[strings.Index(page, "<thead>"):strings.Index(page, "</thead>")]
	headers := identityHeader.FindAllStringSubmatch(head, -1)
	if len(headers) != len(cells) {
		t.Fatalf("the detail row does not have one cell for each column:\n%s", page)
	}
	for i, header := range headers {
		if header[1] == column {
			return html.UnescapeString(cells[i][1])
		}
	}
	t.Fatalf("the detail has no %s column:\n%s", column, page)
	return ""
}
