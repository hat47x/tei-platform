//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/operations"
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
			legacyFixturePath(t, "users.json"), authzPath, db, nil, nil)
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
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil)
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

// An int64 label code holds "1" and "01" as one row, and so do the other types
// with several spellings. A rule for that row authorizes it in each of them, and
// no other row.
func TestTheNormalHostAuthorizesOneIntegerKeyInEverySpelling(t *testing.T) {
	t.Run("int64", func(t *testing.T) {
		normalHostKeySpellings(t, "int64", "bigint", "1", "10", []hostKeyTrial{
			{"rule 1, key 1", "1", "1", "approved:2 draft:1", http.StatusOK},
			{"rule 1, key 01", "1", "01", "approved:2 draft:1", http.StatusOK},
			{"rule 1, key 10", "1", "10", "draft:1 draft:1", http.StatusForbidden},
			{"rule 1, key 010", "1", "010", "draft:1 draft:1", http.StatusForbidden},
		})
	})
	t.Run("decimal", func(t *testing.T) {
		normalHostKeySpellings(t, "decimal", "numeric(10,2)", "1", "1.01", []hostKeyTrial{
			{"rule 1, key 1.00", "1", "1.00", "approved:2 draft:1", http.StatusOK},
			{"rule 1, key 1.01", "1", "1.01", "draft:1 draft:1", http.StatusForbidden},
			// A rule under a former spelling stops until it is given again.
			{"rule 1.00, key 1.00", "1.00", "1.00", "draft:1 draft:1", http.StatusForbidden},
			{"rules 1.00 and 1, key 1.00", "1.00 1", "1.00", "approved:2 draft:1", http.StatusOK},
			// A refusal under a former name stops too, and that opens the row.
			{"rule 1, the embedding Host refuses 1.00", "1 !1.00", "1.00", "approved:2 draft:1", http.StatusOK},
			{"rule 1, the embedding Host refuses 1", "1 !1", "1.00", "draft:1 draft:1", http.StatusForbidden},
		})
	})
	t.Run("datetime-tz", func(t *testing.T) {
		normalHostKeySpellings(t, "datetime-tz", "timestamptz", "2026-12-01T00:00:00Z", "2026-12-01T09:00:00Z", []hostKeyTrial{
			{"rule UTC, key +09:00", "2026-12-01T00:00:00.000000Z", "2026-12-01T09:00:00+09:00", "approved:2 draft:1", http.StatusOK},
			{"rule UTC, another moment", "2026-12-01T00:00:00.000000Z", "2026-12-01T09:00:00Z", "draft:1 draft:1", http.StatusForbidden},
		})
	})
	t.Run("boolean", func(t *testing.T) {
		normalHostKeySpellings(t, "boolean", "boolean", "true", "false", []hostKeyTrial{
			{"rule true, key true", "true", "true", "draft:1 approved:2", http.StatusOK},
			{"rule true, key false", "true", "false", "draft:1 draft:1", http.StatusForbidden},
		})
	})
	t.Run("date", func(t *testing.T) {
		normalHostKeySpellings(t, "date", "date", "2026-12-01", "2026-12-02", []hostKeyTrial{
			{"rule 1 December, its key", "2026-12-01", "2026-12-01", "approved:2 draft:1", http.StatusOK},
			{"rule 1 December, another day", "2026-12-01", "2026-12-02", "draft:1 draft:1", http.StatusForbidden},
		})
	})
	t.Run("the generated page", theGeneratedPageSendsAKeyTheHostAuthorizes)
}

type hostKeyTrial struct {
	name   string
	grant  string // the key values of the rules; "!" marks one the embedding Host refuses
	key    string
	rows   string // in key order
	status int
}

func normalHostKeySpellings(t *testing.T, storage, column, first, other string, trials []hostKeyTrial) {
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
	if err := os.WriteFile(mapping, []byte(strings.Replace(string(raw), before, "label_code -> label_code storage "+storage, 1)), 0o644); err != nil {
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
	for _, trial := range trials {
		t.Run(trial.name, func(t *testing.T) {
			for _, statement := range []string{
				`drop table if exists public.shelf_labels`,
				`create table public.shelf_labels (label_code ` + column + ` primary key, status varchar not null, row_version bigint not null)`,
				`insert into public.shelf_labels values ('` + first + `','draft',1), ('` + other + `','draft',1)`,
			} {
				if _, err := db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
			refused := map[string]bool{}
			for _, value := range strings.Fields(trial.grant) {
				if name, no := strings.CutPrefix(value, "!"); no {
					refused[shelfResource+name] = true
					continue
				}
				appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+value)
			}
			address := freeLoopbackAddress(t)
			t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() {
				done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
					hostEffect: func(_ context.Context, _, resource string) error {
						if refused[resource] {
							return errHostEffectDenied
						}
						return nil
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
			if err := db.QueryRow(`select string_agg(status || ':' || row_version, ' ' order by label_code) from public.shelf_labels`).Scan(&rows); err != nil {
				t.Fatal(err)
			}
			t.Logf("OBS %s: status=%d code=%s rows=%s", trial.name, got.status, got.answer.Code, rows)
			if got.status != trial.status || rows != trial.rows {
				t.Errorf("status=%d rows=%q, want %d %q (%s)", got.status, rows, trial.status, trial.rows, got.raw)
			}
		})
	}
}

var rowSelectionLink = regexp.MustCompile(`href="([^"]*selected=[^"]*)"`)

// The page writes a row's key in its own spelling. Saving the row it shows must
// reach that row under the rule given for the one spelling (#8563).
func theGeneratedPageSendsAKeyTheHostAuthorizes(t *testing.T) {
	build := buildDetailGuardBinaries(t)
	t.Setenv("TZ", "Asia/Tokyo") // the application writes a moment in its own zone
	for _, scene := range []struct{ semantic, storage, column, stored, shown, granted string }{
		{"std.decimal", "decimal", "numeric(10,2)", "1", "1.00", "1"},
		{"std.datetime", "datetime-tz", "timestamptz", "2026-12-01T00:00:00Z", "2026-12-01T09:00:00+09:00", "2026-12-01T00:00:00.000000Z"},
		{"std.boolean", "boolean", "boolean", "true", "true", "true"},
	} {
		t.Run(scene.storage, func(t *testing.T) {
			// A connection keeps the plan of the table it saw, so each type has its own.
			db := normalStartDB(t)
			normalStartLineTables(t, db)
			t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.shelf_labels`) })
			root := keyPageWorkspace(t, scene.semantic, scene.storage)
			loaded, err := workspace.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			index, err := workspace.BuildSourceIndex(root, loaded)
			if err != nil {
				t.Fatal(err)
			}
			update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(shelfOperation))
			if err != nil {
				t.Fatal(err)
			}
			app := generateKeyPage(t, build.cli, root)
			for grant, want := range map[string]string{scene.granted: "200 approved:2", "other": "403 draft:1"} {
				for _, statement := range []string{
					`drop table if exists public.shelf_labels`,
					`create table public.shelf_labels (label_code ` + scene.column + ` primary key, status varchar not null, row_version bigint not null)`,
					`insert into public.shelf_labels values ('` + scene.stored + `','draft',1)`,
				} {
					detailGuardExec(t, db, statement)
				}
				configPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
				appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+grant)
				wiring, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
					legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				server := httptest.NewServer(wiring.Handler)
				t.Cleanup(server.Close)
				host := guardWiringFixture{update: update, sessionKey: sessionKey, csrfIssuer: csrfIssuer, revision: sourceindex.ModelRevision(index)}
				chain := startDetailGuardApp(t, app, detailGuardHost{address: strings.TrimPrefix(server.URL, "http://")})

				link := rowSelectionLink.FindStringSubmatch(detailGuardPage(t, chain.appURL+"/"))
				if link == nil {
					t.Fatal("the page offers no row")
				}
				form := detailGuardFormBody.FindStringSubmatch(detailGuardPage(t, chain.appURL+"/"+strings.TrimPrefix(html.UnescapeString(link[1]), "/")))
				if form == nil {
					t.Fatal("the row offers no form")
				}
				var body map[string]any
				if err := json.Unmarshal([]byte(html.UnescapeString(form[1])), &body); err != nil {
					t.Fatal(err)
				}
				code, answer := host.send(t, chain.appURL, body)
				var row string
				if err := db.QueryRow(`select status || ':' || row_version from public.shelf_labels`).Scan(&row); err != nil {
					t.Fatal(err)
				}
				t.Logf("OBS rule %s, the page sends %v: %d %s, row %s", grant, body["label_code"], code, answer.Code, row)
				wantCode := http.StatusOK
				if strings.HasPrefix(want, "403") {
					wantCode = http.StatusForbidden
				}
				if body["label_code"] != scene.shown || code != wantCode || row != want[4:] {
					t.Errorf("rule %s: the page sends %v, got %d %s %+v, want %s and %s", grant, body["label_code"], code, row, answer, scene.shown, want)
				}
			}
		})
	}
}

// keyPageWorkspace offers the shelf labels on a list, keyed by one type.
func keyPageWorkspace(t *testing.T, semantic, storage string) string {
	t.Helper()
	root := shelfWorkspace(t, shelfShape{})
	for path, edits := range map[string][]string{
		"databases/sales-core/persistence/shelf-label.tei": {"label_code -> label_code storage varchar", "label_code -> label_code storage " + storage},
		"semantic/sales/shelf.tei": {
			"attribute labelCode type sales.label_code", "attribute labelCode type " + semantic,
			"input label_code sales.label_code", "input label_code " + semantic,
			// A list needs a rule of its own.
			"capability sales.shelf_label.approve", "validation sales.shelf_label.version_positive positive {\n    attribute sales.shelf_label.version\n}\n\ncapability sales.shelf_label.approve"},
		"applications/order-entry/application.tei": {"    uses validation sales.order_line.quantity_positive\n",
			"    uses validation sales.order_line.quantity_positive\n    uses validation sales.shelf_label.version_positive\n"},
		"databases/sales-core/contracts/shelf-label.tei": {"    read sales.shelf_label\n",
			"    read sales.shelf_label\n    query list_all {\n        result sales.shelf_label many\n    }\n"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for i := 0; i < len(edits); i += 2 {
			if strings.Count(text, edits[i]) != 1 {
				t.Fatalf("%s does not hold %q exactly once", path, edits[i])
			}
			text = strings.Replace(text, edits[i], edits[i+1], 1)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"shelf-label-list.sql": "SELECT label_code, status, row_version FROM public.shelf_labels ORDER BY label_code;\n",
		"shelf-label-list.tei": `contract-query-sql-realization {
    database sales_core
    contract sales_core.shelf_label
    query list_all
    sql postgres file "shelf-label-list.sql"
    result {
        column label_code -> sales.shelf_label.label_code
        column status -> sales.shelf_label.status
        column row_version -> sales.shelf_label.version
    }
}
`,
	} {
		if err := os.WriteFile(filepath.Join(root, "databases", "sales-core", "query-realizations", name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func generateKeyPage(t *testing.T, cli, root string) string {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target", "-workspace", root, "-out", dest, "-module", "example.com/key-page-proof",
		"-reader", "sales_core/sales_core.shelf_label/list_all/sql/postgres",
		"-operation", shelfOperation, "-build", "-no-checkout").CombinedOutput()
	var envelope struct {
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err != nil || json.Unmarshal(out, &envelope) != nil || envelope.Result.BinaryPath == "" {
		t.Fatalf("tei target: %v\n%s", err, out)
	}
	binary := filepath.Join(dest, envelope.Result.BinaryPath)
	if err := os.Chmod(binary, 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}
