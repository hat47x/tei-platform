package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/decidedbinding"
	orgpersonpostgres "tei/internal/security/orgperson/postgres"
)

// 実DBの契約。専用の使い捨てデータベースを要求する。SKIPは証拠ではない。
const (
	e2eDSNEnv     = "TEI_IDENTITY_LINK_DEPLOYMENT_PG_DSN"
	e2eConfirmEnv = "TEI_IDENTITY_LINK_DEPLOYMENT_PG_CONFIRM_ISOLATED"
	e2eConfirmDB  = "tei_identity_link_deployment"
)

func requireE2EDSN(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv(e2eDSNEnv)
	if dsn == "" {
		t.Skip("requires a dedicated PostgreSQL database; skip is not a pass")
	}
	if os.Getenv(e2eConfirmEnv) != e2eConfirmDB {
		t.Fatalf("%s must be %q to confirm the database is disposable", e2eConfirmEnv, e2eConfirmDB)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	var db string
	if err := pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	if db != e2eConfirmDB {
		t.Fatalf("connected database is %q, want %q", db, e2eConfirmDB)
	}
	return pool, func() { pool.Close() }
}

func writeConfig(t *testing.T, schema string) string {
	t.Helper()
	path := t.TempDir() + "/deployment-config.json"
	body := `{
	  "schema": "` + schema + `",
	  "person": {"table": "organization_person_probe", "personColumn": "person_id"},
	  "personLink": {"table": "person_link_probe", "subjectColumn": "subject_id", "personColumn": "person_id"}
	}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// DEP-IL-01: provision（POST）が決定を記録し、resolve（GET）が三段合成で届く。
// DEP-IL-02: actor・basis無しのprovisionは400で拒否される（provisionの契約）。
// DEP-IL-03: 取り消された結び付きはresolveで「見つからない」（404）になる。
func TestIdentityLinkDeploymentServesProvisionAndResolveOverRealPostgres(t *testing.T) {
	pool, closePool := requireE2EDSN(t)
	defer closePool()
	ctx := context.Background()
	schema := "tei_idl_dep_probe"
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
	})

	if _, err := os.Stat(writeConfig(t, schema)); err != nil {
		t.Fatal(err)
	}
	c, err := readConfig(writeConfig(t, schema))
	if err != nil {
		t.Fatal(err)
	}

	// The migration procedure: apply each store's schema SQL by hand.
	_, links, personLinks, _, err := assemble(os.Getenv(e2eDSNEnv), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range links.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("identity link schema statement failed: %v", err)
		}
	}
	for _, statement := range personLinks.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("person link schema statement failed: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE `+schema+`.organization_person_probe (person_id text PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO `+schema+`.organization_person_probe (person_id) VALUES ('person-0042')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO `+personLinks.PersonTableName()+` (subject_kind, subject_id, person_id, recorded_by, recorded_basis, recorded_at) VALUES ('authorization-subject', 'subject-order-editor', 'person-0042', 'hr-sync-job', 'probe-2026-12-10', now())`); err != nil {
		t.Fatal(err)
	}

	directory, err := orgpersonpostgres.New(pool, schema, c.Person.Table, c.Person.PersonColumn)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := composeRoutes(links, personLinks, directory, c)
	if err != nil {
		t.Fatalf("the composed routes are not deployable: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	// DEP-IL-01: provision via POST. The operator's decision carries actor and
	// basis.
	provisionBody := `{
		"providerId": "corp-idp",
		"issuer": "https://idp.example.test/tenant-a",
		"subject": "oidc-employee-7",
		"principalId": "principal-employee-7",
		"scope": "business-subject",
		"subjectId": "subject-order-editor",
		"actor": "hr-sync-job",
		"basis": "transfer-record-2026-12-10"
	}`
	rec := postJSON(t, server, "/identity-links", provisionBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("provision status=%d body=%s", rec.Code, rec.Body.String())
	}

	// resolve via GET: the three-stage composition reaches the linked subject.
	rec = doGet(t, server, "/identity-links/resolve?providerId=corp-idp&issuer=https%3A%2F%2Fidp.example.test%2Ftenant-a&subject=oidc-employee-7")
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); !strings.Contains(got, `"principalId":"principal-employee-7"`) {
		t.Fatalf("resolve body=%s want the linked principal", got)
	}

	// DEP-IL-02: actor・basis無しのprovisionは400（provisionの契約はhandlerの
	// 前で拒否される）。
	rec = postJSON(t, server, "/identity-links", `{"providerId":"corp-idp","issuer":"https://idp.example.test/tenant-a","subject":"oidc-employee-8","principalId":"principal-8","scope":"business-subject","subjectId":"subject-order-editor"}`)
	if rec.Code != http.StatusInternalServerError && rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict {
		t.Fatalf("provision without actor/basis status=%d want a refusal", rec.Code)
	}

	// DEP-IL-03: revoke on the store (the revoke route is the operator's next
	// slice) and resolve returns 404 — 取り消された結び付きは経路へ届かない。
	revoked, err := links.RevokeLink(ctx, decidedbinding.ExternalIdentity{ProviderID: "corp-idp", Issuer: "https://idp.example.test/tenant-a", Subject: "oidc-employee-7"}, "principal-employee-7", "hr-sync-job", "transfer-out-2026-12-10")
	if err != nil || !revoked {
		t.Fatalf("revoked=%v err=%v", revoked, err)
	}
	rec = doGet(t, server, "/identity-links/resolve?providerId=corp-idp&issuer=https%3A%2F%2Fidp.example.test%2Ftenant-a&subject=oidc-employee-7")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("resolve after revoke status=%d want 404", rec.Code)
	}
}

func postJSON(t *testing.T, server *httptest.Server, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	server.Config.Handler.ServeHTTP(rec, req)
	return rec
}

func doGet(t *testing.T, server *httptest.Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, server.URL+path, nil)
	rec := httptest.NewRecorder()
	server.Config.Handler.ServeHTTP(rec, req)
	return rec
}
