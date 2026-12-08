package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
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
	columns *ownerpostgres.ColumnTable,
	c config,
) (webcomposition.ConsumerOwnRowHandler, error) {
	verifier, err := buildVerifier(c, func() time.Time { return time.Now() })
	if err != nil {
		return webcomposition.ConsumerOwnRowHandler{}, err
	}
	var columnScope *webcomposition.ConsumerColumnScope
	if columns != nil {
		ot := *columns
		columnScope = &webcomposition.ConsumerColumnScope{ColumnsOf: func(ctx context.Context, principal webcomposition.ConsumerPrincipal, resource string) ([]string, bool, error) {
			return ot.ColumnsOf(ctx, principal.PrincipalID, resource)
		}}
	}
	handler := webcomposition.ConsumerOwnRowHandler{
		Verifier: verifier,
		Route: webcomposition.ConsumerRoute{
			Store: links,
			Now:   func() time.Time { return time.Now() },
		},
		Rows:           webcomposition.ConsumerOwnsRow{OwnerOf: owners.OwnerOf},
		ResourceHeader: c.ResourceHeader,
		Body: func(w http.ResponseWriter, principal webcomposition.ConsumerPrincipal, scope webcomposition.ConsumerScope) error {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if columnScope != nil && scope.Rows != nil {
				resource, _ := scope.Rows.(string)
				cols, err := columnScope.DecideColumns(context.Background(), principal, resource)
				if err != nil {
					return fmt.Errorf("the column decision could not be read: %w", err)
				}
				_, err = fmt.Fprintf(w, `{"rows":%q,"columns":["%s"]}`, fmt.Sprintf("%v", scope.Rows), strings.Join(cols, `","`))
				return err
			}
			_, err := fmt.Fprintf(w, `{"rows":%q}`, fmt.Sprintf("%v", scope.Rows))
			return err
		},
		Audit: func(webcomposition.ConsumerAuditRecord) {},
	}
	return handler, handler.Validate()
}

// newColumnsForTest builds the column table the same way assemble does.
func newColumnsForTest(pool *pgxpool.Pool, schema, table, principalColumn, resourceColumn, columnColumn string) (*ownerpostgres.ColumnTable, error) {
	ct, err := ownerpostgres.NewColumnTable(pool, schema, table, principalColumn, resourceColumn, columnColumn)
	if err != nil {
		return nil, err
	}
	return &ct, nil
}
