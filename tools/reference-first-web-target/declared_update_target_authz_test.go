//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// A declared update whose key is neither an order nor an order line is
// authorized per target. The Data here (a shelf label) is public and synthetic.

const (
	shelfOperation = "order_entry.approve_shelf_label"
	shelfResource  = "sales.shelf_label/label_code="
)

type shelfShape struct {
	requires string
	// statusInput declares the transition state as a Capability input too; a
	// declared transition does not need it.
	statusInput bool
	// caption adds one client-mutable input beside the transition.
	caption bool
}

func shelfWorkspace(t *testing.T, shape shelfShape) string {
	t.Helper()
	capabilityInputs := "    input label_code sales.label_code\n"
	bindings := "            input label_code sales.shelf_label.label_code\n"
	writes := "    write sales.shelf_label.status\n"
	if shape.statusInput {
		capabilityInputs += "    input status sales.order_status\n"
		bindings += "            input status sales.shelf_label.status\n"
	}
	if shape.caption {
		capabilityInputs += "    input caption std.text\n"
		bindings += "            input caption sales.shelf_label.caption\n"
		writes += "    write sales.shelf_label.caption\n"
	}
	captionAttribute, captionColumn := "", ""
	if shape.caption {
		captionAttribute = "    attribute caption type std.text\n"
		captionColumn = "    column sales.shelf_label.caption -> caption storage varchar optional\n"
	}
	requires := shape.requires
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
	write("semantic/sales/shelf.tei", `namespace sales

type LabelCode from std.code

data ShelfLabel {
    attribute labelCode type sales.label_code
    attribute status type sales.order_status
`+captionAttribute+`    attribute version type std.integer
}

capability sales.shelf_label.approve {
`+capabilityInputs+`    outcome approved sales.shelf_label
    effect update sales.shelf_label
}
`)
	if requires != "" {
		write("semantic/sales/shelf-guard.tei.md", "# Guard\n\n```tei\nnamespace sales\n\nrule sales.shelf_label.still_draft:\n  sales.shelf_label.status is sales.line_is_absent\n```\n")
		requires = " requires " + requires
	}
	write("databases/sales-core/persistence/shelf-label.tei", `persist sales_core.shelf_label {
    database sales_core
    semantic sales.shelf_label
    table public.shelf_labels

    column sales.shelf_label.label_code -> label_code storage varchar required
    column sales.shelf_label.status -> status storage varchar required
`+captionColumn+`    column sales.shelf_label.version -> row_version storage int64 required

    primary-key sales.shelf_label.label_code
    version sales.shelf_label.version
}
`)
	write("databases/sales-core/contracts/shelf-label.tei", `contract sales_core.shelf_label v1.0 {
    read sales.shelf_label
`+writes+`}
`)
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	raw, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const before = "contract sales_core.order_line ^1"
	if strings.Count(string(raw), before) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", before)
	}
	write("applications/order-entry/application.tei",
		strings.Replace(string(raw), before, before+"\n            contract sales_core.shelf_label ^1", 1))
	write("applications/order-entry/patterns/shelf-label-record.tei", `pattern order_entry.shelf_label_record record {
    data sales.shelf_label
    interaction {
        item sales.shelf_label.label_code
        command sales.shelf_label.approve {
`+bindings+`        }
    }
}
`)
	write("applications/order-entry/patterns/approve-shelf-label.tei", `pattern order_entry.approve_shelf_label command {
    capability sales.shelf_label.approve
    transition sales.shelf_label.status from draft -> approved`+requires+`
    interaction {
        command sales.shelf_label.approve {
`+bindings+`            bind http-api {
                route "/shelf-labels/approve"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/approve-shelf-label.tei", "realize sales.shelf_label.approve with custom go\n")
	return root
}

func shelfTables(t *testing.T, db *sql.DB) {
	t.Helper()
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.shelf_labels`) })
	for _, statement := range []string{
		`drop table if exists public.shelf_labels`,
		`create table public.shelf_labels (label_code varchar primary key, status varchar not null, row_version bigint not null, caption varchar)`,
		`insert into public.shelf_labels values ('SL-1','draft',1,'old'), ('SL-2','draft',1,'old'), ('SL/3','draft',1,'old'), ('SL%2F3','draft',1,'old')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// shelfSnapshot reads every column of every row on the test's own connection.
func shelfSnapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	var out string
	if err := db.QueryRow(`select string_agg(shelf_labels::text, ';' order by label_code) from public.shelf_labels`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// shelfConfig is the normal start config without the order scope, plus the
// operation-level execute grant both verified subjects need first.
func shelfConfig(t *testing.T, root string) (string, string, ed25519.PrivateKey, webcomposition.CSRFIssuer) {
	t.Helper()
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	// The actionId differs from the operation ID, so the per-target action is
	// observably the operation.
	rewriteDeclaredOperation(t, configPath, shelfOperation, normalStartHostAction)
	setShelfScope(t, configPath, "")
	appendRule(t, authzPath, "ORDER_VIEWER", "execute", normalStartHostAction)
	return configPath, authzPath, sessionKey, csrfIssuer
}

func setShelfScope(t *testing.T, configPath, scope string) {
	t.Helper()
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	delete(config, "scopeOrderId")
	if scope != "" {
		config["scopeOrderId"] = scope
	}
	raw, _ = json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendRule(t *testing.T, authzPath, role, action, resource string) {
	t.Helper()
	raw, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	document["rules"] = append(document["rules"].([]any), map[string]any{
		"organization_code": "SALES", "role_code": role, "action": action, "resource": resource, "effect": "allow",
	})
	raw, _ = json.Marshal(document)
	if err := os.WriteFile(authzPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

type shelfAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
}

func shelfPost(t *testing.T, url string, key ed25519.PrivateKey, csrf webcomposition.CSRFIssuer, subject string, body map[string]any) shelfAnswer {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, key, subject))
	issued, err := csrf.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: subject, PrincipalID: "principal-" + subject,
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

func shelfRefused(t *testing.T, label string, got shelfAnswer, status int, code string) {
	t.Helper()
	if got.status != status || got.answer.Status != "rejected" || got.answer.Code != code {
		t.Fatalf("%s: status=%d body=%s, want %d %s", label, got.status, got.raw, status, code)
	}
	if strings.Contains(got.raw, "sales.shelf_label") || strings.Contains(got.raw, "label_code=") {
		t.Fatalf("%s repeated the rule's resource to the caller: %s", label, got.raw)
	}
}

// The normal CLI builds the Host and the application; the application POST is
// authorized per target, and another connection compares every row.
func TestTheNormalHostAuthorizesAGeneratedUpdatePerTarget(t *testing.T) {
	t.Run("status is a capability input", func(t *testing.T) { normalHostShelfApproval(t, shelfShape{statusInput: true}) })
	t.Run("status is only the declared transition", func(t *testing.T) { normalHostShelfApproval(t, shelfShape{}) })
}

func normalHostShelfApproval(t *testing.T, shape shelfShape) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	shelfTables(t, db)
	before := shelfSnapshot(t, db)
	root := shelfWorkspace(t, shape)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", shelfOperation)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	appendRule(t, authzPath, "ORDER_EDITOR", "order_entry.other_operation", shelfResource+"SL-2")
	withoutTargetRule, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	appendRule(t, authzPath, "ORDER_EDITOR", update.Operation, shelfResource+"SL-1")
	granted, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}

	users, err := os.ReadFile(legacyFixturePath(t, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	usersPath := filepath.Join(t.TempDir(), "users.json")
	if err := os.WriteFile(usersPath, users, 0o600); err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	build := func(out, pkg string) {
		t.Helper()
		command := exec.Command("go", "build", "-o", out, pkg)
		command.Dir = repo
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, output)
		}
	}
	hostBinary := filepath.Join(t.TempDir(), "first-web-target"+suffix)
	build(hostBinary, "./tools/reference-first-web-target")
	cli := filepath.Join(t.TempDir(), "tei"+suffix)
	build(cli, "./cmd/tei")

	var stderr, appStderr bytes.Buffer
	start := func(address string, command *exec.Cmd, log *bytes.Buffer) {
		t.Helper()
		command.Stderr = log
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = command.Process.Kill()
			_, _ = command.Process.Wait()
		})
		waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, log)
	}
	hostAddress := freeLoopbackAddress(t)
	host := exec.Command(hostBinary,
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddress,
		"-legacy-users", usersPath,
		"-legacy-authorization", authzPath,
		"-serve-read-from-db",
		"-declared-update-config", configPath,
	)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	start(hostAddress, host, &stderr)

	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/shelf-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", shelfOperation, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target -operation: %v\n%s", err, out)
	}
	var envelope struct {
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || envelope.Result.BinaryPath == "" {
		t.Fatalf("normal tei target answer: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app"+suffix)
	if err := os.WriteFile(appBinary, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL=http://"+hostAddress,
	)
	start(appAddress, app, &appStderr)

	send := func(subject, label, version string) shelfAnswer {
		return shelfPost(t, "http://"+appAddress+update.Route, sessionKey, csrfIssuer, subject,
			map[string]any{"label_code": label, "expectedVersion": version})
	}
	denied := func(name, subject, label string) {
		t.Helper()
		shelfRefused(t, name, send(subject, label, "1"), http.StatusForbidden, "COMMAND_UNAUTHORIZED")
		if got := shelfSnapshot(t, db); got != before {
			t.Fatalf("%s changed the database: %s", name, got)
		}
	}
	// SL-2 is granted for another operation only.
	denied("another target, granted for another operation", "editor", "SL-2")
	denied("another subject", "viewer", "SL-1")
	denied("trailing space", "editor", "SL-1 ")
	denied("unknown target", "editor", "SL-9")

	if err := os.WriteFile(authzPath, withoutTargetRule, 0o600); err != nil {
		t.Fatal(err)
	}
	denied("revoked without a restart", "editor", "SL-1")
	if err := os.WriteFile(authzPath, granted, 0o600); err != nil {
		t.Fatal(err)
	}

	// An unreadable rule or user file is undeterminable, not the startup copy.
	// The Host is asked directly: the generated app reports any 5xx as unknown.
	for _, file := range []struct {
		path string
		good []byte
	}{{authzPath, granted}, {usersPath, users}} {
		if err := os.WriteFile(file.path, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		shelfRefused(t, "unreadable "+filepath.Base(file.path),
			shelfPost(t, "http://"+hostAddress+update.Route, sessionKey, csrfIssuer, "editor",
				map[string]any{"label_code": "SL-1", "expectedVersion": "1", "workspaceRevision": revision}),
			http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE")
		if got := shelfSnapshot(t, db); got != before {
			t.Fatalf("unreadable %s changed the database: %s", file.path, got)
		}
		if err := os.WriteFile(file.path, file.good, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got := send("editor", "SL-1", "7"); got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictRowVersion {
		t.Fatalf("stale version: status=%d body=%s", got.status, got.raw)
	}
	if got := shelfSnapshot(t, db); got != before {
		t.Fatalf("stale version changed the database: %s", got)
	}
	if got := send("editor", "SL-1", "1"); got.status != http.StatusOK || got.answer.Status != "applied" {
		t.Fatalf("allowed target: status=%d body=%s host=%s", got.status, got.raw, stderr.String())
	}
	want := strings.Replace(before, "(SL-1,draft,1,old)", "(SL-1,approved,2,old)", 1)
	if got := shelfSnapshot(t, db); got != want || want == before {
		t.Fatalf("allowed target changed the wrong rows:\n got %s\nwant %s", got, want)
	}
	if got := send("editor", "SL-1", "1"); got.status != http.StatusConflict {
		t.Fatalf("replay: status=%d body=%s", got.status, got.raw)
	}
	if got := shelfSnapshot(t, db); got != want {
		t.Fatalf("replay changed the database: %s", got)
	}
}

// The normal Host start path hands the embedding Host's check to per-target
// updates. Without this pin, dropping that argument would silently skip it.
func TestTheNormalHostStartPassesTheEmbeddingCheckToPerTargetUpdates(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	shelfTables(t, db)
	before := shelfSnapshot(t, db)
	root := shelfWorkspace(t, shelfShape{statusInput: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	for _, label := range []string{"SL-1", "SL-2", "SL/3"} {
		appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+label)
	}

	// The hook runs between the decision and the write; each case sets it.
	var hook func() error
	var seen []string
	address := freeLoopbackAddress(t)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(_ context.Context, subjectID, resourceID string) error {
				seen = append(seen, subjectID+" "+resourceID)
				return hook()
			},
		}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"),
			"-legacy-authorization", authzPath,
			"-serve-read-from-db",
			"-declared-update-config", configPath,
		})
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

	send := func(label string) shelfAnswer {
		return shelfPost(t, "http://"+address+"/shelf-labels/approve", sessionKey, csrfIssuer, "editor",
			map[string]any{"label_code": label, "expectedVersion": "1", "workspaceRevision": revision})
	}
	unchanged := func(name string) {
		t.Helper()
		if got := shelfSnapshot(t, db); got != before {
			t.Fatalf("%s changed the database: %s", name, got)
		}
	}
	hook = func() error { return errHostEffectDenied }
	shelfRefused(t, "embedding denial", send("SL-1"), http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	unchanged("embedding denial")
	hook = func() error { return errors.New("directory offline") }
	got := send("SL-1")
	shelfRefused(t, "embedding check unavailable", got, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE")
	if strings.Contains(got.raw, "directory offline") {
		t.Fatalf("the check's own error reached the caller: %s", got.raw)
	}
	unchanged("embedding check unavailable")
	if want := "subject-order-editor " + shelfResource + "SL-1"; len(seen) != 2 || seen[0] != want {
		t.Fatalf("embedding check saw %q, want %q twice", seen, want)
	}

	// A row whose key holds "/" is named "escaped/...", with "/" written "%2F".
	// A rule that spells it "/" grants nothing.
	hook = func() error { return nil }
	shelfRefused(t, "rule with a raw slash", send("SL/3"), http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	unchanged("rule with a raw slash")
	// The refused key is the caller's text: it stays on the log line it is in.
	var logged bytes.Buffer
	log.SetOutput(&logged)
	got = send("SL-1\nFORGED")
	log.SetOutput(os.Stderr)
	shelfRefused(t, "key with a line break", got, http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	if line := logged.String(); strings.Count(line, "\n") != 1 || !strings.Contains(line, "FORGED") {
		t.Errorf("the refused key broke the log line: %q", line)
	}
	unchanged("key with a line break")
	// A grant given before keys were encoded names the row whose key is the
	// literal text "SL%2F3". It must keep that row and must not reach "SL/3".
	changed := func(step, want string) {
		t.Helper()
		var got string
		if err := db.QueryRow(`select coalesce(string_agg(label_code, ',' order by label_code collate "C"), '') from public.shelf_labels where status <> 'draft' or row_version <> 1`).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: rows changed=%q err=%v, want %q", step, got, err, want)
		}
	}
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+"SL%2F3")
	shelfRefused(t, "earlier grant for the literal text", send("SL/3"), http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	changed("earlier grant, row with a slash", "")
	if got := send("SL%2F3"); got.status != http.StatusOK {
		t.Fatalf("earlier grant for its own row: status=%d body=%s", got.status, got.raw)
	}
	changed("earlier grant, its own row", "SL%2F3")
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, "sales.shelf_label/escaped/label_code=SL%2F3")
	if got := send("SL/3"); got.status != http.StatusOK {
		t.Fatalf("key with a slash: status=%d body=%s", got.status, got.raw)
	}
	changed("grant for the row with a slash", "SL%2F3,SL/3")

	// Authorized, then another connection moves the row: the same UPDATE matches
	// no row and answers with the conflict, not a permission refusal.
	for _, race := range []struct{ label, set, conflict string }{
		{"SL-1", "status = 'cancelled'", webcomposition.ConflictExpectedState},
		{"SL-2", "row_version = 9", webcomposition.ConflictRowVersion},
	} {
		var moved string
		hook = func() error {
			if _, err := db.Exec(`update public.shelf_labels set `+race.set+` where label_code = $1`, race.label); err != nil {
				return err
			}
			moved = shelfSnapshot(t, db)
			return nil
		}
		got := send(race.label)
		if got.status != http.StatusConflict || got.answer.Conflict != race.conflict {
			t.Fatalf("%s moved after the decision: status=%d body=%s, want 409 %s", race.label, got.status, got.raw, race.conflict)
		}
		if after := shelfSnapshot(t, db); after != moved {
			t.Fatalf("%s: the refused save wrote: %s, want %s", race.label, after, moved)
		}
	}
}

type failingExecutor struct{ err error }

func (e failingExecutor) Execute(context.Context, command.Request) (command.Result, error) {
	return command.Result{}, e.err
}

// One normal Host start asks the same database permission twice: before the save
// (hostEffect) and inside its transaction (confirmEffect). A revocation between
// the two is refused for an order line and for a per-target key alike.
func TestTheNormalHostStartConfirmsThePermissionInsideTheSave(t *testing.T) {
	db := normalStartDB(t)
	root := shelfWorkspace(t, shelfShape{statusInput: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	shelfPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+"SL-1")
	raw, err := os.ReadFile(shelfPath)
	if err != nil {
		t.Fatal(err)
	}
	linePath := filepath.Join(t.TempDir(), "line.json")
	if err := os.WriteFile(linePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	const lineOperation = "order_entry.update.sales.order_line"
	rewriteDeclaredOperation(t, linePath, lineOperation, normalStartHostAction)
	setShelfScope(t, linePath, "1001")
	line, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", lineOperation)
	if err != nil {
		t.Fatal(err)
	}

	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.effect_permission`) })
	const revoke = `update public.effect_permission set enabled = false`
	ask := func(row *sql.Row) error {
		var enabled bool
		switch err := row.Scan(&enabled); {
		case errors.Is(err, sql.ErrNoRows), err == nil && !enabled:
			return errHostEffectDenied
		default:
			return err
		}
	}
	const question = `select enabled from public.effect_permission where subject = $1 and resource = $2`
	// between runs after hostEffect said yes. confirming false is a Host whose
	// check in the transaction decides nothing: the answer before this change.
	var between func()
	confirming := true
	inCheck := "" // runs first in the check, to fail it
	address := freeLoopbackAddress(t)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(ctx context.Context, subjectID, resourceID string) error {
				if err := ask(db.QueryRowContext(ctx, question, subjectID, resourceID)); err != nil {
					return err
				}
				between()
				return nil
			},
			confirmEffect: func(ctx context.Context, tx *sql.Tx, subjectID, resourceID string) error {
				if !confirming {
					return nil
				}
				if inCheck == "deadline" {
					bounded, stop := context.WithTimeout(ctx, 300*time.Millisecond)
					defer stop()
					return ask(tx.QueryRowContext(bounded, question+` for update`, subjectID, resourceID))
				}
				if inCheck != "" {
					if _, err := tx.ExecContext(ctx, inCheck); err != nil {
						return err
					}
				}
				return ask(tx.QueryRowContext(ctx, question+` for update`, subjectID, resourceID))
			},
		}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"),
			"-legacy-authorization", authzPath,
			"-serve-read-from-db",
			"-declared-update-config", shelfPath, "-declared-update-config", linePath,
		})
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

	// A route that would save without asking must not start.
	ignored := webHostWiring{
		confirmEffect:   func(context.Context, *sql.Tx, string, string) error { return nil },
		declaredUpdates: []*declaredUpdateWiring{{Route: "/composed", Handler: http.NotFoundHandler()}},
	}
	if err := runCombinedWebTargetWithHost(ctx, ignored, []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", freeLoopbackAddress(t),
		"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
		"-serve-read-from-db", "-declared-update-config", shelfPath,
	}); err == nil || !strings.Contains(err.Error(), "confirmEffect") {
		t.Fatalf("a composed route beside confirmEffect started: %v", err)
	}

	// An Executor that is not the standard save may have written before it passes
	// the check's answer on, so the Host must not say that nothing was written.
	for name, answer := range map[string]error{
		"denial":      &command.ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "driver text"},
		"unavailable": &command.ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "driver text", Cause: webcomposition.ErrTargetPermissionUnavailable},
		"begin":       &command.ExecutionError{Code: "COMMAND_TRANSACTION_BEGIN_FAILED", Message: "driver text", Cause: webcomposition.ErrTargetPermissionUnavailable},
		"bare":        fmt.Errorf("driver text: %w", webcomposition.ErrTargetPermissionUnavailable),
		"conflict":    &saveunit.ExpectedStateConflict{},
		"digest":      &saveunit.SaveError{Code: "SAVE_DETAIL_DIGEST_CONFLICT", Message: "driver text"},
		"header gone": &saveunit.SaveError{Code: "SAVE_PG_PARENT_MISSING", Message: "driver text"},
		"isolation":   fmt.Errorf("driver text: %w", saveunit.ErrIsolationPrerequisite),
	} {
		body := `{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1","workspaceRevision":"` + revision + `"}`
		recorder := httptest.NewRecorder()
		webcomposition.DeclaredUpdateHandler{Update: line, Revision: revision, Invoker: command.Invoker{
			World: loaded.World, Authorizer: command.ReferenceAuthorizer{}, Executor: failingExecutor{answer},
		}}.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, line.Route, strings.NewReader(body)))
		if got := recorder.Body.String(); recorder.Code != http.StatusBadRequest || !strings.Contains(got, `"COMMAND_EXECUTION_FAILED"`) || strings.Contains(got, "driver") || strings.Contains(got, "not saved") {
			t.Errorf("%s from an unproven Executor: status=%d body=%s", name, recorder.Code, got)
		}
	}

	for _, path := range []struct {
		name, route, before, after string
		body                       map[string]any
		row                        func() string
		denied                     string // hostEffect's own refusal code
	}{
		{"line", line.Route, "3|1001|2|C-300|5.00|0.00||v1", "3|1001|2|C-300|5.00|25.00||v2",
			map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}},
			func() string { return normalStartSnapshot(t, db)[2] }, "TARGET_PERMISSION_DENIED"},
		{"target", "/shelf-labels/approve", "(SL-1,draft,1,old)", "(SL-1,approved,2,old)",
			map[string]any{"label_code": "SL-1"},
			func() string {
				var row string
				if err := db.QueryRow(`select shelf_labels::text from public.shelf_labels where label_code = 'SL-1'`).Scan(&row); err != nil {
					t.Fatal(err)
				}
				return row
			}, "COMMAND_UNAUTHORIZED"},
	} {
		path.body["expectedVersion"], path.body["workspaceRevision"] = "1", revision
		send := func() shelfAnswer {
			return shelfPost(t, "http://"+address+path.route, sessionKey, csrfIssuer, "editor", path.body)
		}
		for _, c := range []struct {
			name       string
			confirming bool
			between    func()
			status     int
			code, row  string
			next       bool // the next request meets hostEffect's own refusal
		}{
			{"current", true, func() {}, http.StatusOK, "", path.after, false},
			{"unconfirmed", false, func() { exec(revoke) }, http.StatusOK, "", path.after, true},
			{"revoked", true, func() { exec(revoke) }, http.StatusForbidden, "COMMAND_UNAUTHORIZED", path.before, true},
			{"row deleted", true, func() { exec(`delete from public.effect_permission`) }, http.StatusForbidden, "COMMAND_UNAUTHORIZED", path.before, true},
			{"unavailable", true, func() { exec(`drop table public.effect_permission`) }, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", path.before, false},
		} {
			t.Run(path.name+" "+c.name, func(t *testing.T) {
				normalStartLineTables(t, db)
				shelfTables(t, db)
				exec(`drop table if exists public.effect_permission`)
				exec(`create table public.effect_permission (subject text, resource text, enabled boolean not null, primary key (subject, resource))`)
				exec(`insert into public.effect_permission values ('subject-order-editor', 'order/1001', true), ('subject-order-editor', '` + shelfResource + `SL-1', true)`)
				between, confirming = c.between, c.confirming
				got := send()
				if got.status != c.status || got.answer.Code != c.code {
					t.Errorf("status=%d body=%s, want %d %s", got.status, got.raw, c.status, c.code)
				}
				if strings.Contains(got.raw, "effect_permission") {
					t.Errorf("the check's own error reached the caller: %s", got.raw)
				}
				if row := path.row(); row != c.row {
					t.Errorf("row %s, want %s", row, c.row)
				}
				if c.next {
					shelfRefused(t, "next request", send(), http.StatusForbidden, path.denied)
				}
			})
		}
		// A database fault is not a refusal, its text stays in the Host's log, and
		// only a fault at COMMIT leaves the effect unknown.
		raise := func(code string) string {
			return `raise exception E'driver text\nforged line' using errcode = '` + code + `', schema = 'driver text', table = 'driver text', column = 'driver text', constraint = E'driver text\nforged line';`
		}
		const disconnect = `perform pg_terminate_backend(pg_backend_pid());`
		for _, fault := range []struct {
			name, where, body string
			status            int
			code, answer      string
		}{
			{"disconnected in the update", "update", disconnect, http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", "rejected"},
			{"serialization failure in the update", "update", raise("40001"), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", "rejected"},
			{"deadlock in the update", "update", raise("40P01"), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", "rejected"},
			{"lock timeout in the update", "update", raise("55P03"), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", "rejected"},
			{"statement timeout in the update", "update", raise("57014"), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", "rejected"},
			{"constraint in the update", "update", raise("23505"), http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", "rejected"},
			{"check in the update", "update", raise("23514"), http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", "rejected"},
			{"code taken from a value in the update", "update", raise("ACME1"), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", "rejected"},
			// PostgreSQL itself checks this constraint, whose names are values.
			{"table named after a value in the update", "update", `create temporary table "driver text" (n integer constraint "driver text" check (n > 0)) on commit drop; insert into "driver text" values (0);`, http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", "rejected"},
			{"missing database grant in the update", "update", raise("42501"), http.StatusBadRequest, "COMMAND_EXECUTION_FAILED", "rejected"},
			{"reference restricts", "reference", "", http.StatusBadRequest, "COMMAND_BUSINESS_DENIED", "rejected"},
			{"disconnected at commit", "commit", disconnect, http.StatusBadGateway, "COMMAND_EFFECT_UNKNOWN", "unknown"},
			{"serialization failure at commit", "commit", raise("40001"), http.StatusBadGateway, "COMMAND_EFFECT_UNKNOWN", "unknown"},
			{"disconnected in the check", "check", disconnect, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "rejected"},
			{"serialization failure in the check", "check", raise("40001"), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "rejected"},
			{"deadlock in the check", "check", raise("40P01"), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "rejected"},
			{"lock timeout in the check", "check", raise("55P03"), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "rejected"},
			{"deadline while the check waits for the row", "deadline", "", http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "rejected"},
			{"permission unreadable before the save", "permission", "", http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "rejected"},
			{"scope unreadable", "scope", "", http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "rejected"},
		} {
			if path.name == "target" && fault.where == "scope" {
				continue // a per-target update reads no order scope
			}
			t.Run(path.name+" "+fault.name, func(t *testing.T) {
				normalStartLineTables(t, db)
				shelfTables(t, db)
				exec(`create table if not exists public.effect_permission (subject text, resource text, enabled boolean not null, primary key (subject, resource))`)
				exec(`delete from public.effect_permission; insert into public.effect_permission values ('subject-order-editor', 'order/1001', true), ('subject-order-editor', '` + shelfResource + `SL-1', true)`)
				between, confirming = func() {}, true
				var release *sql.Tx
				restore := `drop function if exists public.fail_save() cascade`
				switch fault.where {
				case "check":
					inCheck = `do $$ begin ` + fault.body + ` end $$`
				case "reference":
					// Real references: 23503, or 23001 from PostgreSQL 18.
					exec(`alter table public.order_lines add constraint driver_line_key unique (order_line_id, unit_price);
						create table public.driver_line_ref as select order_line_id, unit_price from public.order_lines;
						alter table public.driver_line_ref add constraint driver_line_fk foreign key (order_line_id, unit_price) references public.order_lines (order_line_id, unit_price) on update restrict;
						alter table public.shelf_labels add constraint driver_shelf_key unique (label_code, status);
						create table public.driver_shelf_ref as select label_code, status from public.shelf_labels;
						alter table public.driver_shelf_ref add constraint driver_shelf_fk foreign key (label_code, status) references public.shelf_labels (label_code, status) on update restrict`)
					restore = `drop table public.driver_line_ref, public.driver_shelf_ref`
				case "deadline":
					holder, err := db.Begin()
					if err != nil {
						t.Fatal(err)
					}
					release = holder
					between = func() {
						if _, err := holder.Exec(`select 1 from public.effect_permission for update`); err != nil {
							t.Error(err)
						}
					}
					inCheck = "deadline"
					restore = `select 1`
				case "permission":
					// PostgreSQL repeats the stored value it could not convert.
					exec(`alter table public.effect_permission rename to effect_permission_kept;
						create view public.effect_permission as select subject, resource, ('driver text ' || subject)::integer = 1 as enabled from public.effect_permission_kept`)
					restore = `drop view public.effect_permission; alter table public.effect_permission_kept rename to effect_permission`
				case "scope":
					exec(`alter table public.order_lines rename column order_id to driver_text`)
					restore = `alter table public.order_lines rename column driver_text to order_id`
				default:
					trigger, deferred := `create trigger fail_save before update on public.`, ``
					if fault.where == "commit" {
						trigger, deferred = `create constraint trigger fail_save after update on public.`, ` deferrable initially deferred`
					}
					exec(`create function public.fail_save() returns trigger language plpgsql as $$ begin ` + fault.body + ` return new; end $$`)
					for _, table := range []string{"order_lines", "shelf_labels"} {
						exec(trigger + table + deferred + ` for each row execute function public.fail_save()`)
					}
				}
				var logged bytes.Buffer
				log.SetOutput(&logged)
				got := send()
				log.SetOutput(os.Stderr)
				inCheck, between = "", func() {}
				if release != nil {
					_ = release.Rollback()
				}
				exec(restore)
				if got.status != fault.status || got.answer.Code != fault.code || got.answer.Status != fault.answer {
					t.Errorf("status=%d body=%s, want %d %s %s", got.status, got.raw, fault.status, fault.code, fault.answer)
				}
				if strings.Contains(got.raw, "driver") || strings.Contains(got.raw, "SQLSTATE") {
					t.Errorf("the driver's text reached the caller: %s", got.raw)
				}
				if strings.Contains(logged.String(), "driver text") || strings.Contains(logged.String(), "forged") || strings.Contains(logged.String(), "Key (") || strings.Contains(logged.String(), "ACME1") {
					t.Errorf("the database's text reached the Host's log: %q", logged.String())
				}
				if state := regexp.MustCompile(`errcode = '(\w+)'`).FindStringSubmatch(fault.body); state != nil && !strings.Contains(logged.String(), "SQLSTATE "+strings.Replace(state[1], "ACME1", "not listed", 1)) {
					t.Errorf("the Host's log does not name SQLSTATE %s: %q", state[1], logged.String())
				}
				if fault.where == "permission" && !strings.Contains(logged.String(), "SQLSTATE 22P02") {
					t.Errorf("the Host's log does not name the failed conversion: %q", logged.String())
				}
				if fault.where == "reference" && (!strings.Contains(logged.String(), "SQLSTATE 23") || strings.Contains(logged.String(), "driver_")) {
					t.Errorf("the Host's log holds more or less than the SQLSTATE: %q", logged.String())
				}
				if !strings.Contains(logged.String(), "declared update") {
					t.Errorf("the Host's log does not hold the reason: %q", logged.String())
				}
				if row := path.row(); row != path.before {
					t.Errorf("row %s, want %s", row, path.before)
				}
				if again := send(); again.status != http.StatusOK || path.row() != path.after {
					t.Errorf("after the fault: status=%d body=%s row=%s", again.status, again.raw, path.row())
				}
			})
		}
	}
}

func TestPerTargetDeclaredUpdateRefusesAnOrderScopeAndUnmappedRequiresAtStart(t *testing.T) {
	// The start refusals happen before the database is used; this one never connects.
	db, err := sql.Open("pgx", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	start := func(requires, scope string, versioned bool, edit ...func(root string)) error {
		root := shelfWorkspace(t, shelfShape{requires: requires, statusInput: true})
		for _, apply := range edit {
			apply(root)
		}
		if !versioned {
			mapping := filepath.Join(root, "databases", "sales-core", "persistence", "shelf-label.tei")
			raw, err := os.ReadFile(mapping)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(mapping, []byte(strings.Replace(string(raw), "    version sales.shelf_label.version\n", "", 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		configPath, authzPath, _, _ := shelfConfig(t, root)
		setShelfScope(t, configPath, scope)
		_, err = buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
			legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil)
		return err
	}
	if err := start("", "", true); err != nil {
		t.Fatalf("control: a per-target update without a scope must start: %v", err)
	}
	if err := start("", "", false); err == nil || !strings.Contains(err.Error(), "no business row version") {
		t.Fatalf("unversioned: %v", err)
	}
	if err := start("", "1001", true); err == nil || !strings.Contains(err.Error(), "scopeOrderId applies only to order keys") {
		t.Fatalf("scopeOrderId: %v", err)
	}
	if err := start("sales.shelf_label.still_draft", "", true); err != nil {
		t.Fatalf("requires on a mapped read must start: %v", err)
	}
	// The same rule, reading an attribute that no column stores.
	unmappedRead := func(root string) {
		for path, change := range map[string][2]string{
			"semantic/sales/shelf.tei":          {"    attribute version", "    attribute note type std.code\n    attribute version"},
			"semantic/sales/shelf-guard.tei.md": {"sales.shelf_label.status is", "sales.shelf_label.note is"},
		} {
			full := filepath.Join(root, filepath.FromSlash(path))
			raw, err := os.ReadFile(full)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(strings.Replace(string(raw), change[0], change[1], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := start("sales.shelf_label.still_draft", "", true, unmappedRead); err == nil || !strings.Contains(err.Error(), "transition requirements") {
		t.Fatalf("unmapped read: %v", err)
	}
}

// A transition with one client-mutable input beside it: the state and that
// column change in the same UPDATE, or neither does, and the caller cannot
// choose the state.
func TestADeclaredTransitionWithoutAStatusInputWritesStateAndMutableInputTogether(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	shelfTables(t, db)
	before := shelfSnapshot(t, db)
	root := shelfWorkspace(t, shelfShape{caption: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	for _, label := range []string{"SL-1", "SL-2"} {
		appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+label)
	}
	wiring, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(wiring.Handler)
	t.Cleanup(server.Close)
	send := func(label string, extra map[string]any) shelfAnswer {
		body := map[string]any{
			"label_code": label, "caption": "new", "expected": map[string]string{"caption": "old"},
			"expectedVersion": "1", "workspaceRevision": sourceindex.ModelRevision(index),
		}
		for name, value := range extra {
			body[name] = value
		}
		return shelfPost(t, server.URL+wiring.Route, sessionKey, csrfIssuer, "editor", body)
	}
	if got := send("SL-1", map[string]any{"status": "cancelled"}); got.status == http.StatusOK {
		t.Fatalf("a caller-chosen state was accepted: %s", got.raw)
	}
	if got := shelfSnapshot(t, db); got != before {
		t.Fatalf("a caller-chosen state changed the database: %s", got)
	}
	if got := send("SL-1", nil); got.status != http.StatusOK {
		t.Fatalf("transition with a caption: status=%d body=%s", got.status, got.raw)
	}
	want := strings.Replace(before, "(SL-1,draft,1,old)", "(SL-1,approved,2,new)", 1)
	if got := shelfSnapshot(t, db); got != want || want == before {
		t.Fatalf("transition with a caption:\n got %s\nwant %s", got, want)
	}
	if _, err := db.Exec(`update public.shelf_labels set status = 'cancelled' where label_code = 'SL-2'`); err != nil {
		t.Fatal(err)
	}
	moved := shelfSnapshot(t, db)
	if got := send("SL-2", nil); got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
		t.Fatalf("old source state: status=%d body=%s", got.status, got.raw)
	}
	if got := shelfSnapshot(t, db); got != moved {
		t.Fatalf("a refused transition wrote: %s", got)
	}
}

// The label code is stored as int64 here, so "1" and "01" are one row. A rule
// for that row authorizes it in either spelling, and no other row.
func TestTheNormalHostAuthorizesOneIntegerKeyInEverySpelling(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := shelfWorkspace(t, shelfShape{})
	mapping := filepath.Join(root, "databases", "sales-core", "persistence", "shelf-label.tei")
	raw, err := os.ReadFile(mapping)
	if err != nil {
		t.Fatal(err)
	}
	const before = "label_code -> label_code storage varchar"
	if strings.Count(string(raw), before) != 1 {
		t.Fatalf("the mapping does not hold %q once", before)
	}
	if err := os.WriteFile(mapping, []byte(strings.Replace(string(raw), before, "label_code -> label_code storage int64", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.shelf_labels`) })
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	for _, trial := range []struct {
		name, grant, key, rows string
		status                 int
	}{
		{"rule 1, key 1", "1", "1", "1:approved:2 10:draft:1", http.StatusOK},
		{"rule 1, key 01", "1", "01", "1:approved:2 10:draft:1", http.StatusOK},
		{"rule 1, key 10", "1", "10", "1:draft:1 10:draft:1", http.StatusForbidden},
		{"rule 1, key 010", "1", "010", "1:draft:1 10:draft:1", http.StatusForbidden},
	} {
		t.Run(trial.name, func(t *testing.T) {
			for _, statement := range []string{
				`drop table if exists public.shelf_labels`,
				`create table public.shelf_labels (label_code bigint primary key, status varchar not null, row_version bigint not null)`,
				`insert into public.shelf_labels values (1,'draft',1), (10,'draft',1)`,
			} {
				if _, err := db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
			appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+trial.grant)
			address := freeLoopbackAddress(t)
			t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() {
				done <- runCombinedWebTargetWithHost(ctx, webHostWiring{}, []string{
					"-workspace", root, "-application", "order_entry",
					"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
					"-target-revision", testTargetRevision, "-listen", address,
					"-legacy-users", legacyFixturePath(t, "users.json"),
					"-legacy-authorization", authzPath,
					"-serve-read-from-db",
					"-declared-update-config", configPath,
				})
			}()
			defer func() {
				cancel()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Error("the Host did not stop")
				}
			}()
			var stderr bytes.Buffer
			waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)
			got := shelfPost(t, "http://"+address+"/shelf-labels/approve", sessionKey, csrfIssuer, "editor",
				map[string]any{"label_code": trial.key, "expectedVersion": "1", "workspaceRevision": revision})
			var rows string
			if err := db.QueryRow(`select string_agg(label_code || ':' || status || ':' || row_version, ' ' order by label_code) from public.shelf_labels`).Scan(&rows); err != nil {
				t.Fatal(err)
			}
			t.Logf("OBS %s: status=%d code=%s rows=%s", trial.name, got.status, got.answer.Code, rows)
			if got.status != trial.status || rows != trial.rows {
				t.Errorf("status=%d rows=%q, want %d %q (%s)", got.status, rows, trial.status, trial.rows, got.raw)
			}
		})
	}
}

// A save that carries an operation identity keeps the permission check inside
// its transaction: a permission revoked after hostEffect said yes writes
// neither the row nor the receipt.
func TestAnAttemptKeepsThePermissionCheckInsideTheSave(t *testing.T) {
	db := normalStartDB(t)
	root := normalStartWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", normalStartOperationID)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	var database, system string
	if err := db.QueryRow(`select current_database(), system_identifier::text from pg_catalog.pg_control_system()`).Scan(&database, &system); err != nil {
		t.Fatal(err)
	}
	const writer = "development/sales/sales_core.order_line"
	config["writer"], config["writerDatabase"], config["writerSystemId"] = writer, database, system
	raw, _ = json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ddl, err := saveunit.ReceiptTableDDL(declaredReceipts)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.tei_update_receipts`) })
	var confirm error
	asked := 0
	wiring, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db,
		func(context.Context, string, string) error { return nil }, nil,
		func(context.Context, *sql.Tx, string, string) error { asked++; return confirm })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wiring.closeWriter)
	for i, c := range []struct {
		name     string
		confirm  error
		status   int
		row      string
		receipts int
	}{
		{"revoked", errHostEffectDenied, http.StatusForbidden, "3|1001|2|C-300|5.00|0.00||v1", 0},
		{"current", nil, http.StatusOK, "3|1001|2|C-300|5.00|25.00||v2", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			normalStartLineTables(t, db)
			for _, q := range []string{`drop table if exists public.tei_update_receipts`, ddl} {
				if _, err := db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			confirm, asked = c.confirm, 0
			resumable := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Header.Set("X-Tei-Writer", writer)
				r.Header.Set("X-Tei-Attempt", fmt.Sprintf("%032x", i+1))
				if strings.HasSuffix(r.URL.Path, "/result") {
					r.Header.Set("X-Tei-Lookup", "1")
					wiring.resultHandler.ServeHTTP(w, r)
					return
				}
				if resumable {
					r.Header.Set("X-Tei-Resume-Required", "1")
				}
				wiring.Handler.ServeHTTP(w, r)
			}))
			defer server.Close()
			body := map[string]any{
				"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"},
				"expectedVersion": "1", "workspaceRevision": sourceindex.ModelRevision(index),
			}
			got := shelfPost(t, server.URL+update.Route, sessionKey, csrfIssuer, "editor", body)
			var receipts int
			if err := db.QueryRow(`select count(*) from public.tei_update_receipts`).Scan(&receipts); err != nil {
				t.Fatal(err)
			}
			if row := normalStartSnapshot(t, db)[2]; got.status != c.status || row != c.row || receipts != c.receipts || asked != 1 {
				t.Errorf("status=%d body=%s row=%s receipts=%d asked=%d, want %d %s %d 1", got.status, got.raw, row, receipts, asked, c.status, c.row, c.receipts)
			}
			if _, err := db.Exec(`drop table public.tei_update_receipts`); err != nil {
				t.Fatal(err)
			}
			var logged bytes.Buffer
			log.SetOutput(&logged)
			got = shelfPost(t, server.URL+update.Route+"/result", sessionKey, csrfIssuer, "editor", body)
			log.SetOutput(os.Stderr)
			if got.status != http.StatusServiceUnavailable || got.answer.Code != "LOOKUP_UNAVAILABLE" || !strings.Contains(logged.String(), "SQLSTATE 42P01") {
				t.Errorf("lookup without its journal: status=%d body=%s log=%q", got.status, got.raw, logged.String())
			}
			resumable = true
			for _, f := range []struct {
				route, code, reason string
				body                map[string]any
			}{
				{update.Route + "/result", "LOOKUP_UNAVAILABLE", "SAVE_PG_READ_FAILED: SQLSTATE 42P01", map[string]any{"resume": true, "workspaceRevision": sourceindex.ModelRevision(index)}},
				{update.Route, "RECEIPT_UNAVAILABLE", "SAVE_RECEIPT_UNAVAILABLE", body},
			} {
				logged.Reset()
				log.SetOutput(&logged)
				got = shelfPost(t, server.URL+f.route, sessionKey, csrfIssuer, "editor", f.body)
				log.SetOutput(os.Stderr)
				if got.status != http.StatusServiceUnavailable || got.answer.Code != f.code || !strings.Contains(logged.String(), f.reason) {
					t.Errorf("resumption without its journal: status=%d body=%s log=%q", got.status, got.raw, logged.String())
				}
			}
		})
	}
}

// A byte-for-byte journal copy, even under the same login and alias, must
// never certify a different database or a later use of the same business key.
func TestDeclaredReceiptOwnerBindsOriginalAttempt(t *testing.T) {
	cfg := declaredUpdateStartupConfig{
		Writer: "dev/sales/order_line", WriterDatabase: "sales", WriterSystemID: "42",
		OperationID: "update_price", ScopeOrderID: "1001", ActionID: "edit",
	}
	principal := webcomposition.Principal{Issuer: "test", Subject: "user"}
	req := command.Request{Application: "order_entry", Pattern: "edit", Capability: "update",
		Inputs: map[string]string{"line": "3", "price": "35", "expected:price": "25", "expected_version": "2"}}
	update := operations.DeclaredUpdate{Application: "order_entry", Pattern: "edit", Capability: "update", Key: []string{"line"}}
	bound := func(subject, attempt, revision string) string {
		return declaredReceiptOwner(cfg, principal, subject, attempt, revision, update, declaredMaterialOf(update, attempt, req))
	}
	owner := func() string { return bound("linked", "attempt", "rev1") }
	original := owner()
	for label, field := range map[string]*string{
		"database": &cfg.WriterDatabase, "cluster": &cfg.WriterSystemID, "writer": &cfg.Writer,
		"scope": &cfg.ScopeOrderID, "action": &cfg.ActionID, "operation": &cfg.OperationID,
		"issuer": &principal.Issuer, "subject": &principal.Subject,
	} {
		saved := *field
		*field += "2"
		if owner() == original {
			t.Errorf("%s change ignored", label)
		}
		*field = saved
	}
	for field, value := range req.Inputs {
		req.Inputs[field] = value + "1"
		if owner() == original {
			t.Errorf("input %s ignored", field)
		}
		req.Inputs[field] = value
	}
	// What a caller states as a precondition must be bound. A field added to
	// Request later fails here until it is bound or named as Host-made below.
	hostMade := map[string]bool{
		"ExpectedState":   true, // stored values the Host reads for transition guards
		"ExpectedVersion": true, // this route carries the version in Inputs
		"Rows":            true, // this route accepts no detail rows
		"Inputs":          true, // each entry is checked above
	}
	fields := reflect.ValueOf(&req).Elem()
	for i := range fields.NumField() {
		name, field := fields.Type().Field(i).Name, fields.Field(i)
		if hostMade[name] {
			continue
		}
		if field.Kind() != reflect.String {
			t.Errorf("Request.%s is neither bound to the receipt nor named as Host-made", name)
			continue
		}
		saved := field.String()
		field.SetString(saved + "2")
		if owner() == original {
			t.Errorf("Request.%s ignored", name)
		}
		field.SetString(saved)
	}
	if owner() != original {
		t.Fatal("same attempt did not reproduce its identity")
	}
	for _, parts := range [][3]string{{"other", "attempt", "rev1"}, {"linked", "next", "rev1"}, {"linked", "attempt", "rev2"}} {
		if bound(parts[0], parts[1], parts[2]) == original {
			t.Errorf("ignored subject, attempt or revision change: %v", parts)
		}
	}
}

func TestDeclaredAttemptModeChecksBothPathAndMarker(t *testing.T) {
	for _, c := range []struct {
		path          string
		markers       []string
		lookup, valid bool
	}{
		{"/change", nil, false, true},
		{"/change", []string{"1"}, false, false},
		{"/change", []string{""}, false, false},
		{"/change/result", nil, true, false},
		{"/change/result", []string{"1"}, true, true},
		{"/change/result", []string{"1", "1"}, true, false},
		{"/change/result", []string{"0"}, true, false},
		{"/change%2Fresult", []string{"1"}, false, false},
	} {
		r := httptest.NewRequest("POST", c.path, nil)
		for _, value := range c.markers {
			r.Header.Add("X-Tei-Lookup", value)
		}
		if lookup, valid := declaredAttemptMode(r, "/change"); lookup != c.lookup || valid != c.valid {
			t.Errorf("%+v: lookup=%t valid=%t", c, lookup, valid)
		}
	}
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
	}
}

// The owner is compared for a lookup, so what the wire states must reach it.
// The bound call must also keep the Executor it came with: what one request puts
// on it (its scope, its permission check inside the save) is lost with another.
type attemptAuthorizer struct{ err error }

func (a attemptAuthorizer) Authorize(context.Context, command.Request) error { return a.err }

func TestBindingAnAttemptKeepsTheCallAndEveryPrecondition(t *testing.T) {
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	update := operations.DeclaredUpdate{
		Application: "app", Pattern: "edit", Capability: "update", Route: "/change", Key: []string{"id", "part"},
		Mutable: map[string]string{"price": "price"}, Versioned: true, DetailRelation: "lines",
	}
	lookup, authorizer := false, attemptAuthorizer{}
	bind := func(change map[string]any) (owner string, status int, code string) {
		body := map[string]any{
			operations.DeclaredUpdateWorkspaceRevisionField: "rev", "id": "1", "part": "2", "price": "35",
			operations.DeclaredUpdateExpectedField:        map[string]string{"price": "25"},
			operations.DeclaredUpdateExpectedVersionField: "2", operations.DeclaredUpdateDetailDigestField: digest("a"),
		}
		for name, value := range change {
			body[name] = value
			if value == nil {
				delete(body, name)
			}
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		call := command.Invoker{Authorizer: authorizer, Executor: command.PostgresDataExecutor{
			Store:       &saveunit.PostgresStore{},
			ScopeValues: map[core.CanonicalID]string{"order": "1001"},
		}}
		host, err := webcomposition.NewHost(webcomposition.Policy{
			Path: "/change", Method: http.MethodPost, ActionID: "edit", Providers: map[string]string{"p": "issuer"},
		}, webcomposition.Dependencies{
			VerifySession: func(*http.Request) (webcomposition.Principal, error) {
				return webcomposition.Principal{ProviderID: "p", Issuer: "issuer", Subject: "user", PrincipalID: "p:user"}, nil
			},
			VerifyCSRF: func(*http.Request, webcomposition.Principal) bool { return true },
			Authorize:  func(context.Context, webcomposition.Principal, string) (bool, error) { return true, nil },
			Audit:      func(webcomposition.AuditRecord) {},
			Invoke: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				bound, ok := bindDeclaredAttempt(w, r, lookup, false, declaredUpdateStartupConfig{Writer: "w"}, update, "rev", "subject", nil, call)
				if !ok {
					return
				}
				executor := bound.Executor.(command.PostgresDataExecutor)
				if executor.ScopeValues["order"] != "1001" {
					t.Error("the attempt was bound to another Executor")
				}
				owner = reflect.ValueOf(executor.Store).Elem().FieldByName("attempt").Elem().FieldByName("owner").String()
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/change", strings.NewReader(string(raw)))
		r.Header.Set("X-Tei-Attempt", strings.Repeat("a", 32))
		w := httptest.NewRecorder()
		host.ServeHTTP(w, r)
		var answer webcomposition.DeclaredUpdateAnswer
		_ = json.Unmarshal(w.Body.Bytes(), &answer)
		return owner, w.Code, answer.Code
	}
	original, status, code := bind(nil)
	if original == "" {
		t.Fatalf("the attempt was not bound: %d %s", status, code)
	}
	if again, _, _ := bind(nil); again != original {
		t.Fatal("the same request did not reproduce its owner")
	}
	for name, value := range map[string]any{
		"id": "9", "part": "9", "price": "36",
		operations.DeclaredUpdateExpectedField:        map[string]string{"price": "26"},
		operations.DeclaredUpdateExpectedVersionField: "3",
		operations.DeclaredUpdateDetailDigestField:    digest("b"),
	} {
		if owner, status, code := bind(map[string]any{name: value}); owner == "" || owner == original {
			t.Errorf("another %s: owner %q, %d %s", name, owner, status, code)
		}
	}
	for _, value := range []any{nil, "", "sha256:short"} {
		owner, status, code := bind(map[string]any{operations.DeclaredUpdateDetailDigestField: value})
		if owner != "" || status != http.StatusUnprocessableEntity || code != "PRECONDITION_REQUIRED" {
			t.Errorf("detail_digest %v: owner %q, %d %s", value, owner, status, code)
		}
	}
	// A lookup tells a permission that could not be read from a denial, as a save does.
	lookup = true
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("%w: down", webcomposition.ErrTargetPermissionUnavailable), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE"},
		{errHostEffectDenied, http.StatusForbidden, "TARGET_PERMISSION_DENIED"},
	} {
		authorizer.err = c.err
		if owner, status, code := bind(nil); owner != "" || status != c.status || code != c.code {
			t.Errorf("lookup refused with %v: owner %q, %d %s", c.err, owner, status, code)
		}
	}
}

func TestResumeRequiresExplicitWriterAndAttempt(t *testing.T) {
	h := httptest.NewRequest("POST", "/change", nil).Header
	if !validResumeMode(h, false, "") {
		t.Fatal("legacy writer was changed")
	}
	h.Set("X-Tei-Resume-Required", "1")
	if validResumeMode(h, false, "writer") {
		t.Fatal("no attempt")
	}
	h.Set("X-Tei-Attempt", "0123456789abcdef0123456789abcdef")
	if !validResumeMode(h, false, "writer") || validResumeMode(h, true, "writer") || validResumeMode(h, false, "") {
		t.Fatal("only a bound save can opt in")
	}
	h.Add("X-Tei-Resume-Required", "1")
	if validResumeMode(h, false, "writer") {
		t.Fatal("ambiguous opt-in")
	}
}

func TestDeclaredResumeChecksOwnerBeforeScope(t *testing.T) {
	cfg := declaredUpdateStartupConfig{Writer: "primary", WriterDatabase: "sales"}
	principal := webcomposition.Principal{Subject: "user"}
	update := operations.DeclaredUpdate{Application: "order_entry", Pattern: "edit", Capability: "update", Key: []string{"id"}, Mutable: map[string]string{"price": "line.price"}, Versioned: true}
	stated := func(price, digest string) command.Request {
		return command.Request{Application: "order_entry", Pattern: "edit", Capability: "update", DetailDigest: digest,
			Inputs: map[string]string{"id": "3", "price": price, "expected:line.price": "25", "expected_version": "2"}}
	}
	kept := func(material declaredResumeMaterial) string {
		raw, err := json.Marshal(material)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	original := declaredMaterialOf(update, "attempt", stated("35", ""))
	owner := declaredReceiptOwner(cfg, principal, "linked", "attempt", "rev1", update, original)
	valid := func(raw string) bool {
		material, ok := matchesDeclaredMaterial([]byte(raw), owner, cfg, principal, "linked", "attempt", "rev1", update)
		if ok && !reflect.DeepEqual(material, original) {
			t.Errorf("accepted %s as %v", raw, material)
		}
		return ok
	}
	if want := `{"key":{"id":"3"},"requestDigest":"` + original.RequestDigest + `"}`; kept(original) != want {
		t.Fatalf("kept %s, want the key and the digest only", kept(original))
	}
	if !valid(kept(original)) {
		t.Fatal("a matching receipt did not restore its key")
	}
	cfg.WriterDatabase = "other"
	if valid(kept(original)) {
		t.Fatal("accepted a copy on another database")
	}
	cfg.WriterDatabase = "sales"
	principal.Subject = "stranger"
	if valid(kept(original)) {
		t.Fatal("accepted a different principal")
	}
	principal.Subject = "user"
	for name, raw := range map[string]string{
		"another key":            `{"key":{"id":"4"},"requestDigest":"` + original.RequestDigest + `"}`,
		"another price":          kept(declaredMaterialOf(update, "attempt", stated("36", ""))),
		"another detail set":     kept(declaredMaterialOf(update, "attempt", stated("35", "sha256:"+strings.Repeat("ab", 32)))),
		"another attempt":        kept(declaredMaterialOf(update, "other", stated("35", ""))),
		"no key":                 `{"requestDigest":"` + original.RequestDigest + `"}`,
		"an empty key":           `{"key":{"id":""},"requestDigest":"` + original.RequestDigest + `"}`,
		"an extra key":           `{"key":{"id":"3","part":"1"},"requestDigest":"` + original.RequestDigest + `"}`,
		"no digest":              `{"key":{"id":"3"}}`,
		"a field nothing writes": `{"key":{"id":"3"},"requestDigest":"` + original.RequestDigest + `","price":"35"}`,
		"the whole request":      `{"id":"3","price":"35","expected":{"price":"25"},"expectedVersion":"2","workspaceRevision":"rev1"}`,
	} {
		if valid(raw) {
			t.Errorf("accepted %s", name)
		}
	}
}

// A lookup from another tab carries no request of its own: the receipt gives
// back the key and nothing else. The per-target rules and the embedding Host's
// check must still judge the same target as the save, as they stand now. The
// list of unconfirmed saves and the acknowledgement are judged the same way.
func TestAResumedLookupIsAuthorizedPerTargetFromTheKeyAlone(t *testing.T) {
	db := normalStartDB(t)
	shelfTables(t, db)
	root := shelfWorkspace(t, shelfShape{caption: true})
	// A Writer binds to a standard update only, so the caption is a plain edit.
	for _, edit := range [][3]string{
		{"applications/order-entry/patterns/approve-shelf-label.tei", "    transition sales.shelf_label.status from draft -> approved\n", ""},
		{"databases/sales-core/contracts/shelf-label.tei", "    write sales.shelf_label.status\n", ""},
		{"semantic/sales/shelf.tei", "    outcome approved sales.shelf_label\n", "    output sales.shelf_label\n"},
	} {
		full := filepath.Join(root, filepath.FromSlash(edit[0]))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), edit[1]) != 1 {
			t.Fatalf("%s does not hold %q exactly once", edit[0], edit[1])
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), edit[1], edit[2], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const operation = "order_entry.update.sales.shelf_label"
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", operation)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	rewriteDeclaredOperation(t, configPath, operation, normalStartHostAction)
	// The label holds a separator, so its resource is the escaped spelling.
	const target = "sales.shelf_label/escaped/label_code=SL%2F3"
	appendRule(t, authzPath, "ORDER_EDITOR", update.Operation, shelfResource+"SL-2")
	another, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	appendRule(t, authzPath, "ORDER_EDITOR", update.Operation, target)
	granted, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	var database, system string
	if err := db.QueryRow(`select current_database(), system_identifier::text from pg_catalog.pg_control_system()`).Scan(&database, &system); err != nil {
		t.Fatal(err)
	}
	const writer = "development/sales/sales_core.shelf_label"
	config["writer"], config["writerDatabase"], config["writerSystemId"] = writer, database, system
	raw, _ = json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ddl, err := saveunit.ReceiptTableDDL(declaredReceipts)
	if err != nil {
		t.Fatal(err)
	}
	// The Host's own role, without the right to clear pending_owner yet.
	const role = "tei_resume_host"
	const dropRole = `do $$ begin
		if exists (select 1 from pg_catalog.pg_roles where rolname = '` + role + `') then
			drop owned by ` + role + `;
			drop role ` + role + `;
		end if;
	end $$`
	drop := `drop table if exists public.tei_update_receipts; drop table if exists public.shelf_labels; ` + dropRole
	t.Cleanup(func() {
		if _, err := db.Exec(drop); err != nil {
			t.Error(err)
		}
	})
	for _, q := range []string{
		`drop table if exists public.tei_update_receipts`, ddl,
		`alter table public.tei_update_receipts add column if not exists resume_request bytea, add column if not exists pending_owner text`,
		dropRole, `create role ` + role,
		// A recreated public schema grants nothing to everyone.
		`grant usage on schema public to ` + role,
		`grant select, update on public.shelf_labels to ` + role,
		`grant select, insert on public.tei_update_receipts to ` + role,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	query := dsn.Query()
	query.Set("role", role)
	dsn.RawQuery = query.Encode()
	t.Setenv("TEI_WEB_READ_PG_DSN", dsn.String())
	var asked []string
	var embedding error
	wiring, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil,
		func(_ context.Context, _, resource string) error { asked = append(asked, resource); return embedding })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wiring.closeWriter)
	attempt := strings.Repeat("c", 32)
	listing := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Tei-Writer", writer)
		if !listing {
			r.Header.Set("X-Tei-Attempt", attempt)
		}
		if strings.HasSuffix(r.URL.Path, "/result") {
			r.Header.Set("X-Tei-Lookup", "1")
			wiring.resultHandler.ServeHTTP(w, r)
			return
		}
		r.Header.Set("X-Tei-Resume-Required", "2")
		wiring.Handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	revision := sourceindex.ModelRevision(index)
	request := map[string]any{
		"label_code": "SL/3", "caption": "new", "expected": map[string]string{"caption": "old"},
		"expectedVersion": "1", "workspaceRevision": revision,
	}
	saved := shelfPost(t, server.URL+update.Route, sessionKey, csrfIssuer, "editor", request)
	if saved.status != http.StatusOK || saved.answer.Status != "applied" {
		t.Fatalf("save: status=%d body=%s", saved.status, saved.raw)
	}
	after := shelfSnapshot(t, db)
	if !strings.Contains(after, "(SL/3,draft,2,new)") {
		t.Fatalf("the save did not change its row: %s", after)
	}
	receipt := func() string {
		t.Helper()
		var out string
		if err := db.QueryRow(`select to_jsonb(r)::text from public.tei_update_receipts r`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	unconfirmed := receipt()
	// result sends one envelope to the result route and returns what was logged.
	result := func(subject, envelope string) (shelfAnswer, string) {
		t.Helper()
		var logged bytes.Buffer
		log.SetOutput(&logged)
		defer log.SetOutput(os.Stderr)
		listing = envelope == "pending"
		got := shelfPost(t, server.URL+update.Route+"/result", sessionKey, csrfIssuer, subject,
			map[string]any{envelope: true, "workspaceRevision": revision})
		listing = false
		return got, logged.String()
	}
	for _, c := range []struct {
		name      string
		subject   string
		rules     []byte
		embedding error
		status    int
		code      string
		asked     bool
	}{
		{"granted", "editor", granted, nil, http.StatusOK, "LOOKUP_CONFIRMED", true},
		{"granted for another target", "editor", another, nil, http.StatusForbidden, "TARGET_PERMISSION_DENIED", false},
		{"refused by the embedding Host", "editor", granted, errHostEffectDenied, http.StatusForbidden, "TARGET_PERMISSION_DENIED", true},
		{"unreadable rules", "editor", []byte("{"), nil, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", false},
		{"another subject", "viewer", granted, nil, http.StatusConflict, "LOOKUP_NOT_RECORDED", false},
		{"granted again", "editor", granted, nil, http.StatusOK, "LOOKUP_CONFIRMED", true},
	} {
		if err := os.WriteFile(authzPath, c.rules, 0o600); err != nil {
			t.Fatal(err)
		}
		asked, embedding = nil, c.embedding
		got, reason := result(c.subject, "resume")
		if c.status == http.StatusServiceUnavailable && !strings.Contains(reason, "declared update rules could not be read") {
			t.Errorf("%s: the Host's log does not hold the reason: %q", c.name, reason)
		}
		if got.status != c.status || got.answer.Code != c.code {
			t.Errorf("%s: status=%d body=%s, want %d %s", c.name, got.status, got.raw, c.status, c.code)
		}
		if (len(asked) != 0) != c.asked || c.asked && asked[0] != target {
			t.Errorf("%s: the embedding Host was asked about %q", c.name, asked)
		}
		if strings.Contains(got.raw, "SL/3") || strings.Contains(got.raw, "SL%2F3") {
			t.Errorf("%s: the answer names the target: %s", c.name, got.raw)
		}
		listed, _ := result(c.subject, "pending")
		switch {
		case c.status == http.StatusServiceUnavailable:
			if listed.status != c.status || listed.answer.Code != "LOOKUP_UNAVAILABLE" {
				t.Errorf("%s: list: status=%d body=%s", c.name, listed.status, listed.raw)
			}
		case listed.status != http.StatusOK || listed.answer.Status != "pending" || strings.Contains(listed.raw, attempt) != (c.status == http.StatusOK):
			t.Errorf("%s: list: status=%d body=%s", c.name, listed.status, listed.raw)
		}
		// A granted acknowledgement still lacks the column privilege here.
		status, code := c.status, c.code
		if status == http.StatusOK {
			status, code = http.StatusServiceUnavailable, "LOOKUP_UNAVAILABLE"
		}
		noted, logged := result(c.subject, "acknowledge")
		if noted.status != status || noted.answer.Code != code || (c.status == http.StatusOK) != strings.Contains(logged, "acknowledge its receipt: \"SQLSTATE 42501\"") {
			t.Errorf("%s: acknowledgement: status=%d body=%s log=%q", c.name, noted.status, noted.raw, logged)
		}
		if now := receipt(); now != unconfirmed {
			t.Errorf("%s: the receipt changed: %s", c.name, now)
		}
	}
	if _, err := db.Exec(`grant update (pending_owner) on public.tei_update_receipts to ` + role); err != nil {
		t.Fatal(err)
	}
	// The row no longer matches once the acknowledgement reaches it.
	if _, err := db.Exec(`create function public.tei_skip_row() returns trigger language plpgsql as 'begin return null; end'; create trigger tei_skip before update on public.tei_update_receipts for each row execute function public.tei_skip_row()`); err != nil {
		t.Fatal(err)
	}
	if got, logged := result("editor", "acknowledge"); got.answer.Code != "LOOKUP_UNAVAILABLE" || !strings.Contains(logged, `"the receipt changed after it was read"`) || receipt() != unconfirmed {
		t.Errorf("acknowledgement of a changed receipt: status=%d body=%s log=%q", got.status, got.raw, logged)
	}
	if _, err := db.Exec(`drop function public.tei_skip_row() cascade`); err != nil {
		t.Fatal(err)
	}
	var acknowledged string
	if err := db.QueryRow(`select (to_jsonb(r) || '{"pending_owner":null}')::text from public.tei_update_receipts r`).Scan(&acknowledged); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, _ := result("editor", "acknowledge"); got.status != http.StatusOK || got.answer.Status != "acknowledged" || receipt() != acknowledged {
			t.Errorf("acknowledgement: status=%d body=%s receipt=%s", got.status, got.raw, receipt())
		}
	}
	if got, _ := result("editor", "pending"); got.status != http.StatusOK || strings.Contains(got.raw, attempt) {
		t.Errorf("list after the acknowledgement: status=%d body=%s", got.status, got.raw)
	}
	if got, _ := result("editor", "resume"); got.answer.Code != "LOOKUP_CONFIRMED" {
		t.Errorf("lookup after the acknowledgement: status=%d body=%s", got.status, got.raw)
	}
	// The table of row states in the README, in its order. The clearing SQL is
	// the one it gives, so the two cannot differ.
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, clearing, found := strings.Cut(string(readme), "UPDATE public.tei_update_receipts SET resume_request")
	clearing, _, closed := strings.Cut(clearing, ";")
	if !found || !closed {
		t.Fatal("the README gives no clearing SQL")
	}
	clearing = "UPDATE public.tei_update_receipts SET resume_request" + clearing
	const replace = `delete from public.tei_update_receipts; insert into public.tei_update_receipts select * from jsonb_populate_record(null::public.tei_update_receipts, '`
	for _, c := range []struct {
		name, change                       string
		listed                             bool
		resumed, original, noted, clearing int
	}{
		{"no record", `delete from public.tei_update_receipts`, false, 409, 409, 409, 0},
		{"unconfirmed", ``, true, 200, 200, 200, 1},
		{"confirmed", `update public.tei_update_receipts set pending_owner=null`, false, 200, 200, 200, 1},
		{"cleared", `update public.tei_update_receipts set resume_request=null, pending_owner=null`, false, 409, 200, 409, 0},
		{"index alone", `update public.tei_update_receipts set resume_request=null`, false, 409, 200, 409, 1},
		{"whole request kept", `update public.tei_update_receipts set owner='earlier', resume_request=convert_to('{"label_code":"SL/3","caption":"new"}','UTF8')`, false, 409, 409, 409, 1},
	} {
		if _, err := db.Exec(replace + unconfirmed + `'::jsonb); ` + c.change); err != nil {
			t.Fatal(err)
		}
		listed, _ := result("editor", "pending")
		resumed, _ := result("editor", "resume")
		original := shelfPost(t, server.URL+update.Route+"/result", sessionKey, csrfIssuer, "editor", request)
		noted, _ := result("editor", "acknowledge")
		if listed.status != http.StatusOK || strings.Contains(listed.raw, attempt) != c.listed ||
			resumed.status != c.resumed || original.status != c.original || noted.status != c.noted {
			t.Errorf("%s: list %s, resumed %d, original %d, acknowledgement %d", c.name, listed.raw, resumed.status, original.status, noted.status)
		}
		for _, refused := range []shelfAnswer{resumed, original, noted} {
			if refused.status != http.StatusOK && (refused.answer.Status != "unknown" || refused.answer.Code != "LOOKUP_NOT_RECORDED") {
				t.Errorf("%s: %s", c.name, refused.raw)
			}
		}
		// Clearing leaves a recent row alone and keeps every row.
		for _, age := range []struct {
			change string
			rows   int
		}{{`select 1`, 0}, {`update public.tei_update_receipts set recorded_at = recorded_at - interval '31 days'`, c.clearing}} {
			if _, err := db.Exec(age.change); err != nil {
				t.Fatal(err)
			}
			cleared, err := db.Exec(clearing)
			if err != nil {
				t.Fatal(err)
			}
			if rows, _ := cleared.RowsAffected(); rows != int64(age.rows) {
				t.Errorf("%s: cleared %d rows, want %d", c.name, rows, age.rows)
			}
		}
		var left int
		if err := db.QueryRow(`select count(*) from public.tei_update_receipts where resume_request is not null or pending_owner is not null`).Scan(&left); err != nil || left != 0 {
			t.Errorf("%s: %d rows keep a column: %v", c.name, left, err)
		}
	}
	if _, err := db.Exec(`alter table public.tei_update_receipts drop column pending_owner`); err != nil {
		t.Fatal(err)
	}
	if got, logged := result("editor", "pending"); got.answer.Code != "LOOKUP_UNAVAILABLE" || !strings.Contains(logged, `"SQLSTATE 42703"`) {
		t.Errorf("list without its column: status=%d body=%s log=%q", got.status, got.raw, logged)
	}
	if got := shelfSnapshot(t, db); got != after {
		t.Errorf("a lookup changed the rows: %s", got)
	}
}

func TestPendingAttemptRequiresBoundSave(t *testing.T) {
	h := make(http.Header)
	h.Set("X-Tei-Attempt", "0123456789abcdef0123456789abcdef")
	for _, version := range []string{"1", "2", "3", ""} {
		h.Set("X-Tei-Resume-Required", version)
		if validResumeMode(h, false, "writer") != (version == "1" || version == "2") || validResumeMode(h, true, "writer") || validResumeMode(h, false, "") {
			t.Errorf("wrong handling of version %q", version)
		}
	}
}

func TestDeclaredPendingOwnerSeparatesDeploymentAndPrincipal(t *testing.T) {
	cfg := declaredUpdateStartupConfig{Writer: "dev/sales/lines", WriterDatabase: "sales", WriterSystemID: "42", ActionID: "edit", ScopeOrderID: "1001", OperationID: "set_price"}
	principal := webcomposition.Principal{Subject: "user", Issuer: "issuer"}
	update := operations.DeclaredUpdate{Application: "order_entry", Pattern: "edit", Capability: "update"}
	revision, subject := "v1", "linked"
	owner := func() string { return declaredPendingOwner(cfg, principal, subject, revision, update) }
	original := owner()
	for _, field := range []*string{&cfg.Writer, &cfg.WriterDatabase, &cfg.WriterSystemID, &cfg.ActionID, &cfg.ScopeOrderID, &cfg.OperationID,
		&principal.Subject, &principal.Issuer, &subject, &revision, &update.Application, &update.Pattern, &update.Capability} {
		saved := *field
		*field += "2"
		if owner() == original {
			t.Errorf("index ignored change to %q", saved)
		}
		*field = saved
	}
	if owner() != original {
		t.Error("relogin as same subject did not reconstruct index")
	}
}

func TestPendingCandidateRequiresConfirmedResume(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	r := httptest.NewRequest("POST", "/change/result", nil)
	r.Header.Set("X-Tei-Lookup", "1")
	r.Header.Set("X-Tei-Writer", "dev/sales/lines")
	for _, c := range []struct {
		status        int
		code, echo    string
		include, fail bool
	}{
		{200, "LOOKUP_CONFIRMED", id, true, false},
		{200, "LOOKUP_CONFIRMED", "other", false, false},
		{200, "", id, false, false},
		{403, "TARGET_OUT_OF_SCOPE", id, false, false},
		{409, "LOOKUP_NOT_RECORDED", id, false, false},
		{503, "LOOKUP_UNAVAILABLE", id, false, true},
	} {
		handler := http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			var body map[string]any
			if q.Method != "POST" || q.URL.Path != "/change/result" || q.Header.Get("X-Tei-Attempt") != id || q.Header.Get("X-Tei-Lookup") != "1" ||
				q.Header.Get("X-Tei-Writer") != "dev/sales/lines" || json.NewDecoder(q.Body).Decode(&body) != nil || len(body) != 2 || body["resume"] != true || body["workspaceRevision"] != "v1" {
				t.Fatal("candidate lookup must use the same protected route and only the resume envelope")
			}
			w.Header().Set("X-Tei-Attempt", c.echo)
			if c.status != http.StatusOK {
				w.WriteHeader(c.status)
			}
			_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "applied", Code: c.code})
		})
		include, err := verifyPendingAttempt(r, handler, "v1", id)
		if include != c.include || (err != nil) != c.fail {
			t.Errorf("case %+v: include=%t err=%v", c, include, err)
		}
	}
	if r.Header.Get("X-Tei-Attempt") != "" {
		t.Fatal("mutated original request")
	}
	if ok, err := verifyPendingAttempt(r, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Fatal("untrusted candidate reached lookup") }), "v1", ""); ok || err != nil {
		t.Fatal("invalid candidate")
	}
}

func TestDeclaredSessionConfigVerifiesRS256IDToken(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	cfg := declaredUpdateStartupConfig{}
	cfg.Session.Algorithm = "RS256"
	cfg.Session.PublicKey = encode(der)
	cfg.Session.KeyID = "fixture"
	cfg.Session.ProviderID = "test"
	cfg.Session.Issuer = "https://login.example/realms/example"
	cfg.Session.ClientID = "web"
	verification, err := declaredSessionConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	header := encode([]byte(`{"alg":"RS256","kid":"fixture","typ":"JWT"}`))
	claims := encode([]byte(`{"iss":"https://login.example/realms/example","aud":"web","sub":"user","iat":1700000000,"exp":1700000300,"azp":"web"}`))
	data := header + "." + claims
	digest := sha256.Sum256([]byte(data))
	signature, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Unix(1700000100, 0) }
	token := data + "." + encode(signature)
	verified, err := oidclogin.Verify(token, verification, now)
	if err != nil || verified.Identity.Subject != "user" || verified.Identity.ProviderID != "test" {
		t.Fatalf("verified=%+v err=%v", verified, err)
	}
	verification.ClientID = "another-client"
	if _, err := oidclogin.Verify(token, verification, now); err == nil {
		t.Fatal("accepted a different audience")
	}
	cfg.Session.Algorithm = ""
	if _, err := declaredSessionConfig(cfg); err == nil {
		t.Fatal("inferred algorithm from the public key")
	}
	cfg.Session.Algorithm = "RS256"
	cfg.Session.PublicKey = encode(x509.MarshalPKCS1PublicKey(&private.PublicKey))
	if _, err := declaredSessionConfig(cfg); err == nil {
		t.Fatal("accepted a non-PKIX encoding")
	}
}

func TestDeclaredSessionConfigKeepsEdDSAAsDefault(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg := declaredUpdateStartupConfig{}
	cfg.Session.PublicKey = base64.RawURLEncoding.EncodeToString(public)
	for _, algorithm := range []string{"", "EdDSA", "RS256", "unknown"} {
		cfg.Session.Algorithm = algorithm
		config, err := declaredSessionConfig(cfg)
		if algorithm == "" || algorithm == "EdDSA" {
			if err != nil || len(config.Keys) != 1 || config.Keys[0].Alg != oidcjws.AlgEdDSA {
				t.Errorf("%q: %v", algorithm, err)
			}
		} else if err == nil {
			t.Errorf("accepted algorithm %q with raw Ed25519 key", algorithm)
		}
	}
}

func TestOIDCBrowserBindsLoginAndOrigin(t *testing.T) {
	var cfg declaredUpdateStartupConfig
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Session.PublicKey = base64.RawURLEncoding.EncodeToString(pub)
	cfg.Session.KeyID = "key"
	cfg.Session.HeaderName = "X-Test-Session"
	cfg.Session.ClientID = "browser"
	cfg.Session.ProviderID = "test"
	cfg.Session.Issuer = "https://idp.example/realms/test"
	cfg.CSRFKey = browserRandom()
	const origin = "https://app.example"
	const app = "http://127.0.0.1:8082"
	if _, err := newPairedOIDCBrowser(cfg, origin, app, "8083", false, nil); err == nil {
		t.Fatal("accepted a loopback peer for a remote issuer")
	}
	local := cfg
	local.Session.Issuer = "http://127.0.0.1:8080/realms/test"
	for _, port := range []string{"0", "8080", "08080", "8082", "65536", "other", "8081/path"} {
		if _, err := newPairedOIDCBrowser(local, origin, app, port, false, nil); err == nil {
			t.Fatal("accepted peer", port)
		}
	}
	if _, err := newPairedOIDCBrowser(local, origin, app, "8083", false, nil); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"http://app.example", "https://someone@app.example", "https://app.example/path", app} {
		if _, err := newOIDCBrowser(cfg, bad, app); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	h, err := newOIDCBrowser(cfg, origin, app)
	if err != nil {
		t.Fatal(err)
	}
	login := httptest.NewRecorder()
	h.ServeHTTP(login, httptest.NewRequest("GET", origin+"/?order_id=1001", nil))
	loc, err := url.Parse(login.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	q := loc.Query()
	if login.Code != 302 || loc.Host != "idp.example" || q.Get("redirect_uri") != origin+"/callback" || q.Get("code_challenge_method") != "S256" || q.Has("code_verifier") || q.Has("order_id") {
		t.Fatal("unexpected authorization request")
	}
	for _, key := range []string{"nonce", "state", "code_challenge"} {
		if len(q.Get(key)) != 43 {
			t.Fatal(key)
		}
	}
	c := login.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Value == q.Get("state") {
		t.Fatal("invalid login cookie")
	}
	for i, state := range []string{q.Get("state"), "invalid", q.Get("state")} {
		req := httptest.NewRequest("GET", origin+"/callback?code=unused&state="+state, nil)
		if i != 0 {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatal("accepted unbound or replayed callback")
		}
	}
	for from, status := range map[string]int{"": 403, "https://foreign.example": 403, origin: 401} {
		r := httptest.NewRequest("POST", origin+"/operation/result", nil)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", from)
		r.Header.Set(cfg.Session.HeaderName, "untrusted")
		r.AddCookie(c)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal("unexpected POST status", w.Code)
		}
		// Nothing was forwarded, so a screen must be able to read a refusal.
		if w.Body.String() != `{"status":"rejected","code":"HOST_REFUSED"}` || w.Header().Get("Content-Type") != "application/json" {
			t.Fatal("a refused POST does not say so:", w.Body)
		}
	}
}

// The issuer signs both responses. A valid signature alone cannot bind a
// response to the browser that initiated this authorization.
func TestOIDCBrowserNonceAndForwarding(t *testing.T) {
	const origin = "https://app.example"
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	var cfg declaredUpdateStartupConfig
	cfg.Session.HeaderName = "X-Session"
	cfg.Session.KeyID = "fixture"
	cfg.Session.ProviderID = "fixture"
	cfg.Session.ClientID = "browser"
	cfg.Session.PrincipalPrefix = "principal-"
	cfg.Session.PublicKey = encode(pub)
	cfg.CSRFKey = browserRandom()
	type transaction struct{ nonce, challenge string }
	auth := make(chan transaction, 1)
	answers := make(chan string, 2)
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/protocol/openid-connect/userinfo" {
			if r.Header.Get("Authorization") != "Bearer live" || r.Method != "GET" {
				t.Error("wrong UserInfo credentials")
			}
			select {
			case answer := <-answers:
				if answer == "offline" {
					w.WriteHeader(503)
					return
				}
				if answer == "redirect" {
					http.Redirect(w, r, "/other", 302)
					return
				}
				_, _ = w.Write([]byte(answer))
			default:
				t.Error("unexpected UserInfo request")
				w.WriteHeader(500)
			}
			return
		}
		tx := <-auth
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if r.Method != "POST" || r.URL.Path != "/protocol/openid-connect/token" || r.PostFormValue("redirect_uri") != origin+"/callback" || encode(sum[:]) != tx.challenge {
			t.Error("invalid PKCE exchange")
			w.WriteHeader(400)
			return
		}
		now := time.Now()
		payload, _ := json.Marshal(map[string]any{"iss": "http://" + r.Host, "sub": "owner", "azp": "browser", "aud": "browser", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": tx.nonce})
		data := encode([]byte(`{"alg":"EdDSA","kid":"fixture","typ":"JWT"}`)) + "." + encode(payload)
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "live", "id_token": data + "." + encode(ed25519.Sign(priv, []byte(data)))})
	}))
	defer issuer.Close()
	cfg.Session.Issuer = issuer.URL
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || strings.Count(r.Header.Get("X-Session"), ".") != 2 || r.Header.Get("X-Tei-Writer") != "" || r.Header.Get("X-Tei-Lookup") != "1" || strings.Contains(r.Header.Get("Cookie"), "tei_session") || r.Header.Get("X-CSRF-Token") == "" {
			t.Error("invalid edge forwarding")
		}
		w.Header().Set("X-Tei-Attempt", "sensitive")
		w.WriteHeader(204)
	}))
	defer app.Close()
	h, err := newOIDCBrowser(cfg, origin, app.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []bool{true, false} {
		login := httptest.NewRecorder()
		h.ServeHTTP(login, httptest.NewRequest("GET", origin+"/?order_id=1002", nil))
		loc, err := url.Parse(login.Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		q := loc.Query()
		nonce := q.Get("nonce")
		if bad {
			nonce = "different"
		}
		auth <- transaction{nonce, q.Get("code_challenge")}
		callback := httptest.NewRequest("GET", origin+"/callback?code=valid&state="+q.Get("state"), nil)
		callback.AddCookie(login.Result().Cookies()[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, callback)
		if bad {
			if w.Code != 401 {
				t.Fatal("accepted wrong nonce")
			}
			continue
		}
		if w.Code != 303 || w.Header().Get("Location") != "/?order_id=1002" {
			t.Fatal("login failed", w.Code)
		}
		post := httptest.NewRequest("POST", origin+"/save/result", nil)
		for _, c := range w.Result().Cookies() {
			if c.Name == "tei_session" {
				post.AddCookie(c)
			}
		}
		post.Header.Set("Content-Type", "application/json")
		post.Header.Set("Origin", origin)
		post.Header.Set("X-Session", "spoof")
		post.Header.Set("X-Tei-Writer", "spoof")
		post.Header.Set("X-Tei-Lookup", "1")
		ask := func(replies ...string) *httptest.ResponseRecorder {
			t.Helper()
			for _, reply := range replies {
				if reply != "" {
					answers <- reply
				}
			}
			post.Body = http.NoBody
			result := httptest.NewRecorder()
			h.ServeHTTP(result, post)
			if len(answers) != 0 {
				t.Fatalf("UserInfo was not asked for %q", replies)
			}
			return result
		}
		const refused = `{"status":"rejected","code":"HOST_REFUSED"}`
		for _, answer := range []string{`{"sub":"owner"}`, "offline", "redirect", "{}", `{"sub":"owner"} trailing`, `{"sub":"owner"}`} {
			want, body := 503, refused
			if answer == `{"sub":"owner"}` {
				want, body = 204, ""
			}
			replies := []string{answer}
			if want == 204 {
				replies = append(replies, answer)
			}
			if result := ask(replies...); result.Code != want || result.Body.String() != body {
				t.Fatalf("UserInfo %q: got %d %s, want %d %s", answer, result.Code, result.Body, want, body)
			}
		}
		resultAfter := ask(`{"sub":"owner"}`, "offline")
		if resultAfter.Code != 502 || resultAfter.Body.String() != `{"status":"unknown","code":"LOOKUP_UNAVAILABLE"}` || resultAfter.Header().Get("X-Tei-Attempt") != "" {
			t.Fatal("lost identity after forwarding", resultAfter.Code, resultAfter.Body)
		}
		// Once a request is sent on, a lost answer never becomes a refusal.
		app.Close()
		result := ask(`{"sub":"owner"}`)
		if result.Code != 502 || json.Valid(result.Body.Bytes()) {
			t.Fatal("a lost answer was reported as", result.Code, result.Body)
		}
		// Another person ends the session, and the next request finds none.
		for _, answer := range []string{`{"sub":"peer"}`, ""} {
			if result := ask(answer); result.Code != 401 || result.Body.String() != refused {
				t.Fatalf("UserInfo %q: got %d %s", answer, result.Code, result.Body)
			}
		}
	}
}

// The answer about a session can come late: after five seconds, after the ID
// token ended, or after another request already ended the session. None of
// these requests may reach the application.
func TestOIDCBrowserRejectsASessionThatEndsWhileItIsChecked(t *testing.T) {
	const origin = "https://app.example"
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	var cfg declaredUpdateStartupConfig
	cfg.Session.HeaderName, cfg.Session.KeyID, cfg.Session.ProviderID = "X-Session", "fixture", "fixture"
	cfg.Session.ClientID, cfg.Session.PrincipalPrefix = "browser", "principal-"
	cfg.Session.PublicKey, cfg.CSRFKey = encode(pub), browserRandom()
	var nonce, info atomic.Value
	var life, forwarded atomic.Int64
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/userinfo") {
			info.Load().(func(http.ResponseWriter, *http.Request))(w, r)
			return
		}
		now := time.Now()
		payload, _ := json.Marshal(map[string]any{"iss": "http://" + r.Host, "sub": "owner", "azp": "browser", "aud": "browser", "iat": now.Unix(), "exp": now.Unix() + life.Load(), "nonce": nonce.Load()})
		data := encode([]byte(`{"alg":"EdDSA","kid":"fixture","typ":"JWT"}`)) + "." + encode(payload)
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "live", "id_token": data + "." + encode(ed25519.Sign(priv, []byte(data)))})
	}))
	defer issuer.Close()
	cfg.Session.Issuer = issuer.URL
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		forwarded.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer app.Close()
	h, err := newOIDCBrowser(cfg, origin, app.URL)
	if err != nil {
		t.Fatal(err)
	}
	owner := func(w http.ResponseWriter) { _, _ = w.Write([]byte(`{"sub":"owner"}`)) }
	signIn := func(seconds int64) func() (int, string) {
		t.Helper()
		life.Store(seconds)
		login := httptest.NewRecorder()
		h.ServeHTTP(login, httptest.NewRequest("GET", origin+"/", nil))
		to, err := url.Parse(login.Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		nonce.Store(to.Query().Get("nonce"))
		callback := httptest.NewRequest("GET", origin+"/callback?code=valid&state="+to.Query().Get("state"), nil)
		callback.AddCookie(login.Result().Cookies()[0])
		done := httptest.NewRecorder()
		h.ServeHTTP(done, callback)
		if done.Code != http.StatusSeeOther {
			t.Fatal("login failed", done.Code)
		}
		return func() (int, string) {
			post := httptest.NewRequest("POST", origin+"/save/result", nil)
			for _, c := range done.Result().Cookies() {
				if c.Name == "tei_session" {
					post.AddCookie(c)
				}
			}
			post.Header.Set("Content-Type", "application/json")
			post.Header.Set("Origin", origin)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, post)
			return w.Code, w.Body.String()
		}
	}
	const refused = `{"status":"rejected","code":"HOST_REFUSED"}`
	expect := func(name string, code int, body string, want int, sent int64) {
		t.Helper()
		if code != want || (want != http.StatusNoContent && body != refused) || forwarded.Load() != sent {
			t.Fatalf("%s: %d %s, forwarded %d; want %d, forwarded %d", name, code, body, forwarded.Load(), want, sent)
		}
	}

	// A check without an answer ends, and it does not end the session.
	post := signIn(60)
	info.Store(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	began := time.Now()
	code, body := post()
	expect("no answer", code, body, http.StatusServiceUnavailable, 0)
	if took := time.Since(began); took < 4*time.Second || took > 9*time.Second {
		t.Fatal("the check ended after", took)
	}
	info.Store(func(w http.ResponseWriter, _ *http.Request) { owner(w) })
	code, body = post()
	expect("answer again", code, body, http.StatusNoContent, 1)

	// Another request ends the session while the first one waits for its yes.
	asked, release := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	info.Store(func(w http.ResponseWriter, _ *http.Request) {
		if first.CompareAndSwap(false, true) {
			close(asked)
			<-release
			owner(w)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
	type result struct {
		code int
		body string
	}
	waiting := make(chan result, 1)
	go func() { c, b := post(); waiting <- result{c, b} }()
	<-asked
	code, body = post()
	close(release)
	expect("logged out", code, body, http.StatusUnauthorized, 1)
	late := <-waiting
	expect("answered before the logout", late.code, late.body, http.StatusUnauthorized, 1)

	// The ID token ends while the issuer still says yes.
	post = signIn(2)
	info.Store(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2100 * time.Millisecond)
		owner(w)
	})
	code, body = post()
	expect("expired", code, body, http.StatusUnauthorized, 1)
}

// A replacement for the first responder must not replace a missing vote.
func TestWriterUserInfoFailoverRequiresBothNodes(t *testing.T) {
	var mu sync.Mutex
	var primaryStatus, peerStatus int
	var order, expectedHost string
	node := func(name string, code *int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			if r.Host != expectedHost || r.URL.Path != "/realms/test/protocol/openid-connect/userinfo" || r.Header.Get("Authorization") != "Bearer fixture" {
				t.Error("unexpected issuer or request")
			}
			order += name
			w.WriteHeader(*code)
			fmt.Fprint(w, `{"sub":"owner"}`)
		}))
	}
	a := node("A", &primaryStatus)
	defer a.Close()
	b := node("B", &peerStatus)
	defer b.Close()
	u, _ := url.Parse(a.URL)
	mu.Lock()
	expectedHost = u.Host
	mu.Unlock()
	v, _ := url.Parse(b.URL)
	pair := identityPair{port: v.Port()}
	session := browserSession{access: "fixture", principal: webcomposition.Principal{Subject: "owner", Issuer: a.URL + "/realms/test"}}
	for _, row := range []struct {
		a, b, want int
		order      string
	}{
		{200, 200, 200, "AB"}, {503, 200, 503, "AB"}, {401, 200, 401, "BA"},
		{200, 503, 503, "BA"}, {200, 401, 401, "AB"}, {503, 401, 401, "AB"},
		{503, 503, 503, "BA"}, {200, 200, 200, "BA"},
	} {
		mu.Lock()
		order = ""
		primaryStatus, peerStatus = row.a, row.b
		mu.Unlock()
		got := pair.verify(t.Context(), a.Client(), session)
		mu.Lock()
		actual := order
		mu.Unlock()
		if got != row.want || actual != row.order {
			t.Fatalf("%d/%d: got %d %s, want %d %s", row.a, row.b, got, actual, row.want, row.order)
		}
	}
}

// Both providers may still return 200 for the old subject after cache merge.
// A session created under that earlier view must not follow the cluster.
func TestWriterLoginRequiresItsOriginalClusterView(t *testing.T) {
	old, merged := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, test := range []struct {
		a, b string
		want int
	}{
		{old, old, 200}, {old, merged, 401}, {merged, old, 401}, {merged, merged, 401}, {"", old, 401}, {old, "", 401},
	} {
		node := func(view string) *httptest.Server {
			return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reply := map[string]any{"sub": "owner", "tei_writer_online": true}
				if view != "" {
					reply["tei_writer_view"] = view
				}
				json.NewEncoder(w).Encode(reply)
			}))
		}
		a, b := node(test.a), node(test.b)
		u, _ := url.Parse(b.URL)
		pair := identityPair{port: u.Port()}
		session := browserSession{view: old, access: "fixture", principal: webcomposition.Principal{Issuer: a.URL, Subject: "owner"}}
		got := pair.verify(t.Context(), a.Client(), session)
		a.Close()
		b.Close()
		if got != test.want {
			t.Fatalf("original view: got %d, want %d", got, test.want)
		}
	}
}

// Keep the subject and view unchanged. Neither peer can substitute for
// missing durable evidence, even when both HTTP transports return 200.
func TestWriterLoginRequiresPersistentSession(t *testing.T) {
	for _, tt := range []struct {
		a, b any
		want int
	}{
		{true, true, 200}, {true, false, 401}, {false, true, 401}, {false, false, 401},
		{nil, true, 503}, {true, nil, 503}, {"true", true, 503}, {false, nil, 401},
	} {
		node := func(online any) *httptest.Server {
			return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reply := map[string]any{"sub": "owner", "tei_writer_view": "original"}
				if online != nil {
					reply["tei_writer_online"] = online
				}
				json.NewEncoder(w).Encode(reply)
			}))
		}
		a, b := node(tt.a), node(tt.b)
		u, _ := url.Parse(b.URL)
		pair := identityPair{port: u.Port()}
		session := browserSession{view: "original", access: "fixture", principal: webcomposition.Principal{Issuer: a.URL, Subject: "owner"}}
		got := pair.verify(t.Context(), a.Client(), session)
		a.Close()
		b.Close()
		if got != tt.want {
			t.Fatalf("online %v/%v: got %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}
