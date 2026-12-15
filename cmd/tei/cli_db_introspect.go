package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/mysql"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/providers/sqlite"
	"tei/internal/database/schematosemantic"
	"tei/internal/environment"
)

func runDBIntrospect(ctx context.Context, providerName string, dsn string, out io.Writer, convertToSemantic, renderAsSource bool) error {
	return runDBIntrospectAs(ctx, providerName, dsn, out, "", convertToSemantic, renderAsSource)
}

// runDBIntrospectAs observes a database, stamping the snapshot with the
// Database definition the caller named. An unnamed observation keeps the
// provider stamp.
func runDBIntrospectAs(ctx context.Context, providerName, dsn string, out io.Writer, databaseDefinition string, convertToSemantic, renderAsSource bool) error {
	if convertToSemantic {
		// The semantic path carries the coverage report as well as the
		// candidate model, so it goes through its own entry point: a candidate
		// model printed alone reads as a faithful description of the database.
		return runDBIntrospectSemantic(ctx, providerName, dsn, out, renderAsSource)
	}
	pid := environment.DatabaseProvider(strings.ToLower(strings.TrimSpace(providerName)))
	if !pid.Known() || pid == environment.ProviderGeneric {
		return fmt.Errorf("unsupported database provider %q", pid)
	}

	var snap physical.SchemaSnapshot
	var err error

	switch pid {
	case environment.ProviderPostgres:
		snap, err = introspectPostgresAs(ctx, dsn, databaseDefinition)
	case environment.ProviderSQLite:
		snap, err = introspectSQLite(ctx, dsn)
	case environment.ProviderMySQL:
		snap, err = introspectMySQL(ctx, dsn, databaseDefinition)
	default:
		return fmt.Errorf("introspection is not implemented for provider %q", pid)
	}
	if err != nil {
		return err
	}
	// The snapshot names the Database definition when the caller named one:
	// plan-migration compares the snapshot's Database with the definition it
	// plans for, so an observation meant to feed a plan must name it. A
	// provider whose introspection stamped something else is corrected here
	// rather than in each provider.
	if databaseDefinition != "" {
		snap.Database = core.MustCanonicalID(databaseDefinition)
	}

	return writeDBIntrospectResult(out, snap, schematosemantic.DefaultOptions(), convertToSemantic, renderAsSource)
}

// runDBIntrospectSnapshot projects a SAVED schema snapshot instead of reading a
// database.
//
// The adoption plan is computed from a saved snapshot, so the model candidate
// has to be computable from the same snapshot: otherwise the plan and the
// model it points at describe two different moments of the database. The
// projection is the same one a live read uses — there is no second projection
// rule — but the provenance names the saved snapshot, because a projection of a
// file is not a live introspection and saying it was would be a false claim.
//
// Without a projection flag this would only echo the file back, so it is
// refused rather than answered with a copy.
func runDBIntrospectSnapshot(snapshotPath string, out io.Writer, convertToSemantic, renderAsSource bool) error {
	if strings.TrimSpace(snapshotPath) == "" {
		return errors.New("a schema snapshot path is required")
	}
	if !convertToSemantic && !renderAsSource {
		return errors.New("reading a saved snapshot needs -semantic or -semantic-source; without one it would only echo the file")
	}
	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		return fmt.Errorf("read schema snapshot: %w", err)
	}
	var snap physical.SchemaSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return fmt.Errorf("decode schema snapshot: %w", err)
	}
	options := schematosemantic.DefaultOptions()
	options.Source = schematosemantic.SavedSnapshotSource
	return writeDBIntrospectResult(out, snap, options, convertToSemantic, renderAsSource)
}

// writeDBIntrospectResult renders one observed schema: the projection, the
// source text, or the snapshot itself.
func writeDBIntrospectResult(
	out io.Writer,
	snap physical.SchemaSnapshot,
	options schematosemantic.Options,
	convertToSemantic, renderAsSource bool,
) error {
	if convertToSemantic {
		result, err := schematosemantic.Project(snap, options)
		if err != nil {
			return fmt.Errorf("semantic projection: %w", err)
		}
		// The projection's relations name their keys by canonical ID, which a
		// source cannot state. `-semantic-source` renders the same projection as
		// text a Workspace can load; I measured that the JSON form, written into
		// a source as it stands, fails with UNKNOWN_SEMANTIC_RELATION_KEY_*.
		if renderAsSource {
			// An output write failure must not vanish: the caller would read a
			// truncated file as if it were the whole source (#6961).
			if _, err := fmt.Fprint(out, schematosemantic.RenderSource(result)); err != nil {
				return fmt.Errorf("write semantic source: %w", err)
			}
			return nil
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return fmt.Errorf("encode semantic model: %w", err)
		}
		return nil
	}

	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(snap); err != nil {
		return fmt.Errorf("encode schema snapshot: %w", err)
	}
	return nil
}

func introspectPostgres(ctx context.Context, dsn string) (physical.SchemaSnapshot, error) {
	return introspectPostgresAs(ctx, dsn, "")
}

// introspectPostgresAs observes a PostgreSQL database, stamping the snapshot
// with the Database definition the caller says it belongs to.
//
// Without a definition the snapshot is stamped with the provider name, which
// is what an ad-hoc introspection of an unnamed database can honestly say.
// plan-migration compares the snapshot's Database with the definition it
// plans for, so an observation meant to feed a plan must name that definition.
func introspectPostgresAs(ctx context.Context, dsn, databaseDefinition string) (physical.SchemaSnapshot, error) {
	if strings.TrimSpace(dsn) == "" {
		return physical.SchemaSnapshot{}, errors.New("postgres DSN is required")
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	definition := databaseDefinition
	if definition == "" {
		definition = string(environment.ProviderPostgres)
	}
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(definition),
		Definition: core.MustCanonicalID(definition),
		Provider:   environment.ProviderPostgres,
	}
	p := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: conn}}
	snapshot, err := provider.Introspect(ctx, p, instance)
	if err != nil {
		return snapshot, err
	}
	// The snapshot names the Database definition, not the instance: the
	// definition is what the plan is made for, and a plan compares them.
	snapshot.Database = core.MustCanonicalID(definition)
	return snapshot, nil
}

// introspectMySQL observes a MySQL database through information_schema. The
// database the connection names is the schema the snapshot reports, because
// MySQL has no namespace inside a database: TABLE_SCHEMA is DATABASE().
func introspectMySQL(ctx context.Context, dsn, databaseDefinition string) (physical.SchemaSnapshot, error) {
	if strings.TrimSpace(dsn) == "" {
		return physical.SchemaSnapshot{}, errors.New("mysql DSN is required")
	}
	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	definition := databaseDefinition
	if definition == "" {
		definition = string(environment.ProviderMySQL)
	}
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(definition),
		Definition: core.MustCanonicalID(definition),
		Provider:   environment.ProviderMySQL,
	}
	p := mysql.Provider{Catalog: mysql.SQLCatalogReader{DB: conn}}
	snapshot, err := provider.Introspect(ctx, p, instance)
	if err != nil {
		return snapshot, err
	}
	snapshot.Database = core.MustCanonicalID(definition)
	return snapshot, nil
}

func introspectSQLite(ctx context.Context, dsn string) (physical.SchemaSnapshot, error) {
	if strings.TrimSpace(dsn) == "" {
		return physical.SchemaSnapshot{}, errors.New("sqlite DSN is required")
	}
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("sqlite.dev"),
		Definition: core.MustCanonicalID("sqlite"),
		Provider:   environment.ProviderSQLite,
	}
	p := sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: conn}}
	return provider.Introspect(ctx, p, instance)
}

// runDBIntrospectTo writes the observed schema where a caller named, or to out
// when it named none. The path exists so the bytes handed to plan-migration
// are the ones this command wrote: a shell that redirects the output decides
// the encoding, and PowerShell's ">" writes UTF-16LE on Windows.
func runDBIntrospectTo(ctx context.Context, providerName, dsn, outPath, databaseDefinition string, convertToSemantic, renderAsSource bool) error {
	if outPath == "" {
		return runDBIntrospectAs(ctx, providerName, dsn, os.Stdout, databaseDefinition, convertToSemantic, renderAsSource)
	}
	// The file is written whole and closed before any success is reported, so
	// a reader never sees a partial snapshot.
	file, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", outPath, err)
	}
	if err := runDBIntrospectAs(ctx, providerName, dsn, file, databaseDefinition, convertToSemantic, renderAsSource); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	return nil
}
