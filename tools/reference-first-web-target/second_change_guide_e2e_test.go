//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tei/tools/internal/postgresdb"
)

// TestSecondChangeGuideRewritesTheRuleEndToEnd checks the second-change
// handbook (docs/second-change.md) against one real PostgreSQL database. The
// rewrite is the acceptance docs/first-change.md explicitly reserves as a
// separate one: rewriting an existing rule and its example after the first
// change, instead of adding a new one.
//
// The test establishes the first guide's post-change state by executing the
// first handbook's literal shell steps 0-5, verifies it matches
// expected-after.json, and then runs the second handbook's documented blocks:
// the guarded rewrite of the rule document, the Application registration line
// and the implementation selection; validate; the CLI re-read; and the shipped
// Web page in real Chrome. Expectations come from expected-after.json (the
// rewrite's before) and expected-rewrite-after.json (its after), both authored
// independently of the entries.
func TestSecondChangeGuideRewritesTheRuleEndToEnd(t *testing.T) {
	dsn := webReadPostgresDSN(t)
	binary := buildCLIForGuide(t)

	db, err := postgresdb.OpenSQL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := requireIsolatedWebReadDatabase(context.Background(), db, readPostgresDatabase); err != nil {
		t.Fatal(err)
	}

	fixtures, err := filepath.Abs(destinationFixtureRoot(t))
	if err != nil {
		t.Fatal("cannot resolve the published fixture directory")
	}
	firstBytes, err := os.ReadFile(filepath.Join(repoRootForGuide(t), "docs", "first-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	firstHandbook := string(firstBytes)
	secondBytes, err := os.ReadFile(filepath.Join(repoRootForGuide(t), "docs", "second-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	secondHandbook := string(secondBytes)
	if runtime.GOOS == "windows" {
		t.Skip("the documented POSIX shell and symlinks are tested by the PostgreSQL Linux CI")
	}

	attempt := t.TempDir()
	for _, dir := range []string{"reference", "testdata"} {
		if err := os.MkdirAll(filepath.Join(attempt, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for target, source := range map[string]string{
		"tei":                               binary,
		"reference/workspace":               filepath.Join(repoRootForGuide(t), "reference", "workspace"),
		"testdata/destination-order-change": fixtures,
	} {
		if err := os.Symlink(source, filepath.Join(attempt, target)); err != nil {
			t.Fatal(err)
		}
	}
	var preexistingParents, preexistingDetails bool
	if err := db.QueryRowContext(t.Context(),
		"SELECT to_regclass('public.orders') IS NOT NULL, to_regclass('public.order_lines') IS NOT NULL").
		Scan(&preexistingParents, &preexistingDetails); err != nil {
		t.Fatal("cannot verify the disposable database starts empty")
	}
	if preexistingParents || preexistingDetails {
		// The dedicated CI database is shared with earlier tests. Reset only
		// the two known order tables, and only after verifying the ACTUAL
		// isolated database name. This is test setup, not the guide's DDL.
		for _, table := range []string{"public.order_lines", "public.orders"} {
			if _, err := db.Exec("DROP TABLE IF EXISTS " + table); err != nil {
				t.Fatal("cannot reset the isolated order tables before step 0")
			}
		}
	}
	if err := db.QueryRowContext(t.Context(),
		"SELECT to_regclass('public.orders') IS NOT NULL, to_regclass('public.order_lines') IS NOT NULL").
		Scan(&preexistingParents, &preexistingDetails); err != nil || preexistingParents || preexistingDetails {
		t.Fatal("step 0 did not start without parent/detail tables in the isolated database")
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.order_lines", "public.orders"} {
			if _, err := db.Exec("drop table if exists " + table); err != nil {
				t.Errorf("cannot clean up generated %s table: %v", table, err)
			}
		}
	})

	// First guide, step 0: the documented seed. The rewrite starts from the
	// same three orders and five lines, so its before and after answers are
	// comparable with the first guide's expectations.
	setup := exec.Command("sh", "-eu", "-c", documentedGuideShellStep(t, firstHandbook,
		"## 0. 表を作り、明細を入れる", "## 1. 作業領域の写しを作る"))
	setup.Dir = attempt
	setup.Env = append(os.Environ(), "TEI_VIEW_PG_DSN="+dsn, "TMPDIR="+attempt)
	if _, err := setup.CombinedOutput(); err != nil {
		t.Fatalf("step 0's documented CLI and atomic psql script failed: %v (output withheld)", err)
	}
	var ordersInBrowse, linesInRead int
	if err := db.QueryRow("SELECT count(*) FROM public.orders WHERE order_id IN (1001, 1002, 1003)").Scan(&ordersInBrowse); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM public.order_lines").Scan(&linesInRead); err != nil {
		t.Fatal(err)
	}
	if ordersInBrowse != 3 || linesInRead != 5 {
		t.Fatalf("step 0's actual shell committed %d parent orders and %d detail rows, want 3 and 5",
			ordersInBrowse, linesInRead)
	}

	// First guide, step 1: the literal Workspace copy whose receipt names the
	// exact directory every later step edits.
	receipt := filepath.Join(attempt, "guide-workspace.path")
	copyScript := documentedGuideShellStep(t, firstHandbook,
		"## 1. 作業領域の写しを作る", "## 2. 明細を読み、規則の答えを見る")
	copyScript += "\nprintf '%s\\n' \"$TEI_FIRST_WORKSPACE\" > \"$TEI_GUIDE_RECEIPT\"\n"
	copyCmd := exec.Command("sh", "-eu", "-c", copyScript)
	copyCmd.Dir = repoRootForGuide(t)
	copyCmd.Env = append(os.Environ(), "TMPDIR="+attempt, "TEI_GUIDE_RECEIPT="+receipt)
	if output, err := copyCmd.CombinedOutput(); err != nil {
		t.Fatalf("step 1's literal shell copy failed: %v\n%s", err, output)
	}
	workspaceReceipt, err := os.ReadFile(receipt)
	if err != nil {
		t.Fatal(err)
	}
	root := strings.TrimSpace(string(workspaceReceipt))
	if !strings.HasPrefix(root, attempt+string(os.PathSeparator)) {
		t.Fatalf("the guide copy did not make a fresh isolated Workspace: %q", root)
	}

	// First guide, step 2: the pre-edit read.
	viewScript := documentedGuideShellStep(t, firstHandbook,
		"## 2. 明細を読み、規則の答えを見る", "## 3. 規則を一つ足す")
	before := readOrderThroughDocumentedShell(t, attempt, root, dsn, viewScript)
	requireCLIAnswersMatchExpectation(t, before, expectedAnswersForOrder(t, filepath.Join(fixtures, "expected-before.json"), "1001"))

	// First guide, step 3: the literal three-file addition the rewrite will
	// then rewrite.
	editScript := documentedGuideShellStep(t, firstHandbook,
		"## 3. 規則を一つ足す", "## 4. 確かめて、読み直す")
	edit := exec.Command("sh", "-eu", "-c", editScript)
	edit.Dir = repoRootForGuide(t)
	edit.Env = append(os.Environ(), "TEI_FIRST_WORKSPACE="+root)
	if output, err := edit.CombinedOutput(); err != nil {
		t.Fatalf("step 3's documented shell edits failed: %v\n%s", err, output)
	}
	firstRule, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "unit-price.tei.md"))
	if err != nil || !bytes.Equal(firstRule, mustRead(t, filepath.Join(fixtures, "edit", "unit-price.tei.md"))) {
		t.Fatal("step 3 did not place the exact documented rule and example")
	}
	application, err := os.ReadFile(filepath.Join(root, "applications", "order-entry", "application.tei"))
	if err != nil || strings.Count(string(application), "uses validation sales.order_line.unit_price_positive") != 1 {
		t.Fatal("step 3 did not register the rule exactly once in the Application")
	}

	// First guide, step 4: validate and re-read. This state is the rewrite's
	// documented before.
	validateScript := documentedGuideShellStep(t, firstHandbook,
		"## 4. 確かめて、読み直す", "## 5. Webの画面で同じ答えを見る")
	validate := exec.Command("sh", "-eu", "-c", validateScript)
	validate.Dir = attempt
	validate.Env = append(os.Environ(), "TEI_FIRST_WORKSPACE="+root)
	if _, err := validate.CombinedOutput(); err != nil {
		t.Fatalf("step 4: documented validation rejected the edited Workspace: %v (output withheld)", err)
	}
	after := readOrderThroughDocumentedShell(t, attempt, root, dsn, viewScript)
	requireCLIAnswersMatchExpectation(t, after, expectedAnswersForOrder(t, filepath.Join(fixtures, "expected-after.json"), "1001"))
	if after.Answers["3"]["sales.order_line.unit_price_positive"] != "not-satisfied" {
		t.Fatalf("step 4: the zero-price line is not the documented before state: %+v", after.Answers["3"])
	}

	browser := os.Getenv("TEI_VIEW_BROWSER_BINARY")
	if browser != "" && runtime.GOOS == "linux" {
		script := documentedGuideShellStep(t, firstHandbook,
			"## 5. Webの画面で同じ答えを見る", "## 補足　参照フォームで認証と一意性を確かめる")
		t.Run("generated-before", func(t *testing.T) {
			verifyGeneratedGuide(t, attempt, root, dsn, browser, script,
				filepath.Join(fixtures, "expected-after.json"), "sales.order_line.unit_price_positive")
		})
	}

	// Second guide, section 1: the guarded rewrite of the rule document, the
	// Application registration line and the implementation selection. The
	// handbook's shell is executed literally, not replaced by a Go helper.
	rewriteScript := documentedGuideShellStep(t, secondHandbook,
		"## 1. 規則と例を書き換える", "## 2. 検査する")
	rewrite := exec.Command("sh", "-eu", "-c", rewriteScript)
	rewrite.Dir = repoRootForGuide(t)
	rewrite.Env = append(os.Environ(), "TEI_FIRST_WORKSPACE="+root)
	if output, err := rewrite.CombinedOutput(); err != nil {
		t.Fatalf("the second handbook's rewrite failed: %v\n%s", err, output)
	}
	rewrittenRule, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "unit-price.tei.md"))
	if err != nil || !bytes.Equal(rewrittenRule, mustRead(t, filepath.Join(fixtures, "edit", "rewrite-unit-price.tei.md"))) {
		t.Fatal("the rewrite did not place the exact documented rule and example")
	}
	rewrittenApplication, err := os.ReadFile(filepath.Join(root, "applications", "order-entry", "application.tei"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(rewrittenApplication), "uses validation sales.order_line.unit_price_non_negative"); got != 1 {
		t.Fatalf("the rewrite left %d non-negative registrations, want exactly 1", got)
	}
	if strings.Contains(string(rewrittenApplication), "unit_price_positive") {
		t.Fatal("the rewrite left the first change's registration behind")
	}
	// The rewrite must not change the Application's other registrations: the
	// reference Workspace registers three validations and the first change
	// added one, so the count the rewrite hands back equals the count it took.
	if got, want := strings.Count(string(rewrittenApplication), "uses validation"), strings.Count(string(application), "uses validation"); got != want {
		t.Fatalf("the rewrite changed the Application's other registrations: %d uses, want the %d it was given", got, want)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "tei.workspace.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	manifestText := string(manifest)
	if !strings.Contains(manifestText, "  - operator: sales.non_negative\n    use: tei.number.non-negative\n") {
		t.Fatal("the rewrite did not select the implementation the documented rule names")
	}
	if got := strings.Count(manifestText, "  - operator: "); got != 10 {
		t.Fatalf("the manifest holds %d implementation selections, want the reference's 9 plus the rewrite's 1", got)
	}
	if got := strings.Count(manifestText, "  - tei.authoring/v1"); got != 1 {
		t.Fatalf("the rewrite changed the language declaration: %d entries, want 1", got)
	}
	// The handbook refuses a workspace this guide already rewrote. Running it
	// again must fail rather than overwrite or repeat the rewrite.
	rerun := exec.Command("sh", "-eu", "-c", rewriteScript)
	rerun.Dir = repoRootForGuide(t)
	rerun.Env = append(os.Environ(), "TEI_FIRST_WORKSPACE="+root)
	if output, err := rerun.CombinedOutput(); err == nil {
		t.Fatalf("the rewrite ran twice over the same workspace without refusing:\n%s", output)
	}

	// Second guide, section 2: validate the rewritten workspace, and check the
	// example the rewrite rewrites is still a diagnostic when contradicted.
	secondValidateScript := documentedGuideShellStep(t, secondHandbook,
		"## 2. 検査する", "## 3. 書き換え後の答えを読み直す")
	secondValidate := exec.Command("sh", "-eu", "-c", secondValidateScript)
	secondValidate.Dir = attempt
	secondValidate.Env = append(os.Environ(), "TEI_FIRST_WORKSPACE="+root)
	if _, err := secondValidate.CombinedOutput(); err != nil {
		t.Fatalf("the second handbook's validation rejected the rewritten Workspace: %v (output withheld)", err)
	}
	contradicted := contradictTheRewrittenRuleExample(t, root)
	if validated := runGuideCLI(t, binary, "validate", "-workspace", contradicted); validated.code == 0 {
		t.Fatal("an example contradicting the rewritten rule passed validation")
	} else if !strings.Contains(validated.stdout+validated.stderr, "RULE_EXAMPLE_MISMATCH") {
		t.Fatalf("the example mismatch was not the diagnostic: %s", validated.stdout+validated.stderr)
	}

	// Second guide, section 3: the CLI re-read over the rewritten workspace.
	rewriteViewScript := documentedGuideShellStep(t, secondHandbook,
		"## 3. 書き換え後の答えを読み直す", "## 4. Webの画面で同じ答えを見る")
	rewritten := readOrderThroughDocumentedShell(t, attempt, root, dsn, rewriteViewScript)
	rewriteExpectation := expectedAnswersForOrder(t, filepath.Join(fixtures, "expected-rewrite-after.json"), "1001")
	requireCLIAnswersMatchExpectation(t, rewritten, rewriteExpectation)
	if got := rewritten.Answers["3"]["sales.order_line.unit_price_non_negative"]; got != "satisfied" {
		t.Fatalf("the zero-price line did not answer satisfied under the rewritten rule: %+v", rewritten.Answers["3"])
	}
	if _, still := rewritten.Answers["3"]["sales.order_line.unit_price_positive"]; still {
		t.Fatalf("the first change's rule key survived the rewrite: %+v", rewritten.Answers["3"])
	}
	rewrittenOther := readOrderThroughCLI(t, binary, root, dsn, "1002")
	requireCLIAnswersMatchExpectation(t, rewrittenOther, expectedAnswersForOrder(t, filepath.Join(fixtures, "expected-rewrite-after.json"), "1002"))

	// Second guide, section 4: the rewritten workspace in the shipped Web, in
	// real Chrome. Skipped where the browser binary is not configured.
	if browser == "" {
		t.Skip("TEI_VIEW_BROWSER_BINARY is unset; the browser receipt not run")
	}
	if runtime.GOOS == "linux" {
		script := documentedGuideShellStep(t, secondHandbook,
			"## 4. Webの画面で同じ答えを見る", "## 補足　書き換え後の参照フォームを試す")
		t.Run("generated-after", func(t *testing.T) {
			verifyGeneratedGuide(t, attempt, root, dsn, browser, script,
				filepath.Join(fixtures, "expected-rewrite-after.json"), "sales.order_line.unit_price_non_negative")
		})
	}
	webBinary := filepath.Join(t.TempDir(), "first-web-target")
	buildWeb := exec.Command("go", "build", "-o", webBinary, "./tools/reference-first-web-target")
	buildWeb.Dir = repoRootForGuide(t)
	if _, err := buildWeb.CombinedOutput(); err != nil {
		t.Fatalf("cannot build the shipped first Web Target: %v (output withheld)", err)
	}
	revision := exec.Command("git", "rev-parse", "HEAD")
	revision.Dir = repoRootForGuide(t)
	headBytes, err := revision.Output()
	if err != nil {
		t.Fatalf("cannot resolve the guide's actual checkout revision: %v", err)
	}
	head := strings.TrimSpace(string(headBytes))
	address := freeLoopbackAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	web := exec.CommandContext(ctx, webBinary,
		"-serve-read-from-db",
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", "B", "-baseline-revision", head,
		"-target-revision", head, "-listen", address,
	)
	web.Dir = repoRootForGuide(t)
	// Only the child process receives the DSN. It is never an argument,
	// part of the rewritten Workspace or part of a test failure message.
	web.Env = append(os.Environ(), readDSNEnv+"="+dsn)
	if err := web.Start(); err != nil {
		cancel()
		t.Fatalf("cannot start the shipped first Web Target: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- web.Wait() }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the shipped first Web Target did not stop")
		}
	})
	waitForHealth(t, address, done)
	for _, choice := range []struct {
		row            int
		orderID        string
		relationAnswer string
	}{
		{row: 0, orderID: "1001", relationAnswer: "not-satisfied"},
		{row: 1, orderID: "1002", relationAnswer: "satisfied"},
	} {
		t.Run("rewritten-order-"+choice.orderID, func(t *testing.T) {
			dom := chromeDOMFromShippedForm(t, browser, address, choice.row)
			if strings.Contains(dom, dsn) {
				t.Fatal("the Chrome page carried the database connection string")
			}
			pageLines := sectionBetween(dom, `id="order-lines"`, `id="read-identity"`)
			if pageLines == "" {
				t.Fatal("the page did not render the order-line read")
			}
			requirePageAnswersMatchExpectation(t, pageLines,
				expectedAnswersForOrder(t, filepath.Join(fixtures, "expected-rewrite-after.json"), choice.orderID))
			relation := "sales.order.lines.line_number_unique " + choice.relationAnswer
			if !strings.Contains(dom, relation) {
				t.Fatalf("order %s does not show the independently expected Relation answer %s",
					choice.orderID, choice.relationAnswer)
			}
			t.Log("rewritten rule verified in real Chrome for order " + choice.orderID)
		})
	}
	t.Run("documented-go-run", func(t *testing.T) {
		verifySecondChangeGoRunWeb(t, secondHandbook, root, dsn, browser, fixtures)
	})
	// The shipped Web injects no submit store here either. Assert the final
	// database state independently across both tables.
	var persistedOrders, unchangedOrders int
	if err := db.QueryRowContext(t.Context(), `
SELECT count(*), count(*) FILTER (WHERE
  (order_id, customer_id, ordered_at, status, total_amount) IN (
    (1001, 11, '2026-09-18T09:30:00Z', 'draft', 12500.00),
    (1002, 12, '2026-09-18T08:15:00Z', 'draft', 8300.00),
    (1003, 13, '2026-09-18T07:30:00Z', 'draft', 6200.00)
  ))
FROM public.orders`).Scan(&persistedOrders, &unchangedOrders); err != nil {
		t.Fatal("cannot independently inspect the seeded orders after the Web form")
	}
	if persistedOrders != 3 || unchangedOrders != 3 {
		t.Fatalf("diagnostic Web form changed seeded orders: count=%d unchanged=%d; want 3 and 3", persistedOrders, unchangedOrders)
	}
	var persistedLines, unchangedLines int
	if err := db.QueryRowContext(t.Context(), `
SELECT count(*), count(*) FILTER (WHERE
  (order_line_id, order_id, line_number, item_code, quantity, unit_price) IN (
    (1, 1001, 1, 'A-100', 2, 100),
    (2, 1001, 2, 'B-200', 0, 250),
    (3, 1001, 2, 'C-300', 5, 0),
    (4, 1002, 1, 'A-100', 3, 100),
    (5, 1002, 2, 'B-200', 12, 250)
  ))
FROM public.order_lines`).Scan(&persistedLines, &unchangedLines); err != nil {
		t.Fatal("cannot independently inspect the seeded details after the Web form")
	}
	if persistedLines != 5 || unchangedLines != 5 {
		t.Fatalf("diagnostic Web form changed seeded detail rows: count=%d unchanged=%d; want 5 and 5", persistedLines, unchangedLines)
	}
	t.Log("second-change guide verified end to end against real PostgreSQL and Chrome: the first handbook's steps 0-5 established the documented before state; the second handbook's rewrite, validation, CLI re-read and shipped Web page all matched independently authored expectations")
}

// contradictTheRewrittenRuleExample makes the copy the second handbook
// describes: it rewrites the rewritten example's zero row back to
// not-satisfied, which must then be a diagnostic.
func contradictTheRewrittenRuleExample(t *testing.T, root string) string {
	t.Helper()
	scratch := t.TempDir()
	copyWorkspaceForRuleChange(t, root, scratch)
	document := filepath.Join(scratch, "semantic", "sales", "unit-price.tei.md")
	content, err := os.ReadFile(document)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(content), "| 0 | satisfied |", "| 0 | not-satisfied |", 1)
	if edited == string(content) {
		t.Fatal("the rewritten example does not hold the row the handbook names, so this check would be vacuous")
	}
	if err := os.WriteFile(document, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return scratch
}

// verifySecondChangeGoRunWeb exercises the second handbook's documented step-4
// shell, not an in-process test Host. Linux CI only, like the first guide's
// documented go run receipt.
func verifySecondChangeGoRunWeb(t *testing.T, handbook, root, dsn, browser, fixtures string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the documented go run process tree is verified in Linux PostgreSQL CI")
	}
	for _, name := range []string{"setsid", "kill"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("cannot safely manage the documented go run process tree: missing %s", name)
		}
	}
	script := documentedGuideShellStep(t, handbook,
		"## 補足　書き換え後の参照フォームを試す", "## 初回追加と書き換えを混同しない")
	const publishedListen = "-listen 127.0.0.1:8080"
	if strings.Count(script, "go run ./tools/reference-first-web-target") != 1 ||
		strings.Count(script, publishedListen) != 1 ||
		!strings.Contains(script, `export TEI_WEB_READ_PG_DSN="$TEI_VIEW_PG_DSN"`) {
		t.Fatal("the second handbook's Web section no longer contains the documented go run and DSN export")
	}
	address := freeLoopbackAddress(t)
	script = strings.Replace(script, publishedListen, "-listen "+address, 1)
	web := exec.Command("setsid", "sh", "-eu", "-c", script)
	web.Dir = repoRootForGuide(t)
	web.Env = append(os.Environ(), "TEI_VIEW_PG_DSN="+dsn, "TEI_FIRST_WORKSPACE="+root)
	if err := web.Start(); err != nil {
		t.Fatalf("cannot start the documented go run shell: %v (output withheld)", err)
	}
	done := make(chan error, 1)
	go func() { done <- web.Wait() }()
	t.Cleanup(func() {
		group := "-" + strconv.Itoa(web.Process.Pid)
		_ = exec.Command("kill", "-TERM", "--", group).Run()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = exec.Command("kill", "-KILL", "--", group).Run()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("the documented go run process group did not stop")
			}
		}
	})
	waitForHealth(t, address, done)
	for _, choice := range []struct {
		row            int
		orderID        string
		relationAnswer string
	}{
		{row: 0, orderID: "1001", relationAnswer: "not-satisfied"},
		{row: 1, orderID: "1002", relationAnswer: "satisfied"},
	} {
		t.Run("documented-go-run-order-"+choice.orderID, func(t *testing.T) {
			dom := chromeDOMFromShippedForm(t, browser, address, choice.row)
			if strings.Contains(dom, dsn) {
				t.Fatal("the documented go run page exposed the PostgreSQL DSN")
			}
			rows := sectionBetween(dom, `id="order-lines"`, `id="read-identity"`)
			if rows == "" {
				t.Fatal("the documented go run produced no order-line read")
			}
			requirePageAnswersMatchExpectation(t, rows,
				expectedAnswersForOrder(t, filepath.Join(fixtures, "expected-rewrite-after.json"), choice.orderID))
			if !strings.Contains(dom, "sales.order.lines.line_number_unique "+choice.relationAnswer) {
				t.Fatalf("the documented go run gave the wrong Relation answer for order %s", choice.orderID)
			}
			t.Log("rewritten rule verified through the documented go run in real Chrome for order " + choice.orderID)
		})
	}
	t.Log("the second handbook's documented go run shell reached real PostgreSQL and Chrome for both orders through the shipped form; only listen port changed for CI")
}

// mustRead reads a fixture file that must exist for the acceptance to make
// sense, so a missing fixture is a test failure rather than a vacuous pass.
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestSecondChangeRegeneratesWithOnlyThePriceRuleReplaced(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(repoRootForGuide(t), "docs", name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	first := documentedGuideShellStep(t, read("first-change.md"),
		"## 5. Webの画面で同じ答えを見る", "## 補足　参照フォームで認証と一意性を確かめる")
	second := documentedGuideShellStep(t, read("second-change.md"),
		"## 4. Webの画面で同じ答えを見る", "## 補足　書き換え後の参照フォームを試す")
	const oldRule = "-rule sales.order_line.unit_price_positive"
	const newRule = "-rule sales.order_line.unit_price_non_negative"
	if strings.Count(first, oldRule) != 1 || second != strings.Replace(first, oldRule, newRule, 1) {
		t.Fatal("the second generated screen must change only the selected price rule")
	}
}
