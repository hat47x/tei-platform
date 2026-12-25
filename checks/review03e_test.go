//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). A database connection that goes silent instead of
// breaking, and what a failed save writes into the Host's log.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

type review03eHost struct {
	url      string
	key      ed25519.PrivateKey
	csrf     webcomposition.CSRFIssuer
	revision string
	wire     *review03dWire
	between  func()
	confirm  func(context.Context, *sql.Tx) error
}

func review03eStart(t *testing.T, db *sql.DB) *review03eHost {
	t.Helper()
	normalStartLineTables(t, db)
	shelfTables(t, db)
	root := shelfWorkspace(t, shelfShape{caption: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, key, csrf := shelfConfig(t, root)
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+"SL-1")
	wire, _ := review03dWired(t)
	address := freeLoopbackAddress(t)
	h := &review03eHost{
		url: "http://" + address + "/shelf-labels/approve", key: key, csrf: csrf,
		revision: sourceindex.ModelRevision(index), wire: wire,
		between: func() {}, confirm: func(context.Context, *sql.Tx) error { return nil },
	}
	review03dStart(t, []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", address,
		"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", configPath,
	}, &h.between, &h.confirm, address)
	return h
}

// send returns status 0 when the caller gave up after patience.
func (h *review03eHost) send(t *testing.T, caption string, patience time.Duration) (int, string) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{
		"label_code": "SL-1", "caption": caption, "expected": map[string]string{"caption": "old"},
		"expectedVersion": "1", "workspaceRevision": h.revision,
	})
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, h.key, "editor"))
	issued, err := h.csrf.Issue(webcomposition.Principal{ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer, Subject: "editor", PrincipalID: "principal-editor"})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ""
		}
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

func review03eLog(t *testing.T) *review03dLog {
	hostLog := &review03dLog{}
	log.SetOutput(io.MultiWriter(os.Stderr, hostLog))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return hostLog
}

func TestReview03ASilentDatabaseConnection(t *testing.T) {
	db := normalStartDB(t)
	hostLog := review03eLog(t)
	if limit := os.Getenv("REVIEW_IDLE_LIMIT"); limit != "" {
		if _, err := db.Exec(`alter database tei_fixture set idle_in_transaction_session_timeout='` + limit + `'`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = db.Exec(`alter database tei_fixture reset idle_in_transaction_session_timeout`) })
	}
	h := review03eStart(t, db)
	locked := func() bool {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		_, err = tx.Exec(`select 1 from public.shelf_labels where label_code='SL-1' for update nowait`)
		return err != nil
	}
	for _, c := range []struct {
		name, at string
		before   bool
		denied   bool
		saved    bool
		locks    bool // the server's session is left holding the row
	}{
		{name: "begin is not delivered", at: "begin", before: true},
		{name: "the update's answer does not come", at: "update ", locks: true},
		{name: "rollback of a denial is not delivered", at: "rollback", before: true, denied: true},
		{name: "commit is not delivered", at: "commit", before: true, locks: true},
		{name: "commit's answer does not come", at: "commit", saved: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			shelfTables(t, db)
			before := shelfSnapshot(t, db)
			release := make(chan struct{})
			h.confirm = func(context.Context, *sql.Tx) error { return nil }
			if c.denied {
				h.confirm = func(context.Context, *sql.Tx) error { return errHostEffectDenied }
			}
			h.between = func() {
				h.wire.arm(c.at, c.before)
				h.wire.mu.Lock()
				h.wire.hold = release
				h.wire.mu.Unlock()
			}
			hostLog.take()
			status, raw := h.send(t, "new", 3*time.Second)
			left := time.Now()
			during := hostLog.take()
			reason := during
			for reason == "" && time.Since(left) < 5*time.Second {
				time.Sleep(20 * time.Millisecond)
				reason = hostLog.take()
			}
			ended := time.Since(left).Round(10 * time.Millisecond)
			if os.Getenv("REVIEW_IDLE_LIMIT") != "" {
				time.Sleep(1500 * time.Millisecond)
			}
			held := locked()
			saved := shelfSnapshot(t, db) != before
			h.between, h.confirm = func() {}, func(context.Context, *sql.Tx) error { return nil }
			next, nextRaw := h.send(t, "new", 2*time.Second)
			close(release)
			h.wire.mu.Lock()
			h.wire.hold = nil
			h.wire.mu.Unlock()
			t.Logf("RESULT silent/%s: answered within 3s=%v (%d %s) | after the caller left: Host ended in %v, log=%q | row changed=%v row locked=%v | next request within 2s: %d %s",
				c.name, status != 0, status, strings.TrimSpace(raw), ended, reason, saved, held, next, strings.TrimSpace(nextRaw))
			if saved != c.saved || held != (c.locks && os.Getenv("REVIEW_IDLE_LIMIT") == "") {
				t.Errorf("row changed=%v locked=%v, want %v %v", saved, held, c.saved, c.locks)
			}
			if saved && strings.Contains(raw, "rejected") {
				t.Errorf("a saved row was answered as rejected: %s", raw)
			}
			deadline := time.Now().Add(5 * time.Second)
			for locked() && time.Now().Before(deadline) {
				time.Sleep(20 * time.Millisecond)
			}
			if time.Sleep(200 * time.Millisecond); locked() {
				t.Error("the row is still locked after the connection ended")
			}
		})
	}
}

func TestReview03WhatAFailedSaveWritesIntoTheLog(t *testing.T) {
	db := normalStartDB(t)
	hostLog := review03eLog(t)
	h := review03eStart(t, db)
	const forged = "2026/12/25 00:00:00 declared update refused inside its save: forged"
	const caption = "typed-by-the-user\n" + forged
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	echo := func(create, deferred string) func() {
		return func() {
			exec(`create or replace function public.review_echo() returns trigger language plpgsql as $$ begin raise exception 'caption % is refused', new.caption using detail='detail-of-the-row'; end $$`)
			exec(create + ` on public.shelf_labels ` + deferred + ` for each row execute function public.review_echo()`)
		}
	}
	for _, c := range []struct {
		name   string
		setup  func()
		refuse bool
		status int
	}{
		{"a message with the value in the update", echo(`create trigger review_echo before update`, ``), false, 400},
		{"a message with the value at commit", echo(`create constraint trigger review_echo after update`, `deferrable initially deferred`), false, 502},
		{"no connection can be made", func() {}, true, 400},
	} {
		t.Run(c.name, func(t *testing.T) {
			shelfTables(t, db)
			c.setup()
			t.Cleanup(func() { _, _ = db.Exec(`drop function if exists public.review_echo() cascade`) })
			h.between = func() {}
			if c.refuse {
				h.between = func() {
					h.wire.mu.Lock()
					h.wire.refuse = true
					h.wire.mu.Unlock()
					exec(`select pg_terminate_backend(pid) from pg_stat_activity where application_name='review03d-host'`)
					time.Sleep(1100 * time.Millisecond)
				}
			}
			hostLog.take()
			status, raw := h.send(t, caption, 10*time.Second)
			h.wire.mu.Lock()
			h.wire.refuse = false
			h.wire.mu.Unlock()
			got := hostLog.take()
			line := false
			for _, l := range strings.Split(got, "\n") {
				line = line || l == forged || strings.HasPrefix(l, forged)
			}
			t.Logf("RESULT log/%s: %d %s | value in log=%v, forged line=%v, row detail in log=%v | %q", c.name, status, strings.TrimSpace(raw), strings.Contains(got, "typed-by-the-user"), line, strings.Contains(got, "detail-of-the-row"), got)
			if line {
				t.Errorf("the value started a line of its own in the log")
			}
			if status != c.status || got == "" {
				t.Errorf("status %d, want %d; log %q", status, c.status, got)
			}
			for _, secret := range []string{"typed-by-the-user", "local_fixture_only", "caption", "SQLSTATE", "127.0.0.1"} {
				if strings.Contains(raw, secret) {
					t.Errorf("the answer holds %q: %s", secret, raw)
				}
			}
			if strings.Contains(got, "local_fixture_only") || strings.Contains(got, normalStartHostHeader) {
				t.Errorf("the log holds a credential: %q", got)
			}
		})
	}
}
