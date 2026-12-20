package targetgen_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/saveunit"
	"tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/sourceindex"
	"tei/internal/targetgen"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// #9138, candidate for the independent verifier. What is real here and what is
// not:
//
//   - The application binary is generated and built by targetgen from a
//     Workspace that declares the row version and the http-api binding, and it
//     serves the read (/identity) the typed key and displayed values come from.
//   - The write goes through the Host composition that exists today
//     (webcomposition.NewHost): an OIDC ID token verified by TokenSessionVerifier,
//     the signed double-submit CSRF boundary, SubjectLink and the current
//     security.authorize Capability (legacy fixture rules), then the existing
//     command.Invoker with PostgresDataExecutor and saveunit.PostgresStore.
//   - The route, method and body fields are derived with
//     operations.BuildOperationAPI from the declared `bind http-api` command.
//   - NOT adopted, so test-only: the three precondition fields of the body
//     (expected, expectedVersion, workspaceRevision) and the Host handler that
//     turns the body into command.Request. The generated binary has no write
//     route: the product has no decision on that wire yet.
//
// The tokens are signed by a key this test generates; that is a real signature
// check, but it is not a production identity provider.

const (
	hostIssuer   = "https://idp.example.test/tenant-a"
	hostClientID = "tei-order-entry"
	hostProvider = "corp-idp"
	hostHeader   = "X-TEI-Identity-Token"
	hostAction   = "order_entry.line_update_http"
)

type hostWorld struct {
	URL      string
	Revision string
	Route    string
	// Reached counts requests that got past session, CSRF and authorization.
	Reached *atomic.Int64
	Key     ed25519.PrivateKey
	csrf    webcomposition.CSRFIssuer
	// RevokeEditorLink makes the SubjectLink lookup answer "no link".
	RevokeEditorLink *atomic.Bool
	// LoseAcknowledgement makes the executor report an unknown outcome after it
	// has committed.
	LoseAcknowledgement *atomic.Bool
}

type ackLostExecutor struct {
	inner command.Executor
	lose  *atomic.Bool
}

func (e ackLostExecutor) Execute(ctx context.Context, request command.Request) (command.Result, error) {
	result, err := e.inner.Execute(ctx, request)
	if err == nil && e.lose.Load() {
		return command.Result{}, command.NewUnknownExecutionError("COMMIT_ACK_LOST", "the commit acknowledgement was lost", nil)
	}
	return result, err
}

type bindingAdapters func(context.Context, realization.CustomGoBinding) (capabilityinvoke.Adapter, error)

func (f bindingAdapters) ResolveAdapter(ctx context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return f(ctx, binding)
}

func startDeclaredHost(t *testing.T, db *sql.DB, root string) hostWorld {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)

	// Route and method come from the declaration, through the existing API
	// projection; nothing below spells them.
	api, err := operations.BuildOperationAPI(loaded.World, "order_entry", core.CanonicalID("order_entry.update.sales.order_line"))
	if err != nil {
		t.Fatal(err)
	}
	var paths map[string]map[string]json.RawMessage
	raw, _ := json.Marshal(api.Paths)
	if err := json.Unmarshal(raw, &paths); err != nil || len(paths) != 1 {
		t.Fatalf("the declaration must derive exactly one route: %s %v", raw, err)
	}
	var route string
	for path, methods := range paths {
		route = path
		if _, ok := methods["post"]; !ok || len(methods) != 1 {
			t.Fatalf("the declaration must derive POST only: %s", raw)
		}
	}

	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	world := hostWorld{Revision: revision, Route: route, Reached: &atomic.Int64{}, RevokeEditorLink: &atomic.Bool{}, LoseAcknowledgement: &atomic.Bool{}}
	invoker := command.Invoker{
		World:        loaded.World,
		Executor:     ackLostExecutor{inner: command.PostgresDataExecutor{World: loaded.World, Store: store}, lose: world.LoseAcknowledgement},
		Authorizer:   command.ReferenceAuthorizer{},
		DurableStore: true,
	}

	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	world.Key = private
	now := time.Now
	verifier := webcomposition.TokenSessionVerifier{
		HeaderName: hostHeader,
		Config: oidclogin.Config{
			ProviderID: hostProvider, ExpectedIssuer: hostIssuer, ClientID: hostClientID,
			ClockSkew: 30 * time.Second,
			Keys:      []oidcjws.Key{{Kid: "k1", Alg: oidcjws.AlgEdDSA, Public: public}},
		},
		PrincipalID: func(identity identitylink.ExternalIdentity) (string, error) {
			return "principal-" + identity.Subject, nil
		},
		Now: now,
	}
	csrfConfig := webcomposition.CSRFConfig{Key: bytes.Repeat([]byte("k"), 32)}
	csrfVerifier, err := webcomposition.NewCSRFVerifier(csrfConfig)
	if err != nil {
		t.Fatal(err)
	}
	world.csrf, err = webcomposition.NewCSRFIssuer(csrfConfig)
	if err != nil {
		t.Fatal(err)
	}

	// Current authorization: the existing security.authorize Capability over
	// the legacy fixture users, with one added rule for this Action.
	reference := filepath.Join(repositoryRoot(t), "reference", "legacy-auth")
	users, err := legacyauth.LoadFixtureStore(filepath.Join(reference, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	rulesRaw, err := os.ReadFile(filepath.Join(reference, "authorization.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rules map[string]any
	if err := json.Unmarshal(rulesRaw, &rules); err != nil {
		t.Fatal(err)
	}
	rules["rules"] = append(rules["rules"].([]any), map[string]any{
		"organization_code": "SALES", "role_code": "ORDER_EDITOR", "action": "execute", "resource": hostAction, "effect": "allow",
	})
	rulesPath := filepath.Join(t.TempDir(), "authorization.json")
	rulesRaw, _ = json.Marshal(rules)
	if err := os.WriteFile(rulesPath, rulesRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	rule, err := legacyauthorization.LoadFixtureRule(rulesPath)
	if err != nil {
		t.Fatal(err)
	}
	adapter := legacyauthorization.Adapter{Store: users, Rule: rule}
	links := func(_ context.Context, origin webcomposition.ExternalSubject) (webcomposition.SubjectLink, bool, error) {
		switch origin.Subject {
		case "editor":
			if world.RevokeEditorLink.Load() {
				return webcomposition.SubjectLink{}, false, nil
			}
			return webcomposition.SubjectLink{PrincipalID: "principal-editor", SubjectID: "subject-order-editor"}, true, nil
		case "viewer":
			return webcomposition.SubjectLink{PrincipalID: "principal-viewer", SubjectID: "subject-order-viewer"}, true, nil
		}
		return webcomposition.SubjectLink{}, false, nil
	}
	authorize, err := webcomposition.NewCanonicalActionAuthorizer(driver.NewResolver(loaded.World), "order_entry", hostAction, links,
		bindingAdapters(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
			if binding.Identity() != "order_entry/security.authorize" {
				return nil, errors.New("unexpected authorization binding")
			}
			return adapter, nil
		}))
	if err != nil {
		t.Fatal(err)
	}

	host, err := webcomposition.NewHost(webcomposition.Policy{
		Path: route, Method: http.MethodPost, ActionID: hostAction,
		Providers: map[string]string{hostProvider: hostIssuer},
	}, webcomposition.Dependencies{
		VerifySession: verifier.VerifySession,
		VerifyCSRF:    csrfVerifier.VerifyCSRF,
		Authorize:     authorize,
		Invoke: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			world.Reached.Add(1)
			handleDeclaredLineSave(w, r, invoker, revision)
		}),
		Audit: func(webcomposition.AuditRecord) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(host)
	t.Cleanup(server.Close)
	world.URL = server.URL
	return world
}

// lineSaveBody is the derived body (order_line_id, unit_price) plus the three
// precondition fields, which are the test-only proposal.
type lineSaveBody struct {
	OrderLineID       string            `json:"order_line_id"`
	UnitPrice         string            `json:"unit_price"`
	Expected          map[string]string `json:"expected"`
	ExpectedVersion   *string           `json:"expectedVersion"`
	WorkspaceRevision string            `json:"workspaceRevision"`
}

type hostAnswer struct {
	Status string `json:"status"`
	Code   string `json:"code,omitempty"`
	// Conflict says which comparison failed: row-version or expected-state.
	Conflict string `json:"conflict,omitempty"`
	Message  string `json:"message,omitempty"`
}

func handleDeclaredLineSave(w http.ResponseWriter, r *http.Request, invoker command.Invoker, revision string) {
	answer := func(status int, a hostAnswer) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(a)
	}
	var body lineSaveBody
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		answer(http.StatusBadRequest, hostAnswer{Status: "rejected", Code: "INVALID_REQUEST", Message: err.Error()})
		return
	}
	if body.WorkspaceRevision != revision {
		answer(http.StatusConflict, hostAnswer{Status: "rejected", Code: "STALE_WORKSPACE_REVISION", Conflict: "workspace-revision"})
		return
	}
	expectedPrice, ok := body.Expected["unit_price"]
	if body.OrderLineID == "" || body.UnitPrice == "" || !ok || body.ExpectedVersion == nil || len(body.Expected) != 1 {
		answer(http.StatusUnprocessableEntity, hostAnswer{Status: "rejected", Code: "PRECONDITION_REQUIRED"})
		return
	}
	_, err := invoker.Invoke(r.Context(), command.Request{
		Application: "order_entry",
		Pattern:     "order_entry.line_update",
		Capability:  "sales.update_line",
		Inputs: map[string]string{
			"order_line_id":                        body.OrderLineID,
			"unit_price":                           body.UnitPrice,
			"expected:sales.order_line.unit_price": expectedPrice,
			"expected_version":                     *body.ExpectedVersion,
		},
	})
	var conflict *saveunit.ExpectedStateConflict
	switch {
	case err == nil:
		answer(http.StatusOK, hostAnswer{Status: "applied"})
	case command.EffectMayBeUnknown(err):
		// Not "not applied": the commit may have landed. No resend.
		answer(http.StatusBadGateway, hostAnswer{Status: "unknown", Code: "COMMAND_EFFECT_UNKNOWN", Message: "read the row before deciding; do not resend"})
	case errors.As(err, &conflict):
		kind := "expected-state"
		if conflict.Missing {
			kind = "missing"
		} else if conflict.ExpectedVersion != nil && conflict.Stored != nil {
			for attribute, stored := range conflict.Stored {
				if strings.HasSuffix(attribute, "version") && stored != nil && *stored != *conflict.ExpectedVersion {
					kind = "row-version"
				}
			}
		}
		answer(http.StatusConflict, hostAnswer{Status: "rejected", Code: conflict.FailureCode(), Conflict: kind})
	default:
		code, message, _ := command.ReportedFailure(err)
		answer(http.StatusInternalServerError, hostAnswer{Status: "rejected", Code: code, Message: message})
	}
}

func (h hostWorld) token(t *testing.T, subject string, key ed25519.PrivateKey) string {
	t.Helper()
	b64 := base64.RawURLEncoding.EncodeToString
	header, _ := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "k1"})
	claims, _ := json.Marshal(map[string]any{
		"iss": hostIssuer, "sub": subject, "aud": hostClientID,
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Add(-time.Minute).Unix(),
	})
	signing := b64(header) + "." + b64(claims)
	return signing + "." + b64(ed25519.Sign(key, []byte(signing)))
}

type hostCall struct {
	Subject    string
	ForgeToken bool
	NoToken    bool
	NoCSRF     bool
}

func (h hostWorld) save(t *testing.T, call hostCall, body string) (int, hostAnswer) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, h.URL+h.Route, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if !call.NoToken {
		key := h.Key
		if call.ForgeToken {
			_, key, _ = ed25519.GenerateKey(rand.Reader)
		}
		request.Header.Set(hostHeader, h.token(t, call.Subject, key))
	}
	if !call.NoCSRF {
		issued, err := h.csrf.Issue(webcomposition.Principal{ProviderID: hostProvider, Issuer: hostIssuer, Subject: call.Subject, PrincipalID: "principal-" + call.Subject})
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(issued.Cookie)
		request.Header.Set("X-CSRF-Token", issued.Token)
	}
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var answer hostAnswer
	_ = json.Unmarshal(raw, &answer)
	if answer.Status == "" {
		answer.Message = strings.TrimSpace(string(raw))
	}
	return response.StatusCode, answer
}

func versionedLineTables(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, statement := range []string{
		`drop table if exists public.order_lines`, `drop table if exists public.orders`,
		`create table public.orders (order_id bigint primary key, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null)`,
		`create table public.order_lines (order_line_id bigint primary key, order_id bigint not null, line_number bigint not null, item_code varchar not null, quantity numeric not null, unit_price numeric not null, shipped_on date, row_version bigint not null default 1)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.order_lines`)
		_, _ = db.Exec(`drop table if exists public.orders`)
	})
	fixtures := filepath.Join(repositoryRoot(t), "testdata", "destination-order-change")
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("seed %s: %v", seed, err)
		}
	}
}

// snapshotLines reads every column of every order line, plus the orders, over a
// connection the executor and the generated binary do not use.
func snapshotLines(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var out []string
	rows, err := db.Query(`select order_line_id||'|'||order_id||'|'||line_number||'|'||item_code||'|'||quantity::numeric(12,2)||'|'||unit_price::numeric(12,2)||'|'||coalesce(shipped_on::text,'')||'|v'||row_version from public.order_lines order by order_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	rows.Close()
	orders, err := db.Query(`select 'order|'||order_id||'|'||status||'|'||total_amount::numeric(12,2) from public.orders order by order_id`)
	if err != nil {
		t.Fatal(err)
	}
	for orders.Next() {
		var line string
		if err := orders.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	orders.Close()
	return out
}

func startReadApp(t *testing.T, root string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{Root: root, ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres"})
	if err != nil {
		t.Fatalf("generate the application: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{Generation: app, Dir: filepath.Join(t.TempDir(), "build"), ModulePath: "example.com/declared-line-app"})
	if err != nil {
		t.Fatalf("build the generated application: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Logf("generated binary digest=%s", built.BinaryDigest)
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the generated application did not answer: %v\n%s", err, stderr.String())
	}
	return addr
}

// readLineFromApp returns the typed key, displayed price and displayed row
// version of one line, exactly as the generated screen route reports them, and
// the key order of every row.
func readLineFromApp(t *testing.T, addr, want string) (price, version string, keys []string) {
	t.Helper()
	body, status := getScreen(t, "http://"+addr+"/identity?order_id=1001")
	if status != 200 {
		t.Fatalf("identity answered %d: %s", status, body)
	}
	var rows struct {
		Rows []struct {
			Key []struct {
				Attribute string
				Value     *string
			} `json:"key"`
			Values []struct {
				Attribute string
				Value     *string
			} `json:"values"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows.Rows {
		key := ""
		for _, k := range row.Key {
			if strings.EqualFold(k.Attribute, "sales.order_line.order_line_id") && k.Value != nil {
				key = *k.Value
			}
		}
		keys = append(keys, key)
		if key != want {
			continue
		}
		for _, v := range row.Values {
			if v.Value == nil {
				continue
			}
			switch strings.ToLower(v.Attribute) {
			case "sales.order_line.unit_price":
				price = *v.Value
			case "sales.order_line.version":
				version = *v.Value
			}
		}
	}
	return price, version, keys
}

func TestTheDeclaredLineSaveThroughRealSessionChangesOnlyTheNamedPriceAndVersion(t *testing.T) {
	db := realReaderDatabase(t)
	verify := openIndependentConnection(t)
	for _, order := range []string{"line_number, order_line_id", "line_number, unit_price, order_line_id"} {
		t.Run("ORDER BY "+order, func(t *testing.T) {
			versionedLineTables(t, db)
			root := declaredLineSaveWorkspace(t, "ORDER BY "+order)
			app := startReadApp(t, root)
			host := startDeclaredHost(t, db, root)
			editor := hostCall{Subject: "editor"}

			price, version, keys := readLineFromApp(t, app, "3")
			want := []string{"1", "2", "3"}
			if strings.Contains(order, "unit_price") {
				want = []string{"1", "3", "2"}
			}
			if !reflect.DeepEqual(keys, want) {
				t.Fatalf("displayed key order=%v, want %v", keys, want)
			}
			if price != "0" || version != "1" {
				t.Fatalf("generated read of key 3: unit_price=%q version=%q, want 0 and 1", price, version)
			}
			// Hand-written from seed.sql with row_version 1 everywhere.
			base := []string{
				"1|1001|1|A-100|2.00|100.00||v1", "2|1001|2|B-200|0.00|250.00||v1", "3|1001|2|C-300|5.00|0.00||v1",
				"4|1002|1|A-100|3.00|100.00||v1", "5|1002|2|B-200|12.00|250.00||v1",
				"order|1001|draft|12500.00", "order|1002|draft|8300.00", "order|1003|draft|6200.00",
			}
			assertSnapshot := func(want []string) {
				t.Helper()
				if got := snapshotLines(t, verify); !reflect.DeepEqual(got, want) {
					t.Fatalf("independent snapshot\n got %v\nwant %v", got, want)
				}
			}
			assertSnapshot(base)

			body := func(mutate func(map[string]any)) string {
				m := map[string]any{
					"order_line_id": "3", "unit_price": "25",
					"expected":          map[string]string{"unit_price": price},
					"expectedVersion":   version,
					"workspaceRevision": host.Revision,
				}
				if mutate != nil {
					mutate(m)
				}
				raw, _ := json.Marshal(m)
				return string(raw)
			}
			refusals := []struct {
				name     string
				call     hostCall
				body     string
				status   int
				code     string
				conflict string
				reached  bool
			}{
				{"no identity token", hostCall{NoToken: true, Subject: "editor"}, body(nil), 401, "", "", false},
				{"token signed by another key", hostCall{Subject: "editor", ForgeToken: true}, body(nil), 401, "", "", false},
				{"missing CSRF", hostCall{Subject: "editor", NoCSRF: true}, body(nil), 403, "", "", false},
				{"viewer is not granted", hostCall{Subject: "viewer"}, body(nil), 403, "", "", false},
				{"old Workspace revision", editor, body(func(m map[string]any) { m["workspaceRevision"] = "sha256:stale" }), 409, "STALE_WORKSPACE_REVISION", "workspace-revision", true},
				{"old row version", editor, body(func(m map[string]any) { m["expectedVersion"] = "0" }), 409, "SAVE_EXPECTED_STATE_CONFLICT", "row-version", true},
				{"old price", editor, body(func(m map[string]any) { m["expected"] = map[string]string{"unit_price": "250"} }), 409, "SAVE_EXPECTED_STATE_CONFLICT", "expected-state", true},
				{"field outside the declaration", editor, body(func(m map[string]any) { m["quantity"] = "6" }), 400, "INVALID_REQUEST", "", true},
				{"no precondition", editor, body(func(m map[string]any) { delete(m, "expectedVersion") }), 422, "PRECONDITION_REQUIRED", "", true},
			}
			for _, refusal := range refusals {
				before := host.Reached.Load()
				status, answer := host.save(t, refusal.call, refusal.body)
				if status != refusal.status || answer.Status == "applied" {
					t.Fatalf("%s: status=%d answer=%+v, want %d and no application", refusal.name, status, answer, refusal.status)
				}
				if refusal.code != "" && answer.Code != refusal.code {
					t.Fatalf("%s: code=%q, want %q", refusal.name, answer.Code, refusal.code)
				}
				if answer.Conflict != refusal.conflict {
					t.Fatalf("%s: conflict=%q, want %q", refusal.name, answer.Conflict, refusal.conflict)
				}
				if reached := host.Reached.Load() != before; reached != refusal.reached {
					t.Fatalf("%s: reached the Action=%v, want %v", refusal.name, reached, refusal.reached)
				}
				t.Logf("refused %-30s HTTP %d code=%s conflict=%s", refusal.name, status, answer.Code, answer.Conflict)
				assertSnapshot(base)
			}

			// A revoked link is current authorization changing between requests.
			host.RevokeEditorLink.Store(true)
			if status, answer := host.save(t, editor, body(nil)); status != 403 {
				t.Fatalf("revoked link: status=%d answer=%+v, want 403", status, answer)
			}
			host.RevokeEditorLink.Store(false)
			assertSnapshot(base)

			// Unknown outcome: the commit lands, the acknowledgement is lost.
			// The answer must not say "not applied", and nothing resends.
			host.LoseAcknowledgement.Store(true)
			status, answer := host.save(t, editor, body(nil))
			host.LoseAcknowledgement.Store(false)
			if status != 502 || answer.Status != "unknown" {
				t.Fatalf("lost acknowledgement: status=%d answer=%+v, want 502 unknown", status, answer)
			}
			applied := append([]string(nil), base...)
			applied[2] = "3|1001|2|C-300|5.00|25.00||v2"
			assertSnapshot(applied) // the row did change although the answer was "unknown"

			// Back to the seed for the success case.
			versionedLineTables(t, db)
			assertSnapshot(base)
			status, answer = host.save(t, editor, body(nil))
			if status != 200 || answer.Status != "applied" {
				t.Fatalf("save: status=%d answer=%+v, want applied", status, answer)
			}
			assertSnapshot(applied)

			// The same request again carries version 1 and is refused.
			status, answer = host.save(t, editor, body(nil))
			if status != 409 || answer.Conflict != "row-version" {
				t.Fatalf("replay: status=%d answer=%+v, want a 409 row-version conflict", status, answer)
			}
			assertSnapshot(applied)
			_ = fmt.Sprint
		})
	}
}

// No existing mechanism restricts a one-line save to the lines of one order:
// the Store addresses a row by its primary key alone. This test names the
// unmet condition instead of passing without it.
func TestTheDeclaredLineSaveRefusesALineOutsideTheOrder(t *testing.T) {
	t.Skip("unmet: no declared or existing mechanism scopes the save to order 1001; key 4 (order 1002) would be saved with a matching precondition")
}

// openIndependentConnection opens a connection the executor and the generated
// binary do not share, for reading the stored rows back.
func openIndependentConnection(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
