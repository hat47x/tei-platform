package targetgen_test

import (
	"bytes"
	"context"
	"database/sql"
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

const (
	defaultFromBusinessDate = "2032-03-14"
	defaultFromBoundaryDay  = "2031-03-15"
	defaultFromBeforeDay    = "2031-03-14"
	defaultFromAfterDay     = "2031-03-16"
)

// defaultFromSettingsWorkspace returns the #9283 synthetic list Workspace with
// two environment settings and one explicit initial reference. The rows
// are inserted by the test, independently of the Workspace declaration.
func defaultFromSettingsWorkspace(t *testing.T) string {
	t.Helper()
	root := provisionalOrderListWorkspace(t)

	settingsDir := filepath.Join(root, "semantic", "app")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := "# Settings\n\n" +
		"<!-- tei: settings sales.order_list owner=environment refresh=restart -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| businessDate | std.date | yes | |\n" +
		"| fromOffsetDays | std.integer | yes | |\n"
	if err := os.WriteFile(filepath.Join(settingsDir, "sales-order-list-settings.tei.md"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	// The initial value is declared and owned by an application browse Filter.
	// Its Query is the application-layer entry (the same input name and type as
	// the Contract Query reader); targetgen receives an explicit screen binding
	// to this pattern and does not put the initial on the SQL realization.
	applicationDir := filepath.Join(root, "applications", "order-entry")
	queryDir := filepath.Join(applicationDir, "queries")
	patternDir := filepath.Join(applicationDir, "patterns")
	if err := os.WriteFile(filepath.Join(queryDir, "find_open.tei"), []byte(`query order_entry.find_open {
    input from std.date
    datasource sales
    sql postgres file "find_open.sql"
    result {
        column order_id -> sales.order.order_id
        column customer_id -> sales.order.customer_id
        column ordered_at -> sales.order.ordered_at
        column status -> sales.order.status
        column total_amount -> sales.order.total
        column row_version -> sales.order.version
        column ordered_on -> sales.order.ordered_on
    }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(queryDir, "find_open.sql"), []byte(`SELECT
    o.order_id,
    o.customer_id,
    o.ordered_at,
    o.status,
    o.total_amount,
    o.row_version,
    o.ordered_on
FROM public.orders AS o
WHERE o.ordered_on >= :from
  AND o.status = 'open'
ORDER BY o.ordered_on DESC, o.order_id ASC
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(patternDir, "find-open.tei"), []byte(`pattern order_entry.find_open browse {
    data sales.order
    query order_entry.find_open
    filter sales.order.ordered_on { ge } parameter from initial date businessDate minus fromOffsetDays
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// replaceOnce rewrites the single occurrence of old in one Workspace file.
func replaceOnce(t *testing.T, path, old, replacement string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(content), old) != 1 {
		t.Fatalf("%s does not hold %q exactly once:\n%s", path, old, content)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(content), old, replacement, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The screen offers a date for a Filter initial, so generation refuses a
// Contract Query input that is not declared std.date. No database is needed:
// the refusal is decided from the declarations.
func TestGenerateRefusesAFilterInitialOnANonDateInput(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mutate   func(t *testing.T, root string)
		input    string
		declared string
	}{
		{"integer Contract input", func(t *testing.T, root string) {
			replaceOnce(t, filepath.Join(root, "databases", "sales-core", "contracts", "order.tei"),
				"input from type std.date", "input from type std.integer")
		}, "from", "std.integer"},
		{"text throughout on an external_id eq filter", func(t *testing.T, root string) {
			database := filepath.Join(root, "databases", "sales-core")
			application := filepath.Join(root, "applications", "order-entry")
			replaceOnce(t, filepath.Join(database, "contracts", "order.tei"),
				"input from type std.date", "input external type std.text")
			replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.tei"),
				"input from -> from", "input external -> external")
			replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.sql"),
				"o.ordered_on >= :from", "o.external_id = :external")
			replaceOnce(t, filepath.Join(application, "queries", "find_open.tei"),
				"input from std.date", "input external std.text")
			replaceOnce(t, filepath.Join(application, "queries", "find_open.sql"),
				"o.ordered_on >= :from", "o.external_id = :external")
			replaceOnce(t, filepath.Join(application, "patterns", "find-open.tei"),
				"filter sales.order.ordered_on { ge } parameter from",
				"filter sales.order.external_id { eq } parameter external")
		}, "external", "std.text"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := defaultFromSettingsWorkspace(t)
			tc.mutate(t, root)
			_, err := targetgen.Generate(targetgen.Options{
				Root:                 root,
				ReaderID:             "sales_core/sales_core.order/find_open/sql/postgres",
				InitialFilterPattern: "order_entry.find_open",
			})
			if err == nil {
				t.Fatalf("a date initial on a %s input was generated", tc.declared)
			}
			for _, want := range []string{
				"order_entry.find_open",
				"sales_core/sales_core.order/find_open/sql/postgres",
				"input " + tc.input + ", declared " + tc.declared,
			} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("the refusal does not name %q: %v", want, err)
				}
			}
		})
	}
}

// An alias of std.date is still a date: the same type used consistently by the
// Attribute, the Contract Query and the application Query keeps its initial.
func TestGenerateAcceptsAFilterInitialOnAnAliasOfDate(t *testing.T) {
	root := defaultFromSettingsWorkspace(t)
	semantic := filepath.Join(root, "semantic", "sales", "order.tei")
	replaceOnce(t, semantic, "type OrderStatus from std.code\n",
		"type OrderStatus from std.code\ntype OrderDay from std.date\n")
	replaceOnce(t, semantic, "attribute orderedOn type std.date", "attribute orderedOn type sales.order_day")
	replaceOnce(t, filepath.Join(root, "databases", "sales-core", "contracts", "order.tei"),
		"input from type std.date", "input from type sales.order_day")
	// The reference header-detail binding passes the same Attribute.
	replaceOnce(t, filepath.Join(root, "databases", "sales-core", "contracts", "order-line.tei"),
		"input ordered_on type std.date", "input ordered_on type sales.order_day")
	replaceOnce(t, filepath.Join(root, "applications", "order-entry", "queries", "find_open.tei"),
		"input from std.date", "input from sales.order_day")
	app, err := targetgen.Generate(targetgen.Options{
		Root:                 root,
		ReaderID:             "sales_core/sales_core.order/find_open/sql/postgres",
		InitialFilterPattern: "order_entry.find_open",
	})
	if err != nil {
		t.Fatalf("an initial on an alias of std.date was refused: %v", err)
	}
	if !strings.Contains(generatedFile(t, app, "reader.go"), `DateSetting: "businessDate"`) {
		t.Fatal("the alias input lost its initial value")
	}
}

// envWithout returns a copy of environ with the named variables removed, so a
// missing-setting case is not accidentally satisfied by the developer's shell.
func envWithout(environ []string, names ...string) []string {
	out := make([]string, 0, len(environ))
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		drop := false
		for _, excluded := range names {
			if strings.EqualFold(name, excluded) {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, entry)
		}
	}
	return out
}

func defaultFromBinary(t *testing.T, app targetgen.Application) string {
	t.Helper()
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/default-from-settings-screen",
	})
	if err != nil {
		t.Fatalf("build the default-from screen: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}

func generatedFile(t *testing.T, app targetgen.Application, path string) string {
	t.Helper()
	for _, file := range app.Files {
		if file.Path == path {
			return string(file.Content)
		}
	}
	t.Fatalf("the generation has no %s; it wrote %v", path, filePaths(app))
	return ""
}

func seedDefaultFromOrders(t *testing.T) *sql.DB {
	t.Helper()
	db := realReaderDatabase(t)
	if _, err := db.Exec(`drop table if exists public.order_lines`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`drop table if exists public.orders`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.order_lines`)
		_, _ = db.Exec(`drop table if exists public.orders`)
	})
	if _, err := db.Exec(`create table public.orders (
		order_id varchar not null primary key,
		customer_id bigint not null,
		ordered_at timestamptz not null,
		status varchar not null,
		total_amount numeric not null,
		ordered_on date,
		row_version bigint not null
	)`); err != nil {
		t.Fatalf("create the order table: %v", err)
	}
	if _, err := db.Exec(`insert into public.orders
		(order_id, customer_id, ordered_at, status, total_amount, ordered_on, row_version) values
		('R-701', 11, '2031-03-15T09:00:00Z', 'open', 12500.00, '2031-03-15', 17),
		('R-702', 12, '2031-03-14T23:59:59Z', 'open', 8300.00, '2031-03-14', 5),
		('R-703', 13, '2031-04-20T00:00:00Z', 'closed', 6200.00, '2031-04-20', 9)`); err != nil {
		t.Fatalf("seed the order rows: %v", err)
	}
	return db
}

// TestTheListScreenShowsItsSettingsDerivedDefaultAndKeepsExplicitFrom is the
// implementation counterpart of the #6070 acceptance observation. Its expected
// dates are decided by hand: 2032-03-14 minus 365 days is 2031-03-15.
//
// The screen's initial GET is still unsearched. Only an explicit search reaches
// the Query, and its from is passed unchanged, including at the >= boundary.
// The two environment settings are deployment inputs, not arguments to SQL.
func TestTheListScreenShowsItsSettingsDerivedDefaultAndKeepsExplicitFrom(t *testing.T) {
	db := seedDefaultFromOrders(t)

	root := defaultFromSettingsWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{
		Root:                 root,
		ReaderID:             "sales_core/sales_core.order/find_open/sql/postgres",
		InitialFilterPattern: "order_entry.find_open",
	})
	if err != nil {
		t.Fatalf("generate the default-from screen: %v", err)
	}
	// The generated file carries the setting reference and the environment
	// spelling, but no deployment value: 2031-03-15 must not be baked in.
	reader := generatedFile(t, app, "reader.go")
	for _, want := range []string{"readerInputInitials", `DateSetting: "businessDate"`, `DateEnv: "BUSINESSDATE"`, `SubtractDaysSetting: "fromOffsetDays"`, `SubtractDaysEnv: "FROMOFFSETDAYS"`} {
		if !strings.Contains(reader, want) {
			t.Fatalf("reader.go lacks %q:\n%s", want, reader)
		}
	}
	if strings.Contains(reader, defaultFromBoundaryDay) {
		t.Fatal("the generated reader contains the deployment's computed date instead of reading the settings")
	}

	binary := defaultFromBinary(t, app)

	// Without both required deployment settings the generated server refuses
	// before listening. This is a startup condition, not an empty search.
	{
		addr := freeAddress(t)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, binary, "-serve")
		cmd.Env = append(envWithout(os.Environ(), "BUSINESSDATE", "FROMOFFSETDAYS"),
			"TEI_TARGET_ADDR="+addr,
			"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("the server started without its required settings:\n%s", out)
		}
		if ctx.Err() != nil {
			cancel()
			t.Fatalf("the server did not refuse before listening:\n%s", out)
		}
		cancel()
		if !strings.Contains(string(out), "businessDate") || !strings.Contains(string(out), "BUSINESSDATE") {
			t.Fatalf("the startup refusal did not name the missing settings:\n%s", out)
		}
	}
	{
		addr := freeAddress(t)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, binary, "-serve")
		cmd.Env = append(envWithout(os.Environ(), "BUSINESSDATE", "FROMOFFSETDAYS"),
			"BUSINESSDATE=2032-02-30",
			"FROMOFFSETDAYS=365",
			"TEI_TARGET_ADDR="+addr,
			"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
		out, err := cmd.CombinedOutput()
		if err == nil || ctx.Err() != nil {
			cancel()
			t.Fatalf("an invalid date setting was not refused at startup:\n%s", out)
		}
		cancel()
		if !strings.Contains(string(out), "std.date") || strings.Contains(string(out), "2032-02-30") {
			t.Fatalf("the startup refusal did not name the declared type without quoting the value:\n%s", out)
		}
	}

	addr := freeAddress(t)
	command := exec.Command(binary, "-serve")
	command.Env = append(os.Environ(),
		"BUSINESSDATE="+defaultFromBusinessDate,
		"FROMOFFSETDAYS=365",
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start the default-from screen: %v", err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the default-from screen did not answer: %v\n%s", err, stderr.String())
	}

	// Stage 1: the initial page is unsearched and displays the derived initial
	// value only in the required from input. No rows were fetched.
	initial, status := getScreen(t, "http://"+addr+"/")
	if status != http.StatusOK || !strings.Contains(initial, "Not searched yet") ||
		strings.Contains(initial, "No rows.") {
		t.Fatalf("the initial GET / must be unsearched, got %d: %s", status, initial)
	}
	if !strings.Contains(initial, `<input name="from" value="`+defaultFromBoundaryDay+`" required>`) {
		t.Fatalf("the initial from input did not show %s:\n%s", defaultFromBoundaryDay, initial)
	}
	for _, mustBeAbsent := range []string{`<td class="key">R-701</td>`, `<td class="key">R-702</td>`, `<td class="key">R-703</td>`} {
		if strings.Contains(initial, mustBeAbsent) {
			t.Fatalf("the unsearched initial GET showed a row: %s", mustBeAbsent)
		}
	}

	// Stage 2: submitting the shown value searches explicitly. The SQL's >=
	// includes the boundary day and excludes the day before and the closed row.
	atBoundary, status := getScreen(t, "http://"+addr+"/?from="+defaultFromBoundaryDay)
	if status != http.StatusOK || !strings.Contains(atBoundary, `<td class="key">R-701</td>`) {
		t.Fatalf("from=%s must include boundary R-701, got %d: %s", defaultFromBoundaryDay, status, atBoundary)
	}
	for _, excluded := range []string{`<td class="key">R-702</td>`, `<td class="key">R-703</td>`} {
		if strings.Contains(atBoundary, excluded) {
			t.Fatalf("from=%s must exclude %q:\n%s", defaultFromBoundaryDay, excluded, atBoundary)
		}
	}

	// Stage 3: an explicit earlier from takes priority over the setting-derived
	// initial value and is kept in the form. R-702 is returned; R-703 is not.
	before, status := getScreen(t, "http://"+addr+"/?from="+defaultFromBeforeDay)
	if status != http.StatusOK {
		t.Fatalf("from=%s answered %d: %s", defaultFromBeforeDay, status, before)
	}
	for _, included := range []string{`<td class="key">R-701</td>`, `<td class="key">R-702</td>`} {
		if !strings.Contains(before, included) {
			t.Fatalf("explicit from=%s must include %q:\n%s", defaultFromBeforeDay, included, before)
		}
	}
	if strings.Contains(before, `<td class="key">R-703</td>`) {
		t.Fatalf("explicit from=%s included closed R-703:\n%s", defaultFromBeforeDay, before)
	}
	if !strings.Contains(before, `name="from" value="`+defaultFromBeforeDay+`"`) {
		t.Fatalf("the explicit from was replaced in the form:\n%s", before)
	}

	// Stage 4: a later explicit boundary is a successful zero result.
	after, status := getScreen(t, "http://"+addr+"/?from="+defaultFromAfterDay)
	if status != http.StatusOK || !strings.Contains(after, "No rows.") {
		t.Fatalf("from=%s must be a successful zero result, got %d: %s", defaultFromAfterDay, status, after)
	}

	// Stage 5: the reads did not change the seeded rows or the boundary version.
	var orderRows, boundaryVersion int
	if err := db.QueryRow(`select count(*) from public.orders`).Scan(&orderRows); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`select row_version from public.orders where order_id = 'R-701'`).Scan(&boundaryVersion); err != nil {
		t.Fatal(err)
	}
	if orderRows != 3 || boundaryVersion != 17 {
		t.Fatalf("the reads changed the seed: rows=%d R-701 version=%d", orderRows, boundaryVersion)
	}

	// Stage 6: the setting values are read when the server starts, not baked
	// at generation. Restarting the same binary with a different offset changes
	// only the next process's displayed initial value.
	if err := command.Process.Kill(); err != nil {
		t.Fatalf("stop the first server: %v", err)
	}
	// Reap the first process before starting its replacement. A force-killed
	// process may report a non-success exit; only its released listener matters.
	_, _ = command.Process.Wait()
	restartAddr := freeAddress(t)
	restarted := exec.Command(binary, "-serve")
	restarted.Env = append(os.Environ(),
		"BUSINESSDATE="+defaultFromBusinessDate,
		"FROMOFFSETDAYS=1",
		"TEI_TARGET_ADDR="+restartAddr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var restartedStderr bytes.Buffer
	restarted.Stderr = &restartedStderr
	if err := restarted.Start(); err != nil {
		t.Fatalf("restart the default-from screen: %v", err)
	}
	t.Cleanup(func() {
		_ = restarted.Process.Kill()
		_, _ = restarted.Process.Wait()
	})
	if err := waitForServer(restartAddr, 20*time.Second); err != nil {
		t.Fatalf("the restarted default-from screen did not answer: %v\n%s", err, restartedStderr.String())
	}
	restartedInitial, status := getScreen(t, "http://"+restartAddr+"/")
	if status != http.StatusOK || !strings.Contains(restartedInitial, `<input name="from" value="2032-03-13" required>`) {
		t.Fatalf("the restarted server did not read its new setting: %d\n%s", status, restartedInitial)
	}

	t.Run("a range binds each input to its own placeholder", defaultFromRange)
	t.Run("a blank optional bound is no condition", defaultFromOptionalBound)
	t.Run("a search without the optional from does not show its initial", defaultFromOmittedInitial)
}

// defaultFromOmittedInitial declares `from`, which has an initial date, optional
// and leaves it out of a search. The rows are read with no lower bound, so the
// form must not show the initial date as if it had limited them.
func defaultFromOmittedInitial(t *testing.T) {
	root := defaultFromSettingsWorkspace(t)
	database := filepath.Join(root, "databases", "sales-core")
	replaceOnce(t, filepath.Join(database, "contracts", "order.tei"),
		"input from type std.date", "input from type std.date optional\n        input to type std.date")
	replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.tei"),
		"input from -> from", "input from -> from\n    input to -> to")
	replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.sql"),
		"o.ordered_on >= :from", "o.ordered_on < :to AND (:from::date IS NULL OR o.ordered_on >= :from::date)")
	app, err := targetgen.Generate(targetgen.Options{
		Root:                 root,
		ReaderID:             "sales_core/sales_core.order/find_open/sql/postgres",
		InitialFilterPattern: "order_entry.find_open",
	})
	if err != nil {
		t.Fatalf("generate the omitted initial screen: %v", err)
	}
	addr := freeAddress(t)
	command := exec.Command(defaultFromBinary(t, app), "-serve")
	command.Env = append(os.Environ(), "BUSINESSDATE="+defaultFromBusinessDate, "FROMOFFSETDAYS=365",
		"TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err := command.Start(); err != nil {
		t.Fatalf("start the omitted initial screen: %v", err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the omitted initial screen did not answer: %v", err)
	}
	shown := `<input name="from" value="` + defaultFromBoundaryDay + `"`
	if form, status := getScreen(t, "http://"+addr+"/"); status != http.StatusOK || !strings.Contains(form, shown) {
		t.Fatalf("the unsearched page must show the initial from, got %d: %s", status, form)
	}
	page, status := getScreen(t, "http://"+addr+"/?to="+defaultFromBoundaryDay)
	if status != http.StatusOK || !strings.Contains(page, `<td class="key">R-702</td>`) || strings.Contains(page, shown) {
		t.Fatalf("a search without from must return R-702 and show no from, got %d: %s", status, page)
	}
}

// defaultFromOptionalBound declares the upper bound optional in the Contract
// Query. The typed cast is PostgreSQL's requirement and lives in its SQL only.
func defaultFromOptionalBound(t *testing.T) {
	root := defaultFromSettingsWorkspace(t)
	database := filepath.Join(root, "databases", "sales-core")
	replaceOnce(t, filepath.Join(database, "contracts", "order.tei"),
		"input from type std.date", "input from type std.date\n        input to type std.date optional")
	replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.tei"),
		"input from -> from", "input from -> from\n    input to -> to")
	replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.sql"),
		"o.ordered_on >= :from", "o.ordered_on >= :from AND (:to::date IS NULL OR o.ordered_on < :to::date)")
	app, err := targetgen.Generate(targetgen.Options{Root: root, ReaderID: "sales_core/sales_core.order/find_open/sql/postgres"})
	if err != nil {
		t.Fatalf("generate the optional bound screen: %v", err)
	}
	addr := freeAddress(t)
	command := exec.Command(defaultFromBinary(t, app), "-serve")
	command.Env = append(os.Environ(), "BUSINESSDATE="+defaultFromBusinessDate, "FROMOFFSETDAYS=365",
		"TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start the optional bound screen: %v", err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the optional bound screen did not answer: %v\n%s", err, stderr.String())
	}
	from := "/?from=" + defaultFromBeforeDay
	for _, tc := range []struct {
		path      string
		upperRows bool
	}{
		{from, true},
		{from + "&to=", true},
		{from + "&to=" + defaultFromBoundaryDay, false},
	} {
		page, status := getScreen(t, "http://"+addr+tc.path)
		if status != http.StatusOK || !strings.Contains(page, `<td class="key">R-702</td>`) ||
			strings.Contains(page, `<td class="key">R-701</td>`) != tc.upperRows {
			t.Fatalf("%s: R-701 expected %t, got %d: %s", tc.path, tc.upperRows, status, page)
		}
	}
	read := func(query string) (string, int) { return getScreen(t, "http://"+addr+"/read?"+query) }
	lower := "from=" + defaultFromBeforeDay
	omitted, omittedStatus := read(lower)
	blank, blankStatus := read(lower + "&to=")
	bounded, boundedStatus := read(lower + "&to=" + defaultFromBoundaryDay)
	if omittedStatus != http.StatusOK || blankStatus != http.StatusOK || boundedStatus != http.StatusOK ||
		omitted != blank || omitted == bounded {
		t.Fatalf("/read: omitted %d %q, blank %d %q, stated %d %q", omittedStatus, omitted, blankStatus, blank, boundedStatus, bounded)
	}
	if body, status := read("to=" + defaultFromBoundaryDay); status == http.StatusOK {
		t.Fatalf("/read accepted a missing required input: %s", body)
	}

	// The command line goes through the same reading function.
	binary := defaultFromBinary(t, app)
	cli := func(pairs ...string) (string, error) {
		run := exec.Command(binary, append([]string{"-read"}, pairs...)...)
		run.Env = append(os.Environ(), "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
		output, err := run.Output()
		return string(output), err
	}
	cliOmitted, errOmitted := cli(lower)
	cliBlank, errBlank := cli(lower, "to=")
	cliBounded, errBounded := cli(lower, "to="+defaultFromBoundaryDay)
	if errOmitted != nil || errBlank != nil || errBounded != nil || cliOmitted != cliBlank || cliOmitted == cliBounded {
		t.Fatalf("-read: omitted %q %v, blank %q %v, stated %q %v", cliOmitted, errOmitted, cliBlank, errBlank, cliBounded, errBounded)
	}
	if output, err := cli("to=" + defaultFromBoundaryDay); err == nil {
		t.Fatalf("-read accepted a missing required input: %s", output)
	}
}

// defaultFromRange reads the half-open range [from, to). The SQL names :to
// before :from, so the placeholder order differs from the declaration order.
// The expected rows are decided by hand from the seed.
func defaultFromRange(t *testing.T) {
	root := defaultFromSettingsWorkspace(t)
	database := filepath.Join(root, "databases", "sales-core")
	replaceOnce(t, filepath.Join(database, "contracts", "order.tei"),
		"input from type std.date", "input from type std.date\n        input to type std.date")
	replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.tei"),
		"input from -> from", "input from -> from\n    input to -> to")
	replaceOnce(t, filepath.Join(database, "query-realizations", "order-find-open.sql"),
		"o.ordered_on >= :from", "o.ordered_on < :to AND o.ordered_on >= :from")
	app, err := targetgen.Generate(targetgen.Options{Root: root, ReaderID: "sales_core/sales_core.order/find_open/sql/postgres"})
	if err != nil {
		t.Fatalf("generate the range screen: %v", err)
	}
	addr := freeAddress(t)
	command := exec.Command(defaultFromBinary(t, app), "-serve")
	command.Env = append(os.Environ(), "BUSINESSDATE="+defaultFromBusinessDate, "FROMOFFSETDAYS=365",
		"TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start the range screen: %v", err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the range screen did not answer: %v\n%s", err, stderr.String())
	}
	// The form keeps the declared order although the SQL names :to first.
	form, status := getScreen(t, "http://"+addr+"/")
	from, to := strings.Index(form, `name="from"`), strings.Index(form, `name="to"`)
	if status != http.StatusOK || from < 0 || to < from {
		t.Fatalf("the form must list from before to, got %d: %s", status, form)
	}
	for _, tc := range []struct{ from, to, included, excluded string }{
		{defaultFromBeforeDay, defaultFromBoundaryDay, "R-702", "R-701"},
		{defaultFromBoundaryDay, defaultFromAfterDay, "R-701", "R-702"},
	} {
		page, status := getScreen(t, "http://"+addr+"/?from="+tc.from+"&to="+tc.to)
		if status != http.StatusOK || !strings.Contains(page, `<td class="key">`+tc.included+`</td>`) ||
			strings.Contains(page, `<td class="key">`+tc.excluded+`</td>`) {
			t.Fatalf("from=%s to=%s must return %s and not %s, got %d: %s", tc.from, tc.to, tc.included, tc.excluded, status, page)
		}
	}
}

// TestFilterInitialBindingChangesOnlyTheScreenConsumer is the controlled
// comparison requested for #9299's adoption review. Both binaries are
// generated from the same Workspace, the same ReaderID and the same SQL
// Query. Only the explicit InitialFilterPattern screen binding differs.
//
// The non-screen consumers (the generated -read CLI and the JSON /read route)
// must be identical: -read needs no Settings, no default fills a missing from,
// and an explicit from returns the same body. The screen alone displays the
// Filter initial. Both servers refuse to start without the required Settings
// the Workspace declares.
func TestFilterInitialBindingChangesOnlyTheScreenConsumer(t *testing.T) {
	seedDefaultFromOrders(t)
	root := defaultFromSettingsWorkspace(t)
	const readerID = "sales_core/sales_core.order/find_open/sql/postgres"

	bound, err := targetgen.Generate(targetgen.Options{
		Root:                 root,
		ReaderID:             readerID,
		InitialFilterPattern: "order_entry.find_open",
	})
	if err != nil {
		t.Fatalf("generate the explicitly bound screen: %v", err)
	}
	control, err := targetgen.Generate(targetgen.Options{Root: root, ReaderID: readerID})
	if err != nil {
		t.Fatalf("generate the same reader without the screen binding: %v", err)
	}
	// The Filter declaration is in both Workspaces. Only the explicit screen
	// binding carries it to the generated reader; the control Query stays
	// untouched even though the Workspace declares the Filter initial.
	if strings.Contains(generatedFile(t, control, "reader.go"), "readerInputInitials") {
		t.Fatal("the Filter initial reached the reader without the explicit screen binding")
	}

	boundBinary := defaultFromBinary(t, bound)
	controlBinary := defaultFromBinary(t, control)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")

	runRead := func(binary string, withSettings bool, arguments ...string) (string, string, error) {
		cmd := exec.Command(binary, append([]string{"-read"}, arguments...)...)
		env := envWithout(os.Environ(), "BUSINESSDATE", "FROMOFFSETDAYS")
		if withSettings {
			env = append(env, "BUSINESSDATE="+defaultFromBusinessDate, "FROMOFFSETDAYS=365")
		}
		cmd.Env = append(env, "TEI_TARGET_PG_DSN="+dsn)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}

	// The explicit -read CLI does not need either deployment Setting. Both
	// binaries use the same Query and print the same answer rows for the same
	// explicit from: the initial value did not become a Query input default.
	boundOut, boundErr, err := runRead(boundBinary, false, "from="+defaultFromBoundaryDay)
	if err != nil || boundErr != "" {
		t.Fatalf("the screen-bound binary's -read needed Settings or failed: %v\n%s", err, boundErr)
	}
	controlOut, controlErr, err := runRead(controlBinary, false, "from="+defaultFromBoundaryDay)
	if err != nil || controlErr != "" {
		t.Fatalf("the control binary's -read failed: %v\n%s", err, controlErr)
	}
	if strings.TrimSpace(boundOut) == "" {
		t.Fatal("the explicit -read returned no answer rows")
	}
	if boundOut != controlOut {
		t.Fatalf("the initial declaration changed the explicit -read result:\nbound:\n%s\ncontrol:\n%s", boundOut, controlOut)
	}

	// Even when the deployment Settings are present, omitting from on the CLI
	// is refused in both binaries. The initial value is not applied there.
	boundMissingOut, boundMissingErr, boundMissingRun := runRead(boundBinary, true)
	controlMissingOut, controlMissingErr, controlMissingRun := runRead(controlBinary, true)
	if boundMissingRun == nil || controlMissingRun == nil {
		t.Fatalf("missing from on -read was accepted: bound=%v control=%v", boundMissingRun, controlMissingRun)
	}
	for _, stderr := range []string{boundMissingErr, controlMissingErr} {
		if !strings.Contains(stderr, `needs the input "from"`) {
			t.Fatalf("-read without from did not report the missing Query input:\n%s", stderr)
		}
	}
	if boundMissingOut != controlMissingOut || boundMissingErr != controlMissingErr {
		t.Fatalf("the initial declaration changed the missing -read result:\nbound out=%q err=%q\ncontrol out=%q err=%q",
			boundMissingOut, boundMissingErr, controlMissingOut, controlMissingErr)
	}

	startServer := func(binary string) string {
		addr := freeAddress(t)
		cmd := exec.Command(binary, "-serve")
		cmd.Env = append(envWithout(os.Environ(), "BUSINESSDATE", "FROMOFFSETDAYS"),
			"BUSINESSDATE="+defaultFromBusinessDate, "FROMOFFSETDAYS=365", "TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+dsn)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("start the generated server: %v", err)
		}
		stop := func() {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
		t.Cleanup(stop)
		if err := waitForServer(addr, 20*time.Second); err != nil {
			stop()
			t.Fatalf("the generated server did not answer: %v\n%s", err, stderr.String())
		}
		return addr
	}

	// The declared Settings are the deployment's to supply, whether or not this
	// screen uses them.
	unset := exec.Command(controlBinary, "-serve")
	unset.Env = append(envWithout(os.Environ(), "BUSINESSDATE", "FROMOFFSETDAYS"), "TEI_TARGET_ADDR="+freeAddress(t), "TEI_TARGET_PG_DSN="+dsn)
	if out, err := unset.CombinedOutput(); err == nil || !strings.Contains(string(out), "BUSINESSDATE") || !strings.Contains(string(out), "FROMOFFSETDAYS") {
		t.Fatalf("the unbound control started without the declared Settings: %v\n%s", err, out)
	}

	// With Settings present, the control still has an empty form: only the
	// explicit screen binding may consume the Filter initial.
	boundAddr := startServer(boundBinary)
	controlAddr := startServer(controlBinary)
	controlInitialWithSettings, controlStatus := getScreen(t, "http://"+controlAddr+"/")
	if controlStatus != http.StatusOK || !strings.Contains(controlInitialWithSettings, `<input name="from" value="" required>`) {
		t.Fatalf("Settings alone filled the unbound control form: %d\n%s", controlStatus, controlInitialWithSettings)
	}
	boundInitial, boundStatus := getScreen(t, "http://"+boundAddr+"/")
	if boundStatus != http.StatusOK || !strings.Contains(boundInitial, `<input name="from" value="`+defaultFromBoundaryDay+`" required>`) {
		t.Fatalf("the explicitly bound screen lost its Filter initial: %d\n%s", boundStatus, boundInitial)
	}

	// The JSON read route is a non-screen consumer of the same Query. With an
	// explicit from it must return the same response in both binaries, and
	// without from it must refuse rather than apply the screen initial.
	boundRead, boundStatus := getScreen(t, "http://"+boundAddr+"/read?from="+defaultFromBoundaryDay)
	controlRead, controlStatus := getScreen(t, "http://"+controlAddr+"/read?from="+defaultFromBoundaryDay)
	if boundStatus != http.StatusOK || controlStatus != http.StatusOK {
		t.Fatalf("explicit /read failed: bound=%d control=%d\n%s\n%s", boundStatus, controlStatus, boundRead, controlRead)
	}
	if boundRead != controlRead || !strings.Contains(boundRead, "sales.order.total_positive") {
		t.Fatalf("/read differed with the screen initial:\nbound:\n%s\ncontrol:\n%s", boundRead, controlRead)
	}
	boundMissingRead, boundReadStatus := getScreen(t, "http://"+boundAddr+"/read")
	controlMissingRead, controlReadStatus := getScreen(t, "http://"+controlAddr+"/read")
	if boundReadStatus != http.StatusBadGateway || controlReadStatus != http.StatusBadGateway || boundMissingRead != controlMissingRead {
		t.Fatalf("/read without from was changed by the initial: bound=%d %q control=%d %q",
			boundReadStatus, boundMissingRead, controlReadStatus, controlMissingRead)
	}
}
