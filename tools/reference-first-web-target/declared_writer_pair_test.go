//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// writerProbe drives an actual generated application through a relay to one of
// two normal Host processes. The independent SQL connections never use the
// application's writer selection or read route.
type writerProbe struct {
	changeAccount                                                       func(*testing.T, string)
	oidc                                                                map[string]string
	reboundHost, deniedHost, outOfScopeHost                             string
	appURL, route, selectedHost, otherHost, selectedWriter, otherWriter string
	selectedDB, otherDB                                                 *sql.DB
	target                                                              atomic.Value
	drop                                                                atomic.Bool
	dropped, attempts                                                   atomic.Int64
	relogin                                                             func() http.Header
	headers, peerHeaders                                                http.Header
	lookupResults                                                       chan string
	assertDB                                                            func(int)
}

// Run with bash tools/reference-first-web-target/run-writer-pair.sh.
func TestGeneratedWriterPair(t *testing.T) {
	if os.Getenv("TEI_TEST_WRITER_PAIR") == "" {
		t.Skip("run with run-writer-pair.sh and disposable PostgreSQL")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "tei_fixture" || os.Getenv("PGHOST") != "127.0.0.1" || os.Getenv("PGPASSWORD") == "" {
		t.Fatal("requires disposable pair")
	}
	// Only the test coordinator may administer the disposable realm.
	secret := os.Getenv("TEI_OIDC_FIXTURE_SECRET")
	t.Setenv("TEI_OIDC_FIXTURE_SECRET", "")
	changeAccount := func(t *testing.T, action string) { t.Helper(); changeKeycloakAccount(t, action, secret) }
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	build := func(pkg string) string {
		binary := filepath.Join(t.TempDir(), "binary")
		cmd := exec.Command("go", "build", "-o", binary, pkg)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, out)
		}
		return binary
	}
	hostBinary, cli := build("./tools/reference-first-web-target"), build("./cmd/tei")
	for _, scenario := range []string{"forward", "reverse", "legacy"} {
		t.Run(scenario, func(t *testing.T) { runWriterPair(t, scenario, hostBinary, cli, changeAccount) })
	}
}
func dualWriterWorkspace(t *testing.T, legacy bool) string {
	t.Helper()
	root := normalStartWorkspace(t)
	read := func(rel string) string {
		b, e := os.ReadFile(filepath.Join(root, rel))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	put := func(rel, txt string) {
		path := filepath.Join(root, rel)
		if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(txt), 0644); e != nil {
			t.Fatal(e)
		}
	}
	add := func(path, tail string) {
		body := strings.TrimSpace(read(path))
		if !strings.HasSuffix(body, "}") {
			t.Fatal("fixture syntax")
		}
		put(path, strings.TrimSuffix(body, "}")+tail+"}\n")
	}
	const a = "databases/sales-core/"
	const b = "databases/other-core/"
	for _, rel := range []string{"database.tei", "persistence/order.tei", "persistence/order-line.tei", "relation-storage/order-line.tei", "query-realizations/order-line-find-by-order.tei", "query-realizations/order-line-find-by-order.sql"} {
		put(b+rel, strings.ReplaceAll(read(a+rel), "sales_core", "other_core"))
	}
	put(b+"contracts/order-line.tei", `contract other_core.order_line v1.0 {
    read sales.order_line
    write sales.order_line.unit_price
    query find_by_order {
        input order_id type sales.order_id
        result sales.order_line many
    }
}
`)
	add("applications/order-entry/application.tei", `
    database other {
        target other_core
        access read-write
        requires {
            contract other_core.order_line ^1
        }
    }
`)
	for env, instance := range map[string]string{"development": "dev", "production": "prod"} {
		add("environments/"+env+"/environment.tei", `
    database-instance other_core.`+instance+` {
        definition other_core
        provider postgres
    }
    bind order_entry.other -> other_core.`+instance+`
`)
	}
	const bindings = "environments/development/contract-query-executors/"
	put(bindings+"other-line.tei", strings.ReplaceAll(read(bindings+"order-line-find-by-order.tei"), "sales_core", "other_core"))
	if legacy {
		rebind := func(rel string, replacements ...string) {
			put(b+rel, strings.NewReplacer(replacements...).Replace(read(b+rel)))
		}
		rebind("persistence/order-line.tei", "table public.order_lines", "table public.legacy_items", " -> order_line_id ", " -> legacy_line_id ")
		rebind("relation-storage/order-line.tei", " -> order_id ", " -> legacy_order_id ")
		rebind("query-realizations/order-line-find-by-order.tei", "column order_line_id ->", "column legacy_line_id ->")
		rebind("query-realizations/order-line-find-by-order.sql", "order_line_id", "legacy_line_id", "FROM public.order_lines", "FROM public.legacy_items", "WHERE order_id =", "WHERE legacy_order_id =")
	}
	return root
}

func readLineFromApp(t *testing.T, addr, want string) (price, version string, keys []string) {
	t.Helper()
	body, status := scopeGet(t, "http://"+addr+"/identity?order_id=1001")
	if status != 200 {
		t.Fatalf("identity answered %d: %s", status, body)
	}
	var rows struct {
		Rows []struct {
			Key []struct {
				Attribute string
				Value     *string
			} `json:"key"`
			Values []struct {
				Attribute string
				Value     *string
			} `json:"values"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows.Rows {
		key := ""
		for _, k := range row.Key {
			if strings.EqualFold(k.Attribute, "sales.order_line.order_line_id") && k.Value != nil {
				key = *k.Value
			}
		}
		keys = append(keys, key)
		if key != want {
			continue
		}
		for _, v := range row.Values {
			if v.Value == nil {
				continue
			}
			switch strings.ToLower(v.Attribute) {
			case "sales.order_line.unit_price":
				price = *v.Value
			case "sales.order_line.version":
				version = *v.Value
			}
		}
	}
	return price, version, keys
}

func scopeGet(t *testing.T, url string) (string, int) {
	t.Helper()
	r, e := (&http.Client{Timeout: 30 * time.Second}).Get(url)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	b, e := io.ReadAll(r.Body)
	if e != nil {
		t.Fatal(e)
	}
	return string(b), r.StatusCode
}

func openWriterDB(t *testing.T, name string, legacy bool) *sql.DB {
	db, e := sql.Open("pgx", "dbname="+name)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	var actual, marker string
	if e = db.QueryRow("select current_database(), token from public.writer_pair").Scan(&actual, &marker); e != nil || actual != name || marker != os.Getenv("TEI_TEST_WRITER_PAIR") {
		t.Fatal("disposable marker mismatch")
	}
	normalStartLineTables(t, db)
	ddl, e := saveunit.ReceiptTableDDL("public.tei_update_receipts")
	if e != nil {
		t.Fatal(e)
	}
	ddl += "; ALTER TABLE public.tei_update_receipts ADD COLUMN IF NOT EXISTS resume_request bytea"
	ddl += "; ALTER TABLE public.tei_update_receipts ADD COLUMN IF NOT EXISTS pending_owner text"
	if _, e = db.Exec(ddl); e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`create table writer_audit(id bigserial primary key,prior_price numeric,price numeric,version bigint);
  create function capture_writer() returns trigger as $$ begin
    insert into writer_audit(prior_price,price,version) values(old.unit_price,new.unit_price,new.row_version); return new;
  end $$ language plpgsql;
  create trigger capture after update on order_lines for each row execute function capture_writer();`)
	if e != nil {
		t.Fatal(e)
	}
	if legacy {
		_, e = db.Exec(`alter table public.order_lines rename to legacy_items;
    alter table public.legacy_items rename column order_line_id to legacy_line_id;
    alter table public.legacy_items rename column order_id to legacy_order_id;`)
		if e != nil {
			t.Fatal(e)
		}
		t.Log("B physical table=public.legacy_items key=legacy_line_id parent=legacy_order_id")
	}
	return db
}

func runWriterPair(t *testing.T, scenario, hostBinary, cli string, changeAccount func(*testing.T, string)) {
	legacy := scenario == "legacy"
	selectedName, otherName := "tei_fixture_"+scenario+"_a", "tei_fixture_"+scenario+"_b"
	selectedWriter, otherWriter := "development/sales/sales_core.order_line", "development/other/other_core.order_line"
	reader := "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	if scenario != "forward" {
		selectedName, otherName = otherName, selectedName
		selectedWriter, otherWriter = otherWriter, selectedWriter
		reader = "other_core/other_core.order_line/find_by_order/sql/postgres"
	}
	selectedDB, otherDB := openWriterDB(t, selectedName, legacy), openWriterDB(t, otherName, false)
	p := &writerProbe{changeAccount: changeAccount, selectedDB: selectedDB, otherDB: otherDB, selectedWriter: selectedWriter, otherWriter: otherWriter, lookupResults: make(chan string, 8)}
	base := []string{
		"1|1001|1|A-100|2.00|100.00||v1", "2|1001|2|B-200|0.00|250.00||v1", "3|1001|2|C-300|5.00|0.00||v1",
		"4|1002|1|A-100|3.00|100.00||v1", "5|1002|2|B-200|12.00|250.00||v1",
		"order|1001|draft|12500.00|v1", "order|1002|draft|8300.00|v1", "order|1003|draft|6200.00|v1",
	}
	assertDB := func(db *sql.DB, count int) {
		t.Helper()
		want := append([]string{}, base...)
		if count == 1 {
			want[2] = "3|1001|2|C-300|5.00|25.00||v2"
		}
		if count == 2 {
			want[2] = "3|1001|2|C-300|5.00|35.00||v3"
		}
		var got []string
		if legacy && db == selectedDB {
			got = legacyWriterSnapshot(t, db)
		} else {
			got = normalStartSnapshot(t, db)
		}
		var n int
		var name string
		if e := db.QueryRow("select current_database(),count(*) from writer_audit").Scan(&name, &n); e != nil {
			t.Fatal(e)
		}
		if n != count || !reflect.DeepEqual(got, want) {
			t.Fatalf("DB=%s got=%v want=%v audit=%d want=%d", name, got, want, n, count)
		}
		t.Logf("independent DB=%s key3=%s updates=%d; other 4 lines + 3 order projections unchanged", name, got[2], n)
	}

	p.assertDB = func(count int) { t.Helper(); assertDB(selectedDB, count); assertDB(otherDB, 0) }
	p.assertDB(0)
	root := dualWriterWorkspace(t, legacy)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", normalStartOperationID); err == nil {
		t.Fatal("ambiguous write accepted without selection")
	}
	selected, err := operations.SelectUpdateWriter(loaded.World, "order_entry", normalStartOperationID, selectedWriter)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(selected, "order_entry", normalStartOperationID)
	if err != nil {
		t.Fatal(err)
	}
	p.route = update.Route
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	// Give a second, distinct subject the same editor grants in this temporary
	// fixture. Its request must get past authorization but not see our attempts.
	rawUsers, err := os.ReadFile(legacyFixturePath(t, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	var accounts struct {
		Schema string           `json:"schema"`
		Users  []map[string]any `json:"users"`
	}
	if err := json.Unmarshal(rawUsers, &accounts); err != nil {
		t.Fatal(err)
	}
	for _, user := range accounts.Users {
		if user["subject_id"] == "subject-order-viewer" {
			user["role_code"] = "ORDER_EDITOR"
		}
	}
	usersPath := filepath.Join(t.TempDir(), "users.json")
	rawUsers, err = json.Marshal(accounts)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(usersPath, rawUsers, 0600); err != nil {
		t.Fatal(err)
	}
	sessionHeaders := func(subject string) http.Header {
		t.Helper()
		request := &http.Request{Header: http.Header{}}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, subject))
		issued, err := csrfIssuer.Issue(webcomposition.Principal{
			ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
			Subject: subject, PrincipalID: "principal-" + subject,
		})
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(issued.Cookie)
		request.Header.Set("X-CSRF-Token", issued.Token)
		return request.Header
	}
	p.headers = sessionHeaders("editor")
	rawConfig, e := os.ReadFile(configPath)
	if e != nil {
		t.Fatal(e)
	}
	start := func(writer, expected, dsn, mismatch, scope, grants string) string {

		address := freeLoopbackAddress(t)
		var cfg map[string]any
		if e := json.Unmarshal(rawConfig, &cfg); e != nil {
			t.Fatal(e)
		}
		cfg["writer"] = writer
		cfg["scopeOrderId"] = scope
		cfg["writerDatabase"] = expected
		source := selectedDB
		if expected == otherName {
			source = otherDB
		}
		var systemID string
		if e := source.QueryRow("select system_identifier::text from pg_catalog.pg_control_system()").Scan(&systemID); e != nil || systemID == "" {
			t.Fatal("cannot identify DB system", e)
		}
		if mismatch == "other server" {
			if systemID == "1" {
				systemID = "2"
			} else {
				systemID = "1"
			}
		}
		cfg["writerSystemId"] = systemID
		c, e := json.Marshal(cfg)
		if e != nil {
			t.Fatal(e)
		}
		configPath := filepath.Join(t.TempDir(), "writer.json")
		if e := os.WriteFile(configPath, c, 0600); e != nil {
			t.Fatal(e)
		}
		host := exec.Command(hostBinary,
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", usersPath,
			"-legacy-authorization", grants,
			"-serve-read-from-db",
			"-declared-update-config", configPath,
		)
		host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+dsn)
		var hostStderr bytes.Buffer
		host.Stderr = &hostStderr
		if err := host.Start(); err != nil {
			t.Fatalf("start the normal reference Host CLI: %v", err)
		}

		stopped := make(chan error, 1)
		go func() { stopped <- host.Wait(); close(stopped) }()
		t.Cleanup(func() { _ = host.Process.Kill(); <-stopped })
		deadline := time.After(30 * time.Second)
		for {
			select {
			case e := <-stopped:
				if mismatch != "" && e != nil && strings.Contains(hostStderr.String(), "WRITER_TARGET_MISMATCH") {
					t.Logf("Host startup refused %s: WRITER_TARGET_MISMATCH", mismatch)
					return ""
				}
				t.Fatalf("unexpected startup exit writer=%s, error=%v: %s", writer, e, hostStderr.String())
			case <-deadline:
				t.Fatalf("timeout starting %s", writer)
			case <-time.After(75 * time.Millisecond):
				resp, err := (&http.Client{Timeout: time.Second}).Get("http://" + address + "/healthz")
				if err == nil {
					resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						return "http://" + address
					}
				}
			}
		}
	}

	p.selectedHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", authzPath)
	p.otherHost = start(otherWriter, otherName, "dbname="+otherName, "", "1001", authzPath)
	for _, negative := range []struct{ name, dsn string }{
		{"wrong database", "dbname=" + otherName},
		{"other server", "dbname=" + selectedName},
		{"read-only session", "dbname=" + selectedName + " default_transaction_read_only=on"},
	} {
		if start(selectedWriter, selectedName, negative.dsn, negative.name, "1001", authzPath) != "" {
			t.Fatalf("Host accepted %s", negative.name)
		}
		p.assertDB(0)
	}
	p.target.Store(p.otherHost)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		save := r.URL.Path == p.route
		if save {
			p.attempts.Add(1)
		} else if r.URL.Path != p.route+"/result" {
			t.Errorf("unexpected route %s", r.URL.Path)
			http.Error(w, "unexpected", 404)
			return
		}
		if got := r.Header.Values("X-Tei-Writer"); len(got) != 1 || got[0] != selectedWriter {
			t.Errorf("generated writer must replace caller header, got %v", got)
		}
		req, e := http.NewRequest(r.Method, p.target.Load().(string)+r.URL.RequestURI(), r.Body)
		if e != nil {
			t.Error(e)
			http.Error(w, "request", 500)
			return
		}
		req.Header = r.Header.Clone()
		resp, e := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if e != nil {
			t.Error(e)
			http.Error(w, "forward", 500)
			return
		}
		defer resp.Body.Close()
		data, e := io.ReadAll(resp.Body)
		if e != nil {
			t.Error(e)
			return
		}
		var reply webcomposition.DeclaredUpdateAnswer
		if e = json.Unmarshal(data, &reply); e != nil && resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			t.Error(e)
			http.Error(w, "unexpected response", 500)
			return
		}
		if !save {
			if r.Header.Get("X-Tei-Lookup") != "1" {
				t.Error("result requests need lookup marker")
			}
			result := reply.Code
			if reply.Status == "pending" || reply.Status == "acknowledged" {
				result = reply.Status
				if reply.Status == "acknowledged" && (r.Header.Get("X-Tei-Attempt") == "" || r.Header.Get("X-Tei-Attempt") != resp.Header.Get("X-Tei-Attempt")) {
					t.Error("acknowledgment does not match attempt")
				}
			}
			select {
			case p.lookupResults <- fmt.Sprintf("%d %s", resp.StatusCode, result):
			default:
				t.Error("unexpected repeated lookup")
			}
		}
		t.Logf("normal Host reply HTTP %d status=%s", resp.StatusCode, reply.Status)
		if save && p.drop.Load() {
			if r.Header.Get("X-Tei-Resume-Required") != "2" {
				t.Error("browser save must support pending discovery")
			}
			if resp.StatusCode != 200 || reply.Status != "applied" {
				t.Error("response was not an applied result")
			}
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			p.dropped.Add(1)
			_ = conn.Close()
			return
		}
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(data)
	}))
	defer relay.Close()
	address := strings.TrimPrefix(relay.URL, "http://")
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/normal-command-proof",
		"-reader", reader,
		"-operation", normalStartOperationID, "-writer", selectedWriter, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target -operation: %v\n%s", err, out)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("normal tei target did not answer an OK envelope: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatalf("read the CLI-generated binary: %v", err)
	}
	appBinary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(appBinary, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN=dbname="+selectedName,
		"TEI_TARGET_HOST_URL=http://"+address,
	)
	app.Stderr = os.Stderr
	if err := app.Start(); err != nil {
		t.Fatalf("start the CLI-generated binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	t.Logf("fixed generated binary sha256=%x route=%s", sha256.Sum256(generated), update.Route)
	read := func(price, version string) map[string]any {
		p, v, keys := readLineFromApp(t, appAddress, "3")
		if p != price || v != version || len(keys) != 3 {
			t.Fatalf("GET identity %s,%s,%v", p, v, keys)
		}
		t.Logf("GET identity order=1001 key=3 price=%s version=%s", p, v)
		return map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": p}, "expectedVersion": v}
	}
	p.appURL = "http://" + appAddress
	p.peerHeaders = sessionHeaders("viewer")
	post := func(headers http.Header, body map[string]any, status int, want, code string) {
		t.Helper()
		before := p.attempts.Load()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		request.Header = headers.Clone()
		request.Header.Set("X-Tei-Writer", otherWriter)
		response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		rawResponse, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		var answer webcomposition.DeclaredUpdateAnswer
		_ = json.Unmarshal(rawResponse, &answer)

		if code != "" && answer.Code != code {
			t.Fatalf("want %s got %+v", code, answer)
		}
		t.Logf("generated HTTP %d status=%s code=%s", response.StatusCode, answer.Status, answer.Code)
		if response.StatusCode != status || answer.Status != want || p.attempts.Load() != before+1 {
			t.Fatalf("unexpected result %d %+v", response.StatusCode, answer)
		}
	}
	body := read("0", "1")
	post(p.headers, body, 409, "rejected", "WRITER_MISMATCH")
	p.assertDB(0)
	p.target.Store(p.selectedHost)
	post(p.headers, body, 200, "applied", "")
	p.assertDB(1)
	read("25", "2")
	// Conflict (not forbidden) proves the peer has write access to this row.
	post(p.peerHeaders, body, 409, "rejected", "SAVE_EXPECTED_STATE_CONFLICT")
	p.assertDB(1)
	// Force the receipt insert to fail after a valid UPDATE. Even the audit
	// trigger must roll back. This control uses a separate attempt.
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts add constraint refuse_receipts check (false)"); err != nil {
		t.Fatal(err)
	}
	probe := read("25", "2")
	probe["unit_price"] = "31"
	raw, err := json.Marshal(probe)
	if err != nil {
		t.Fatal(err)
	}
	failed, err := http.NewRequest("POST", p.appURL+p.route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	failed.Header = p.headers.Clone()
	failed.Header.Set("X-Tei-Attempt", strings.Repeat("a", 32))
	failed.Header.Set("X-Tei-Resume-Required", "1")
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(failed)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode < 400 {
		t.Fatal("confirmed a save without its receipt")
	}
	// Sequence increments survive abort. Prove the UPDATE reached the trigger
	// before the receipt failure, ruling out a pre-write refusal.
	var sequence int
	if err := p.selectedDB.QueryRow("select last_value from public.writer_audit_id_seq").Scan(&sequence); err != nil || sequence != 2 {
		t.Fatalf("receipt failure did not exercise rollback: audit sequence=%d err=%v", sequence, err)
	}
	p.assertDB(1)
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts drop constraint refuse_receipts"); err != nil {
		t.Fatal(err)
	}
	t.Logf("receipt failure: HTTP %d, price and audit rolled back", response.StatusCode)
	// Simulate a deployment with the previous schema. The Host must refuse
	// a resumable save before the UPDATE, even if an ordinary save could run.
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts rename column resume_request to old_column"); err != nil {
		t.Fatal(err)
	}
	unavailable, err := http.NewRequest("POST", p.appURL+p.route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	unavailable.Header = failed.Header.Clone()
	unavailable.Header.Set("X-Tei-Attempt", strings.Repeat("b", 32))
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(unavailable)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected unknown from unavailable Host, got %d", res.StatusCode)
	}
	if err := p.selectedDB.QueryRow("select last_value from public.writer_audit_id_seq").Scan(&sequence); err != nil || sequence != 2 {
		t.Fatalf("update reached trigger without resume column: sequence=%d err=%v", sequence, err)
	}
	p.assertDB(1)
	t.Log("missing resume column: refused before UPDATE")
	if _, err := p.selectedDB.Exec("alter table public.tei_update_receipts rename column old_column to resume_request"); err != nil {
		t.Fatal(err)
	}
	// The protocol controls above use the original EdDSA setup. In the
	// Keycloak lane every Host used from the first browser save onward
	// instead verifies ID tokens from the disposable realm.
	if os.Getenv("TEI_OIDC_ISSUER") != "" {
		rawConfig = p.startOIDC(t, configPath)
		p.selectedHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", authzPath)
		p.otherHost = start(otherWriter, otherName, "dbname="+otherName, "", "1001", authzPath)
		p.target.Store(p.selectedHost)
	}
	// Reusing a writer identifier after deployment must not move the
	// authority to confirm a save. A copied receipt alone does not suffice.
	if !legacy {
		p.reboundHost = start(selectedWriter, otherName, "dbname="+otherName, "", "1001", authzPath)
	}
	p.deniedHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1001", legacyFixturePath(t, "authorization.json"))
	p.outOfScopeHost = start(selectedWriter, selectedName, "dbname="+selectedName, "", "1002", authzPath)
	p.relogin = func() http.Header { return sessionHeaders("editor") }
	checkWriterRecovery(t, p)
	read("35", "3")
	p.assertDB(2)
	if p.attempts.Load() != 6 || p.dropped.Load() != 1 {
		t.Fatalf("unexpected writes=%d or lost replies=%d", p.attempts.Load(), p.dropped.Load())
	}
}
func legacyWriterSnapshot(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var out []string
	rows, err := db.Query(`select legacy_line_id||'|'||legacy_order_id||'|'||line_number||'|'||item_code||'|'||quantity::numeric(12,2)||'|'||unit_price::numeric(12,2)||'|'||coalesce(shipped_on::text,'')||'|v'||row_version from public.legacy_items order by legacy_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	rows.Close()
	orders, err := db.Query(`select 'order|'||order_id||'|'||status||'|'||total_amount::numeric(12,2)||'|v'||row_version from public.orders order by order_id`)
	if err != nil {
		t.Fatal(err)
	}
	for orders.Next() {
		var line string
		if err := orders.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	orders.Close()
	return out
}
