package targetgen_test

import (
	"bytes"
	"context"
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
// two environment settings and one explicit Draft initial reference. The rows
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

	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-find-open.tei")
	text, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const inputLine = "    input from -> from\n"
	if strings.Count(string(text), inputLine) != 1 {
		t.Fatalf("the order list realization lacks exactly one input line:\n%s", text)
	}
	text = []byte(strings.Replace(string(text), inputLine,
		"    input from -> from initial date businessDate minus fromOffsetDays\n", 1))
	if err := os.WriteFile(realizationPath, text, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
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

// TestTheListScreenShowsItsSettingsDerivedDefaultAndKeepsExplicitFrom is the
// implementation counterpart of the #6070 acceptance observation. Its expected
// dates are decided by hand: 2032-03-14 minus 365 days is 2031-03-15.
//
// The screen's initial GET is still unsearched. Only an explicit search reaches
// the Query, and its from is passed unchanged, including at the >= boundary.
// The two environment settings are deployment inputs, not arguments to SQL.
func TestTheListScreenShowsItsSettingsDerivedDefaultAndKeepsExplicitFrom(t *testing.T) {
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

	root := defaultFromSettingsWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "sales_core/sales_core.order/find_open/sql/postgres",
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
}
