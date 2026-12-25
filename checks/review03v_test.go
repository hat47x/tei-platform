//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). An approval without any input: the generated screen in
// Chrome, the normal Host and PostgreSQL. Nothing answers in their place. The database
// is silenced under the Host's own connection, so TIMEOUT is the Host's own answer.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

// review03vWorkspace turns the price update into draft -> approved on the same row.
func review03vWorkspace(t *testing.T, root string, dbs ...*sql.DB) {
	t.Helper()
	edit := func(path string, pairs ...string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for i := 0; i < len(pairs); i += 2 {
			if strings.Count(text, pairs[i]) != 1 {
				t.Fatalf("%s does not hold %q exactly once:\n%s", path, pairs[i], text)
			}
			text = strings.Replace(text, pairs[i], pairs[i+1], 1)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("semantic/sales/order.tei", "    attribute shippedOn type std.date\n    attribute version type std.integer\n",
		"    attribute shippedOn type std.date\n    attribute approval type sales.order_status\n    attribute version type std.integer\n")
	for _, db := range []string{"sales-core"} {
		edit("databases/"+db+"/persistence/order-line.tei", "    column sales.order_line.version -> row_version",
			"    column sales.order_line.approval -> approval storage varchar required\n    column sales.order_line.version -> row_version")
		edit("databases/"+db+"/query-realizations/order-line-find-by-order.tei", "        column row_version -> sales.order_line.version\n",
			"        column approval -> sales.order_line.approval\n        column row_version -> sales.order_line.version\n")
		edit("databases/"+db+"/query-realizations/order-line-find-by-order.sql", "    row_version\nFROM", "    approval,\n    row_version\nFROM")
		edit("databases/"+db+"/contracts/order-line.tei", "    write sales.order_line.unit_price\n", "    write sales.order_line.approval\n")
	}
	edit("semantic/sales/line-actions.tei", "    input unit_price std.money\n    output sales.order_line\n", "    outcome approved sales.order_line\n")
	edit("applications/order-entry/patterns/line-update.tei", "        item sales.order_line.unit_price\n", "", "            input unit_price sales.order_line.unit_price\n", "")
	edit("applications/order-entry/patterns/line-update-http.tei", "    capability sales.update_line\n",
		"    capability sales.update_line\n    transition sales.order_line.approval from draft -> approved\n", "            input unit_price sales.order_line.unit_price\n", "")
	for _, db := range dbs {
		if _, err := db.Exec(`alter table public.order_lines add column approval varchar not null default 'draft'`); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReview03VApprovalWithoutInputs(t *testing.T) {
	const operation = "order_entry.line_update_http"
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	review03vWorkspace(t, root, db)
	configPath, authzPath, key, csrf := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, operation, normalStartHostAction)
	setShelfScope(t, configPath, "") // one rule per target; an order scope reads the database first and answers 503
	appendRule(t, authzPath, "ORDER_EDITOR", operation, strings.NewReplacer("shelf_label", "order_line", "label_code", "order_line_id").Replace(shelfResource)+"3")

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	bin := t.TempDir()
	for out, pkg := range map[string]string{"host": "./tools/reference-first-web-target", "tei": "./cmd/tei"} {
		build := exec.Command("go", "build", "-o", filepath.Join(bin, out), pkg)
		build.Dir = repo
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, output)
		}
	}
	target := func(more ...string) ([]byte, string, error) {
		dest := filepath.Join(t.TempDir(), "app")
		out, err := exec.Command(filepath.Join(bin, "tei"), append([]string{"target", "-workspace", root, "-out", dest,
			"-module", "example.com/approval", "-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
			"-operation", operation, "-build", "-no-checkout"}, more...)...).CombinedOutput()
		return out, dest, err
	}
	out, _, err := target("-writer", "development/sales/sales_core.order_line")
	t.Logf("RESULT 0 generate with a writer | error=%v | %s", err, strings.Join(strings.Fields(string(out)), " "))
	if err == nil {
		t.Error("an approval now takes a writer: measure the lookup through it")
	}
	out, dest, err := target()
	if err != nil {
		t.Fatalf("tei target: %v\n%s", err, out)
	}
	var envelope struct {
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil {
		t.Fatal(err)
	}

	wire := &review03hWire{}
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	const upstream = "localhost:5432"
	if strings.Count(dsn, upstream) != 1 {
		t.Fatal("unexpected DSN")
	}
	silenced := strings.Replace(dsn, upstream, wire.serve(t, upstream), 1) + "&connect_timeout=2"
	start := func(address string, command *exec.Cmd, env ...string) *bytes.Buffer {
		t.Helper()
		var stderr bytes.Buffer
		command.Env, command.Stderr = append(os.Environ(), env...), &stderr
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = command.Process.Kill(); _, _ = command.Process.Wait() })
		waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)
		return &stderr
	}
	hostAddress, appAddress := freeLoopbackAddress(t), freeLoopbackAddress(t)
	start(hostAddress, exec.Command(filepath.Join(bin, "host"),
		"-workspace", root, "-application", "order_entry", "-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddress, "-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath, "-serve-read-from-db", "-declared-update-config", configPath), "TEI_WEB_READ_PG_DSN="+silenced)
	start(appAddress, exec.Command(filepath.Join(dest, envelope.Result.BinaryPath), "-serve"),
		"TEI_TARGET_ADDR="+appAddress, "TEI_TARGET_PG_DSN="+dsn, "TEI_TARGET_HOST_URL=http://"+hostAddress)

	issued, err := csrf.Issue(webcomposition.Principal{ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer, Subject: "editor", PrincipalID: "principal-editor"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "testdata/review03v.mjs")
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	send, events := json.NewEncoder(input), json.NewDecoder(output)
	_ = send.Encode(map[string]any{"url": "http://" + appAddress, "route": "/order-lines/unit-price",
		"A": map[string]any{"headers": map[string]string{normalStartHostHeader: normalStartToken(t, key, "editor"), http.CanonicalHeaderKey("X-CSRF-Token"): issued.Token},
			"cookies": map[string]string{issued.Cookie.Name: issued.Cookie.Value}}})
	run := func(statement string) {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.review03v_updates; drop function if exists public.review03v_audit() cascade; drop function if exists public.review03v_refuse() cascade`)
	})
	run(`create table public.review03v_updates (id bigserial primary key, change text)`)
	run(`create function public.review03v_audit() returns trigger language plpgsql as $$ begin insert into public.review03v_updates (change) values (old.approval || ' v' || old.row_version || ' -> ' || new.approval || ' v' || new.row_version); return new; end $$`)
	run(`create function public.review03v_refuse() returns trigger language plpgsql as $$ begin raise exception 'refused at COMMIT'; end $$`)
	run(`create trigger review03v_audit after update on public.order_lines for each row execute function public.review03v_audit()`)
	gate := make(chan struct{})
	speak := func() {
		wire.mu.Lock()
		quiet := wire.stall != nil
		wire.stall = nil
		wire.mu.Unlock()
		if quiet {
			close(gate)
			gate = make(chan struct{})
		}
	}
	for {
		var ask struct{ Do, Text string }
		if err := events.Decode(&ask); err != nil {
			break
		}
		reply := map[string]any{}
		switch ask.Do {
		case "say":
			t.Logf("RESULT %s", ask.Text)
			continue
		case "reset":
			speak()
			run(`drop trigger if exists review03v_refuse on public.order_lines`)
			run(`update public.order_lines set approval='draft', row_version=1 where order_line_id='3'`)
			run(`delete from public.review03v_updates`)
		case "silent":
			wire.silence(gate)
		case "speak":
			speak()
		case "refuse commit":
			run(`create constraint trigger review03v_refuse after update on public.order_lines deferrable initially deferred for each row execute function public.review03v_refuse()`)
		case "allow commit":
			run(`drop trigger review03v_refuse on public.order_lines`)
		case "state":
			var row, updates string
			if err := db.QueryRow(`select approval || ' v' || row_version, (select coalesce(string_agg(change, '; ' order by id), 'none') from public.review03v_updates) from public.order_lines where order_line_id='3'`).Scan(&row, &updates); err != nil {
				t.Fatal(err)
			}
			reply["row"], reply["updates"] = row, updates
		default:
			t.Fatalf("unknown request %q", ask.Do)
		}
		if err := send.Encode(reply); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("browser: %v", err)
	}
	var others string
	if err := db.QueryRow(`select string_agg(approval || row_version, ',') from public.order_lines where order_line_id<>'3'`).Scan(&others); err != nil || others != "draft1,draft1,draft1,draft1" {
		t.Errorf("another line changed: %q %v", others, err)
	}
}
