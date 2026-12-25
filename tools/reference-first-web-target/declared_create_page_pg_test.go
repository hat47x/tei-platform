//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	noteOperation = "order_entry.create.sales.shelf_note"
	noteRoute     = "/shelf-notes"
	omitted       = "(the item is not sent)"
)

// shelfNoteWorkspace adds one public synthetic Data whose create the application
// declares for HTTP. extraItem is one more item of the entry page.
func shelfNoteWorkspace(t *testing.T, extraItem string) string {
	t.Helper()
	root := normalStartWorkspace(t)
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"note_code", "urgent", "due", "weight", "memo", "seen"}
	types := []string{"sales.note_code", "std.boolean", "std.date", "std.decimal", "std.text", "sales.seen_at"}
	inputs, items, bindings := "", "", ""
	for i, name := range names {
		inputs += "    input " + name + " " + types[i] + "\n"
		items += "        item sales.shelf_note." + name + "\n"
		bindings += "            input " + name + " sales.shelf_note." + name + "\n"
	}
	write("semantic/sales/shelf-note.tei", `namespace sales

type NoteCode from std.code
type SeenAt from std.datetime

data ShelfNote {
    attribute noteCode type sales.note_code required
    attribute urgent type std.boolean required
    attribute due type std.date
    attribute weight type std.decimal
    attribute memo type std.text
    attribute seen type sales.seen_at
    attribute writtenBy type std.text
}

capability sales.shelf_note.add {
`+inputs+`    output sales.shelf_note
    effect create sales.shelf_note
}
`)
	write("databases/sales-core/persistence/shelf-note.tei", `persist sales_core.shelf_note {
    database sales_core
    semantic sales.shelf_note
    table public.shelf_notes

    column sales.shelf_note.note_code -> note_code storage varchar required
    column sales.shelf_note.urgent -> urgent storage boolean required
    column sales.shelf_note.due -> due storage date optional
    column sales.shelf_note.weight -> weight storage decimal optional
    column sales.shelf_note.memo -> memo storage varchar optional
    column sales.shelf_note.seen -> seen storage datetime-tz optional
    column sales.shelf_note.written_by -> written_by storage varchar optional

    primary-key sales.shelf_note.note_code
}
`)
	write("applications/order-entry/patterns/shelf-note-record.tei", `pattern order_entry.shelf_note_record record {
    data sales.shelf_note
    interaction {
`+items+extraItem+`        command sales.shelf_note.add {
`+bindings+`        }
    }
}
`)
	write("applications/order-entry/patterns/add-shelf-note.tei", `pattern order_entry.add_shelf_note command {
    capability sales.shelf_note.add
    interaction {
        command sales.shelf_note.add {
`+bindings+`            bind http-api {
                route "`+noteRoute+`"
                method post
                body json
            }
        }
    }
}
`)
	appPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	write("applications/order-entry/application.tei", strings.Replace(string(app), "application order_entry {", "application order_entry {\n    time-zone Asia/Tokyo", 1))
	write("applications/order-entry/realizations/add-shelf-note.tei", "realize sales.shelf_note.add with custom go\n")
	return root
}

func page(t *testing.T, route, token string) []byte {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, route, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set(normalStartHostHeader, token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The normal Host start serves the entry page of a declared create on its own
// route, and the page's button saves what the page shows. The permission is asked
// before the save and again inside its transaction.
func TestTheNormalHostStartServesADeclaredCreatePage(t *testing.T) {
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
	inserts := func() (count int) {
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
	refused := func(name string, got shelfAnswer, status int, code, rows string) {
		t.Helper()
		if got.status != status || got.answer.Status != "rejected" || got.answer.Code != code || strings.Contains(got.raw, "SQLSTATE") {
			t.Fatalf("%s: status=%d body=%s, want %d %s", name, got.status, got.raw, status, code)
		}
		if now := stored(); now != rows {
			t.Fatalf("%s changed the table: %s, want %s", name, now, rows)
		}
	}

	if err := os.WriteFile(authzPath, withoutRule, 0o600); err != nil {
		t.Fatal(err)
	}
	refused("no rule for this create", send(nil), http.StatusForbidden, "COMMAND_UNAUTHORIZED", "")
	if err := os.WriteFile(authzPath, granted, 0o600); err != nil {
		t.Fatal(err)
	}
	decided = func() { run(`update public.note_permission set enabled = false`) }
	refused("revoked after the decision", send(nil), http.StatusForbidden, "COMMAND_UNAUTHORIZED", "")
	decided = func() {}
	run(`update public.note_permission set enabled = true`)
	confirmError = fmt.Errorf("directory offline")
	refused("permission cannot be read", send(nil), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "")
	confirmError = nil

	const first = "N-1|t|null|null|[]|null|"
	if got := send(nil); got.status != http.StatusOK || got.answer.Status != "applied" || stored() != first+"db" {
		t.Fatalf("create: status=%d body=%s rows=%s", got.status, got.raw, stored())
	}
	refused("the same number again", send(map[string]any{"memo": "other"}), http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", first+"db")
	refused("too long", send(map[string]any{"note_code": "N-1234567"}), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", first+"db")
	// PostgreSQL refuses the value that is too long while it plans the insert.
	attempted := inserts()
	if attempted != 2 {
		t.Fatalf("the insert counter reads %d after one save and one duplicate", attempted)
	}
	for _, tc := range []struct {
		name, item string
		value      any
		status     int
		code       string
	}{
		{"a required item is empty", "urgent", "", http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"the key is empty", "note_code", "", http.StatusUnprocessableEntity, "KEY_INCOMPLETE"},
		{"a required item is missing", "urgent", omitted, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"the key is missing", "note_code", omitted, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"an optional item is missing", "due", omitted, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"null", "due", nil, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"a JSON boolean", "urgent", false, http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"an item the create does not take", "written_by", "x", http.StatusUnprocessableEntity, "INVALID_REQUEST"},
		{"another spelling of yes", "urgent", "t", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"no such day", "due", "2026-02-30", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"not a number", "weight", "1,5", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"a number only Go reads", "weight", "NaN", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"a year PostgreSQL does not have", "due", "0000-01-01", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		{"a moment before year 1", "seen", "0001-01-01T00:00", http.StatusBadRequest, "INVALID_COMMAND_INPUT"},
		// Tokyo kept summer time in 1948.
		{"a time the declared zone skips", "seen", "1948-05-02T00:30", http.StatusUnprocessableEntity, "INVALID_COMMAND_INPUT"},
		{"a time the declared zone repeats", "seen", "1948-09-12T00:30", http.StatusUnprocessableEntity, "INVALID_COMMAND_INPUT"},
	} {
		got := send(map[string]any{"note_code": "N-2", tc.item: tc.value})
		refused(tc.name, got, tc.status, tc.code, first+"db")
		if now := inserts(); now != attempted {
			t.Fatalf("%s reached the insert (%d, want %d)", tc.name, now, attempted)
		}
		t.Logf("%s: %s=%v -> %d %s", tc.name, tc.item, tc.value, got.status, strings.TrimSpace(got.raw))
	}

	t.Run("no declared time zone", func(t *testing.T) {
		root := shelfNoteWorkspace(t, "")
		appPath := filepath.Join(root, "applications", "order-entry", "application.tei")
		app, err := os.ReadFile(appPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(appPath, bytes.Replace(app, []byte("    time-zone Asia/Tokyo\n"), nil, 1), 0o644); err != nil {
			t.Fatal(err)
		}
		configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
		rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
		setShelfScope(t, configPath, "")
		appendRule(t, authzPath, "ORDER_EDITOR", noteOperation, "sales.shelf_note")
		route := "http://" + start(root, authzPath, configPath) + noteRoute
		if raw := string(page(t, route, normalStartToken(t, sessionKey, "editor"))); !strings.Contains(raw, `name="sales.shelf_note.seen" type="text"`) {
			t.Fatalf("the page offers a date-time without an offset: %s", raw)
		}
		send := func(seen string) shelfAnswer {
			return shelfPost(t, route, sessionKey, csrfIssuer, "editor", map[string]any{"note_code": "Z-1", "urgent": "false", "due": "", "weight": "", "memo": "", "seen": seen})
		}
		refused("a date-time without an offset", send("2027-01-31T08:15"), http.StatusBadRequest, "INVALID_COMMAND_INPUT", first+"db")
		if got, rows := send("2027-01-31T08:15:00-05:00"), first+"db Z-1|f|null|null|[]|2027-01-31 13:15|db"; got.status != http.StatusOK || stored() != rows {
			t.Fatalf("a stated offset: status=%d body=%s rows=%s", got.status, got.raw, stored())
		}
	})

	t.Run("in a browser", func(t *testing.T) {
		browser := os.Getenv("TEI_VIEW_BROWSER_BINARY")
		if browser == "" {
			t.Skip("TEI_VIEW_BROWSER_BINARY is unset; the page's button was not pressed")
		}
		run(`delete from public.shelf_notes`)
		// The proxy stands for the deployment's gateway, which adds the session
		// header, and appends the hands of the person at the page.
		target, _ := url.Parse("http://" + address)
		proxy := httputil.NewSingleHostReverseProxy(target)
		direct := proxy.Director
		proxy.Director = func(r *http.Request) {
			direct(r)
			r.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
			r.Header.Del("Accept-Encoding")
		}
		cut := false
		proxy.ModifyResponse = func(r *http.Response) error {
			hands := r.Request.URL.Query().Get("hands")
			if r.Request.Method == http.MethodPost {
				if cut {
					return fmt.Errorf("the answer is lost")
				}
				return nil
			}
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				return err
			}
			page := strings.Replace(string(raw), "</body>", "<script>const item = name => document.getElementsByName('sales.shelf_note.' + name)[0];"+hands+"</script></body>", 1)
			r.Body = io.NopCloser(strings.NewReader(page))
			r.ContentLength = int64(len(page))
			r.Header.Set("Content-Length", strconv.Itoa(len(page)))
			return nil
		}
		gateway := httptest.NewServer(proxy)
		defer gateway.Close()
		const press = "button.click();"
		full := `item("note_code").value="B-1";item("urgent").checked=true;item("due").value="2027-01-31";item("weight").value="12.50";item("seen").value="2027-01-31T08:15";item("memo").value=" <a> & \"b\" ";`
		rows := ""
		for _, tc := range []struct {
			name, hands, state, says, adds string
			cut                            bool
		}{
			{name: "all values", hands: full + press, state: "saved", says: "保存しました", adds: `B-1|t|2027-01-31|12.50|[ <a> & "b" ]|2027-01-30 23:15|db`},
			{name: "nothing but the number, pressed twice", hands: `item("note_code").value="B-2";` + press + press, state: "saved", adds: " B-2|f|null|null|[]|null|db"},
			{name: "the same number again", hands: `item("note_code").value="B-2";` + press, state: "refused", says: "COMMAND_BUSINESS_DENIED"},
			{name: "no number", hands: press, state: "not-saved"},
			{name: "a number the browser cannot read", hands: `item("note_code").value="B-3";item("weight").focus();document.execCommand("insertText",false,"1e");` + press, state: "not-saved"},
			{name: "the answer is lost", hands: `item("note_code").value="B-4";` + press, state: "unknown", says: "送り直さず", adds: " B-4|f|null|null|[]|null|db", cut: true},
		} {
			cut = tc.cut
			command := exec.Command(browser, "--headless=new", "--disable-gpu", "--no-first-run", "--no-sandbox", "--user-data-dir="+t.TempDir(),
				"--virtual-time-budget=5000", "--dump-dom", gateway.URL+noteRoute+"?hands="+url.QueryEscape(tc.hands))
			out, err := command.Output()
			if err != nil {
				t.Fatalf("%s: the browser failed: %v", tc.name, err)
			}
			got := regexp.MustCompile(`(?s)<p id="create-answer"[^>]*data-state="([^"]*)"[^>]*>(.*?)</p>`).FindStringSubmatch(string(out))
			if got == nil || got[1] != tc.state || !strings.Contains(html.UnescapeString(got[2]), tc.says) {
				t.Fatalf("%s: the page says %q, want %s %q", tc.name, got, tc.state, tc.says)
			}
			rows += tc.adds
			if now := stored(); now != rows {
				t.Fatalf("%s: the table holds %s, want %s", tc.name, now, rows)
			}
		}
	})
}

// A page that shows a value the create would lose does not start.
func TestADeclaredCreatePageThatWouldLoseAValueStopsTheStart(t *testing.T) {
	normalStartDB(t)
	root := shelfNoteWorkspace(t, "        item sales.shelf_note.written_by\n")
	configPath, authzPath, _, _ := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
	setShelfScope(t, configPath, "")
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	err := runCombinedWebTargetWithHost(context.Background(), webHostWiring{}, []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", freeLoopbackAddress(t),
		"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", configPath,
	})
	if err == nil || !strings.Contains(err.Error(), "sales.shelf_note.written_by, which the create does not take") {
		t.Fatalf("err=%v", err)
	}
}
