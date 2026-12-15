package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	ownerpostgres "tei/internal/security/consumerownrow/postgres"
	decidedbindingpostgres "tei/internal/security/decidedbinding/postgres"
	webcomposition "tei/reference/web-composition/go-host"
)

// newLinksForTest builds the identity link store the same way assemble does.
func newLinksForTest(pool *pgxpool.Pool, schema string) (decidedbindingpostgres.Provider, error) {
	return decidedbindingpostgres.New(pool, schema)
}

// newOwnersForTest builds the owner table the same way assemble does.
func newOwnersForTest(pool *pgxpool.Pool, schema, table, resourceColumn, ownerColumn string) (ownerpostgres.OwnerTable, error) {
	return ownerpostgres.New(pool, schema, table, resourceColumn, ownerColumn)
}

// buildHandler assembles the four-stage handler exactly as serve() does — by
// calling the same composeHandler, not by copying its wiring. The E2E test calls
// it so the test owns the listener instead of a port.
func buildHandler(
	links decidedbindingpostgres.Provider,
	owners ownerpostgres.OwnerTable,
	columns *ownerpostgres.ColumnTable,
	reads *ownerpostgres.ReadTable,
	c config,
) (webcomposition.ConsumerOwnRowHandler, error) {
	return composeHandler(links, owners, columns, reads, c, func(webcomposition.ConsumerAuditRecord) {})
}

// newColumnsForTest builds the column table the same way assemble does.
func newColumnsForTest(pool *pgxpool.Pool, schema, table, principalColumn, resourceColumn, columnColumn string) (*ownerpostgres.ColumnTable, error) {
	ct, err := ownerpostgres.NewColumnTable(pool, schema, table, principalColumn, resourceColumn, columnColumn)
	if err != nil {
		return nil, err
	}
	return &ct, nil
}
