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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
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
//     Workspace that declares the row version and the http-api binding. It
//     serves the read (/identity) the typed key and displayed values come from
//     and the declared update route, which forwards to the Host with the
//     caller's credentials unchanged.
//   - The Host is the composition that exists today
//     (webcomposition.NewHost): an OIDC ID token verified by TokenSessionVerifier,
//     the signed double-submit CSRF boundary, SubjectLink and the current
//     security.authorize Capability (legacy fixture rules), then the existing
//     command.Invoker with PostgresDataExecutor and saveunit.PostgresStore.
//   - The route, method, key and changeable inputs are derived by
//     operations.DeriveDeclaredUpdate from the declared `bind http-api` command.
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
	// Routes maps operation IDs to their declared paths when the Host serves
	// more than one operation over the same session and authorization wiring.
	Routes map[string]string
	// Reached counts requests that got past session, CSRF and authorization.
	Reached *atomic.Int64
	Key     ed25519.PrivateKey
	csrf    webcomposition.CSRFIssuer
	// RevokeEditorLink makes the SubjectLink lookup answer "no link".
	RevokeEditorLink *atomic.Bool
	// LoseAcknowledgement makes the executor report an unknown outcome after it
	// has committed.
	LoseAcknowledgement *atomic.Bool
	// CommandAuthorizer is the per-target authorization decision the Invoker
	// consults. Existing tests leave it allowing every request; the browser
	// resend test changes it after the first write has committed.
	CommandAuthorizer *screenOperationRetryAuthorizer
}

type ackLostExecutor struct{ inner command.Executor }

func (e ackLostExecutor) Execute(ctx context.Context, request command.Request) (command.Result, error) {
	result, err := e.inner.Execute(ctx, request)
	if err == nil {
		return command.Result{}, command.NewUnknownExecutionError("COMMIT_ACK_LOST", "the commit acknowledgement was lost", nil)
	}
	return result, err
}

type bindingAdapters func(context.Context, realization.CustomGoBinding) (capabilityinvoke.Adapter, error)

func (f bindingAdapters) ResolveAdapter(ctx context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return f(ctx, binding)
}

type declaredHostOperation struct {
	OperationID string
	ActionID    string
}

func startDeclaredHost(t *testing.T, db *sql.DB, root string) hostWorld {
	t.Helper()
	return startDeclaredHostOperations(t, db, root, []declaredHostOperation{{
		OperationID: "order_entry.update.sales.order_line", ActionID: hostAction,
	}})
}

func startDeclaredHostOperations(t *testing.T, db *sql.DB, root string, specs []declaredHostOperation) hostWorld {
	t.Helper()
	if len(specs) == 0 {
		t.Fatal("the Host needs at least one declared operation")
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)

	// Route, method, key and changeable inputs come from each declaration.
	updates := make([]operations.DeclaredUpdate, len(specs))
	world := hostWorld{
		Revision: revision, Reached: &atomic.Int64{}, Routes: map[string]string{},
		RevokeEditorLink: &atomic.Bool{}, LoseAcknowledgement: &atomic.Bool{},
		CommandAuthorizer: &screenOperationRetryAuthorizer{},
	}
	for i, spec := range specs {
		update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(spec.OperationID))
		if err != nil {
			t.Fatal(err)
		}
		updates[i] = update
		if prior, exists := world.Routes[update.Route]; exists {
			t.Fatalf("operations %s and %s share declared route %s", prior, spec.OperationID, update.Route)
		}
		world.Routes[update.Route] = spec.OperationID
		world.Routes[spec.OperationID] = update.Route
		if i == 0 {
			world.Route = update.Route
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
	allowedActions := map[string]bool{}
	for _, spec := range specs {
		allowedActions[spec.ActionID] = true
	}
	for actionID := range allowedActions {
		rules["rules"] = append(rules["rules"].([]any), map[string]any{
			"organization_code": "SALES", "role_code": "ORDER_EDITOR", "action": "execute", "resource": actionID, "effect": "allow",
		})
	}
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
	resolver := driver.NewResolver(loaded.World)
	authorizers := map[core.CanonicalID]func(context.Context, webcomposition.Principal, string) (bool, error){}
	for _, spec := range specs {
		actionID := core.CanonicalID(spec.ActionID)
		if _, done := authorizers[actionID]; done {
			continue
		}
		authorizer, err := webcomposition.NewCanonicalActionAuthorizer(resolver, "order_entry", actionID, links,
			bindingAdapters(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
				if binding.Identity() != "order_entry/security.authorize" {
					return nil, errors.New("unexpected authorization binding")
				}
				return adapter, nil
			}))
		if err != nil {
			t.Fatal(err)
		}
		authorizers[actionID] = authorizer
	}
	authorize := func(ctx context.Context, principal webcomposition.Principal, actionID string) (bool, error) {
		authorizer, ok := authorizers[core.CanonicalID(actionID)]
		if !ok {
			return false, nil
		}
		return authorizer(ctx, principal, actionID)
	}

	mux := http.NewServeMux()
	for i, spec := range specs {
		update := updates[i]
		fixed := map[core.CanonicalID]string{}
		for _, input := range update.FixedInputs {
			fixed[input.Attribute] = input.Value
		}
		invoker := command.Invoker{
			World:        loaded.World,
			Executor:     command.PostgresDataExecutor{World: loaded.World, Store: store, FixedValues: fixed},
			Authorizer:   world.CommandAuthorizer,
			DurableStore: true,
		}
		host, err := webcomposition.NewHost(webcomposition.Policy{
			Path: update.Route, Method: http.MethodPost, ActionID: spec.ActionID,
			Providers: map[string]string{hostProvider: hostIssuer},
		}, webcomposition.Dependencies{
			VerifySession: verifier.VerifySession,
			VerifyCSRF:    csrfVerifier.VerifyCSRF,
			Authorize:     authorize,
			Invoke: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				world.Reached.Add(1)
				// Wrapped only while it loses the answer: the Host does not
				// trust a conflict from an Executor that may have written.
				answering := invoker
				if world.LoseAcknowledgement.Load() {
					answering.Executor = ackLostExecutor{inner: invoker.Executor}
				}
				webcomposition.DeclaredUpdateHandler{Update: update, Invoker: answering, Revision: revision}.ServeHTTP(w, r)
			}),
			Audit: func(webcomposition.AuditRecord) {},
		})
		if err != nil {
			t.Fatal(err)
		}
		mux.Handle(update.Route, host)
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	world.URL = server.URL
	return world
}

type hostAnswer = webcomposition.DeclaredUpdateAnswer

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

// save posts to the generated application, which forwards to the Host.
func (h hostWorld) save(t *testing.T, app string, call hostCall, body string) (int, hostAnswer) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, "http://"+app+h.Route, strings.NewReader(body))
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

func startDeclaredApp(t *testing.T, root, hostURL string, writer ...string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{Root: root, ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres", OperationID: "order_entry.update.sales.order_line", Writer: strings.Join(writer, "")})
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
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"), "TEI_TARGET_HOST_URL="+hostURL)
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

// A line outside the order is not refused by this package: the Store addresses a
// row by its primary key alone. The normally started Host refuses it before the
// Command runs, and TestTheNormalReferenceHostCommandServesTheDeclaredUpdateFromACLIGeneratedApp
// (tools/reference-first-web-target) observes that through the generated
// application: key 4 of order 1002 answers 403 TARGET_OUT_OF_SCOPE and no row
// changes.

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
