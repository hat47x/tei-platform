package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"

	"tei/internal/security/decidedbinding"
)

// 実DBの契約。専用の使い捨てデータベースを要求する。SKIPは証拠ではない。
const (
	confirmDB  = "tei_consumer_own_row"
	confirmEnv = "TEI_CONSUMER_OWN_ROW_PG_CONFIRM_ISOLATED"
)

func requireDSN(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skip("requires a dedicated PostgreSQL database; skip is not a pass")
	}
	if os.Getenv(confirmEnv) != confirmDB {
		t.Fatalf("%s must be %q to confirm the database is disposable", confirmEnv, confirmDB)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	var db string
	if err := pool.QueryRow(context.Background(), `SELECT current_database()`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	if db != confirmDB {
		t.Fatalf("connected database is %q, want %q", db, confirmDB)
	}
	return pool, func() {}
}

// DEP-01: the deployment runs end to end over real PostgreSQL. The schema SQL
// applies, a consumer link row exists, a correctly signed token names the
// consumer, and the own row is served. A wrong owner's row and a row with no
// recorded owner are one indistinguishable 403.
func TestDeploymentServesTheOwnRowOverRealPostgres(t *testing.T) {
	pool, closePool := requireDSN(t)
	defer closePool()
	ctx := context.Background()

	schema := "tei_consume_" + fmt.Sprintf("%d", time.Now().UnixNano()%100000000)
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`); err != nil {
		t.Fatal(err)
	}
	// The schema cleanup must run while the pool is still open, so it is
	// registered to run before closePool's defer by using t.Cleanup here and
	// closing the pool in the same cleanup.
	t.Cleanup(func() {
		defer closePool()
		if _, err := pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS `+schema+` CASCADE`); err != nil {
			t.Errorf("the test schema could not be dropped: %v", err)
		}
	})
	if _, err := pool.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}

	// The token boundary's key pair. The public half goes to the config file;
	// the private half signs the test token.
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pubPath := filepath.Join(dir, "issuer.pub")
	if err := os.WriteFile(pubPath, []byte(base64.RawURLEncoding.EncodeToString(public)), 0o600); err != nil {
		t.Fatal(err)
	}

	c := config{
		Schema:      schema,
		PrincipalID: "principal-consumer-31",
		ConsumerLink: struct {
			ProviderID string `json:"providerId"`
			Issuer     string `json:"issuer"`
			Subject    string `json:"subject"`
		}{
			ProviderID: "corp-idp",
			Issuer:     "https://idp.example.test/tenant-a",
			Subject:    "01H8-EXTERNAL-SUBJECT",
		},
		Verifier: struct {
			HeaderName    string `json:"headerName"`
			ProviderID    string `json:"providerId"`
			Issuer        string `json:"issuer"`
			ClientID      string `json:"clientId"`
			Kid           string `json:"kid"`
			PublicKeyPath string `json:"publicKeyPath"`
		}{
			HeaderName:    "X-TEI-Identity-Token",
			ProviderID:    "corp-idp",
			Issuer:        "https://idp.example.test/tenant-a",
			ClientID:      "tei-order-entry",
			Kid:           "ed-1",
			PublicKeyPath: pubPath,
		},
		OwnerRow: struct {
			Table          string `json:"table"`
			ResourceColumn string `json:"resourceColumn"`
			OwnerColumn    string `json:"ownerColumn"`
		}{
			Table:          "consumer_orders",
			ResourceColumn: "resource_id",
			OwnerColumn:    "owner_principal",
		},
		ResourceHeader: "X-Resource-Id",
		ColumnRow: &struct {
			Table           string `json:"table"`
			PrincipalColumn string `json:"principalColumn"`
			ResourceColumn  string `json:"resourceColumn"`
			ColumnColumn    string `json:"columnColumn"`
		}{
			Table:           "consumer_columns",
			PrincipalColumn: "principal_id",
			ResourceColumn:  "resource_id",
			ColumnColumn:    "column_name",
		},
		ProviderRead: &struct {
			Table          string `json:"table"`
			ResourceColumn string `json:"resourceColumn"`
			PayloadColumn  string `json:"payloadColumn"`
		}{
			Table:          "consumer_payloads",
			ResourceColumn: "resource_id",
			PayloadColumn:  "payload",
		},
	}

	// The migration procedure: apply the store's schema SQL by hand.
	if _, err := pool.Exec(ctx, `CREATE TABLE `+schema+`.consumer_orders (
		resource_id text NOT NULL,
		owner_principal text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE `+schema+`.consumer_payloads (
		resource_id text PRIMARY KEY,
		payload text NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE `+schema+`.consumer_columns (
		principal_id text NOT NULL,
		resource_id text NOT NULL,
		column_name text NOT NULL)`); err != nil {
		t.Fatal(err)
	}

	// The stores. Identity links come from the provider's own table, whose
	// schema SQL the deployment applies first.
	links, err := newLinksForTest(pool, schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range links.LinkSchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("schema statement failed: %v", err)
		}
	}
	owners, err := newOwnersForTest(pool, schema, c.OwnerRow.Table, c.OwnerRow.ResourceColumn, c.OwnerRow.OwnerColumn)
	if err != nil {
		t.Fatal(err)
	}

	// The deployment data: one current consumer link, and three resource rows.
	principalID := c.PrincipalID
	linkRequest := decidedbinding.LinkProvisionRequest{
		External: decidedbinding.ExternalIdentity{
			ProviderID: c.ConsumerLink.ProviderID,
			Issuer:     c.ConsumerLink.Issuer,
			Subject:    c.ConsumerLink.Subject,
		},
		PrincipalID: principalID,
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "deployment-2026-12-08",
	}
	result, err := decidedbinding.ProvisionLink(ctx, links, linkRequest, time.Now)
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("the consumer link could not be recorded: outcome=%+v err=%v", result.Outcome, err)
	}
	for _, row := range [][2]string{
		{"order-77", principalID},
		{"order-78", "principal-consumer-32"},
		{"order-79", ""},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO `+schema+`.consumer_orders (resource_id, owner_principal) VALUES ($1,$2)`, row[0], row[1]); err != nil {
			t.Fatal(err)
		}
	}

	// The Provider's answer for the own row: the body discloses it as-is
	// (DEP-03).
	if _, err := pool.Exec(ctx, `INSERT INTO `+schema+`.consumer_payloads (resource_id, payload) VALUES ($1,$2)`,
		"order-77", `{"orderId":"order-77","total":500}`); err != nil {
		t.Fatal(err)
	}
	// The Owner's column decision for the own row: three columns the body
	// discloses (DEP-02).
	for _, col := range []string{"orderId", "placedAt", "total"} {
		if _, err := pool.Exec(ctx, `INSERT INTO `+schema+`.consumer_columns (principal_id, resource_id, column_name) VALUES ($1,$2,$3)`,
			principalID, "order-77", col); err != nil {
			t.Fatal(err)
		}
	}

	// Assemble the four stages the same way serve() does, but through
	// httptest so the test owns the listener.
	columns, err := newColumnsForTest(pool, schema, c.ColumnRow.Table, c.ColumnRow.PrincipalColumn, c.ColumnRow.ResourceColumn, c.ColumnRow.ColumnColumn)
	if err != nil {
		t.Fatal(err)
	}
	reads, err := ownerpostgres.NewReadTable(pool, schema, c.ProviderRead.Table, c.ProviderRead.ResourceColumn, c.ProviderRead.PayloadColumn)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := buildHandler(links, owners, columns, &reads, c)
	if err != nil {
		t.Fatalf("the composed handler is not deployable: %v", err)
	}

	// A correctly signed token naming the linked identity.
	claims := map[string]any{
		"iss": c.Verifier.Issuer,
		"sub": c.ConsumerLink.Subject,
		"aud": c.Verifier.ClientID,
		"exp": time.Now().Add(time.Hour).Unix(),
		"iat": time.Now().Add(-time.Minute).Unix(),
	}
	rawClaims, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	header, err := json.Marshal(map[string]any{"alg": "EdDSA", "kid": c.Verifier.Kid})
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	signingInput := []byte(b64(header) + "." + b64(rawClaims))
	token := string(signingInput) + "." + b64(ed25519.Sign(private, signingInput))

	do := func(resource string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/consumer/row", nil)
		req.Header.Set(c.Verifier.HeaderName, token)
		req.Header.Set(c.ResourceHeader, resource)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	// The own row is served with the row named.
	rec := do("order-77")
	if rec.Code != http.StatusOK {
		t.Fatalf("own row: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); !contains(got, "order-77") {
		t.Fatalf("own row body=%s want the resource named", got)
	}
	// DEP-03: the body also discloses the Provider's answer for the own row.
	if got := rec.Body.String(); !contains(got, `"payload":`) || !contains(got, `"total":500`) {
		t.Fatalf("own row body=%s want the Provider payload", got)
	}
	// DEP-02: the body also discloses the Owner's named columns for the own
	// row. The column table recorded three columns for this principal.
	if got := rec.Body.String(); !contains(got, "orderId") || !contains(got, "placedAt") || !contains(got, "total") {
		t.Fatalf("own row body=%s want the Owner's columns", got)
	}

	// Another owner's row and a row with no recorded owner are one 403.
	for _, resource := range []string{"order-78", "order-79"} {
		rec = do(resource)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("row %s: status=%d want 403", resource, rec.Code)
		}
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (haystack == needle ||
		len(needle) == 0 || indexOf(haystack, needle) >= 0)
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
