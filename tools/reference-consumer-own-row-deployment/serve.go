package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"
	identitylink "tei/internal/security/identitylink"
	"tei/internal/security/identitylink/oidcjws"
	"tei/internal/security/identitylink/oidclogin"
	identitylinkpostgres "tei/internal/security/identitylink/postgres"
	webcomposition "tei/reference/web-composition/go-host"
)

// serve wires the four-stage handler from the real stores and serves it.
//
// The token verifier is intentionally synthetic: it maps every verified
// identity to a principal the config names, and refuses every token that the
// deployment's fixed header does not carry. A real IdP connection is #3412's
// P2 and is NOT RUN here. What this wiring proves is the parts below the
// token: the link store, the owner table, the row mechanic, and the handler's
// stage order over net/http with real PostgreSQL underneath.
func serve(
	pool *pgxpool.Pool,
	links identitylinkpostgres.Provider,
	owners ownerpostgres.OwnerTable,
	columns *ownerpostgres.ColumnTable,
	reads *ownerpostgres.ReadTable,
	c config,
	listen string,
	stdout *os.File,
	stderr *os.File,
) error {
	// The whole four-stage composition lives in composeHandler, which the E2E
	// test calls too: the test cannot pass while this wiring is broken.
	handler, err := composeHandler(links, owners, columns, reads, c, func(record webcomposition.ConsumerAuditRecord) {
		// The audit never receives the token. Stage and reason only.
		_, _ = fmt.Fprintf(stderr, "audit stage=%s reason=%s\n", record.Stage, record.Reason)
	})
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/consumer/row", handler)
	_, _ = fmt.Fprintf(stdout, "listening on %s, resource header %s\n", listen, c.ResourceHeader)
	server := &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

var _ = errors.New
var _ = json.Marshal

// buildVerifier builds the shipped token boundary over the deployment's fixed
// expectations. The config names the issuer, client and provider; the trusted
// Ed25519 public key is read from the config directory (issuer.pub, base64
// raw-url of the key bytes). This is the same shape TokenSessionVerifier
// ships, with the key material the deployment holds instead of a live JWKS.
func buildVerifier(c config, now func() time.Time) (webcomposition.TokenSessionVerifier, error) {
	publicRaw, err := os.ReadFile(c.Verifier.PublicKeyPath)
	if err != nil {
		return webcomposition.TokenSessionVerifier{}, fmt.Errorf("the deployment verifier needs a trusted public key: %w", err)
	}
	keyBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(publicRaw)))
	if err != nil || len(keyBytes) != ed25519.PublicKeySize {
		return webcomposition.TokenSessionVerifier{}, fmt.Errorf("the trusted public key must be a base64url Ed25519 public key")
	}
	cfg := oidclogin.Config{
		ProviderID:     c.Verifier.ProviderID,
		ExpectedIssuer: c.Verifier.Issuer,
		ClientID:       c.Verifier.ClientID,
		Keys: []oidcjws.Key{{
			Kid:    c.Verifier.Kid,
			Alg:    oidcjws.AlgEdDSA,
			Public: ed25519.PublicKey(keyBytes),
		}},
		ClockSkew: time.Minute,
	}
	return webcomposition.TokenSessionVerifier{
		HeaderName:  c.Verifier.HeaderName,
		Config:      cfg,
		PrincipalID: func(identitylink.ExternalIdentity) (string, error) { return c.PrincipalID, nil },
		Now:         now,
	}, nil
}
