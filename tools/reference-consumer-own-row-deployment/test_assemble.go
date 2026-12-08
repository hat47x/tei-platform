package main

import (
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"
	identitylinkpostgres "tei/internal/security/identitylink/postgres"
	webcomposition "tei/reference/web-composition/go-host"
)

// newLinksForTest builds the identity link store the same way assemble does.
func newLinksForTest(pool *pgxpool.Pool, schema string) (identitylinkpostgres.Provider, error) {
	return identitylinkpostgres.New(pool, schema)
}

// newOwnersForTest builds the owner table the same way assemble does.
func newOwnersForTest(pool *pgxpool.Pool, schema, table, resourceColumn, ownerColumn string) (ownerpostgres.OwnerTable, error) {
	return ownerpostgres.New(pool, schema, table, resourceColumn, ownerColumn)
}

// buildHandler assembles the four-stage handler exactly as serve() does. The
// E2E test calls it so the test owns the listener instead of a port.
func buildHandler(
	links identitylinkpostgres.Provider,
	owners ownerpostgres.OwnerTable,
	c config,
) (webcomposition.ConsumerOwnRowHandler, error) {
	verifier, err := buildVerifier(c, func() time.Time { return time.Now() })
	if err != nil {
		return webcomposition.ConsumerOwnRowHandler{}, err
	}
	handler := webcomposition.ConsumerOwnRowHandler{
		Verifier: verifier,
		Route: webcomposition.ConsumerRoute{
			Store: links,
			Now:   func() time.Time { return time.Now() },
		},
		Rows:           webcomposition.ConsumerOwnsRow{OwnerOf: owners.OwnerOf},
		ResourceHeader: c.ResourceHeader,
		Body: func(w http.ResponseWriter, _ webcomposition.ConsumerPrincipal, scope webcomposition.ConsumerScope) error {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, err := fmt.Fprintf(w, `{"rows":%q}`, fmt.Sprintf("%v", scope.Rows))
			return err
		},
		Audit: func(webcomposition.ConsumerAuditRecord) {},
	}
	return handler, handler.Validate()
}
