//go:build !tei_order_only && !tei_repair_only

package main

import (
	"log"
	"sync"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

)

func TestProbe63(t *testing.T) {
	db := normalStartDB(t)
	run := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.shelf_notes, public.note_permission; drop sequence if exists public.shelf_note_inserts; drop function if exists public.count_shelf_note_insert()`)
	})
	run(`drop table if exists public.shelf_notes, public.note_permission`)
	run(`create table public.shelf_notes (note_code varchar(6) primary key, urgent boolean not null, due date default '2000-01-01', weight numeric(6,2) default 9, memo varchar, seen timestamptz default now(), written_by varchar default 'db')`)
	run(`create table public.note_permission (subject varchar primary key, enabled boolean not null)`)
	// A sequence keeps its count through a rollback, so it tells a refusal before the
	// insert from an insert that was undone.
	run(`drop sequence if exists public.shelf_note_inserts`)
	run(`create sequence public.shelf_note_inserts`)
	run(`create or replace function public.count_shelf_note_insert() returns trigger language plpgsql as $$ begin perform nextval('public.shelf_note_inserts'); return null; end $$`)
	run(`create trigger count_insert before insert on public.shelf_notes for each statement execute function public.count_shelf_note_insert()`)
	_ = func() (count int) {
		t.Helper()
		if err := db.QueryRow(`select case when is_called then last_value else 0 end from public.shelf_note_inserts`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	run(`insert into public.note_permission values ('subject-order-editor', true)`)
	stored := func() string {
		t.Helper()
		var rows sql.NullString
		if err := db.QueryRow(`select string_agg(concat_ws('|', note_code, urgent, coalesce(due::text,'null'), coalesce(weight::text,'null'), '['||memo||']', coalesce(to_char(seen at time zone 'UTC', 'YYYY-MM-DD HH24:MI'),'null'), written_by), ' ' order by note_code) from public.shelf_notes`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows.String
	}

	root := shelfNoteWorkspace(t, "")
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
	setShelfScope(t, configPath, "")
	granted, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	withoutRule := granted
	appendRule(t, authzPath, "ORDER_EDITOR", noteOperation, "sales.shelf_note")
	if granted, err = os.ReadFile(authzPath); err != nil {
		t.Fatal(err)
	}

	// decided runs after the first permission answer and before the save.
	decided := func() {}
	confirmError := error(nil)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	start := func(root, authzPath, configPath string) (address string) {
		t.Helper()
		address = freeLoopbackAddress(t)
		arguments := []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"),
			"-legacy-authorization", authzPath,
			"-serve-read-from-db",
			"-declared-update-config", configPath,
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
				hostEffect: func(_ context.Context, subjectID, resourceID string) error {
					if resourceID != "sales.shelf_note" {
						return fmt.Errorf("asked about %s", resourceID)
					}
					decided()
					return nil
				},
				confirmEffect: func(ctx context.Context, tx *sql.Tx, subjectID, resourceID string) error {
					if confirmError != nil {
						return confirmError
					}
					var enabled bool
					if err := tx.QueryRowContext(ctx, `select enabled from public.note_permission where subject = $1 for update`, subjectID).Scan(&enabled); err != nil {
						return err
					}
					if !enabled || resourceID != "sales.shelf_note" {
						return errHostEffectDenied
					}
					return nil
				},
			}, arguments)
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
		return address
	}
	address := start(root, authzPath, configPath)
	route := "http://" + address + noteRoute

	if raw := string(page(t, route, normalStartToken(t, sessionKey, "editor"))); !strings.Contains(raw, "seen（Asia/Tokyo）</label>") || !strings.Contains(raw, `name="sales.shelf_note.seen" type="datetime-local"`) {
		t.Fatalf("the page does not say which zone its date-time is in: %s", raw)
	}
	response, err := http.Get(route)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the page without a session: %d", response.StatusCode)
	}

	send := func(change map[string]any) shelfAnswer {
		body := map[string]any{"note_code": "N-1", "urgent": "true", "due": "", "weight": "", "memo": "", "seen": ""}
		for name, value := range change {
			if body[name] = value; value == omitted {
				delete(body, name)
			}
		}
		return shelfPost(t, route, sessionKey, csrfIssuer, "editor", body)
	}

	_, _ = withoutRule, &decided
	const secret = "secret-4711"
	out := &probe63Log{}
	before := log.Writer()
	log.SetOutput(out)
	defer log.SetOutput(before)
	leaks := 0
	report := func(name string, got shelfAnswer, wantState string) {
		t.Helper()
		logged := out.take()
		t.Logf("RESULT %s: %d %s rows=%q | log %q", name, got.status, got.answer.Code, stored(), strings.TrimSpace(logged))
		if strings.Contains(logged+got.raw, secret) || strings.Contains(logged+got.raw, "N-4711") {
			leaks++
			t.Errorf("%s: a stored or sent value left the Host", name)
		}
		if wantState != "" && !strings.Contains(logged, wantState) {
			t.Errorf("%s: the log does not name %s", name, wantState)
		}
	}
	value := map[string]any{"note_code": "N-4711", "memo": secret}
	run(`create or replace function public.probe63() returns trigger language plpgsql as $$ begin raise exception 'row holds secret-4711' using errcode = tg_argv[0], detail = 'Key (memo)=(secret-4711)'; end $$`)
	defer run(`drop function if exists public.probe63() cascade`)
	for _, state := range []string{"P0001", "23514", "23505", "40001", "57014"} {
		for _, deferred := range []bool{false, true} {
			kind := `create trigger probe63 before insert on public.shelf_notes for each row execute function public.probe63('` + state + `')`
			if deferred {
				kind = `create constraint trigger probe63 after insert on public.shelf_notes deferrable initially deferred for each row execute function public.probe63('` + state + `')`
			}
			run(kind)
			out.take()
			got := send(value)
			run(`drop trigger probe63 on public.shelf_notes`)
			report(fmt.Sprintf("raised %s at commit=%t", state, deferred), got, state)
			if stored() != "" {
				t.Errorf("a refused create left a row")
			}
		}
	}
	// PostgreSQL's own messages: they carry the row or the key by themselves.
	run(`alter table public.shelf_notes add constraint probe63_check check (memo <> 'secret-4711')`)
	out.take()
	report("check constraint", send(value), "23514")
	run(`alter table public.shelf_notes drop constraint probe63_check`)
	run(`alter table public.shelf_notes add constraint probe63_unique unique (memo) deferrable initially deferred`)
	run(`insert into public.shelf_notes (note_code, urgent, memo) values ('N-0', true, 'secret-4711')`)
	out.take()
	report("unique at commit", send(value), "23505")
	run(`alter table public.shelf_notes drop constraint probe63_unique`)
	run(`delete from public.shelf_notes`)
	run(`insert into public.shelf_notes (note_code, urgent) values ('N-4711', true)`)
	out.take()
	report("duplicate key", send(value), "23505")
	run(`delete from public.shelf_notes`)
	confirmError = fmt.Errorf("row holds secret-4711")
	out.take()
	report("permission check fails", send(value), "")
	confirmError = nil
	got := send(value)
	report("saved", got, "")
	if got.status != http.StatusOK {
		t.Errorf("the control save was refused: %d", got.status)
	}
	t.Logf("leaks %d", leaks)
}

type probe63Log struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *probe63Log) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *probe63Log) take() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.b.String()
	l.b.Reset()
	return s
}
