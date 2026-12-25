package targetgen_test

import (
	"bytes"
	"encoding/json"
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

// A list reader can show every row's complete business key and typed version
// while the read still does not establish that the list contains every row of
// the relation. Key and version are facts about the rows this read returned,
// taken from the persistence mapping and the row's projection; they are not a
// coverage verdict. The provisional order-list Query has no header-detail
// coverage qualification, so its generated screen reports "partial" even
// though each displayed row can be identified by its complete key and version.
//
// This is the runtime regression for that boundary: the typed key and version
// must remain readable, and the coverage statement must keep reporting partial
// instead of being promoted to complete when the key is present (#6346).
func TestAPartialListReadShowsTypedKeyAndVersionWithoutClaimingCompleteCoverage(t *testing.T) {
	db := realReaderDatabase(t)
	if _, err := db.Exec(`drop table if exists public.order_lines cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`drop table if exists public.orders cascade`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.order_lines cascade`)
		_, _ = db.Exec(`drop table if exists public.orders cascade`)
	})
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
		t.Fatalf("create the orders table: %v", err)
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
		t.Fatalf("generate the partial list screen: %v", err)
	}
	// The provisional list reader has no header-detail binding, so generation
	// resolves no completeness qualification for it. The screen must therefore
	// keep reporting partial; the key/version display is not a coverage fact.
	if app.Reader == nil {
		t.Fatal("the list generation carries no reader")
	}
	if app.Reader.Coverage != nil && app.Reader.Coverage.Status == "complete" {
		t.Fatalf("the unqualified list reader was already promoted to complete coverage: %+v", app.Reader.Coverage)
	}

	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/partial-list-coverage-boundary",
	})
	if err != nil {
		t.Fatalf("build the partial list screen: %v", err)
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
		t.Fatalf("start the partial list screen: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the partial list screen did not answer: %v\n%s", err, stderr.String())
	}

	// The explicit filtered search returns one identifiable row. Its coverage
	// statement must stay partial: the key is readable, the whole list is not
	// claimed to be complete.
	page, status := getScreen(t, "http://"+addr+"/?from=2031-03-15")
	if status != http.StatusOK {
		t.Fatalf("the partial list screen answered %d: %s", status, page)
	}
	if !strings.Contains(page, `<td class="key">R-701</td>`) {
		t.Fatalf("the partial list screen did not show the row key:\n%s", page)
	}
	if !strings.Contains(page, "coverage: partial") {
		t.Fatalf("the partial list screen did not report partial coverage:\n%s", page)
	}
	if strings.Contains(page, "coverage: complete") {
		t.Fatalf("a partial list read was presented as a complete result:\n%s", page)
	}

	// The typed identity route carries the complete key and version even
	// though the coverage verdict is partial.
	identityBody, status := getScreen(t, "http://"+addr+"/identity?from=2031-03-15")
	if status != http.StatusOK {
		t.Fatalf("the identity read answered %d: %s", status, identityBody)
	}
	var identity struct {
		Reader        string   `json:"reader"`
		KeyAttributes []string `json:"keyAttributes"`
		RowCount      int      `json:"rowCount"`
		Rows          []struct {
			Key []struct {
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
	if len(identity.KeyAttributes) != 1 || identity.KeyAttributes[0] != "sales.order.order_id" {
		t.Fatalf("identity keyAttributes=%v, want the typed order key", identity.KeyAttributes)
	}
	if identity.RowCount != 1 || len(identity.Rows) != 1 ||
		len(identity.Rows[0].Key) != 1 ||
		identity.Rows[0].Key[0].Attribute != "sales.order.order_id" ||
		identity.Rows[0].Key[0].Value == nil || *identity.Rows[0].Key[0].Value != "R-701" {
		t.Fatalf("the partial read did not keep the complete typed key R-701:\n%s", identityBody)
	}
	version := ""
	for _, value := range identity.Rows[0].Values {
		if value.Attribute == "sales.order.version" && value.Value != nil {
			version = *value.Value
		}
	}
	if version != "17" {
		t.Fatalf("the partial read did not carry the typed version 17: %s", identityBody)
	}

	// Selecting by the key keeps the selected version visible on the same
	// partial page: readable identity is not a completeness claim.
	selected := `?from=2031-03-15&selected=%7B%22sales.order.order_id%22%3A%22R-701%22%7D`
	selectedPage, status := getScreen(t, "http://"+addr+"/"+selected)
	if status != http.StatusOK || !strings.Contains(selectedPage, "Selected row") ||
		!strings.Contains(selectedPage, "<dt>sales.order.version</dt><dd>17</dd>") {
		t.Fatalf("the selected row did not keep its typed version 17 on the partial read, status=%d:\n%s", status, selectedPage)
	}
	if !strings.Contains(selectedPage, "coverage: partial") || strings.Contains(selectedPage, "coverage: complete") {
		t.Fatalf("selecting a key changed the partial coverage verdict, status=%d:\n%s", status, selectedPage)
	}
}

// The partial list screen above is only half of the contrast: the coverage
// statement must actually switch words on the same screen route. This control
// uses the shipped complete reader for the order-lines relation, whose
// header-detail binding `covers sales.order.lines` qualifies completely. The
// page must say complete there and must not carry the partial word, so a
// template that always prints partial, or ignores .Coverage, is caught.
func TestTheCompleteReaderScreenReportsCompleteCoverage(t *testing.T) {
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
		t.Fatalf("seed the rows: %v", err)
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root:     filepath.Join("..", "..", "reference", "workspace"),
		Rules:    []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate the complete reader screen: %v", err)
	}
	if app.Reader == nil || app.Reader.Coverage == nil ||
		app.Reader.Coverage.Status != "complete" || !app.Reader.Coverage.Complete {
		t.Fatalf("the shipped reader is not completely qualified: %+v", app.Reader)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/complete-coverage-screen",
	})
	if err != nil {
		t.Fatalf("build the complete reader screen: %v", err)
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
		t.Fatalf("start the complete reader screen: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the complete reader screen did not answer: %v\n%s", err, stderr.String())
	}

	page, status := getScreen(t, "http://"+addr+"/?order_id=1001")
	if status != http.StatusOK {
		t.Fatalf("the complete reader screen answered %d: %s", status, page)
	}
	if !strings.Contains(page, "<strong>coverage: complete</strong>") {
		t.Fatalf("the complete reader screen does not report complete coverage:\n%s", page)
	}
	if strings.Contains(page, "coverage: partial") {
		t.Fatalf("the complete reader screen was presented as partial:\n%s", page)
	}
	if !strings.Contains(page, "does not claim the list is complete") {
		t.Fatalf("the complete coverage statement dropped what it leaves open:\n%s", page)
	}
}
