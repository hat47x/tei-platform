package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	identitylinkpostgres "tei/internal/security/identitylink/postgres"
	orgpersonpostgres "tei/internal/security/orgperson/postgres"
	personlinkpostgres "tei/internal/security/personlink/postgres"
)

// assemble opens one pool and builds every store from it. The pool is shared:
// one connection per store would make one outage look like four.
func assemble(dsn string, c config) (*pgxpool.Pool, identitylinkpostgres.Provider, personlinkpostgres.Provider, orgpersonpostgres.Directory, error) {
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		return nil, identitylinkpostgres.Provider{}, personlinkpostgres.Provider{}, orgpersonpostgres.Directory{}, fmt.Errorf("the deployment database could not be opened: %w", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		return nil, identitylinkpostgres.Provider{}, personlinkpostgres.Provider{}, orgpersonpostgres.Directory{}, fmt.Errorf("the deployment database could not be reached: %w", err)
	}
	links, err := identitylinkpostgres.New(pool, c.Schema)
	if err != nil {
		pool.Close()
		return nil, identitylinkpostgres.Provider{}, personlinkpostgres.Provider{}, orgpersonpostgres.Directory{}, fmt.Errorf("the identity link store could not be built: %w", err)
	}
	personLinks, err := personlinkpostgres.New(pool, c.Schema)
	if err != nil {
		pool.Close()
		return nil, identitylinkpostgres.Provider{}, personlinkpostgres.Provider{}, orgpersonpostgres.Directory{}, fmt.Errorf("the person link store could not be built: %w", err)
	}
	directory, err := orgpersonpostgres.New(pool, c.Schema, c.Person.Table, c.Person.PersonColumn)
	if err != nil {
		pool.Close()
		return nil, identitylinkpostgres.Provider{}, personlinkpostgres.Provider{}, orgpersonpostgres.Directory{}, fmt.Errorf("the organization directory could not be built: %w", err)
	}
	return pool, links, personLinks, directory, nil
}
