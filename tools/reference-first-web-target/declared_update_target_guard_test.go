//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"regexp"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// A second synthetic shelf label operation, approved -> cancelled, that
// requires one nullable stored attribute to be absent. Its key is not an order
// key, so it is authorized per target before the guard reads the row.

const (
	guardedShelfOperation = "order_entry.cancel_shelf_label"
	guardedShelfRoute     = "/shelf-labels/cancel"
	guardedShelfSubject   = "subject-order-editor"
)

func guardedShelfEdit(t *testing.T, root, path, old, replacement string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	raw, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), old) != 1 {
		t.Fatalf("%s does not hold %q exactly once", path, old)
	}
	if err := os.WriteFile(full, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// guardedShelfWorkspace extends the shelf label fixture. With mapRecall false
// the guard attribute is declared but not stored in any column. With
// statusInput false the cancel Capability does not declare the state as an
// input; only the transition states it.
func guardedShelfWorkspace(t *testing.T, mapRecall, statusInput bool) string {
	t.Helper()
	capabilityStatus, bindingStatus := "", ""
	if statusInput {
		capabilityStatus = "    input status sales.order_status\n"
		bindingStatus = "            input status sales.shelf_label.status\n"
	}
	root := shelfWorkspace(t, shelfShape{statusInput: true})
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	guardedShelfEdit(t, root, "semantic/sales/shelf.tei",
		"    attribute version type std.integer\n", "    attribute version type std.integer\n    attribute recall_code type std.code\n")
	if mapRecall {
		const version = "    column sales.shelf_label.version -> row_version storage int64 required\n"
		guardedShelfEdit(t, root, "databases/sales-core/persistence/shelf-label.tei", version,
			version+"    column sales.shelf_label.recall_code -> recall_code storage varchar optional\n")
	}
	write("semantic/sales/shelf-recall.tei.md", "# Shelf label recall guard\n\n```tei\nnamespace sales\n\nrule sales.shelf_label.not_recalled:\n  sales.shelf_label.recall_code is sales.line_is_absent\n```\n")
	write("semantic/sales/shelf-cancel.tei", `namespace sales

capability sales.shelf_label.cancel {
    input label_code sales.label_code
`+capabilityStatus+`    outcome cancelled sales.shelf_label
    effect update sales.shelf_label
}
`)
	write("applications/order-entry/patterns/shelf-label-cancel-record.tei", `pattern order_entry.shelf_label_cancel_record record {
    data sales.shelf_label
    interaction {
        item sales.shelf_label.label_code
        command sales.shelf_label.cancel {
            input label_code sales.shelf_label.label_code
`+bindingStatus+`        }
    }
}
`)
	write("applications/order-entry/patterns/cancel-shelf-label.tei", `pattern order_entry.cancel_shelf_label command {
    capability sales.shelf_label.cancel
    transition sales.shelf_label.status from approved -> cancelled requires sales.shelf_label.not_recalled
    interaction {
        command sales.shelf_label.cancel {
            input label_code sales.shelf_label.label_code
`+bindingStatus+`            bind http-api {
                route "/shelf-labels/cancel"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/cancel-shelf-label.tei", "realize sales.shelf_label.cancel with custom go\n")
	return root
}

// guardedShelfRows is the seeded table as shelfSnapshot prints it. SL-4 is
// granted but has no row.
const guardedShelfRows = `(SL-1,approved,1,);(SL-2,approved,1,);(SL-3,approved,1,R-1);(SL-5,approved,1,"");(SL-6,approved,1,);(SL-7,approved,1,)`

// guardedShelfFixture holds the tables, the workspace and the rules: the
// cancel operation is granted on SL-1 to SL-5 and "SL/3" is not granted; SL-6
// is granted for the approval operation only; SL-7 has no rule.
type guardedShelfFixture struct {
	db         *sql.DB // the Host's Store in embedded tests, and seeding
	other      *sql.DB // the test's separate connection
	root       string
	loaded     workspace.Result
	update     operations.DeclaredUpdate
	revision   string
	configPath string
	authzPath  string
	usersPath  string
	key        ed25519.PrivateKey
	csrf       webcomposition.CSRFIssuer
}

func guardedShelfSetup(t *testing.T, statusInput bool) guardedShelfFixture {
	t.Helper()
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.shelf_labels`) })
	for _, statement := range []string{
		`drop table if exists public.shelf_labels`,
		`create table public.shelf_labels (label_code varchar primary key, status varchar not null, row_version bigint not null, recall_code varchar)`,
		`insert into public.shelf_labels values ('SL-1','approved',1,null), ('SL-2','approved',1,null), ('SL-3','approved',1,'R-1'), ('SL-5','approved',1,''), ('SL-6','approved',1,null), ('SL-7','approved',1,null)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	f := guardedShelfFixture{db: db, other: guardIndependentDB(t), root: guardedShelfWorkspace(t, true, statusInput)}
	if got := shelfSnapshot(t, f.other); got != guardedShelfRows {
		t.Fatalf("seed = %s, want %s", got, guardedShelfRows)
	}
	var err error
	if f.loaded, err = workspace.Load(f.root); err != nil {
		t.Fatal(err)
	}
	if f.update, err = operations.DeriveDeclaredUpdate(f.loaded.World, "order_entry", guardedShelfOperation); err != nil {
		t.Fatal(err)
	}
	if f.update.Route != guardedShelfRoute || len(f.update.TransitionGuardReads) != 1 ||
		f.update.TransitionGuardReads[0] != "sales.shelf_label.recall_code" {
		t.Fatalf("derived cancel update = %+v", f.update)
	}
	index, err := workspace.BuildSourceIndex(f.root, f.loaded)
	if err != nil {
		t.Fatal(err)
	}
	f.revision = sourceindex.ModelRevision(index)
	f.configPath, f.authzPath, f.key, f.csrf = shelfConfig(t, f.root)
	rewriteDeclaredOperation(t, f.configPath, guardedShelfOperation, normalStartHostAction)
	for _, label := range []string{"SL-1", "SL-2", "SL-3", "SL-4", "SL-5"} {
		appendRule(t, f.authzPath, "ORDER_EDITOR", guardedShelfOperation, shelfResource+label)
	}
	appendRule(t, f.authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+"SL-6")
	users, err := os.ReadFile(legacyFixturePath(t, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	f.usersPath = filepath.Join(t.TempDir(), "users.json")
	if err := os.WriteFile(f.usersPath, users, 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f guardedShelfFixture) unchanged(t *testing.T, label, want string) {
	t.Helper()
	if got := shelfSnapshot(t, f.other); got != want {
		t.Fatalf("%s: rows = %s, want %s", label, got, want)
	}
}

// post calls a Host directly, so it states the workspace revision itself.
func (f guardedShelfFixture) post(t *testing.T, base, subject, label, version string) shelfAnswer {
	t.Helper()
	return shelfPost(t, base+guardedShelfRoute, f.key, f.csrf, subject,
		map[string]any{"label_code": label, "expectedVersion": version, "workspaceRevision": f.revision})
}

// lock holds the target table so that no other session can read or write it
// until release is called.
func (f guardedShelfFixture) lock(t *testing.T) (release func()) {
	t.Helper()
	tx, err := f.other.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.Exec(`lock table public.shelf_labels in access exclusive mode`); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	}
}

// guardedShelfSend runs a request beside the test so that a blocked Host can
// be observed.
func guardedShelfSend(send func() shelfAnswer) <-chan shelfAnswer {
	answered := make(chan shelfAnswer, 1)
	go func() { answered <- send() }()
	return answered
}

func guardedShelfReceive(t *testing.T, label string, answered <-chan shelfAnswer) shelfAnswer {
	t.Helper()
	select {
	case got := <-answered:
		return got
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no answer while the target table or row is held: the Host is waiting on it", label)
		return shelfAnswer{}
	}
}

// waiting returns the statement another session is blocked on. It
// fails if the request is answered first.
func (f guardedShelfFixture) waiting(t *testing.T, answered <-chan shelfAnswer) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case got := <-answered:
			t.Fatalf("answered without waiting for the lock: status=%d body=%s", got.status, got.raw)
		default:
		}
		var query string
		err := f.db.QueryRow(`select query from pg_stat_activity where datname = current_database() and pid <> pg_backend_pid() and wait_event_type = 'Lock' and query ilike '%shelf_labels%' limit 1`).Scan(&query)
		if err == nil {
			return query
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("no session was seen waiting on the target")
	return ""
}

func guardedShelfBuild(t *testing.T, name, pkg string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	command := exec.Command("go", "build", "-o", out, pkg)
	command.Dir = filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", pkg, err, output)
	}
	return out
}

// guardedShelfStart starts a process and waits for it to be healthy. A process
// that exits first fails at once with what it printed.
func guardedShelfStart(t *testing.T, address string, command *exec.Cmd) {
	t.Helper()
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	t.Cleanup(func() { _ = command.Process.Kill() })
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			t.Fatalf("%s exited before it served: %v\n%s", filepath.Base(command.Path), err, stderr.String())
		default:
		}
		response, err := (&http.Client{Timeout: 500 * time.Millisecond}).Get("http://" + address + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s did not become healthy", filepath.Base(command.Path))
}

func (f guardedShelfFixture) hostArgs(t *testing.T, root, address string) []string {
	t.Helper()
	return []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", address,
		"-legacy-users", f.usersPath,
		"-legacy-authorization", f.authzPath,
		"-serve-read-from-db",
		"-declared-update-config", f.configPath,
	}
}

// guardedShelfHostDSN names the Host's sessions so that the database's
// statement log can be read for the Host alone.
func guardedShelfHostDSN() string {
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	return dsn + separator + "application_name=guardshelf_host"
}

// The normal CLI builds the application, and the normally started Host binary
// serves it. Rows are compared on the test's own connection. The Capability has no
// state input here; the in-process tests below declare one.
func TestGuardedShelfNormalHostCancelsAGeneratedUpdatePerTarget(t *testing.T) {
	f := guardedShelfSetup(t, false)
	hostBinary := guardedShelfBuild(t, "first-web-target", "./tools/reference-first-web-target")
	cli := guardedShelfBuild(t, "tei", "./cmd/tei")

	hostAddress := freeLoopbackAddress(t)
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", f.root, "-out", dest, "-module", "example.com/guarded-shelf-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", guardedShelfOperation, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target -operation: %v\n%s", err, out)
	}
	// The answer names the built binary relative to the output directory.
	_, rest, found := strings.Cut(string(out), `"binaryPath":`)
	if !found {
		t.Fatalf("normal tei target answer: %s", out)
	}
	_, rest, _ = strings.Cut(rest, `"`)
	binaryPath, _, _ := strings.Cut(rest, `"`)
	generated, err := os.ReadFile(filepath.Join(dest, binaryPath))
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(appBinary, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	// Hold the Host's port before asking for the application's port. Both are
	// loopback addresses from the same pool; starting the application first
	// could hand it the Host's address, and its health check would then be the
	// application answering on both ports.
	host := exec.Command(hostBinary, f.hostArgs(t, f.root, hostAddress)...)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+guardedShelfHostDSN())
	guardedShelfStart(t, hostAddress, host)
	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL=http://"+hostAddress,
	)
	guardedShelfStart(t, appAddress, app)

	send := func(subject, label, version string) shelfAnswer {
		return shelfPost(t, "http://"+appAddress+guardedShelfRoute, f.key, f.csrf, subject,
			map[string]any{"label_code": label, "expectedVersion": version})
	}
	granted, err := os.ReadFile(f.authzPath)
	if err != nil {
		t.Fatal(err)
	}
	users, err := os.ReadFile(f.usersPath)
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string, content []byte) {
		t.Helper()
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Refused while the table is locked: a prompt answer proves the Host did
	// not read it. The positive control below proves the lock would show one.
	release := f.lock(t)
	denied := func(name, subject, label string) {
		t.Helper()
		got := guardedShelfReceive(t, name, guardedShelfSend(func() shelfAnswer { return send(subject, label, "1") }))
		shelfRefused(t, name, got, http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	}
	denied("another target", "editor", "SL-7")
	denied("granted for another operation only", "editor", "SL-6")
	denied("another subject", "viewer", "SL-1")
	write(f.authzPath, []byte(strings.ReplaceAll(string(granted), guardedShelfOperation, "order_entry.other_operation")))
	denied("revoked without a restart", "editor", "SL-1")
	write(f.authzPath, granted)
	// The Host is asked directly: the generated app reports any 5xx as unknown.
	for _, file := range []struct {
		path string
		good []byte
	}{{f.authzPath, granted}, {f.usersPath, users}} {
		write(file.path, []byte("{"))
		name := "unreadable " + filepath.Base(file.path)
		got := guardedShelfReceive(t, name, guardedShelfSend(func() shelfAnswer {
			return f.post(t, "http://"+hostAddress, "editor", "SL-1", "1")
		}))
		shelfRefused(t, name, got, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE")
		write(file.path, file.good)
	}
	answered := guardedShelfSend(func() shelfAnswer { return send("editor", "SL-3", "1") })
	if query := f.waiting(t, answered); !strings.HasPrefix(strings.ToLower(query), "select") {
		t.Fatalf("authorized request waits on %q, want the guard's select", query)
	}
	select {
	case got := <-answered:
		t.Fatalf("authorized request answered under the lock: %d %s", got.status, got.raw)
	case <-time.After(500 * time.Millisecond):
	}
	release()
	refused := func(name string, got shelfAnswer, code, want string) {
		t.Helper()
		if got.status != http.StatusUnprocessableEntity || got.answer.Status != "rejected" || got.answer.Code != code {
			t.Fatalf("%s: status=%d body=%s, want 422 %s", name, got.status, got.raw, code)
		}
		f.unchanged(t, name, want)
	}
	refused("authorized under the lock", guardedShelfReceive(t, "positive control", answered),
		"TRANSITION_GUARD_NOT_SATISFIED", guardedShelfRows)
	f.unchanged(t, "refused requests", guardedShelfRows)

	// The condition does not hold, or there is no row to observe.
	refused("non-empty recall code", send("editor", "SL-3", "1"), "TRANSITION_GUARD_NOT_SATISFIED", guardedShelfRows)
	refused("empty recall code", send("editor", "SL-5", "1"), "TRANSITION_GUARD_NOT_SATISFIED", guardedShelfRows)
	refused("granted key without a row", send("editor", "SL-4", "1"), "TRANSITION_GUARD_UNDECIDED", guardedShelfRows)

	// The condition holds.
	if got := send("editor", "SL-1", "7"); got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictRowVersion {
		t.Fatalf("stale version: status=%d body=%s", got.status, got.raw)
	}
	f.unchanged(t, "stale version", guardedShelfRows)
	if got := send("editor", "SL-1", "1"); got.status != http.StatusOK || got.answer.Status != "applied" {
		t.Fatalf("allowed cancel: status=%d body=%s", got.status, got.raw)
	}
	cancelled := strings.Replace(guardedShelfRows, "(SL-1,approved,1,)", "(SL-1,cancelled,2,)", 1)
	f.unchanged(t, "allowed cancel", cancelled)
	if got := send("editor", "SL-1", "1"); got.status != http.StatusConflict || got.answer.Status != "rejected" {
		t.Fatalf("replay: status=%d body=%s", got.status, got.raw)
	}
	f.unchanged(t, "replay", cancelled)

	// The condition changes after it was evaluated, with no version bump and no
	// test hook: the change stays uncommitted while the Host reads the old
	// value (READ COMMITTED), and the Host's UPDATE waits on the row lock.
	tx, err := f.other.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.Exec(`update public.shelf_labels set recall_code = 'R-2' where label_code = 'SL-2'`); err != nil {
		t.Fatal(err)
	}
	answered = guardedShelfSend(func() shelfAnswer { return send("editor", "SL-2", "1") })
	query := strings.ToLower(f.waiting(t, answered))
	_, where, _ := strings.Cut(query, " where ")
	if !strings.HasPrefix(query, "update") && !strings.HasSuffix(query, "for no key update") {
		t.Fatalf("the Host waits on %q, want its update or the row lock before it", query)
	}
	// The driver writes the values into the statement text, so compare them too.
	compact := strings.Join(strings.Fields(where), " ")
	for _, condition := range []string{`"label_code" = 'sl-2'`, `"status" = 'approved'`, `"recall_code" is null`, `"row_version" = '1'`} {
		if !strings.Contains(compact, condition) {
			t.Fatalf("the waiting update lacks %s: %s", condition, query)
		}
	}
	t.Logf("waiting update: %s", query)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	got := guardedShelfReceive(t, "changed condition", answered)
	if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
		t.Fatalf("condition changed after evaluation: status=%d body=%s, want 409 expected-state", got.status, got.raw)
	}
	f.unchanged(t, "condition changed after evaluation",
		strings.Replace(cancelled, "(SL-2,approved,1,)", "(SL-2,approved,1,R-2)", 1))
}

// A guard attribute with no stored column cannot be observed: the normally
// started Host refuses to serve the operation.
func TestGuardedShelfNormalHostRefusesAnUnmappedGuardRead(t *testing.T) {
	f := guardedShelfSetup(t, true)
	root := guardedShelfWorkspace(t, false, true)
	hostBinary := guardedShelfBuild(t, "first-web-target", "./tools/reference-first-web-target")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	host := exec.CommandContext(ctx, hostBinary, f.hostArgs(t, root, freeLoopbackAddress(t))...)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+guardedShelfHostDSN())
	out, err := host.CombinedOutput()
	if err == nil || ctx.Err() != nil || !strings.Contains(string(out), "transition requirements") ||
		!strings.Contains(string(out), guardedShelfOperation) {
		t.Fatalf("unmapped guard read: err=%v output=%s, want a start refusal", err, out)
	}
	f.unchanged(t, "unmapped guard read", guardedShelfRows)
}

// Direct calls of the start wiring; nothing is served.
func TestGuardedShelfEmbeddedStartup(t *testing.T) {
	db, err := sql.Open("pgx", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	start := func(mapRecall, versioned bool, scope string) error {
		root := guardedShelfWorkspace(t, mapRecall, true)
		if !versioned {
			guardedShelfEdit(t, root, "databases/sales-core/persistence/shelf-label.tei", "    version sales.shelf_label.version\n", "")
		}
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		configPath, authzPath, _, _ := shelfConfig(t, root)
		rewriteDeclaredOperation(t, configPath, guardedShelfOperation, normalStartHostAction)
		setShelfScope(t, configPath, scope)
		_, err = buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
			legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil)
		return err
	}
	if err := start(true, true, ""); err != nil {
		t.Errorf("a stored guard read must start: %v", err)
	}
	for _, refusal := range []struct {
		name                 string
		mapRecall, versioned bool
		scope, want          string
	}{
		{"unmapped guard read", false, true, "", "transition requirements"},
		{"no row version", true, false, "", "no business row version"},
		{"order scope", true, true, "1001", "scopeOrderId applies only to order keys"},
	} {
		if err := start(refusal.mapRecall, refusal.versioned, refusal.scope); err == nil || !strings.Contains(err.Error(), refusal.want) {
			t.Errorf("%s: %v, want %q", refusal.name, err, refusal.want)
		}
	}
}

// In process. afterGuardRead is a test hook that normal start leaves nil; the
// hook-free form of this race is in the normal Host test. The hook counts completed
// evaluations, not reads; the table lock tests are the evidence of no read.
func TestGuardedShelfEmbeddedAfterGuardReadHook(t *testing.T) {
	f := guardedShelfSetup(t, true)
	calls := 0
	wiring, err := buildDeclaredUpdateWiring(f.configPath, "order_entry", f.loaded, f.root,
		f.usersPath, f.authzPath, f.db, nil, func() {
			calls++
			if _, err := f.other.Exec(`update public.shelf_labels set recall_code = 'R-2' where label_code = 'SL-2'`); err != nil {
				t.Error(err)
			}
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(wiring.Handler)
	t.Cleanup(server.Close)
	shelfRefused(t, "refused target", f.post(t, server.URL, "editor", "SL-6", "1"), http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	if calls != 0 {
		t.Fatalf("the guard evaluation completed %d times for a refused target", calls)
	}
	f.unchanged(t, "refused target", guardedShelfRows)
	got := f.post(t, server.URL, "editor", "SL-2", "1")
	if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState || calls != 1 {
		t.Fatalf("changed in the hook: status=%d body=%s calls=%d, want 409 expected-state, 1 call", got.status, got.raw, calls)
	}
	f.unchanged(t, "changed in the hook", strings.Replace(guardedShelfRows, "(SL-2,approved,1,)", "(SL-2,approved,1,R-2)", 1))
}

func (f guardedShelfFixture) postRaw(t *testing.T, base, body string) shelfAnswer {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, base+guardedShelfRoute, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, f.key, "editor"))
	issued, err := f.csrf.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	out := shelfAnswer{status: response.StatusCode, raw: string(payload)}
	_ = json.Unmarshal(payload, &out.answer)
	return out
}

// In process: the embedding Host's check, and request bodies that name no
// single usable key.
func TestGuardedShelfEmbeddedHostCheckAndKeys(t *testing.T) {
	f := guardedShelfSetup(t, true)
	appendRule(t, f.authzPath, "ORDER_EDITOR", guardedShelfOperation, shelfResource+"SL/9")

	// answers[i] is what call i+1 of one request returns; later calls allow.
	var answers []error
	var seen []string
	address := freeLoopbackAddress(t)
	t.Setenv("TEI_WEB_READ_PG_DSN", guardedShelfHostDSN())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(_ context.Context, subjectID, resourceID string) error {
				seen = append(seen, subjectID+" "+resourceID)
				if len(seen) <= len(answers) {
					return answers[len(seen)-1]
				}
				return nil
			},
		}, f.hostArgs(t, f.root, address))
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the Host did not stop")
		}
	})
	for deadline := time.Now().Add(25 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		select {
		case err := <-done:
			done <- err // the cleanup receives it again
			t.Fatalf("the Host did not start: %v", err)
		default:
		}
		response, err := (&http.Client{Timeout: 500 * time.Millisecond}).Get("http://" + address + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the Host did not become healthy")
		}
	}
	base := "http://" + address

	checked := func(label string, times int) {
		t.Helper()
		if len(seen) != times {
			t.Fatalf("%s: embedding check saw %q, want %d calls", label, seen, times)
		}
		for _, call := range seen {
			if want := guardedShelfSubject + " " + shelfResource + label; call != want {
				t.Fatalf("embedding check saw %q, want %q", call, want)
			}
		}
		seen = nil
	}
	underLock := func(name string, send func() shelfAnswer, status int, code string) {
		t.Helper()
		release := f.lock(t)
		got := guardedShelfReceive(t, name, guardedShelfSend(send))
		release()
		shelfRefused(t, name, got, status, code)
		f.unchanged(t, name, guardedShelfRows)
	}
	sl1 := func() shelfAnswer { return f.post(t, base, "editor", "SL-1", "1") }
	offline := errors.New("directory offline")
	answers = []error{errHostEffectDenied}
	underLock("denied by the embedding check", sl1, http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	checked("SL-1", 1)
	answers = []error{offline}
	underLock("embedding check unavailable", sl1, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE")
	checked("SL-1", 1)

	// Allowed before the read, refused right before the write.
	for _, second := range []struct {
		err    error
		status int
		code   string
	}{
		{errHostEffectDenied, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
		{offline, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE"},
	} {
		answers = []error{nil, second.err}
		got := sl1()
		if got.status != second.status || got.answer.Code != second.code || strings.Contains(got.raw, "directory offline") {
			t.Fatalf("refused on the second call: status=%d body=%s, want %d %s", got.status, got.raw, second.status, second.code)
		}
		f.unchanged(t, "refused on the second call", guardedShelfRows)
		checked("SL-1", 2)
	}
	answers = nil

	// Refused before any row is read.
	for _, body := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"invalid JSON", `{`, http.StatusBadRequest, "INVALID_REQUEST"},
		{"trailing data", `{"label_code":"SL-1"}{}`, http.StatusBadRequest, "INVALID_REQUEST"},
		{"too large", `{"label_code":"SL-1","x":"` + strings.Repeat("a", 1<<16) + `"}`, http.StatusUnprocessableEntity, "TRANSITION_GUARD_UNRESOLVED"},
		{"missing key", `{}`, http.StatusUnprocessableEntity, "TRANSITION_GUARD_UNRESOLVED"},
		{"empty key", `{"label_code":""}`, http.StatusUnprocessableEntity, "TRANSITION_GUARD_UNRESOLVED"},
		{"null key", `{"label_code":null}`, http.StatusUnprocessableEntity, "TRANSITION_GUARD_UNRESOLVED"},
		{"number key", `{"label_code":1}`, http.StatusUnprocessableEntity, "TRANSITION_GUARD_UNRESOLVED"},
		{"unknown field on a granted key", `{"label_code":"SL-1","bogus":"x"}`, http.StatusBadRequest, "INVALID_REQUEST"},
		{"unknown field without a granted key", `{"label_code":"SL-7","bogus":"x"}`, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
		{"ungranted slash key", `{"label_code":"SL/3"}`, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
		{"duplicate member, last not granted", `{"label_code":"SL-1","label_code":"SL-7"}`, http.StatusForbidden, "COMMAND_UNAUTHORIZED"},
	} {
		underLock(body.name, func() shelfAnswer { return f.postRaw(t, base, body.body) }, body.status, body.code)
	}
	seen = nil

	// A rule that spells "/" in a key value grants nothing. The row's own name
	// is "escaped/..."; granted, "SL/9" has no row and answers as SL-4 does.
	underLock("slash key granted by its raw spelling", func() shelfAnswer { return f.post(t, base, "editor", "SL/9", "1") },
		http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	checked("SL/9", 0)
	appendRule(t, f.authzPath, "ORDER_EDITOR", guardedShelfOperation, "sales.shelf_label/escaped/label_code=SL%2F9")
	got := f.post(t, base, "editor", "SL/9", "1")
	if got.status != http.StatusUnprocessableEntity || got.answer.Code != "TRANSITION_GUARD_UNDECIDED" {
		t.Fatalf("granted slash key without a row: status=%d body=%s", got.status, got.raw)
	}
	if want := guardedShelfSubject + " sales.shelf_label/escaped/label_code=SL%2F9"; len(seen) != 1 || seen[0] != want {
		t.Fatalf("embedding check saw %q, want %q once", seen, want)
	}
	seen = nil
	// The last duplicate member is the key that is authorized and read.
	got = f.postRaw(t, base, `{"label_code":"SL-7","label_code":"SL-3","expectedVersion":"1","workspaceRevision":"`+f.revision+`"}`)
	if got.status != http.StatusUnprocessableEntity || got.answer.Code != "TRANSITION_GUARD_NOT_SATISFIED" {
		t.Fatalf("duplicate member, last granted: status=%d body=%s", got.status, got.raw)
	}
	checked("SL-3", 1)
	f.unchanged(t, "keys", guardedShelfRows)

	if got := sl1(); got.status != http.StatusOK || got.answer.Status != "applied" {
		t.Fatalf("allowed: status=%d body=%s", got.status, got.raw)
	}
	checked("SL-1", 2)
	f.unchanged(t, "allowed", strings.Replace(guardedShelfRows, "(SL-1,approved,1,)", "(SL-1,cancelled,2,)", 1))
}

var errProposalRevoked = errors.New("the permission this request was granted is no longer current")

// The order-line save re-checks the granted authority version inside its own transaction, through
// the row lock internal/security/effectcommit/postgres already requires (lock_authority). Expected
// answers and rows are written by hand. "off" is today's path: no check inside the transaction.
func TestTheSaveConfirmsTheAuthorityInItsOwnTransaction(t *testing.T) {
	ctx := context.Background()
	db := normalStartDB(t)
	loaded, err := workspace.Load(normalStartWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop schema if exists proposal_authority cascade`) })
	reset := func() {
		normalStartLineTables(t, db)
		exec(`drop schema if exists proposal_authority cascade; create schema proposal_authority;
create table proposal_authority.authority(subject text, resource text, policy bigint not null, enabled boolean not null, primary key(subject,resource));
insert into proposal_authority.authority values ('editor','order/1001',1,true);
create function proposal_authority.lock_authority(p_subject text,p_resource text,p_policy bigint) returns boolean language plpgsql as $$
declare v_policy bigint; v_enabled boolean; begin
select policy,enabled into v_policy,v_enabled from proposal_authority.authority where subject=p_subject and resource=p_resource for update;
if not found then return false; end if; return v_enabled and v_policy=p_policy; end $$;`)
	}
	const revoke = `update proposal_authority.authority set policy=policy+1, enabled=false where subject='editor'`
	confirm := func(ctx context.Context, tx *sql.Tx, _ command.Request) error {
		var allowed bool
		if err := tx.QueryRowContext(ctx, `select proposal_authority.lock_authority('editor','order/1001',1)`).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return &command.ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "revoked", Cause: errProposalRevoked}
		}
		return nil
	}
	save := func(on bool) string {
		executor := command.PostgresDataExecutor{World: loaded.World, Store: store,
			ScopeValues: map[core.CanonicalID]string{"sales.order.order_id": "1001"}}
		if on {
			executor.ConfirmInTransaction = confirm
		}
		invoker := command.Invoker{World: loaded.World, Executor: executor, Authorizer: command.ReferenceAuthorizer{}, DurableStore: true}
		_, err := invoker.Invoke(ctx, command.Request{
			Application: "order_entry", Pattern: "order_entry.line_update", Capability: "sales.update_line",
			Inputs: map[string]string{"order_line_id": "3", "unit_price": "25",
				"expected:sales.order_line.unit_price": "0", "expected_version": "1"},
		})
		var conflict *saveunit.ExpectedStateConflict
		switch {
		case err == nil:
			return "applied"
		case errors.Is(err, errProposalRevoked):
			var refused *command.ExecutionError
			if !errors.As(err, &refused) || refused.Code != "COMMAND_UNAUTHORIZED" || refused.Retryable() != failure.NotRetryable || command.EffectMayBeUnknown(err) {
				return "misclassified revocation: " + err.Error()
			}
			return "revoked"
		case errors.As(err, &conflict):
			return "conflict"
		}
		return "error: " + err.Error()
	}
	const before, after = "3|1001|2|C-300|5.00|0.00||v1", "3|1001|2|C-300|5.00|25.00||v2"
	want := func(t *testing.T, got, answer, row string) {
		t.Helper()
		stored := normalStartSnapshot(t, db)[2]
		t.Logf("%s row=%s", got, stored)
		if got != answer || stored != row {
			t.Errorf("got %s %s; want %s %s", got, stored, answer, row)
		}
	}
	// waiting returns once a backend that runs pattern is blocked by the given backend.
	waiting := func(t *testing.T, blocker int, pattern string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			var n int
			if err := db.QueryRow(`select count(*) from pg_stat_activity where $1 = any(pg_blocking_pids(pid)) and query ilike $2`, blocker, pattern).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				return
			}
		}
		t.Fatalf("nothing matching %s waits for backend %d", pattern, blocker)
	}
	begin := func(t *testing.T) (*sql.Tx, int) {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		var pid int
		if err := tx.QueryRow(`select pg_backend_pid()`).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		return tx, pid
	}

	t.Run("control_current_permission", func(t *testing.T) { reset(); want(t, save(true), "applied", after) })
	t.Run("off_revoked_after_the_decision", func(t *testing.T) { reset(); exec(revoke); want(t, save(false), "applied", after) })
	t.Run("revoked_after_the_decision", func(t *testing.T) { reset(); exec(revoke); want(t, save(true), "revoked", before) })
	for _, commit := range []bool{true, false} {
		name, answer, row := "revoker_first_commits", "revoked", before
		if !commit {
			name, answer, row = "revoker_first_rolls_back", "applied", after
		}
		t.Run(name, func(t *testing.T) {
			reset()
			tx, pid := begin(t)
			defer tx.Rollback()
			if _, err := tx.Exec(revoke); err != nil {
				t.Fatal(err)
			}
			done := make(chan string, 1)
			go func() { done <- save(true) }()
			waiting(t, pid, "%lock_authority%")
			if commit {
				err = tx.Commit()
			} else {
				err = tx.Rollback()
			}
			if err != nil {
				t.Fatal(err)
			}
			want(t, <-done, answer, row)
		})
	}
	t.Run("save_first_the_revocation_waits", func(t *testing.T) {
		reset()
		tx, pid := begin(t)
		defer tx.Rollback()
		if _, err := tx.Exec(`select 1 from public.order_lines where order_line_id=3 for update`); err != nil {
			t.Fatal(err)
		}
		saved := make(chan string, 1)
		go func() { saved <- save(true) }()
		waiting(t, pid, "%order_lines%")
		var savePid int
		if err := db.QueryRow(`select pid from pg_stat_activity where $1 = any(pg_blocking_pids(pid)) limit 1`, pid).Scan(&savePid); err != nil {
			t.Fatal(err)
		}
		revoked := make(chan error, 1)
		start := time.Now()
		go func() { _, err := db.Exec(revoke); revoked <- err }()
		waiting(t, savePid, "update proposal_authority%")
		// The business row lock now also delays the revocation.
		time.Sleep(700 * time.Millisecond)
		select {
		case <-revoked:
			t.Fatal("the revocation did not wait")
		default:
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		want(t, <-saved, "applied", after)
		if err := <-revoked; err != nil {
			t.Fatal(err)
		}
		t.Logf("the revocation waited %v, as long as the save waited for its row", time.Since(start).Round(100*time.Millisecond))
		want(t, save(true), "revoked", after)
	})
	// A check that cannot answer is not a denial.
	t.Run("check_failure_is_not_a_denial", func(t *testing.T) {
		reset()
		exec(`drop function proposal_authority.lock_authority(text,text,bigint)`)
		if got := save(true); !strings.HasPrefix(got, "error: ") || !strings.Contains(got, "COMMAND_EXECUTION_FAILED") && !strings.Contains(got, "lock_authority") {
			t.Errorf("got %s", got)
		}
		if stored := normalStartSnapshot(t, db)[2]; stored != before {
			t.Errorf("row changed: %s", stored)
		}
	})
	t.Run("scope_condition_still_applies", func(t *testing.T) {
		reset()
		exec(`update public.order_lines set order_id=1002 where order_line_id=3`)
		want(t, save(true), "conflict", "3|1002|2|C-300|5.00|0.00||v1")
	})
}

func TestDeclaredWriterIsAnExactSingleExpectation(t *testing.T) {
	const a = "development/sales/sales_core.order_line"
	const b = "development/other/other_core.order_line"
	for _, tc := range []struct {
		want     string
		values   []string
		accepted bool
	}{
		{"", nil, true}, {"", []string{a}, false}, {a, nil, false}, {a, []string{a}, true},
		{a, []string{b}, false}, {a, []string{a, b}, false}, {a, []string{a, a}, false},
		{a, []string{a + "," + b}, false},
	} {
		h := make(http.Header)
		for _, v := range tc.values {
			h.Add("X-Tei-Writer", v)
		}
		if matchesDeclaredWriter(h, tc.want) != tc.accepted {
			t.Errorf("Host %q, request %q: want match=%t", tc.want, tc.values, tc.accepted)
		}
	}
}

func TestDeclaredWriterScopeUsesMappedNames(t *testing.T) {
	w := ir.World{Persistence: []persistence.Mapping{{
		SemanticData: "sales.order_line", Table: "legacy.items",
		Columns: []persistence.ColumnMapping{{Attribute: "sales.order_line.order_line_id", Column: "item_key"}},
		RelationStorage: []persistence.RelationStorageMapping{{
			Relation:   declaredOrderScopeRelation,
			Components: []persistence.RelationStorageComponentMapping{{SourceAttribute: declaredOrderScopeAttribute, Column: "parent_key"}},
		}},
	}}}
	got, err := orderLineScopeQuery(w)
	if err != nil || got != `select "parent_key"::text from "legacy"."items" where "item_key"::text = $1` {
		t.Fatalf("scope query = %q (%v)", got, err)
	}
	w.Persistence[0].RelationStorage = nil
	if _, err := orderLineScopeQuery(w); err == nil {
		t.Fatal("unmapped scope must never fall back to the reference table")
	}
}

func TestDeclaredWriterRejectsIncompletePhysicalIdentity(t *testing.T) {
	for _, in := range [][3]string{{"", "a", "1"}, {"password=private", "", "1"}, {"password=private", "a", ""}, {"postgres://%zz:private", "a", "1"}} {
		db, err := openDeclaredWriter(in[0], in[1], in[2])
		if db != nil || err == nil || !strings.Contains(err.Error(), "WRITER_TARGET_MISMATCH") || strings.Contains(err.Error(), "private") {
			t.Fatal("expected a refusal without connection fragments")
		}
		// A connection opened later meets the same refusal inside a permission read.
		reason := webcomposition.LogReason(fmt.Errorf("%w: %w", webcomposition.ErrTargetPermissionUnavailable, err))
		if !strings.Contains(reason, "WRITER_TARGET_MISMATCH") || strings.Contains(reason, "private") {
			t.Fatalf("the Host log must name the refusal: %q", reason)
		}
	}
}

// A declared route's request cannot carry a row, so an application generated
// for such an operation could never run it: `tei target` refuses to make one.
func TestTargetRefusesAnOperationThatTakesARow(t *testing.T) {
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei.exe")
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	for name, tc := range map[string]struct {
		workspace func(t *testing.T) string
		operation string
		want      string
	}{
		"create": {func(t *testing.T) string {
			root := shelfNoteWorkspace(t, "")
			guardedShelfEdit(t, root, "semantic/sales/shelf-note.tei", "    output sales.shelf_note\n", "    input shelf_note sales.shelf_note\n    output sales.shelf_note\n")
			return root
		}, noteOperation, "shelf_note: a request to the declared route cannot carry this row input"},
		"create with another data's row": {func(t *testing.T) string {
			root := shelfNoteWorkspace(t, "")
			guardedShelfEdit(t, root, "semantic/sales/shelf-note.tei", "    output sales.shelf_note\n", "    input line sales.order_line\n    output sales.shelf_note\n")
			return root
		}, noteOperation, "line: a request to the declared route cannot carry this row input"},
		"update": {func(t *testing.T) string {
			root := normalStartWorkspace(t)
			// With input bindings the update derivation already refuses this.
			for _, pattern := range []string{"line-update.tei", "line-update-http.tei"} {
				full := filepath.Join(root, "applications", "order-entry", "patterns", pattern)
				raw, err := os.ReadFile(full)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, regexp.MustCompile(`(?m)^ +input .*\n`).ReplaceAll(raw, nil), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			guardedShelfEdit(t, root, "semantic/sales/line-actions.tei", "    input order_line_id sales.order_line_id\n", "    input order_line_id sales.order_line_id\n    input order_line sales.order_line\n")
			return root
		}, normalStartOperationID, "order_line: a request to the declared route cannot carry this row input"},
	} {
		t.Run(name, func(t *testing.T) {
			root := tc.workspace(t)
			dest := filepath.Join(t.TempDir(), "app")
			raw, err := exec.Command(cli, "target", "-workspace", root, "-out", dest, "-module", "example.com/row",
				"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-operation", tc.operation, "-no-checkout").CombinedOutput()
			if err == nil || !strings.Contains(string(raw), tc.want) {
				t.Fatalf("tei target: %v\n%s", err, raw)
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatal("an application was generated")
			}
		})
	}
}
