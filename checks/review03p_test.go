//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). What LogReason keeps and drops for errors PostgreSQL,
// the driver and the network really give.

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

func TestReview03PWhatTheLogKeeps(t *testing.T) {
	db := normalStartDB(t)
	const secret = "ACME-secret"
	say := func(name string, err error) {
		if err == nil {
			t.Errorf("%s: no error", name)
			return
		}
		got := webcomposition.LogReason(err)
		t.Logf("RESULT %s | leak=%v | log=%s | text=%s", name, strings.Contains(got, secret), got, err)
	}
	exec := func(statement string) error { _, err := db.Exec(statement); return err }
	for _, statement := range []string{`drop table if exists review03p`, `create table review03p (k text primary key, n int check (n > 0))`, `insert into review03p values ('` + secret + `', 1)`} {
		if err := exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = exec(`drop table if exists review03p`) })
	say("duplicate key", exec(`insert into review03p values ('`+secret+`', 1)`))
	say("bad number", exec(`insert into review03p values ('x', '`+secret+`'::int)`))
	say("raise with the value", exec(`do $$ begin raise exception 'no `+secret+`'; end $$`))
	say("raise naming the value as a constraint", exec(`do $$ begin raise exception 'x' using constraint = '`+secret+`', column = '`+secret+`', table = '`+secret+`'; end $$`))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := db.ExecContext(ctx, `select pg_sleep(5)`)
	say("deadline", err)
	open := func(change func(*url.URL)) *sql.DB {
		dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
		if err != nil {
			t.Fatal("the DSN is not a URL")
		}
		change(dsn)
		other, err := sql.Open("pgx", dsn.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = other.Close() })
		return other
	}
	say("nobody listens", open(func(u *url.URL) { u.Host = "127.0.0.1:1" }).Ping())
	say("wrong password", open(func(u *url.URL) { u.User = url.UserPassword("tei", secret) }).Ping())
	say("unknown host", open(func(u *url.URL) { u.Host = secret + ".invalid:5432" }).Ping())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = io.ReadFull(conn, make([]byte, 8))
			_ = conn.Close()
		}
	}()
	say("closed while connecting", open(func(u *url.URL) { u.Host = listener.Addr().String() }).Ping())
	one := open(func(*url.URL) {})
	one.SetMaxOpenConns(1)
	tx, err := one.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	if err := tx.QueryRow(`select pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`select pg_terminate_backend($1)`, pid); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	say("backend killed, first use", func() error { _, err := tx.Exec(`select 1`); return err }())
	say("backend killed, commit", tx.Commit())
	say("transaction already finished", func() error { _, err := tx.Exec(`select 1`); return err }())
	say("no row", db.QueryRow(`select 1 where false`).Scan(&pid))
	say("value does not fit", db.QueryRow(`select '`+secret+`'::text`).Scan(&pid))
}

// A refused key is written to the log. A line break in it must not start a line.
func TestReview03PARefusedKeyStaysOnItsLine(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := shelfWorkspace(t, shelfShape{})
	shelfTables(t, db)
	configPath, authzPath, sessionKey, csrf := shelfConfig(t, root)
	host, revision := review03pHost(t, root, configPath, authzPath)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	got := shelfPost(t, host, sessionKey, csrf, "editor", map[string]any{"workspaceRevision": revision, "label_code": "SL-1\nFORGED line", "expectedVersion": "1"})
	log.SetOutput(os.Stderr)
	if got.answer.Code != "COMMAND_UNAUTHORIZED" {
		t.Errorf("not refused by the authorization: %s", got.raw)
	}
	t.Logf("RESULT refused key: %d %s | log=%q | own line=%v", got.status, got.answer.Code, logged.String(), strings.Contains(logged.String(), "\nFORGED"))
}

func review03pHost(t *testing.T, root, configPath, authzPath string) (string, string) {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	address := freeLoopbackAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
			"-serve-read-from-db", "-declared-update-config", configPath,
		})
	}()
	t.Cleanup(func() { cancel(); <-done })
	waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &bytes.Buffer{})
	return "http://" + address + "/shelf-labels/approve", sourceindex.ModelRevision(index)
}
