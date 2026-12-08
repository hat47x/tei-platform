package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// browseReadDOMObservation is what tools/reference-browse-read-dom reports
// after opening one rendered list page in a real browser. The Go test never
// reads the HTML itself: what is checked is the DOM a person would see.
type browseReadDOMObservation struct {
	InnerWidth         int      `json:"innerWidth"`
	ScrollWidth        int      `json:"scrollWidth"`
	HasWrapper         bool     `json:"hasWrapper"`
	WrapperClientWidth *int     `json:"wrapperClientWidth"`
	WrapperScrollWidth *int     `json:"wrapperScrollWidth"`
	OverflowX          string   `json:"overflowX"`
	NarrowRuleApplied  bool     `json:"narrowRuleApplied"`
	MetaViewport       string   `json:"metaViewport"`
	CoverageText       string   `json:"coverageText"`
	NotAskedText       []string `json:"notAskedText"`
	OmittedText        *string  `json:"omittedText"`
	PageErrors         []string `json:"pageErrors"`
	Headers            []string `json:"headers"`
	Rows               []struct {
		Key     string   `json:"key"`
		Values  []string `json:"values"`
		Answers []string `json:"answers"`
	} `json:"rows"`
}

// browserBinary returns the browser the check should drive. Naming it is the
// caller's job: a test that silently falls back would make "no observation" look
// like "observed and fine".
//
// The value may be a bare name from PATH (CI sets google-chrome) or an absolute
// path; playwright launches a file, not a PATH lookup, so a bare name is
// resolved here before it reaches the adapter.
func browserBinary(t *testing.T) string {
	t.Helper()
	if named := os.Getenv("TEI_VIEW_BROWSER_BINARY"); named != "" {
		if filepath.IsAbs(named) {
			return named
		}
		if resolved, err := exec.LookPath(named); err == nil {
			return resolved
		}
		return named // let the adapter fail with the name the caller chose
	}
	for _, candidate := range []string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`/usr/bin/google-chrome`,
		`/usr/bin/chromium`,
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// observeBrowsePageInBrowser opens one page file in a real browser through the
// adapter and returns what the browser saw.
func observeBrowsePageInBrowser(t *testing.T, pagePath string, width, height int) browseReadDOMObservation {
	t.Helper()
	browser := browserBinary(t)
	if browser == "" {
		t.Skip("no browser binary; the list page was not observed in a real browser")
	}
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; the browser adapter was not run")
	}
	adapter := filepath.Join("..", "..", "tools", "reference-browse-read-dom", "browse_read_dom.mjs")
	absolutePage, err := filepath.Abs(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	pageURL := "file:///" + strings.ReplaceAll(filepath.ToSlash(absolutePage), " ", "%20")
	command := exec.Command("node", adapter, browser, pageURL, playwrightRoot,
		strconv.Itoa(width), strconv.Itoa(height))
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		// Both streams matter: the adapter writes its reason to stderr, and
		// without it a CI failure said only "exit status 1".
		t.Fatalf("the browser adapter failed: %v\nstdout:\n%s\nstderr:\n%s",
			err, stdout.String(), stderr.String())
	}
	raw := []byte(stdout.String())
	var observation browseReadDOMObservation
	if err := json.Unmarshal(raw, &observation); err != nil {
		t.Fatalf("the browser adapter did not answer with JSON: %v\n%s", err, raw)
	}
	return observation
}

// TestBrowseListPageShowsTheRealRowsInARealBrowser is the one run that connects
// the three facts this repository checked separately before:
//
//	the rows come from a real PostgreSQL,
//	the product CLI renders them to HTML, and
//	a real browser shows those rows and rule answers on screen.
//
// The expected keys, statuses and totals are read off the Seed in
// testdata/destination-order-change/ and the Query's own `ORDER BY ordered_at
// DESC`, never off the rendered page.
func TestBrowseListPageShowsTheRealRowsInARealBrowser(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the list page was not observed from real PostgreSQL")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspace := filepath.Join("..", "..", "reference", "workspace")
	fixtures := filepath.Join("..", "..", "testdata", "destination-order-change")
	binary := buildCLIForLifecycle(t)

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql")
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}

	// The page the CLI rendered from that database, written once and read by
	// the browser exactly as a user would open it.
	rendered := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.recent_orders",
		"-environment", "development",
		"-input", "from=2026-01-01T00:00:00Z",
		"-format", "html")
	if rendered.code != 0 {
		t.Fatalf("the CLI did not render the list page: code=%d stdout=%s stderr=%s",
			rendered.code, rendered.stdout, rendered.stderr)
	}
	if strings.Contains(rendered.stdout, dsn) {
		t.Fatal("the database connection string appeared in the rendered page")
	}
	pagePath := filepath.Join(t.TempDir(), "browse.html")
	if err := os.WriteFile(pagePath, []byte(rendered.stdout), 0o600); err != nil {
		t.Fatal(err)
	}

	// The Seed fixes three orders and the Query orders them newest first.
	// The page names each row by its business key. The JSON form writes the key
	// as an array so a composite key stays unambiguous; the page shows the value a
	// reader matches against the order number, which is what the Seed fixes.
	wantOrder := []string{"1001", "1002", "1003"}

	t.Run("desktop", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		// A read of order rows answers no order-line rule, so the table has the
		// key column followed by the columns the Query selected and no answer
		// columns. The Query selects five order attributes; the key column is
		// not one of them.
		wantHeaders := []string{
			"key",
			"sales.order.order_id",
			"sales.order.customer_id",
			"sales.order.ordered_at",
			"sales.order.status",
			"sales.order.total",
		}
		if !reflect.DeepEqual(seen.Headers, wantHeaders) {
			t.Fatalf("the page headers are %v, expected the key plus the Query's five columns", seen.Headers)
		}
		if len(seen.Rows) != len(wantOrder) {
			t.Fatalf("the page shows %d rows, the Seed has %d", len(seen.Rows), len(wantOrder))
		}
		for index, want := range wantOrder {
			if seen.Rows[index].Key != want {
				t.Fatalf("row %d shows key %q, expected independently %q (ORDER BY ordered_at DESC)",
					index, seen.Rows[index].Key, want)
			}
			if len(seen.Rows[index].Answers) != 0 {
				t.Fatalf("row %s shows %d answers, but this read answers no rule",
					seen.Rows[index].Key, len(seen.Rows[index].Answers))
			}
			// The columns the Query selected are on the page with their values:
			// a visitor came for the order's own data, not only for its key.
			if len(seen.Rows[index].Values) != len(wantHeaders)-1 {
				t.Fatalf("row %s shows %d values for %d columns",
					seen.Rows[index].Key, len(seen.Rows[index].Values), len(wantHeaders)-1)
			}
			// The business key a reader matches is in the row, not only in a title.
			if seen.Rows[index].Key == "" {
				t.Fatalf("row %d has no key on the page", index)
			}
		}
		// A browse read never claims the relation's every row; the page must
		// say so where the reader looks, not only in the JSON.
		if !strings.Contains(seen.CoverageText, "partial") {
			t.Fatalf("the page does not state partial coverage: %q", seen.CoverageText)
		}
		// A read of order rows answers no order-line rule. The page must name
		// the rules it did not ask: an empty answer column with no such list
		// would read as "these rules were answered".
		notAsked := strings.Join(seen.NotAskedText, "\n")
		for _, rule := range []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		} {
			if !strings.Contains(notAsked, rule) {
				t.Fatalf("the page does not name the rule it did not ask (%s): %v", rule, seen.NotAskedText)
			}
		}
	})

	t.Run("telephone width", func(t *testing.T) {
		seen := observeBrowsePageInBrowser(t, pagePath, 375, 812)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if seen.InnerWidth != 375 {
			t.Fatalf("the browser viewport is %dpx, expected 375px", seen.InnerWidth)
		}
		// The page must not grow wider than the device. The answer table is
		// wider than 375px by design; it scrolls inside its own wrapper, so the
		// document width is the device width.
		if seen.ScrollWidth > seen.InnerWidth {
			t.Fatalf("the document is %dpx wide in a %dpx viewport", seen.ScrollWidth, seen.InnerWidth)
		}
		if !seen.HasWrapper || seen.OverflowX != "auto" {
			t.Fatalf("the answer table has no horizontal scroll wrapper (hasWrapper=%v overflowX=%q)",
				seen.HasWrapper, seen.OverflowX)
		}
		if !seen.NarrowRuleApplied {
			t.Fatal("the narrow-width layout rule did not apply at 375px")
		}
		if seen.MetaViewport == "" || !strings.Contains(seen.MetaViewport, "width=device-width") {
			t.Fatalf("the page does not declare a device-width viewport: %q", seen.MetaViewport)
		}
		// The same rows the desktop view showed are on the narrow page: a
		// layout that hid them would be unreadable in a different way.
		if len(seen.Rows) != len(wantOrder) {
			t.Fatalf("the narrow page shows %d rows, the Seed has %d", len(seen.Rows), len(wantOrder))
		}
		for index, want := range wantOrder {
			if seen.Rows[index].Key != want {
				t.Fatalf("narrow page row %d shows key %q, expected independently %q",
					index, seen.Rows[index].Key, want)
			}
		}
		// Three rows fit the default cap with room to spare, so the page must
		// not warn about an omission here.
		if seen.OmittedText != nil {
			t.Fatalf("the page warns about an omission that did not happen: %q", *seen.OmittedText)
		}
	})

	t.Run("a list beyond the cap shows the notice in the browser", func(t *testing.T) {
		// 300 more orders make 303, which is beyond the documented default cap
		// of 200. The numbers in the notice are arithmetic on the Seed, not a
		// copy of the page.
		for i := 0; i < 300; i++ {
			if _, err := db.Exec(`insert into public.orders (order_id, customer_id, ordered_at, status, total_amount)
				values ($1, 11, $2, 'draft', 100.00)`,
				9000+i, "2026-01-02T00:00:00Z"); err != nil {
				t.Fatalf("cannot add a row beyond the cap: %v", err)
			}
		}
		t.Cleanup(func() {
			if _, err := db.Exec("delete from public.orders where order_id >= 9000"); err != nil {
				t.Errorf("cannot remove the extra rows: %v", err)
			}
		})

		rendered := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "order_entry",
			"-pattern", "order_entry.recent_orders",
			"-environment", "development",
			"-input", "from=2026-01-01T00:00:00Z",
			"-format", "html")
		if rendered.code != 0 {
			t.Fatalf("the CLI did not render the capped list: code=%d stderr=%s", rendered.code, rendered.stderr)
		}
		cappedPath := filepath.Join(t.TempDir(), "capped.html")
		if err := os.WriteFile(cappedPath, []byte(rendered.stdout), 0o600); err != nil {
			t.Fatal(err)
		}

		seen := observeBrowsePageInBrowser(t, cappedPath, 1280, 800)
		if len(seen.PageErrors) != 0 {
			t.Fatalf("the page raised script errors: %v", seen.PageErrors)
		}
		if seen.OmittedText == nil {
			t.Fatal("the page printed only part of the list without saying so")
		}
		for _, want := range []string{
			// 303 read, 200 printed => 103 not printed.
			"103 of 303 rows are not printed",
			"keeps 200 rows",
			"limit 200",
		} {
			if !strings.Contains(*seen.OmittedText, want) {
				t.Fatalf("the omission notice does not say %q: %q", want, *seen.OmittedText)
			}
		}
		if len(seen.Rows) != 200 {
			t.Fatalf("the page shows %d rows, the cap keeps 200", len(seen.Rows))
		}
	})
}
