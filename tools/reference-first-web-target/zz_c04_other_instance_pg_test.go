//go:build !tei_order_only && !tei_repair_only

package main

// Verification only (PR 9431, not for merge). Two PostgreSQL clusters, A and B,
// hold the same database name, tables, keys and versions. They are two instances
// of one database definition. Public synthetic data only.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

const c04Writer = "development/sales/sales_core.order_line"

func c04DB(t *testing.T, env string) (*sql.DB, string, string) {
	t.Helper()
	dsn := os.Getenv(env)
	if dsn == "" {
		t.Skip(env + " is unset")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var id string
	if err := db.QueryRow("select system_identifier::text from pg_catalog.pg_control_system()").Scan(&id); err != nil {
		t.Fatal(err)
	}
	normalStartLineTables(t, db)
	return db, dsn, id
}

func c04Workspace(t *testing.T) string {
	t.Helper()
	root := normalStartWorkspace(t)
	path := filepath.Join(root, "environments", "development", "environment.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(raw), "    database-instance master_data.dev {", "    database-instance sales_core.second {\n        definition sales_core\n        provider postgres\n    }\n\n    database-instance master_data.dev {", 1)
	text = strings.Replace(text, "bind order_entry.sales -> sales_core.dev", "bind order_entry.sales -> sales_core.second", 1)
	if strings.Count(text, "sales_core.second") != 2 {
		t.Fatal("the environment fixture changed")
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	// DSH-04 scratch addition: the selected instance needs its own declared
	// PostgreSQL executor binding for the order-line read.
	bindingPath := filepath.Join(root, "environments", "development", "contract-query-executors", "order-line-find-by-order-second.tei")
	binding := `contract-query-executor-binding {
    environment development
    instance sales_core.second
    database sales_core
    contract sales_core.order_line
    query find_by_order
    executor database.query.postgres
}
`
	if err := os.WriteFile(bindingPath, []byte(binding), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

var c04Build struct {
	sync.Once
	dir string
	err error
	out []byte
}

func c04Binaries(t *testing.T) (string, string) {
	t.Helper()
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	c04Build.Do(func() {
		if c04Build.dir, c04Build.err = os.MkdirTemp("", "c04"); c04Build.err != nil {
			return
		}
		for name, pkg := range map[string]string{"tei.exe": "./cmd/tei", "host.exe": "./tools/reference-first-web-target"} {
			cmd := exec.Command("go", "build", "-o", filepath.Join(c04Build.dir, name), pkg)
			cmd.Dir = repo
			if c04Build.out, c04Build.err = cmd.CombinedOutput(); c04Build.err != nil {
				return
			}
		}
	})
	if c04Build.err != nil {
		t.Fatalf("build: %v\n%s", c04Build.err, c04Build.out)
	}
	return filepath.Join(c04Build.dir, "tei.exe"), filepath.Join(c04Build.dir, "host.exe")
}

type c04App struct {
	url  string
	key  ed25519.PrivateKey
	csrf webcomposition.CSRFIssuer
}

// c04Generate runs the normal CLI and returns an executable.
func c04Generate(t *testing.T, root string) string {
	t.Helper()
	cli, _ := c04Binaries(t)
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target", "-workspace", root, "-out", dest, "-module", "example.com/c04",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-writer", c04Writer, "-build", "-no-checkout").CombinedOutput()
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err != nil || json.Unmarshal(out, &envelope) != nil || !envelope.OK {
		t.Fatalf("generate: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(bin, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	return bin
}

func c04Start(t *testing.T, root, readerDSN, writerDSN, writerSystemID string, readerEnv ...string) c04App {
	t.Helper()
	_, hostBin := c04Binaries(t)
	appBin := c04Generate(t, root)
	configPath, authzPath, key, csrf := normalStartCommandConfig(t, root)
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	config["writer"], config["writerDatabase"], config["writerSystemId"] = c04Writer, "tei_fixture", writerSystemID
	raw, _ = json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(name string, cmd *exec.Cmd, env ...string) {
		cmd.Env = append(os.Environ(), env...)
		var log bytes.Buffer
		cmd.Stdout, cmd.Stderr = &log, &log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			if t.Failed() {
				t.Logf("%s log:\n%s", name, log.String())
			}
		})
	}
	hostAddr, appAddr := freeLoopbackAddress(t), freeLoopbackAddress(t)
	run("host", exec.Command(hostBin, "-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddr,
		"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", configPath), "TEI_WEB_READ_PG_DSN="+writerDSN)
	normalStartWaitHTTP(t, "http://"+hostAddr+"/healthz", 25*time.Second)
	run("app", exec.Command(appBin, "-serve"), append([]string{"TEI_TARGET_ADDR=" + appAddr,
		"TEI_TARGET_PG_DSN=" + readerDSN, "TEI_TARGET_HOST_URL=http://" + hostAddr}, readerEnv...)...)
	normalStartWaitHTTP(t, "http://"+appAddr+"/healthz", 20*time.Second)
	return c04App{url: "http://" + appAddr, key: key, csrf: csrf}
}

func (a c04App) read(t *testing.T) (int, string) {
	t.Helper()
	response, err := http.Get(a.url + "/identity?order_id=1001")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(raw)
}

func (a c04App) save(t *testing.T, price, expected, version string) (int, webcomposition.DeclaredUpdateAnswer) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"order_line_id": "3", "unit_price": price,
		"expected": map[string]string{"unit_price": expected}, "expectedVersion": version})
	request, err := http.NewRequest(http.MethodPost, a.url+"/order-lines/unit-price", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, a.key, "editor"))
	issued, err := a.csrf.Issue(webcomposition.Principal{ProviderID: normalStartHostProvider,
		Issuer: normalStartHostIssuer, Subject: "editor", PrincipalID: "principal-editor"})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := (&http.Client{Timeout: 40 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var answer webcomposition.DeclaredUpdateAnswer
	body, _ := io.ReadAll(response.Body)
	_ = json.Unmarshal(body, &answer)
	return response.StatusCode, answer
}

func c04Line3(t *testing.T, db *sql.DB) string {
	t.Helper()
	for _, line := range normalStartSnapshot(t, db) {
		if strings.HasPrefix(line, "3|") {
			return line
		}
	}
	t.Fatal("line 3 is missing")
	return ""
}

// The Host's writer checks all hold in every case; only the reader's cluster and
// what B holds differ. The outcomes are logged, and asserted as measured facts.
func TestC04ReaderOnAnotherInstanceOfTheSameDefinition(t *testing.T) {
	for _, tc := range []struct {
		name, changeB string
		readerIsB     bool
		readerEnv     []string
		applied       bool
	}{
		{"control: reader and writer on B", `update public.order_lines set quantity = 500 where order_line_id = 3`, true, nil, true},
		{"reader A, B differs outside the edited value", `update public.order_lines set quantity = 500, item_code = 'Z-999' where order_line_id = 3`, false, nil, true},
		{"the same, with TEI_TARGET_PG_DATABASE", `update public.order_lines set quantity = 500, item_code = 'Z-999' where order_line_id = 3`, false, []string{"TEI_TARGET_PG_DATABASE=tei_fixture"}, true},
		{"reader A, B differs in the edited value", `update public.order_lines set unit_price = 7 where order_line_id = 3`, false, nil, false},
		{"reader A, B differs in the version", `update public.order_lines set row_version = 2 where order_line_id = 3`, false, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, dsnA, idA := c04DB(t, "C04_PG_A")
			b, dsnB, idB := c04DB(t, "C04_PG_B")
			if idA == idB {
				t.Fatal("A and B must be two clusters")
			}
			if _, err := b.Exec(tc.changeB); err != nil {
				t.Fatal(err)
			}
			beforeA, beforeB := normalStartSnapshot(t, a), normalStartSnapshot(t, b)
			lineB := c04Line3(t, b)
			reader := dsnA
			if tc.readerIsB {
				reader = dsnB
			}
			app := c04Start(t, c04Workspace(t), reader, dsnB, idB, tc.readerEnv...)
			readStatus, shown := app.read(t)
			if readStatus != 200 {
				t.Fatalf("read: %d %s", readStatus, shown)
			}
			if got := strings.Contains(shown, "500"); got != tc.readerIsB {
				t.Fatalf("the screen's rows do not come from the expected cluster: %s", shown)
			}
			status, answer := app.save(t, "25", "0", "1")
			t.Logf("RESULT %s | save %d %s %s | A %s | B %s -> %s", tc.name, status, answer.Status, answer.Code, c04Line3(t, a), lineB, c04Line3(t, b))
			if strings.Join(normalStartSnapshot(t, a), "\n") != strings.Join(beforeA, "\n") {
				t.Fatal("A changed")
			}
			changed := strings.Join(normalStartSnapshot(t, b), "\n") != strings.Join(beforeB, "\n")
			if changed != tc.applied || (answer.Status == "applied") != tc.applied || (status == 200) != tc.applied {
				t.Fatalf("applied: want %t, got status %d answer %+v changed %t", tc.applied, status, answer, changed)
			}
		})
	}
}

// c04Proxy forwards to one of two servers, and can be moved while it runs.
type c04Proxy struct {
	sync.Mutex
	target string
	open   []net.Conn
	dials  int
}

func (p *c04Proxy) move(target string, drop bool) {
	p.Lock()
	defer p.Unlock()
	p.target = target
	if drop {
		for _, c := range p.open {
			_ = c.Close()
		}
		p.open = nil
	}
}

func c04StartProxy(t *testing.T, dsn string) (*c04Proxy, string) {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &c04Proxy{target: u.Host}
	t.Cleanup(func() { _ = l.Close(); p.move("", true) })
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			p.Lock()
			out, err := net.Dial("tcp", p.target)
			if err != nil {
				p.Unlock()
				_ = in.Close()
				continue
			}
			p.open = append(p.open, in, out)
			p.dials++
			p.Unlock()
			go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
			go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
		}
	}()
	u.Host = l.Addr().String()
	return p, u.String()
}

func c04Host(t *testing.T, dsn string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}

// The Host starts on A. Its next physical connection reaches B, which has the
// same database name, rows and versions. The save must not reach B, and the Host
// must work again, without a restart, when A is back.
func TestC04WriterConnectionReplacedByAnotherCluster(t *testing.T) {
	a, dsnA, idA := c04DB(t, "C04_PG_A")
	b, dsnB, _ := c04DB(t, "C04_PG_B")
	proxy, through := c04StartProxy(t, dsnA)
	app := c04Start(t, c04Workspace(t), dsnA, through, idA)
	if status, answer := app.save(t, "25", "0", "1"); status != 200 {
		t.Fatalf("control on A: %d %+v", status, answer)
	}
	// B gets the row A now has, so that only the cluster can tell them apart.
	if _, err := b.Exec(`update public.order_lines set unit_price = 25, row_version = 2 where order_line_id = 3`); err != nil {
		t.Fatal(err)
	}
	beforeA, beforeB := normalStartSnapshot(t, a), normalStartSnapshot(t, b)
	proxy.move(c04Host(t, dsnB), true)
	status, answer := app.save(t, "35", "25", "2")
	t.Logf("RESULT moved to B | save %d %s %s | A %s | B %s", status, answer.Status, answer.Code, c04Line3(t, a), c04Line3(t, b))
	if status == 200 || strings.Join(normalStartSnapshot(t, a), "\n") != strings.Join(beforeA, "\n") ||
		strings.Join(normalStartSnapshot(t, b), "\n") != strings.Join(beforeB, "\n") {
		t.Fatalf("the save must be refused with both databases unchanged: %d %+v", status, answer)
	}
	proxy.move(c04Host(t, dsnA), true)
	status, answer = app.save(t, "35", "25", "2")
	t.Logf("RESULT back on A | save %d %s %s | A %s | B %s", status, answer.Status, answer.Code, c04Line3(t, a), c04Line3(t, b))
	if status != 200 || strings.Join(normalStartSnapshot(t, b), "\n") != strings.Join(beforeB, "\n") {
		t.Fatalf("the Host must recover on A: %d %+v", status, answer)
	}
}

// The pool's own reuse: one connection, used, then made unfit before the next use.
func TestC04WriterPoolChecksEveryReuse(t *testing.T) {
	_, dsnA, idA := c04DB(t, "C04_PG_A")
	_, dsnB, _ := c04DB(t, "C04_PG_B")
	proxy, through := c04StartProxy(t, dsnA)
	db, err := openDeclaredWriter(through, "tei_fixture", idA)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	pid := func() (out int, readOnly string, err error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err = db.QueryRowContext(ctx, `select pg_backend_pid(), current_setting('transaction_read_only')`).Scan(&out, &readOnly)
		return
	}
	first, _, err := pid()
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := pid()
	if err != nil || again != first {
		t.Fatalf("control: a fit connection is reused: %d %d %v", first, again, err)
	}
	if _, err := db.Exec(`set default_transaction_read_only = on`); err != nil {
		t.Fatal(err)
	}
	next, readOnly, err := pid()
	t.Logf("RESULT read-only session | first pid %d next pid %d read-only %q err %v", first, next, readOnly, err)
	if err != nil || next == first || readOnly != "off" {
		t.Fatal("a session that became read-only must be replaced")
	}
	// The established connection stays on A while new ones would reach B.
	proxy.move(c04Host(t, dsnB), false)
	if kept, _, err := pid(); err != nil || kept != next {
		t.Fatalf("control: the established connection to A stays usable: %d %v", kept, err)
	}
	proxy.move(c04Host(t, dsnB), true)
	_, _, err = pid()
	t.Logf("RESULT replacement reaches B | err %v", err)
	if err == nil || !strings.Contains(err.Error(), "WRITER_TARGET_MISMATCH") {
		t.Fatalf("a replacement on another cluster must be refused: %v", err)
	}
}

// Another cluster at startup, with the same database name.
func TestC04WriterRefusesTheOtherClusterAtStartup(t *testing.T) {
	_, _, idA := c04DB(t, "C04_PG_A")
	_, dsnB, idB := c04DB(t, "C04_PG_B")
	if db, err := openDeclaredWriter(dsnB, "tei_fixture", idA); err == nil {
		_ = db.Close()
		t.Fatal("B must not pass as A")
	}
	db, err := openDeclaredWriter(dsnB, "tei_fixture", idB)
	if err != nil {
		t.Fatalf("control: B passes as B: %v", err)
	}
	_ = db.Close()
}
