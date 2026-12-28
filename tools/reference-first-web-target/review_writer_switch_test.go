//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"tei/internal/command"
	"tei/internal/saveunit"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"

	"github.com/jackc/pgx/v5"
)

// switchProxy forwards to one backend and can move to another, which closes the
// connections it carries: what a connection address does when it is repointed.
type switchProxy struct {
	net.Listener
	mu     sync.Mutex
	target string
	conns  []net.Conn
}

func newSwitchProxy(t *testing.T, target string) *switchProxy {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &switchProxy{Listener: l, target: target}
	t.Cleanup(func() { _ = l.Close(); p.moveTo("") })
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			p.mu.Lock()
			out, err := net.Dial("tcp", p.target)
			if err != nil {
				_ = in.Close()
				p.mu.Unlock()
				continue
			}
			p.conns = append(p.conns, in, out)
			p.mu.Unlock()
			go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
			go func() { _, _ = io.Copy(in, out); _ = in.Close() }()
		}
	}()
	return p
}

func (p *switchProxy) moveTo(target string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.target = target
	for _, c := range p.conns {
		_ = c.Close()
	}
	p.conns = nil
}

// Two real servers hold the same database name, key and row.
func TestReviewWriterSwitch(t *testing.T) {
	dsnA, dsnB := os.Getenv("REVIEW_PG_A"), os.Getenv("REVIEW_PG_B")
	if dsnA == "" || dsnB == "" {
		t.Fatal("REVIEW_PG_A and REVIEW_PG_B are required")
	}
	ctx := context.Background()
	hosts, ids := [2]string{}, [2]string{}
	admins := [2]*pgx.Conn{}
	for i, dsn := range []string{dsnA, dsnB} {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		hosts[i] = u.Host
		c, err := pgx.Connect(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		admins[i] = c
		t.Cleanup(func() { _ = c.Close(ctx) })
		if _, err := c.Exec(ctx, `drop table if exists public.order_lines; create table public.order_lines(order_line_id int primary key, order_id int); insert into public.order_lines values (3,1001)`); err != nil {
			t.Fatal(err)
		}
		if err := c.QueryRow(ctx, `select system_identifier::text from pg_control_system()`).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	if ids[0] == ids[1] {
		t.Fatal("the two servers must differ")
	}
	loaded, err := workspace.Load(normalStartWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	const lineQuery = `select order_id::text from public.order_lines where order_line_id::text = $1`

	for name, change := range map[string]struct{ apply, undo func(*switchProxy) }{
		"moved to another server": {func(p *switchProxy) { p.moveTo(hosts[1]) }, func(*switchProxy) {}},
		"became read only": {
			func(*switchProxy) {
				reviewExec(t, admins[0], `alter system set default_transaction_read_only=on`, `select pg_reload_conf()`, `select pg_sleep(1)`)
			},
			func(*switchProxy) {
				reviewExec(t, admins[0], `set default_transaction_read_only=off`, `alter system reset default_transaction_read_only`, `select pg_reload_conf()`, `select pg_sleep(1)`)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			proxy := newSwitchProxy(t, hosts[0])
			u, _ := url.Parse(dsnA)
			u.Host = proxy.Addr().String()
			db, err := openDeclaredWriter(u.String(), strings.TrimPrefix(u.Path, "/"), ids[0])
			if err != nil {
				t.Fatalf("the expected server was refused: %v", err)
			}
			defer db.Close()
			scope := func() error {
				r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"order_line_id":"3"}`))
				return requireDeclaredUpdateScope(r, db, "1001", []string{"order_line_id"}, lineQuery)
			}
			store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
			if err != nil {
				t.Fatal(err)
			}
			begin := func() error {
				tx, err := store.UnitOfWork().Start(ctx)
				if err == nil {
					_ = tx.Rollback(ctx)
				}
				return err
			}
			if err := errors.Join(scope(), begin()); err != nil {
				t.Fatalf("before the change: %v", err)
			}
			change.apply(proxy)
			defer change.undo(proxy)
			scopeErr, beginErr := scope(), begin()
			if !errors.Is(scopeErr, webcomposition.ErrTargetPermissionUnavailable) || beginErr == nil {
				t.Errorf("the changed server was used: scope %v, begin %v", scopeErr, beginErr)
			}
			for where, err := range map[string]error{"scope": scopeErr, "begin": beginErr} {
				reason := webcomposition.LogReason(err)
				t.Logf("%s log: %q", where, reason)
				if !strings.Contains(reason, "WRITER_TARGET_MISMATCH") || strings.Contains(reason, ids[0]) || strings.Contains(reason, ids[1]) {
					t.Errorf("%s: the log does not name the mismatch alone: %q", where, reason)
				}
			}
		})
	}
}

func reviewExec(t *testing.T, c *pgx.Conn, statements ...string) {
	t.Helper()
	for _, s := range statements {
		if _, err := c.Exec(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
}
