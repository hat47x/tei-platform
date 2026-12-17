package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/environment"
)

// dbIntrospectSemanticResponse is the `db-introspect -semantic` document.
//
// It carries both halves of a reverse engineering: the candidate semantic
// model, and what that model accounted for. The second half exists because a
// candidate model alone reads as a faithful description of the database, and
// it is not one: it is storage structure reinterpreted as candidate meaning,
// and some observed objects may not reach it at all.
type dbIntrospectSemanticResponse struct {
	SchemaVersion string `json:"schemaVersion"`
	// SnapshotFingerprint binds the candidate model to the schema it was read
	// from, so a model recorded now cannot be compared with a later database
	// and believed to be the same observation.
	SnapshotFingerprint string `json:"snapshotFingerprint"`
	// Provider names the realization policy the round-trip check used.
	Provider environment.DatabaseProvider `json:"provider"`
	// Effect states what the document is and is not.
	Effect string `json:"effect"`

	schematosemantic.ProjectionResult

	Coverage schematosemantic.CoverageReport `json:"coverage"`
	// ProvenanceBoundary separates what was observed from what was inferred.
	ProvenanceBoundary dbIntrospectProvenanceBoundary `json:"provenanceBoundary"`
}

// dbIntrospectProvenanceBoundary names, in one place, which parts of the
// document are observations and which are inferences. A caller that reads only
// the candidate model cannot tell the difference from the model alone.
type dbIntrospectProvenanceBoundary struct {
	Observed []string `json:"observed"`
	Inferred []string `json:"inferred"`
	// NotObserved names what a reader would expect a database schema read to
	// include and this read did not.
	NotObserved []string `json:"notObserved"`
}

// runDBIntrospectSemantic reads the database and writes the candidate semantic
// model together with its coverage report.
func runDBIntrospectSemantic(ctx context.Context, providerName, dsn string, out io.Writer, renderAsSource bool) error {
	pid, snapshot, err := observeForIntrospect(ctx, providerName, dsn)
	if err != nil {
		return err
	}

	projection, err := schematosemantic.Project(snapshot, schematosemantic.DefaultOptions())
	if err != nil {
		return fmt.Errorf("semantic projection: %w", err)
	}
	coverage := schematosemantic.AssessCoverage(snapshot, schematosemantic.CoverageOptions{Provider: pid})

	// `-semantic-source` renders the candidate model as text a Workspace can
	// load, because the projection's relations name their keys by canonical ID
	// (#-semantic-source). The coverage report is not part of that source text:
	// it is a report about the model, not a declaration in it, so it is not
	// mixed into the source the caller will load.
	if renderAsSource {
		fmt.Fprint(out, schematosemantic.RenderSource(projection))
		return nil
	}

	// The snapshot providers do not all populate SchemaSnapshot.Fingerprint,
	// so the binding uses the projection's own content fingerprint: it is
	// computed from the normalized snapshot this answer was derived from, and
	// it exists for every provider.
	response := dbIntrospectSemanticResponse{
		SchemaVersion:       "tei.cli.db-introspect-semantic/v0",
		SnapshotFingerprint: projection.Provenance.ContentFingerprint,
		Provider:            pid,
		Effect:              "read-only candidate meaning derived from storage structure; not accepted meaning, not an Owner decision, and not a statement that the candidate model rebuilds the database",
		ProjectionResult:    projection,
		Coverage:            coverage,
		ProvenanceBoundary: dbIntrospectProvenanceBoundary{
			Observed: []string{
				"tables, their kind, columns and column order, read from the catalog",
				"physical types, nullability and defaults as the catalog spells them",
				"primary keys, unique constraints and foreign keys as the catalog reports them",
				"indexes and their state, when the catalog reports them",
			},
			Inferred: []string{
				"that a table is a Data and a column is an Attribute",
				"that a physical primary key or unique constraint is a business key (it stays a structural candidate)",
				"the semantic type of a column, from its physical type",
				"a Relation from each foreign key",
			},
			NotObserved: []string{
				"the values stored in any column",
				"the meaning the Owner intends for a table, column or key",
				"which applications read or write the database",
				"checks, triggers and views beyond what the catalog projection reads",
			},
		},
	}
	return writeIndentedJSON(out, response)
}

// observeForIntrospect resolves the provider and reads one snapshot, refusing
// a provider whose introspection this CLI does not implement.
func observeForIntrospect(ctx context.Context, providerName, dsn string) (environment.DatabaseProvider, physical.SchemaSnapshot, error) {
	pid := environment.DatabaseProvider(strings.ToLower(strings.TrimSpace(providerName)))
	if !pid.Known() || pid == environment.ProviderGeneric {
		return "", physical.SchemaSnapshot{}, fmt.Errorf("%s", unsupportedDatabaseProviderMessage(string(pid)))
	}
	if strings.TrimSpace(dsn) == "" {
		return "", physical.SchemaSnapshot{}, errors.New("database DSN is required")
	}
	switch pid {
	case environment.ProviderPostgres:
		snapshot, err := introspectPostgres(ctx, dsn)
		return pid, snapshot, err
	case environment.ProviderSQLite:
		snapshot, err := introspectSQLite(ctx, dsn)
		return pid, snapshot, err
	default:
		return "", physical.SchemaSnapshot{}, fmt.Errorf("introspection is not implemented for provider %q", pid)
	}
}

// writeIndentedJSON writes one JSON document the way the other CLI commands
// write theirs.
func writeIndentedJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
