package main

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"

	// Register the built-in drivers for the CLI's database/sql entry points.
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// builtinIntrospector is one Database provider this CLI can observe (#8558).
// This table is the single place the CLI names a concrete provider: a provider
// appears here only when its implementation and its driver are carried in the
// same binary. The key is the existing environment.DatabaseProvider identifier,
// so no new selection axis is introduced.
type builtinIntrospector struct {
	id         environment.DatabaseProvider
	driver     string
	defaultDef string
	// instance builds the DatabaseInstance for one observation. definition is
	// the definition the caller named, already defaulted to defaultDef. The
	// SQLite entry keeps a fixed instance identity because that is what its
	// introspection stamps; provider.Introspect then checks the snapshot agrees.
	instance func(definition string) environment.DatabaseInstance
	open     func(conn *sql.DB) provider.Provider
}

// builtinIntrospectors lists the providers this binary carries. It is a slice,
// not a map, so the refusal message stays in a stable order.
func builtinIntrospectors() []builtinIntrospector {
	return []builtinIntrospector{
		{
			id:         environment.ProviderPostgres,
			driver:     "pgx",
			defaultDef: string(environment.ProviderPostgres),
			instance: func(definition string) environment.DatabaseInstance {
				return environment.DatabaseInstance{
					ID:         core.MustCanonicalID(definition),
					Definition: core.MustCanonicalID(definition),
					Provider:   environment.ProviderPostgres,
				}
			},
			open: func(conn *sql.DB) provider.Provider {
				return postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: conn}}
			},
		},
		{
			id:         environment.ProviderSQLite,
			driver:     "sqlite",
			defaultDef: string(environment.ProviderSQLite),
			instance: func(string) environment.DatabaseInstance {
				return environment.DatabaseInstance{
					ID:         core.MustCanonicalID("sqlite.dev"),
					Definition: core.MustCanonicalID("sqlite"),
					Provider:   environment.ProviderSQLite,
				}
			},
			open: func(conn *sql.DB) provider.Provider {
				return sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: conn}}
			},
		},
	}
}

// providerFor resolves one registered introspector by name. A name the CLI does
// not carry returns false, so a caller refuses rather than reaching for a
// provider that is not there.
func providerFor(id environment.DatabaseProvider) (builtinIntrospector, bool) {
	for _, entry := range builtinIntrospectors() {
		if entry.id == id {
			return entry, true
		}
	}
	return builtinIntrospector{}, false
}

// introspectableProviderNames returns the provider names this binary can
// introspect, sorted, so a refusal names the registered alternatives instead of
// every Database provider that exists.
func introspectableProviderNames() []string {
	entries := builtinIntrospectors()
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, string(entry.id))
	}
	sort.Strings(names)
	return names
}

// introspectFor observes one database through the provider the CLI carries for
// id. It refuses a provider the CLI does not carry instead of guessing.
func introspectFor(ctx context.Context, id environment.DatabaseProvider, dsn, definition string) (physical.SchemaSnapshot, error) {
	if !id.Known() || id == environment.ProviderGeneric {
		return physical.SchemaSnapshot{}, fmt.Errorf("%s", unsupportedDatabaseProviderMessage(string(id)))
	}
	entry, ok := providerFor(id)
	if !ok {
		return physical.SchemaSnapshot{}, fmt.Errorf("introspection is not implemented for provider %q", id)
	}
	return introspectDatabase(ctx, entry, dsn, definition)
}

// introspectDatabase observes one database and stamps the snapshot with the
// Database definition the caller named. Without a definition the snapshot is
// stamped with the provider's own default, which is what an ad-hoc
// introspection of an unnamed database can honestly say. plan-migration compares
// the snapshot's Database with the definition it plans for, so an observation
// meant to feed a plan must name that definition.
//
// The snapshot names the Database definition, not the instance: the definition is
// what the plan is made for, and a plan compares them. provider.Introspect has
// already checked the snapshot agrees with the instance definition, so the stamp
// below only pins the definition the caller asked for.
func introspectDatabase(ctx context.Context, entry builtinIntrospector, dsn, definition string) (physical.SchemaSnapshot, error) {
	if strings.TrimSpace(dsn) == "" {
		return physical.SchemaSnapshot{}, fmt.Errorf("%s DSN is required", entry.id)
	}
	conn, err := sql.Open(entry.driver, dsn)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	if definition == "" {
		definition = entry.defaultDef
	}
	instance := entry.instance(definition)
	snapshot, err := provider.Introspect(ctx, entry.open(conn), instance)
	if err != nil {
		return snapshot, err
	}
	snapshot.Database = core.MustCanonicalID(definition)
	return snapshot, nil
}
