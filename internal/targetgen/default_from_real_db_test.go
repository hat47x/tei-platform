package targetgen_test

import (
	"bytes"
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

// The public synthetic counterpart of a business date of 2032-03-14. 365 days
// earlier is 2031-03-15, the boundary day R-701 was ordered on. R-702 is the
// open order on the day before; R-703 is closed and outside the filter anyway.
//
// This test records the two behaviours the current Reader entry already has:
// the initial GET / does not search; and an explicit from is the value the
// Query compares with, including the boundary day. It also records the gap:
// the initial input is empty, not the 2031-03-15 value a business-date-derived
// default would show. Supplying that initial value is not expressible with
// the current public declarations; the acceptance gap is recorded on #6070.
func TestTheListScreenDistinguishesTheDefaultFromCandidateFromAnExplicitFrom(t *testing.T) {
	const boundaryDay = "2031-03-15"
	const beforeBoundary = "2031-03-14"
	const afterBoundary = "2031-03-16"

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

	root := provisionalOrderListWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "sales_core/sales_core.order/find_open/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate the default-from screen: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/default-from-screen-app",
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
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the default-from screen: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the default-from screen did not answer: %v\n%s", err, stderr.String())
	}

	// The initial page is unsearched, not a zero-row result. The from input is
	// required and empty: the current Reader entry neither computes nor shows
	// a business-date-derived default value. A later implementation would
	// replace the empty value with 2031-03-15 (2032-03-14 minus 365 days) while
	// keeping this page unsearched until the user explicitly submits.
	initial, status := getScreen(t, "http://"+addr+"/")
	if status != http.StatusOK || !strings.Contains(initial, "Not searched yet") ||
		strings.Contains(initial, "No rows.") {
		t.Fatalf("the initial GET / must be unsearched, got %d: %s", status, initial)
	}
	if !strings.Contains(initial, `<input name="from" value="" required>`) {
		t.Fatalf("the initial from input is not the observed empty required field:\n%s", initial)
	}
	t.Logf("default-from gap: business date 2032-03-14 yields %s, but initial GET / leaves from empty", boundaryDay)

	// If the caller passes the candidate default explicitly, the Query owns
	// the comparison and includes its boundary day.
	atBoundary, status := getScreen(t, "http://"+addr+"/?from="+boundaryDay)
	if status != http.StatusOK || !strings.Contains(atBoundary, `<td class="key">R-701</td>`) {
		t.Fatalf("from=%s must include boundary R-701, got %d: %s", boundaryDay, status, atBoundary)
	}
	for _, excluded := range []string{`<td class="key">R-702</td>`, `<td class="key">R-703</td>`} {
		if strings.Contains(atBoundary, excluded) {
			t.Fatalf("from=%s must exclude %q:\n%s", boundaryDay, excluded, atBoundary)
		}
	}

	// An explicit earlier from must be used as given. It must not be replaced
	// by an initial value or recomputed from a business date.
	before, status := getScreen(t, "http://"+addr+"/?from="+beforeBoundary)
	if status != http.StatusOK {
		t.Fatalf("from=%s answered %d: %s", beforeBoundary, status, before)
	}
	for _, included := range []string{`<td class="key">R-701</td>`, `<td class="key">R-702</td>`} {
		if !strings.Contains(before, included) {
			t.Fatalf("explicit from=%s must include %q:\n%s", beforeBoundary, included, before)
		}
	}
	if strings.Contains(before, `<td class="key">R-703</td>`) {
		t.Fatalf("explicit from=%s included closed R-703:\n%s", beforeBoundary, before)
	}
	if !strings.Contains(before, `name="from" value="`+beforeBoundary+`"`) {
		t.Fatalf("the submitted explicit from=%s was not kept in the input:\n%s", beforeBoundary, before)
	}

	// Beyond the boundary is a successful explicit zero result.
	after, status := getScreen(t, "http://"+addr+"/?from="+afterBoundary)
	if status != http.StatusOK || !strings.Contains(after, "No rows.") {
		t.Fatalf("from=%s must be a successful zero result, got %d: %s", afterBoundary, status, after)
	}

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
}
