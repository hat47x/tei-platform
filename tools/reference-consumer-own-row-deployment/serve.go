package main

import (
	"context"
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
	c config,
	listen string,
	stdout *os.File,
	stderr *os.File,
) error {
	// The row mechanic compares the verified principal with the recorded
	// owner. It is a mechanic, not a policy: which table records ownership is
	// the deployment's choice, made in the config.
	rows := webcomposition.ConsumerOwnsRow{OwnerOf: owners.OwnerOf}
	// The column mechanic copies the Owner's column decision for a row the
	// consumer can read. It is optional: when the deployment configures no
	// column table, the body decides what to show without a column decision.
	var columnScope *webcomposition.ConsumerColumnScope
	if columns != nil {
		ot := *columns
		columnScope = &webcomposition.ConsumerColumnScope{ColumnsOf: func(ctx context.Context, principal webcomposition.ConsumerPrincipal, resource string) ([]string, bool, error) {
			return ot.ColumnsOf(ctx, principal.PrincipalID, resource)
		}}
	}
	// The token verifier runs the real oidclogin boundary over a deployment
	// supplied key set: the config directory holds the trusted public key and
	// the issuer/client expectations. A real IdP connection (Discovery, JWKS
	// fetch) is #3412's P2 and is NOT RUN here; what this wiring proves is
	// that the four stages run over real PostgreSQL stores with the shipped
	// token boundary in place.
	verifier, err := buildVerifier(c, time.Now)
	if err != nil {
		return err
	}
	handler := webcomposition.ConsumerOwnRowHandler{
		Verifier: verifier,
		Route: webcomposition.ConsumerRoute{
			Store: links,
			Now:   time.Now,
		},
		Rows:           rows,
		ResourceHeader: c.ResourceHeader,
		Body: func(w http.ResponseWriter, _ webcomposition.ConsumerPrincipal, scope webcomposition.ConsumerScope) error {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			// The column decision is the Owner's. When the deployment
			// configures a column table, the body discloses the Owner's named
			// columns. Without one, the body discloses only the row.
			if columnScope != nil && scope.Rows != nil {
				resource, _ := scope.Rows.(string)
				cols, err := columnScope.DecideColumns(context.Background(), webcomposition.ConsumerPrincipal{}, resource)
				if err != nil {
					return fmt.Errorf("the column decision could not be read: %w", err)
				}
				return json.NewEncoder(w).Encode(map[string]any{"rows": scope.Rows, "columns": cols})
			}
			return json.NewEncoder(w).Encode(map[string]any{"rows": scope.Rows})
		},
		Audit: func(record webcomposition.ConsumerAuditRecord) {
			// The audit never receives the token. Stage and reason only.
			_, _ = fmt.Fprintf(stderr, "audit stage=%s reason=%s\n", record.Stage, record.Reason)
		},
	}
	if err := handler.Validate(); err != nil {
		return fmt.Errorf("the composed handler is not deployable: %w", err)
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
