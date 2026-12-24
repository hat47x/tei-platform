//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

// The detail comparison and the permission check inside the save, in one request.
func TestTheDetailGuardAndThePermissionCheckShareOneSave(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	build := buildDetailGuardBinaries(t)
	root := detailGuardWorkspace(t, true, false)
	app := build.generate(t, root)

	dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("TEI_TEST_POSTGRES_DSN is not a URL")
	}
	query := dsn.Query()
	query.Set("application_name", "guard-confirm-host")
	dsn.RawQuery = query.Encode()
	host := build.hostCommand(t, root, dsn.String())
	t.Setenv("TEI_WEB_READ_PG_DSN", dsn.String())

	var asked atomic.Int64
	var level atomic.Value
	answer := func() error { return nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(context.Context, string, string) error { return nil },
			confirmEffect: func(ctx context.Context, tx *sql.Tx, _, _ string) error {
				asked.Add(1)
				var got string
				if err := tx.QueryRowContext(ctx, `show transaction_isolation`).Scan(&got); err != nil {
					return err
				}
				level.Store(got)
				return answer()
			},
		}, host.cmd.Args[1:])
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the Host did not stop")
		}
	})
	waitHTTPWithStderr(t, "http://"+host.address+"/healthz", 25*time.Second, &bytes.Buffer{})

	address := freeLoopbackAddress(t)
	cmd := exec.Command(app, "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+address,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"), "TEI_TARGET_HOST_URL=http://"+host.address)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	startDetailGuardProcess(t, cmd, address, stderr)
	chain := detailGuardChain{appURL: "http://" + address, hostURL: "http://" + host.address, host: host}

	shown := func(t *testing.T) []byte {
		t.Helper()
		var body map[string]any
		if err := json.Unmarshal(chain.guardedBody(t), &body); err != nil {
			t.Fatal(err)
		}
		body["workspaceRevision"] = host.wiring.revision
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	const drop = `delete from public.order_lines where order_line_id=1`
	allow := func() error { return nil }
	revoke := func() error { return errHostEffectDenied }
	broken := func() error { return errors.New("driver text") }
	for _, c := range []struct {
		name    string
		answer  func() error
		changed bool
		status  int
		code    string
	}{
		{"allowed and unchanged", allow, false, http.StatusOK, ""},
		{"allowed and a line changed", allow, true, http.StatusConflict, "SAVE_DETAIL_DIGEST_CONFLICT"},
		{"revoked", revoke, false, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
		{"revoked and a line changed", revoke, true, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
		{"unreadable permission", broken, false, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			detailGuardReset(t, db)
			body := shown(t)
			if c.changed {
				detailGuardExec(t, db, drop)
			}
			before := guardRows(t, independent)
			answer = c.answer
			asked.Store(0)
			code, got := chain.submit(t, chain.hostURL, body)
			if code != c.status || got.Code != c.code || strings.Contains(got.Message, "driver") {
				t.Fatalf("status=%d answer=%+v, want %d %s", code, got, c.status, c.code)
			}
			if asked.Load() != 1 || level.Load() != "read committed" {
				t.Fatalf("asked %d times at %v, want once at read committed", asked.Load(), level.Load())
			}
			if c.status == http.StatusOK {
				detailGuardApplied(t, independent, before, code, got)
				return
			}
			detailGuardUnchanged(t, independent, before)
		})
	}

	t.Run("allowed while a writer holds the header", func(t *testing.T) {
		detailGuardReset(t, db)
		body := shown(t)
		answer = allow
		before := guardRows(t, independent)
		writer, err := independent.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = writer.Rollback() }()
		var pid int
		if err := writer.QueryRow(`select pg_backend_pid() from public.orders where order_id=1001 for update`).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Exec(drop); err != nil {
			t.Fatal(err)
		}
		var code int
		var got webcomposition.DeclaredUpdateAnswer
		var sent error
		finished := make(chan struct{})
		go func() { defer close(finished); code, got, sent = chain.post(t, chain.hostURL, body) }()
		waitBlockedBy(t, db, pid, finished)
		if err := writer.Commit(); err != nil {
			t.Fatal(err)
		}
		<-finished
		if sent != nil {
			t.Fatal(sent)
		}
		detailGuardConflicted(t, code, got)
		want := guardCopyRows(before)
		delete(want, "line|1")
		detailGuardUnchanged(t, independent, want)
	})

	t.Run("isolation raised while the Host runs", func(t *testing.T) {
		detailGuardReset(t, db)
		body := shown(t)
		answer = allow
		var database string
		if err := db.QueryRow(`select quote_ident(current_database())`).Scan(&database); err != nil {
			t.Fatal(err)
		}
		const reconnect = `select pg_terminate_backend(pid) from pg_stat_activity where application_name='guard-confirm-host'`
		t.Cleanup(func() { _, _ = db.Exec(`alter database ` + database + ` reset default_transaction_isolation`) })
		detailGuardExec(t, db, `alter database `+database+` set default_transaction_isolation='repeatable read'`, reconnect)
		before := guardRows(t, independent)
		asked.Store(0)
		last := ""
		for attempt := 0; attempt < 5 && last != "ENVIRONMENT_PREREQUISITE_MISMATCH"; attempt++ {
			code, got := chain.submit(t, chain.hostURL, body)
			t.Logf("attempt %d: %d %+v", attempt, code, got)
			last = got.Code
			detailGuardUnchanged(t, independent, before)
		}
		if last != "ENVIRONMENT_PREREQUISITE_MISMATCH" || asked.Load() != 0 {
			t.Fatalf("last code %q, asked %d times; want the isolation named before the permission is asked", last, asked.Load())
		}
	})
}
