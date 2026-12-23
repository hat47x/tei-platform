//go:build !tei_order_only && !tei_repair_only

package main

// Verification only (not product code). Expected results are written in the
// case tables below, before the first run.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"html"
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

	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func saWrite(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func saReplace(t *testing.T, root, path, old, repl string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("%s does not hold %q", path, old)
	}
	saWrite(t, root, path, strings.ReplaceAll(string(raw), old, repl))
}

func saExec(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()
	for _, s := range statements {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func saRows(t *testing.T, db *sql.DB, order string) string {
	t.Helper()
	var out string
	if err := db.QueryRow(`select coalesce(string_agg(shelf_labels::text, ' ' order by ` + order + `),'') from public.shelf_labels`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Task 1: the CLI-built application against the normal Host, int64 key.
func TestSAGeneratedAppIntegerKey(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.shelf_labels`) })
	reset := func() {
		saExec(t, db, `drop table if exists public.shelf_labels`,
			`create table public.shelf_labels (label_code bigint primary key, status varchar not null, row_version bigint not null, caption varchar)`,
			`insert into public.shelf_labels values (1,'draft',1,'old'), (10,'draft',1,'old')`)
	}
	reset()
	root := shelfWorkspace(t, shelfShape{caption: true})
	saReplace(t, root, "databases/sales-core/persistence/shelf-label.tei",
		"label_code -> label_code storage varchar", "label_code -> label_code storage int64")
	saReplace(t, root, "databases/sales-core/contracts/shelf-label.tei", "    read sales.shelf_label\n",
		"    read sales.shelf_label\n    query find_by_code {\n        input label_code type sales.label_code\n        result sales.shelf_label many\n    }\n")
	saWrite(t, root, "databases/sales-core/query-realizations/shelf-label-find-by-code.sql",
		"SELECT\n    label_code,\n    status,\n    caption,\n    row_version\nFROM public.shelf_labels\nWHERE label_code = :label_code\nORDER BY label_code;\n")
	saWrite(t, root, "databases/sales-core/query-realizations/shelf-label-find-by-code.tei", `contract-query-sql-realization {
    database sales_core
    contract sales_core.shelf_label
    query find_by_code
    sql postgres file "shelf-label-find-by-code.sql"
    input label_code -> label_code
    result {
        column label_code -> sales.shelf_label.label_code
        column status -> sales.shelf_label.status
        column caption -> sales.shelf_label.caption
        column row_version -> sales.shelf_label.version
    }
}
`)
	// The CLI needs one Rule it can lower for this reader; it is not attached to the operation.
	saWrite(t, root, "semantic/sales/shelf-guard.tei.md", "# Guard\n\n```tei\nnamespace sales\n\nrule sales.shelf_label.still_draft:\n  sales.shelf_label.status is sales.line_is_absent\n```\n")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", shelfOperation)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	base, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	grant := func(code string) {
		if err := os.WriteFile(authzPath, base, 0o600); err != nil {
			t.Fatal(err)
		}
		appendRule(t, authzPath, "ORDER_EDITOR", update.Operation, shelfResource+code)
	}

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	build := func(out, pkg string) {
		command := exec.Command("go", "build", "-o", out, pkg)
		command.Dir = repo
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, output)
		}
	}
	hostBinary := filepath.Join(t.TempDir(), "host"+suffix)
	build(hostBinary, "./tools/reference-first-web-target")
	cli := filepath.Join(t.TempDir(), "tei"+suffix)
	build(cli, "./cmd/tei")

	var hostLog, appLog bytes.Buffer
	start := func(address string, command *exec.Cmd, log *bytes.Buffer) {
		command.Stderr = log
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = command.Process.Kill()
			_, _ = command.Process.Wait()
		})
		waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, log)
	}
	hostAddress := freeLoopbackAddress(t)
	host := exec.Command(hostBinary,
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddress,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath,
		"-serve-read-from-db",
		"-declared-update-config", configPath,
	)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	start(hostAddress, host, &hostLog)

	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/shelf-proof",
		"-reader", "sales_core/sales_core.shelf_label/find_by_code/sql/postgres",
		"-operation", shelfOperation, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("tei target: %v\n%s", err, out)
	}
	var envelope struct {
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || envelope.Result.BinaryPath == "" {
		t.Fatalf("tei target answer: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app"+suffix)
	if err := os.WriteFile(appBinary, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL=http://"+hostAddress,
	)
	start(appAddress, app, &appLog)

	get := func(path string) (int, string) {
		response, err := http.Get("http://" + appAddress + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(raw)
	}
	bodyRE := regexp.MustCompile(`data-body="([^"]*)"`)
	sel := func(code string) string {
		return "&selected=" + url.QueryEscape(`{"sales.shelf_label.label_code":"`+code+`"}`)
	}
	// Edit-page reads, no credentials. wantForm is the key in the form's body, "" for no form.
	reset()
	var formBody string
	for _, c := range []struct {
		name, path, wantForm string
		wantMissing          bool
	}{
		{"page label_code=1 selected=1 (control)", "/?label_code=1" + sel("1"), "1", false},
		{"page label_code=01 nothing selected", "/?label_code=01", "", false},
		{"page label_code=01 selected=1", "/?label_code=01" + sel("1"), "1", false},
		{"page label_code=01 selected=01", "/?label_code=01" + sel("01"), "", true},
		{"page label_code=10 selected=10", "/?label_code=10" + sel("10"), "10", false},
	} {
		before := saRows(t, db, "label_code")
		status, page := get(c.path)
		form := ""
		if m := bodyRE.FindStringSubmatch(page); m != nil {
			var body map[string]any
			if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &body); err != nil {
				t.Fatal(err)
			}
			form, _ = body["label_code"].(string)
			if formBody == "" {
				formBody = html.UnescapeString(m[1])
			}
		}
		missing := strings.Contains(page, "The selected key is not in this result.")
		keys := regexp.MustCompile(`<td class="key">([^<]*)</td>`).FindAllStringSubmatch(page, -1)
		var shown []string
		for _, k := range keys {
			shown = append(shown, k[1])
		}
		after := saRows(t, db, "label_code")
		t.Logf("OBS %s: status=%d rowKeys=%v formKey=%q selectedMissing=%v before=%s after=%s", c.name, status, shown, form, missing, before, after)
		if status != 200 || form != c.wantForm || missing != c.wantMissing || before != after {
			t.Errorf("%s: differs from expected form=%q missing=%v\n%s", c.name, c.wantForm, c.wantMissing, page)
		}
	}
	status, identity := get("/identity?label_code=01")
	t.Logf("OBS identity?label_code=01: status=%d body=%s", status, identity)
	t.Logf("OBS form data-body from the generated page: %s", formBody)

	for _, c := range []struct {
		grant, key, changed string
		status              int
		code                string
	}{
		{"1", "1", "1", 200, ""},
		{"1", "01", "1", 200, ""},
		{"1", "+1", "1", 200, ""},
		{"1", "10", "", 403, "COMMAND_UNAUTHORIZED"},
		{"1", "010", "", 403, "COMMAND_UNAUTHORIZED"},
		{"1", " 1", "", 403, "COMMAND_UNAUTHORIZED"},
		{"10", "10", "10", 200, ""},
		{"10", "010", "10", 200, ""},
		{"10", "01", "", 403, "COMMAND_UNAUTHORIZED"},
		{"01", "01", "", 403, "COMMAND_UNAUTHORIZED"},
		{"01", "1", "", 403, "COMMAND_UNAUTHORIZED"},
	} {
		reset()
		grant(c.grant)
		// The body the page's form carries, with the key and the edited caption replaced.
		var body map[string]any
		if err := json.Unmarshal([]byte(formBody), &body); err != nil {
			t.Fatal(err)
		}
		body["label_code"], body["caption"] = c.key, "new"
		before := saRows(t, db, "label_code")
		got := shelfPost(t, "http://"+appAddress+update.Route, sessionKey, csrfIssuer, "editor", body)
		after := saRows(t, db, "label_code")
		want := before
		if c.changed != "" {
			want = strings.Replace(before, "("+c.changed+",draft,1,old)", "("+c.changed+",approved,2,new)", 1)
		}
		t.Logf("OBS grant label_code=%s key=%q: status=%d answer=%s before=%s after=%s", c.grant, c.key, got.status, strings.TrimSpace(got.raw), before, after)
		if got.status != c.status || got.answer.Code != c.code || after != want {
			t.Errorf("grant %s key %q: differs from expected %d %q changed=%q", c.grant, c.key, c.status, c.code, c.changed)
		}
	}
	if t.Failed() {
		t.Logf("host log:\n%s\napp log:\n%s", hostLog.String(), appLog.String())
	}
}

// Task 2: two-part key (a, b) through the normal Host over HTTP.
type saKey struct{ a, b string }

type saRule struct {
	rule string // resource after "sales.shelf_label/"
	want int    // index of the only row it may grant, -1 for none
}

func saComposite(t *testing.T, bInt bool, rows []saKey, rules []saRule, requests []saKey, wantFor func(rule saRule, req saKey) int) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.shelf_labels`) })
	root := shelfWorkspace(t, shelfShape{})
	saReplace(t, root, "semantic/sales/shelf.tei", "    attribute labelCode type sales.label_code\n",
		"    attribute a type sales.label_code\n    attribute b type sales.label_code\n")
	saReplace(t, root, "semantic/sales/shelf.tei", "    input label_code sales.label_code\n",
		"    input a sales.label_code\n    input b sales.label_code\n")
	bStorage, bSQL := "varchar", "varchar"
	if bInt {
		bStorage, bSQL = "int64", "bigint"
	}
	saReplace(t, root, "databases/sales-core/persistence/shelf-label.tei",
		"    column sales.shelf_label.label_code -> label_code storage varchar required\n",
		"    column sales.shelf_label.a -> a storage varchar required\n    column sales.shelf_label.b -> b storage "+bStorage+" required\n")
	saReplace(t, root, "databases/sales-core/persistence/shelf-label.tei",
		"    primary-key sales.shelf_label.label_code\n",
		"    primary-key sales.shelf_label.a\n    primary-key sales.shelf_label.b\n")
	saReplace(t, root, "applications/order-entry/patterns/shelf-label-record.tei",
		"item sales.shelf_label.label_code\n", "item sales.shelf_label.a\n        item sales.shelf_label.b\n")
	for _, p := range []string{"applications/order-entry/patterns/shelf-label-record.tei", "applications/order-entry/patterns/approve-shelf-label.tei"} {
		saReplace(t, root, p, "            input label_code sales.shelf_label.label_code\n",
			"            input a sales.shelf_label.a\n            input b sales.shelf_label.b\n")
	}
	reset := func() {
		saExec(t, db, `drop table if exists public.shelf_labels`,
			`create table public.shelf_labels (a varchar not null, b `+bSQL+` not null, status varchar not null, row_version bigint not null, primary key (a,b))`)
		for _, k := range rows {
			if _, err := db.Exec(`insert into public.shelf_labels values ($1,$2,'draft',1)`, k.a, k.b); err != nil {
				t.Fatal(err)
			}
		}
	}
	reset()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("workspace load: %v", err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", shelfOperation)
	if err != nil {
		t.Fatalf("derive declared update: %v", err)
	}
	t.Logf("OBS derived key=%v route=%s versioned=%v", update.Key, update.Route, update.Versioned)
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	base, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	address := freeLoopbackAddress(t)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"),
			"-legacy-authorization", authzPath,
			"-serve-read-from-db",
			"-declared-update-config", configPath,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the Host did not stop")
		}
	})
	var stderr bytes.Buffer
	waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)

	const order = `a collate "C", b::text collate "C"`
	for _, rule := range rules {
		if err := os.WriteFile(authzPath, base, 0o600); err != nil {
			t.Fatal(err)
		}
		appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, "sales.shelf_label/"+rule.rule)
		reset()
		t.Logf("OBS RULE %q rows before: %s", rule.rule, saRows(t, db, order))
		applied := 0
		for _, req := range requests {
			reset()
			before := saRows(t, db, order)
			got := shelfPost(t, "http://"+address+update.Route, sessionKey, csrfIssuer, "editor",
				map[string]any{"a": req.a, "b": req.b, "expectedVersion": "1", "workspaceRevision": revision})
			after := saRows(t, db, order)
			var changed string
			if err := db.QueryRow(`select coalesce(string_agg('(' || a || ' | ' || b || ')', ' '),'') from public.shelf_labels where status <> 'draft' or row_version <> 1`).Scan(&changed); err != nil {
				t.Fatal(err)
			}
			want := wantFor(rule, req)
			wantStatus, wantCode, wantChanged := 403, "COMMAND_UNAUTHORIZED", ""
			if want >= 0 {
				wantStatus, wantCode, wantChanged = 200, "", "("+rows[want].a+" | "+rows[want].b+")"
				applied++
			}
			t.Logf("OBS rule=%q req=(%q,%q): status=%d code=%q changed=%q expected=%d %q", rule.rule, req.a, req.b, got.status, got.answer.Code, changed, wantStatus, wantChanged)
			if got.status != wantStatus || got.answer.Code != wantCode || changed != wantChanged || (want < 0 && after != before) {
				t.Errorf("DIFF rule=%q req=(%q,%q): %s\n before=%s\n after=%s", rule.rule, req.a, req.b, got.raw, before, after)
			}
			if got.status == 200 {
				t.Logf("OBS   all rows after: %s", after)
			}
		}
		t.Logf("OBS RULE %q: expected applications=%d", rule.rule, applied)
	}
}

func TestSACompositeVarcharKey(t *testing.T) {
	rows := []saKey{
		0: {"x", "2"},
		1: {"x/b=2", "9"},
		2: {"x", "2/b=9"},
		3: {"x/y", "1"},
		4: {"x%2Fy", "1"},
		5: {"x", "y"},
		6: {"y", "x"},
		7: {"p%q", "r/s"},
		8: {"x", "y/b=1"},
	}
	rules := []saRule{
		{"a=x/y/b=1", -1},       // unescaped spelling of the slash row
		{"a=x%2Fy/b=1", 4},      // old-style literal
		{"escaped/a=x%2Fy/b=1", 3},
		{"a=x/b=2", 0},
		{"a=x/b=2/b=9", -1},     // ambiguous text of rows 1 and 2
		{"escaped/a=x%2Fb=2/b=9", 1},
		{"escaped/a=x/b=2%2Fb=9", 2},
		{"a=x/b=y", 5},          // part order
		{"a=y/b=x", 6},
		{"b=y/a=x", -1},
		{"a=p%q/b=r/s", -1},
		{"escaped/a=p%q/b=r%2Fs", -1}, // "%" not written %25
		{"escaped/a=p%25q/b=r%2Fs", 7},
		{"a=x/y/b=1/b=1", -1},
		{"escaped/a=x/b=y%2Fb=1", 8},
		{"escaped/a=x/b=2", -1}, // escaped name of a row with no slash
	}
	saComposite(t, false, rows, rules, rows, func(rule saRule, req saKey) int {
		if rule.want >= 0 && rows[rule.want] == req {
			return rule.want
		}
		return -1
	})
}

func TestSACompositeInt64Part(t *testing.T) {
	rows := []saKey{0: {"x", "1"}, 1: {"x/y", "1"}, 2: {"x%2Fy", "1"}, 3: {"x", "10"}, 4: {"x/y", "10"}}
	rules := []saRule{
		{"a=x/b=1", 0},
		{"a=x/b=01", -1},
		{"a=x/y/b=1", -1},
		{"a=x%2Fy/b=1", 2},
		{"escaped/a=x%2Fy/b=1", 1},
		{"escaped/a=x%2Fy/b=01", -1},
	}
	requests := append(append([]saKey{}, rows...), saKey{"x", "01"}, saKey{"x/y", "01"}, saKey{"x%2Fy", "01"}, saKey{"x", "010"})
	saComposite(t, true, rows, rules, requests, func(rule saRule, req saKey) int {
		canonical := req
		canonical.b = strings.TrimPrefix(req.b, "0")
		if rule.want >= 0 && rows[rule.want] == canonical {
			return rule.want
		}
		return -1
	})
}
