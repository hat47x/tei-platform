package main

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/environment"
	"tei/internal/ir"
)

// concreteProviderNames returns the Database providers a caller can pass to
// `-provider`, sorted. `generic` is excluded: it is a kind, not a concrete
// provider a realization can run against.
func concreteProviderNames() []string {
	all := []environment.DatabaseProvider{
		environment.ProviderPostgres,
		environment.ProviderOracle,
		environment.ProviderMySQL,
		environment.ProviderMariaDB,
		environment.ProviderSQLServer,
		environment.ProviderSQLite,
		environment.ProviderDB2,
		environment.ProviderClickHouse,
	}
	names := make([]string, 0, len(all))
	for _, provider := range all {
		if provider.Known() && provider != environment.ProviderGeneric {
			names = append(names, string(provider))
		}
	}
	sort.Strings(names)
	return names
}

// unsupportedProviderMessage names the providers that would have worked. A caller
// that mistyped `-provider` cannot recover from "unsupported" alone.
func unsupportedProviderMessage(provider string) string {
	names := concreteProviderNames()
	if len(names) == 0 {
		return fmt.Sprintf("unsupported concrete database provider %q", provider)
	}
	return fmt.Sprintf("unsupported concrete database provider %q; supported providers: %s", provider, strings.Join(names, ", "))
}

// unsupportedDatabaseProviderMessage names the providers for the introspection
// commands, which phrase the same refusal as "unsupported database provider".
// The leading phrase is kept because callers and tests key on it. The names come
// from the built-in provider table, so the refusal offers only what this binary
// can actually introspect rather than every Database provider that exists.
func unsupportedDatabaseProviderMessage(provider string) string {
	base := fmt.Sprintf("unsupported database provider %q", provider)
	names := introspectableProviderNames()
	if len(names) == 0 {
		return base
	}
	return base + "; supported providers: " + strings.Join(names, ", ")
}

// declaredDatabaseIDs returns the Database IDs the Workspace declares, sorted.
func declaredDatabaseIDs(world ir.World) []string {
	ids := make([]string, 0, len(world.Databases))
	seen := map[string]bool{}
	for i := range world.Databases {
		id := string(world.Databases[i].ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// unknownDatabaseMessage names the Databases that would have worked. A caller
// that mistyped `-database` cannot recover from "unknown" alone.
func unknownDatabaseMessage(world ir.World, databaseID string) string {
	ids := declaredDatabaseIDs(world)
	if len(ids) == 0 {
		return fmt.Sprintf("unknown database %s; the workspace declares no database", databaseID)
	}
	return fmt.Sprintf("unknown database %s; declared databases: %s", databaseID, strings.Join(ids, ", "))
}
