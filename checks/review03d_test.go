//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). What the normally started Host answers when the
// transaction itself fails: BEGIN, ROLLBACK or COMMIT lost on the wire, and the
// SQLSTATEs a real PostgreSQL raises by itself. No answer may claim "nothing was
// written" when the row changed, and none may leave a lock behind.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// review03dWire forwards PostgreSQL traffic, records each statement with its
// connection, and cuts the connection once at an armed statement: before the
// server sees it, or after the server has answered it.
type review03dWire struct {
	mu     sync.Mutex
	log    []string
	prefix string
	before bool
	cuts   int
	hold   chan struct{} // not nil: hold the connection instead of closing it
	refuse bool          // close every new connection
}

func (w *review03dWire) arm(prefix string, before bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.log, w.prefix, w.before, w.cuts = nil, prefix, before, 0
}

func (w *review03dWire) seen() ([]string, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.log...), w.cuts
}

// statement records sql and says whether the connection is to be cut at it.
func (w *review03dWire) statement(id int, sql string) (cut, before bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	text := strings.ToLower(strings.Join(strings.Fields(sql), " "))
	w.log = append(w.log, fmt.Sprintf("%d %s", id, text))
	if w.prefix == "" || !strings.HasPrefix(text, w.prefix) {
		return false, false
	}
	w.prefix = ""
	w.cuts++
	return true, w.before
}

func (w *review03dWire) serve(t *testing.T, upstream string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for id := 1; ; id++ {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go w.forward(id, client, upstream)
		}
	}()
	return listener.Addr().String()
}

func (w *review03dWire) forward(id int, client net.Conn, upstream string) {
	defer client.Close()
	w.mu.Lock()
	refuse := w.refuse
	w.mu.Unlock()
	if refuse {
		return
	}
	server, err := net.Dial("tcp", upstream)
	if err != nil {
		return
	}
	defer server.Close()
	var mu sync.Mutex
	dropping := false
	go func() {
		defer client.Close()
		defer server.Close()
		buffer := make([]byte, 1<<16)
		for {
			n, err := server.Read(buffer)
			mu.Lock()
			drop := dropping
			mu.Unlock()
			if drop && w.held() != nil {
				<-w.held()
				return
			}
			if drop || err != nil {
				return // the server has answered; the client never hears it
			}
			if _, err := client.Write(buffer[:n]); err != nil {
				return
			}
		}
	}()
	read := func(size int) ([]byte, error) {
		out := make([]byte, size)
		_, err := io.ReadFull(client, out)
		return out, err
	}
	head, err := read(4)
	if err != nil {
		return
	}
	rest, err := read(int(binary.BigEndian.Uint32(head)) - 4)
	if err != nil {
		return
	}
	if _, err := server.Write(append(head, rest...)); err != nil {
		return
	}
	text := func(b []byte) (string, []byte) {
		at := bytes.IndexByte(b, 0)
		if at < 0 {
			return "", nil
		}
		return string(b[:at]), b[at+1:]
	}
	prepared := map[string]string{}
	for {
		head, err := read(5)
		if err != nil {
			return
		}
		body, err := read(int(binary.BigEndian.Uint32(head[1:])) - 4)
		if err != nil {
			return
		}
		sql, runs := "", false
		switch head[0] {
		case 'Q':
			sql, _ = text(body)
			runs = true
		case 'P':
			name, after := text(body)
			prepared[name], _ = text(after)
		case 'B':
			_, after := text(body)
			name, _ := text(after)
			sql, runs = prepared[name], true
		}
		if runs {
			if cut, before := w.statement(id, sql); cut {
				if before {
					if hold := w.held(); hold != nil {
						<-hold
					}
					return
				}
				mu.Lock()
				dropping = true
				mu.Unlock()
			}
		}
		if _, err := server.Write(append(head, body...)); err != nil {
			return
		}
		mu.Lock()
		held := dropping
		mu.Unlock()
		if hold := w.held(); held && hold != nil {
			<-hold
			return
		}
	}
}

func (w *review03dWire) held() chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hold
}

type review03dAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
}

type review03dRoute struct {
	name, table, key string // table and key hold the row the update changes
	guarded          bool
	reset            func(t *testing.T)
	send             func(t *testing.T) review03dAnswer
	rows             func(t *testing.T) string
	between          *func()
	confirm          *func(context.Context, *sql.Tx) error
	wire             *review03dWire
}

type review03dLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *review03dLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *review03dLog) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.b.String()
	l.b.Reset()
	return out
}

func review03dStart(t *testing.T, args []string, between *func(), confirm *func(context.Context, *sql.Tx) error, address string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect:    func(context.Context, string, string) error { (*between)(); return nil },
			confirmEffect: func(ctx context.Context, tx *sql.Tx, _, _ string) error { return (*confirm)(ctx, tx) },
		}, args)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the Host did not stop")
		}
	})
	waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &bytes.Buffer{})
}

func review03dWired(t *testing.T) (*review03dWire, string) {
	t.Helper()
	dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("the DSN is not a URL")
	}
	wire := &review03dWire{}
	dsn.Host = wire.serve(t, dsn.Host)
	query := dsn.Query()
	query.Set("application_name", "review03d-host")
	dsn.RawQuery = query.Encode()
	t.Setenv("TEI_WEB_READ_PG_DSN", dsn.String())
	return wire, dsn.String()
}

func review03dGuarded(t *testing.T, db *sql.DB) review03dRoute {
	t.Helper()
	normalStartLineTables(t, db)
	build := buildDetailGuardBinaries(t)
	root := detailGuardWorkspace(t, true, false)
	app := build.generate(t, root)
	wire, dsn := review03dWired(t)
	host := build.hostCommand(t, root, dsn)
	between, confirm := func() {}, func(context.Context, *sql.Tx) error { return nil }
	review03dStart(t, host.cmd.Args[1:], &between, &confirm, host.address)
	chain := startDetailGuardApp(t, app, host)
	detailGuardReset(t, db)
	var body map[string]any
	if err := json.Unmarshal(chain.guardedBody(t), &body); err != nil {
		t.Fatal(err)
	}
	body["workspaceRevision"] = host.wiring.revision
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return review03dRoute{
		name: "guarded", table: "public.orders", key: "order_id=1001", guarded: true,
		reset: func(t *testing.T) { detailGuardReset(t, db) },
		send: func(t *testing.T) review03dAnswer {
			code, answer, err := chain.post(t, chain.hostURL, raw)
			if err != nil {
				t.Fatal(err)
			}
			return review03dAnswer{code, answer, fmt.Sprintf("%+v", answer)}
		},
		rows:    func(t *testing.T) string { return strings.Join(normalStartSnapshot(t, db), "\n") },
		between: &between, confirm: &confirm, wire: wire,
	}
}

func review03dUnguarded(t *testing.T, db *sql.DB) review03dRoute {
	t.Helper()
	normalStartLineTables(t, db)
	shelfTables(t, db)
	root := shelfWorkspace(t, shelfShape{statusInput: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+"SL-1")
	wire, _ := review03dWired(t)
	address := freeLoopbackAddress(t)
	between, confirm := func() {}, func(context.Context, *sql.Tx) error { return nil }
	review03dStart(t, []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", address,
		"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", configPath,
	}, &between, &confirm, address)
	body := map[string]any{"label_code": "SL-1", "expectedVersion": "1", "workspaceRevision": sourceindex.ModelRevision(index)}
	return review03dRoute{
		name: "unguarded", table: "public.shelf_labels", key: "label_code='SL-1'",
		reset: func(t *testing.T) { shelfTables(t, db) },
		send: func(t *testing.T) review03dAnswer {
			got := shelfPost(t, "http://"+address+"/shelf-labels/approve", sessionKey, csrfIssuer, "editor", body)
			return review03dAnswer{got.status, got.answer, got.raw}
		},
		rows:    func(t *testing.T) string { return shelfSnapshot(t, db) },
		between: &between, confirm: &confirm, wire: wire,
	}
}

func TestReview03TheSaveTransactionFailsOnTheWireOrInTheServer(t *testing.T) {
	db := normalStartDB(t)
	var version int
	if err := db.QueryRow(`select current_setting('server_version_num')::int`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	t.Logf("RESULT server_version_num=%d", version)
	hostLog := &review03dLog{}
	log.SetOutput(io.MultiWriter(os.Stderr, hostLog))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	maintenance, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	maintenance.Path = "/postgres"
	outside, err := sql.Open("pgx", maintenance.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = outside.Close() })

	for _, build := range []func(*testing.T, *sql.DB) review03dRoute{review03dGuarded, review03dUnguarded} {
		review03dScenes(t, db, outside, hostLog, version, build(t, db))
	}
}

func review03dScenes(t *testing.T, db, outside *sql.DB, hostLog *review03dLog, version int, r review03dRoute) {
	exec := func(on *sql.DB, statement string) {
		t.Helper()
		if _, err := on.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	const reconnect = `select pg_terminate_backend(pid) from pg_stat_activity where application_name='review03d-host'`
	const asked = `select 'confirm_permission'`
	allow := func(ctx context.Context, tx *sql.Tx) error { _, err := tx.ExecContext(ctx, asked); return err }
	after := func(setup string) func(context.Context, *sql.Tx) error {
		return func(ctx context.Context, tx *sql.Tx) error {
			if err := allow(ctx, tx); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, setup)
			return err
		}
	}
	trigger := func(when, body string) string {
		create := `create trigger review_fail before update on ` + r.table
		if when == "commit" {
			create = `create constraint trigger review_fail after update on ` + r.table + ` deferrable initially deferred`
		}
		return `create or replace function public.review_fail() returns trigger language plpgsql as $$ begin ` + body + ` return new; end $$; ` + create + ` for each row execute function public.review_fail()`
	}
	const dropTrigger = `drop function if exists public.review_fail() cascade`
	const failed, refused, unknown = "COMMAND_EXECUTION_FAILED", "COMMAND_UNAUTHORIZED", "COMMAND_EFFECT_UNKNOWN"
	var holder *sql.Tx
	hold := func() {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`select 1 from ` + r.table + ` where ` + r.key + ` for update`); err != nil {
			t.Fatal(err)
		}
		holder = tx
	}
	type scene struct {
		name     string
		cut      string // statement prefix to cut at
		before   bool
		setup    func()
		between  func()
		confirm  func(context.Context, *sql.Tx) error
		restore  func()
		status   int
		code     string
		state    string // SQLSTATE the Host's log must name
		changed  string // "", "saved" or "other"
		resend   int
		only     string
		minimum  int
		cutCount int
	}
	const saved, other = "saved", "other"
	scenes := []scene{
		{name: "control", status: 200, changed: saved, resend: 409},
		// BEGIN
		{name: "begin never reaches the server", cut: "begin", before: true, status: 400, code: failed, resend: 200},
		{name: "begin is answered but the answer is lost", cut: "begin", status: 400, code: failed, resend: 200},
		{name: "the pooled session was killed", between: func() { exec(outside, reconnect) }, status: 400, code: failed, state: "57P01", resend: 200},
		{name: "the database refuses new connections", state: "55000",
			between: func() {
				exec(outside, `alter database tei_fixture allow_connections false`)
				exec(outside, reconnect)
				time.Sleep(1100 * time.Millisecond) // the pool pings a connection idle for over a second
			},
			restore: func() { exec(outside, `alter database tei_fixture allow_connections true`) },
			status:  400, code: failed, resend: 200},
		{name: "the isolation question is lost", cut: "show default_transaction_isolation", status: 400, code: failed, resend: 200, only: "guarded"},
		{name: "the permission answer is lost", cut: asked, status: 503, code: "TARGET_PERMISSION_UNAVAILABLE", resend: 200},
		{name: "the header lock answer is lost", cut: "select 1 from public.orders p", status: 400, code: failed, resend: 200, only: "guarded"},
		{name: "the update answer is lost", cut: "update ", status: 400, code: failed, resend: 200},
		// ROLLBACK after a refusal that is already certain
		{name: "rollback of a denial never arrives", cut: "rollback", before: true,
			confirm: func(ctx context.Context, tx *sql.Tx) error { _ = allow(ctx, tx); return errHostEffectDenied },
			status:  403, code: refused, resend: 200},
		{name: "rollback answer of a denial is lost", cut: "rollback",
			confirm: func(ctx context.Context, tx *sql.Tx) error { _ = allow(ctx, tx); return errHostEffectDenied },
			status:  403, code: refused, resend: 200},
		{name: "rollback of a version conflict never arrives", cut: "rollback", before: true,
			between: func() { exec(db, `update `+r.table+` set row_version=2 where `+r.key) },
			status:  409, code: "SAVE_EXPECTED_STATE_CONFLICT", changed: other, resend: 409},
		{name: "rollback of a constraint refusal never arrives", cut: "rollback", before: true,
			setup:  func() { exec(db, trigger("update", `raise exception 'driver text' using errcode='23514';`)) },
			status: 400, code: "COMMAND_BUSINESS_DENIED", state: "23514", resend: 200},
		{name: "rollback of a technical failure never arrives", cut: "rollback", before: true,
			setup:  func() { exec(db, trigger("update", `raise exception 'driver text' using errcode='40001';`)) },
			status: 400, code: failed, state: "40001", resend: 200},
		// COMMIT: the same answer whether or not the row changed
		{name: "commit never reaches the server", cut: "commit", before: true, status: 502, code: unknown, resend: 200},
		{name: "commit is done but the answer is lost", cut: "commit", status: 502, code: unknown, changed: saved, resend: 409},
		{name: "a real deferred reference fails at commit",
			setup: func() {
				exec(db, `create table public.review_status as select distinct status from `+r.table+`; alter table public.review_status add primary key (status);
					alter table `+r.table+` add constraint review_fk foreign key (status) references public.review_status (status) deferrable initially deferred`)
			},
			restore: func() { exec(db, `drop table public.review_status cascade`) },
			status:  502, code: unknown, state: "23503", resend: 200},
		// SQLSTATEs the server raises by itself
		{name: "real lock timeout", between: hold, confirm: after(`set local lock_timeout='200ms'`), status: 400, code: failed, state: "55P03", resend: 200},
		{name: "real statement timeout", between: hold, confirm: after(`set local statement_timeout='200ms'`), status: 400, code: failed, state: "57014", resend: 200},
		{name: "real deadlock",
			setup: func() {
				exec(db, `create table public.review_lock (id int primary key); insert into public.review_lock values (1)`)
			},
			between: hold,
			confirm: func(ctx context.Context, tx *sql.Tx) error {
				if err := after(`set local deadlock_timeout='300ms'`)(ctx, tx); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `select 1 from public.review_lock for update`); err != nil {
					return err
				}
				go func(other *sql.Tx) { _, _ = other.Exec(`select 1 from public.review_lock for update`) }(holder)
				time.Sleep(100 * time.Millisecond)
				return nil
			},
			restore: func() { exec(db, `drop table public.review_lock`) },
			status:  400, code: failed, state: "40P01", resend: 200},
		{name: "real serialization failure", only: "unguarded",
			confirm: func(ctx context.Context, tx *sql.Tx) error {
				if _, err := tx.ExecContext(ctx, `set transaction isolation level repeatable read`); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `select count(*) from `+r.table); err != nil {
					return err
				}
				_, err := db.Exec(`update ` + r.table + ` set row_version=2 where ` + r.key)
				return err
			},
			status: 400, code: failed, state: "40001", changed: other, resend: 409},
		{name: "a read-only database, as after a failover",
			between: func() {
				exec(outside, `alter database tei_fixture set default_transaction_read_only=on`)
				exec(outside, reconnect)
				time.Sleep(1100 * time.Millisecond) // the pool pings a connection idle for over a second
			},
			restore: func() {
				exec(outside, `alter database tei_fixture reset default_transaction_read_only`)
				exec(outside, reconnect)
				time.Sleep(1100 * time.Millisecond)
			},
			status: 400, code: failed, state: "25006", resend: 200},
		{name: "idle in transaction timeout between two statements",
			confirm: func(ctx context.Context, tx *sql.Tx) error {
				if err := after(`set local idle_in_transaction_session_timeout='100ms'`)(ctx, tx); err != nil {
					return err
				}
				time.Sleep(400 * time.Millisecond)
				return nil
			},
			status: 400, code: failed, resend: 200},
		{name: "transaction timeout in the update", minimum: 170000,
			setup:   func() { exec(db, trigger("update", `perform pg_sleep(2);`)) },
			confirm: after(`set local transaction_timeout='500ms'`), status: 400, code: failed, state: "25P04", resend: 200},
		{name: "transaction timeout at commit", minimum: 170000,
			setup:   func() { exec(db, trigger("commit", `perform pg_sleep(2);`)) },
			confirm: after(`set local transaction_timeout='500ms'`), status: 502, code: unknown, state: "25P04", resend: 200},
	}
	for _, c := range scenes {
		if c.only != "" && c.only != r.name {
			continue
		}
		t.Run(r.name+"/"+c.name, func(t *testing.T) {
			if version < c.minimum {
				t.Skipf("needs server %d", c.minimum)
			}
			r.reset(t)
			exec(db, dropTrigger)
			if c.setup != nil {
				c.setup()
			}
			start := r.rows(t)
			hostLog.take()
			*r.confirm = allow
			if c.confirm != nil {
				*r.confirm = c.confirm
			}
			*r.between = func() {
				if c.between != nil {
					c.between()
				}
				r.wire.arm(c.cut, c.before)
			}
			began := time.Now()
			got := r.send(t)
			took := time.Since(began).Round(10 * time.Millisecond)
			statements, cuts := r.wire.seen()
			*r.between, *r.confirm = func() {}, allow
			if holder != nil {
				_ = holder.Rollback()
				holder = nil
			}
			if c.restore != nil {
				c.restore()
			}
			reason := hostLog.take()
			// A cut or killed session ends by itself; wait for it before reading.
			deadline := time.Now().Add(5 * time.Second)
			for open := 1; open > 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				if err := db.QueryRow(`select count(*) from pg_stat_activity where application_name='review03d-host' and (xact_start is not null or state='active')`).Scan(&open); err != nil {
					t.Fatal(err)
				}
			}
			end := r.rows(t)
			states := regexp.MustCompile(`SQLSTATE \w{5}`).FindAllString(reason, -1)
			t.Logf("RESULT %s/%s: %d %s %s changed=%v took=%s log=%v cuts=%d", r.name, c.name, got.status, got.answer.Status, got.answer.Code, end != start, took, states, cuts)
			if got.status != c.status || got.answer.Code != c.code {
				t.Errorf("answer %d %s, want %d %s; log: %s", got.status, got.raw, c.status, c.code, reason)
			}
			if (end != start) != (c.changed != "") {
				t.Errorf("rows changed=%v, want %q\nbefore %s\nafter %s", end != start, c.changed, start, end)
			}
			if c.changed == saved && got.answer.Status == "rejected" {
				t.Errorf("a saved row was answered as rejected")
			}
			if strings.Contains(got.raw, "driver") || strings.Contains(got.raw, "SQLSTATE") {
				t.Errorf("the driver's text reached the caller: %s", got.raw)
			}
			if c.state != "" && !strings.Contains(reason, c.state) {
				t.Errorf("the Host's log does not name %s: %s", c.state, reason)
			}
			if want := map[bool]int{true: 1}[c.cut != ""]; cuts != want {
				t.Errorf("cut %d times, want %d; statements %q", cuts, want, statements)
			}
			if c.name == "control" {
				t.Logf("RESULT %s statements:\n%s", r.name, strings.Join(statements, "\n"))
				review03dOrder(t, r.guarded, statements)
			}
			exec(db, dropTrigger)
			began = time.Now()
			again := r.send(t)
			t.Logf("RESULT %s/%s again: %d %s took=%s", r.name, c.name, again.status, again.answer.Code, time.Since(began).Round(10*time.Millisecond))
			if again.status != c.resend {
				t.Errorf("sent again: %d %s, want %d", again.status, again.raw, c.resend)
			}
			if (r.rows(t) != end) != (c.resend == 200) {
				t.Errorf("sent again: the rows do not fit the answer %d", again.status)
			}
		})
	}
}

// review03dOrder checks on the wire that one connection carries the whole save:
// begin, permission, then for a guarded save header and details, update, commit.
func review03dOrder(t *testing.T, guarded bool, statements []string) {
	t.Helper()
	want := []string{"begin", "select 'confirm_permission'", "update ", "commit"}
	if guarded {
		want = []string{"begin isolation level read committed", "show default_transaction_isolation", "select 'confirm_permission'",
			"select 1 from public.orders p", "select ", "update ", "commit"}
	}
	at, connection := 0, ""
	for _, line := range statements {
		id, text, _ := strings.Cut(line, " ")
		if at < len(want) && strings.HasPrefix(text, want[at]) && (at == 0 || id == connection) {
			if want[at] == "select " && !strings.Contains(text, "order_lines") {
				continue
			}
			if strings.HasPrefix(want[at], "select 1 from public.orders") && !strings.Contains(text, "for ") {
				continue
			}
			connection = id
			at++
		}
	}
	if at != len(want) {
		t.Errorf("the save did not run %q in order on one connection (stopped at %d)", want, at)
	}
}
