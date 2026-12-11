//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"tei/tools/internal/postgresdb"
)

// TestShippedWebPageShowsRealPostgresRowAnswers is plan/NOW.md road item 2's
// remaining half: the page a person opens in a browser carries the per-row rule
// answers of a read of a real PostgreSQL database.
//
// It drives the shipped entry point (runCombinedWebTargetWithHost with the
// empty Host wiring, as runCombinedWebTarget does for the binary) and supplies the read database
// through the CLI flag `-serve-read-from-db` (main), with the connection string in
// the environment variable the shipped binary reads. The expectations are written from the
// fixture's seed and the Application's declared rules, not copied from the
// response: order 1001 holds quantities 2, 0 and 5, and its lines carry
// line numbers 1, 2 and 2.
func TestShippedWebPageShowsRealPostgresRowAnswers(t *testing.T) {
	dsn := webReadPostgresDSN(t)
	db, err := postgresdb.OpenSQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := requireIsolatedWebReadDatabase(context.Background(), db, readPostgresDatabase); err != nil {
		t.Fatal(err)
	}
	if err := seedReadFixture(t, db); err != nil {
		t.Fatal(err)
	}
	// The page must show the three seeded lines, not the two fixture rows, so
	// the table stays until the process has served its response.
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })

	// The server reads the DSN from the environment, so the test sets it for the
	// duration of the run and puts back whatever was there.
	t.Setenv(readDSNEnv, dsn)

	address := freeLoopbackAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{},
			[]string{
				"-workspace", referenceWorkspacePath(t), "-application", "order_entry",
				"-baseline-id", "B", "-baseline-revision", testBaselineRevision,
				"-target-revision", testTargetRevision, "-listen", address,
				"-legacy-users", legacyFixturePath(t, "users.json"),
				"-legacy-authorization", legacyFixturePath(t, "authorization.json"),
				// The read source is selected by the flag; the connection string
				// comes from the environment, because #1119 keeps a secret out of
				// argv and out of logs. Passing a -read-pg-dsn here would test a
				// flag the binary does not have.
				"-serve-read-from-db",
			})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the web target did not stop with its context")
		}
	})
	waitForHealth(t, address, done)

	page := postCustomSubmitPage(t, address, url.Values{
		"loginId":    {"legacy-order-editor"},
		"credential": {"editor-secret"},
		"from":       {"2026-09-01T00:00:00Z"},
		"row":        {"0"},
	})

	if strings.Contains(page, dsn) {
		t.Fatal("the page carried the database connection string")
	}

	// The read section exists and names the read; without it the answers below
	// would be unattributable to this database read.
	if !strings.Contains(page, `id="read-result"`) || !strings.Contains(page, `id="order-lines"`) {
		t.Fatalf("the page did not render the read section")
	}
	if !strings.Contains(page, "Selected order") || !strings.Contains(page, "Row count") {
		t.Fatalf("the page does not name the read its answers belong to")
	}
	if strings.Contains(page, "No order-line rows.") {
		t.Fatalf("the page shows no order lines although the database holds three")
	}

	// The three seeded quantities appear. A fixture read would show only
	// quantities 2 and 1, so these values discriminate the database from it.
	for _, want := range []string{"2.000", "0.000", "5.000"} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not show the seeded quantity %q", want)
		}
	}

	// Every line is answered for both row rules.
	for _, rule := range []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	} {
		if got := strings.Count(page, rule); got < 3 {
			t.Fatalf("rule %s is answered %d times, want one per seeded line (3)", rule, got)
		}
	}
	// Exactly one line fails the positive-quantity rule: the one with 0.
	// Count inside the order-lines article only: the page also prints answer
	// pills for the Command's own Canonical Validations, and the styling class
	// names contain "not-satisfied" as a substring.
	lines := sectionBetween(page, `id="order-lines"`, `id="read-identity"`)
	if lines == "" {
		t.Fatalf("the order-lines section could not be isolated")
	}
	// Counts alone would also pass if a failing answer moved to another line.
	// The primary key, not the display position or duplicate line_number, is
	// the identity that binds each displayed value to its Rule answer.
	requireRenderedOrderLineAnswersByPrimaryKey(t, lines)
	if got := strings.Count(lines, `<span class="pill">not-satisfied</span>`); got != 1 {
		t.Fatalf("not-satisfied answer pills in the order-lines section=%d, want exactly the one seeded zero quantity", got)
	}
	if got := strings.Count(lines, `<span class="pill">satisfied</span>`); got != 5 {
		t.Fatalf("satisfied answer pills in the order-lines section=%d, want 5 (two rules on three lines, one failing)", got)
	}

	// The relation-wide rule is refuted by the witnessed duplicate and its
	// answer reaches the page, not only the JSON endpoint.
	if !strings.Contains(page, "sales.order.lines.line_number_unique") {
		t.Fatalf("the page does not show the relation-wide uniqueness answer")
	}
	if !strings.Contains(page, "sales.order.lines.line_number_unique not-satisfied") {
		t.Fatalf("the witnessed duplicate did not refute uniqueness on the page")
	}
	// This is a different qualification from the earlier HTTP-body assertion:
	// an actual browser must receive the PostgreSQL-backed page and preserve
	// the business row keys and Rule decisions in its DOM.
	t.Run("chrome-dom", func(t *testing.T) {
		dom := actualWebReadChromeDOM(t, address)
		if !strings.Contains(dom, `id="read-result"`) ||
			!strings.Contains(dom, `id="read-identity"`) ||
			strings.Contains(dom, dsn) {
			t.Fatal("Chrome did not receive the PostgreSQL-backed read or exposed the DSN")
		}
		lines := sectionBetween(dom, `id="order-lines"`, `id="read-identity"`)
		if lines == "" {
			t.Fatal("Chrome DOM did not contain the order-line read")
		}
		requireRenderedOrderLineAnswersByPrimaryKey(t, lines)
		if !strings.Contains(dom, "sales.order.lines.line_number_unique not-satisfied") {
			t.Fatal("Chrome DOM lost the witnessed duplicate's Relation decision")
		}
		t.Log("actual first Web HTTP Chrome DOM verified for order 1001")
	})
}

// requireRenderedOrderLineAnswersByPrimaryKey checks the same HTML response
// the shipped Web entry point returned. The expected primary keys, values and
// decisions were written from seed.sql and the declared Rules, not calculated
// from the implementation or from the response. Two lines deliberately have
// line_number=2; neither that number nor "Line N" identifies a business row.
func requireRenderedOrderLineAnswersByPrimaryKey(t *testing.T, lines string) {
	t.Helper()
	parts := strings.Split(lines, "<p><strong>Line ")
	if got := len(parts) - 1; got != 3 {
		t.Fatalf("rendered %d order-line blocks, want the three independently seeded rows", got)
	}
	type expectedLine struct {
		quantity   string
		lineNumber string
		quantityOK string
	}
	expected := map[string]expectedLine{
		"1": {quantity: "2.000", lineNumber: "1", quantityOK: "satisfied"},
		"2": {quantity: "0.000", lineNumber: "2", quantityOK: "not-satisfied"},
		"3": {quantity: "5.000", lineNumber: "2", quantityOK: "satisfied"},
	}
	valueOf := func(block, attribute string) (string, bool) {
		marker := "<code>" + attribute + "</code></th><td>"
		start := strings.Index(block, marker)
		if start < 0 {
			return "", false
		}
		tail := block[start+len(marker):]
		end := strings.Index(tail, "</td>")
		if end < 0 {
			return "", false
		}
		return strings.TrimSpace(tail[:end]), true
	}
	seen := make(map[string]bool)
	for _, block := range parts[1:] {
		key, ok := valueOf(block, "sales.order_line.order_line_id")
		if !ok {
			t.Fatal("rendered line lacks its declared primary-key attribute")
		}
		want, exists := expected[key]
		if !exists || seen[key] {
			t.Fatalf("rendered unknown or repeated order-line primary key %q", key)
		}
		seen[key] = true
		for _, check := range []struct {
			attribute string
			want      string
		}{
			{"sales.order_line.quantity", want.quantity},
			{"sales.order_line.line_number", want.lineNumber},
		} {
			got, present := valueOf(block, check.attribute)
			if !present || got != check.want {
				t.Fatalf("order line %s: %s=%q (present=%t), want %q", key, check.attribute, got, present, check.want)
			}
		}
		for _, rule := range []struct {
			id     string
			answer string
		}{
			{"sales.order_line.quantity_positive", want.quantityOK},
			{"sales.order_line.line_number_positive", "satisfied"},
		} {
			fragment := "<code>" + rule.id + "</code> <span class=\"pill\">" + rule.answer + "</span>"
			if !strings.Contains(block, fragment) {
				t.Fatalf("order line %s does not carry the independent answer %s=%s", key, rule.id, rule.answer)
			}
		}
		if count := strings.Count(block, "<p class=\"status-line\">"); count != 2 {
			t.Fatalf("order line %s has %d rule answers, want exactly two", key, count)
		}
	}
	if len(seen) != len(expected) {
		t.Fatalf("rendered %d distinct primary keys, want %d", len(seen), len(expected))
	}
}

// actualWebReadChromeDOM opens a genuine Web Target HTTP form in headless Chrome.
// The disposable bootstrap only submits the form; the final document is served
// by the running first Web Target, backed by the real PostgreSQL read. A browser
// opening a static CLI-generated file would not exercise this HTTP boundary.
func actualWebReadChromeDOM(t *testing.T, address string) string {
	t.Helper()
	browser := os.Getenv("TEI_VIEW_BROWSER_BINARY")
	if browser == "" {
		t.Skip("TEI_VIEW_BROWSER_BINARY is unset; real Web Chrome DOM not run")
	}
	bootstrap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, fmt.Sprintf(`<!doctype html><html><body>
<form id="bootstrap-post" method="post" action="http://%s/custom-submit">
<input type="hidden" name="loginId" value="legacy-order-editor">
<input type="hidden" name="credential" value="editor-secret">
<input type="hidden" name="from" value="2026-09-01T00:00:00Z">
<input type="hidden" name="row" value="0">
</form><script>document.getElementById("bootstrap-post").submit()</script></body></html>`, address))
	}))
	defer bootstrap.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser,
		"--headless", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
		"--no-first-run", "--virtual-time-budget=7500",
		"--user-data-dir="+t.TempDir(), "--dump-dom", bootstrap.URL)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Chrome failed to render the first Web Target HTTP page: %v", err)
	}
	dom := string(output)
	if strings.Contains(dom, `id="bootstrap-post"`) ||
		!strings.Contains(dom, `id="read-result"`) {
		t.Fatal("Chrome did not navigate from the submission bootstrap to the Web Target result")
	}
	return dom
}

// webReadPostgresDSN reads the DSN the Web read tests use and refuses to run
// without the explicit disposable-database confirmation. It is the same
// environment contract the runner-level read test uses, so one CI job can
// serve both without a second disposable database.
func webReadPostgresDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv(readPostgresDSNEnv)
	if dsn == "" {
		t.Skip(readPostgresDSNEnv + " is not set; real PostgreSQL Web page not run")
	}
	if os.Getenv(readPostgresNameEnv) != readPostgresDatabase {
		t.Fatalf("refusing to modify %q without %s=%s", readPostgresDatabase, readPostgresNameEnv, readPostgresDatabase)
	}
	return dsn
}

// freeLoopbackAddress reserves and releases a port, so the server binds the
// address the client was told about without racing another process for it.
func freeLoopbackAddress(t *testing.T) string {
	t.Helper()
	reservation, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reservation.Addr().String()
	if err := reservation.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

// waitForHealth waits until the target publishes HTTP, and fails with the
// server's own error if it stops first.
func waitForHealth(t *testing.T, address string, done <-chan error) {
	t.Helper()
	client := &http.Client{Timeout: 10 * time.Second}
	waitForGuideHTTP(t, address, done, client, 20*time.Second)
}

func waitForGuideHTTP(t *testing.T, address string, done <-chan error, client *http.Client, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		response, err := client.Get("http://" + address + "/healthz")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		select {
		case err := <-done:
			t.Fatalf("the web target stopped before publishing HTTP: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the web target did not publish HTTP")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// postCustomSubmitPage posts the page's own form and returns the rendered page.
func postCustomSubmitPage(t *testing.T, address string, form url.Values) string {
	t.Helper()
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.PostForm("http://"+address+"/custom-submit", form)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.StatusCode, raw)
	}
	return string(raw)
}

// sectionBetween isolates one rendered section, so a count inside it does not
// include answers the page prints elsewhere.
func sectionBetween(page, start, end string) string {
	from := strings.Index(page, start)
	if from < 0 {
		return ""
	}
	to := strings.Index(page[from:], end)
	if to <= 0 {
		if rest := strings.Index(page[from:], "</section>"); rest > 0 {
			return page[from : from+rest]
		}
		return page[from:]
	}
	return page[from : from+to]
}
