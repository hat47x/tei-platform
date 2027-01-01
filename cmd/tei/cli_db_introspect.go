package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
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
		return fmt.Errorf("%s", unsupportedDatabaseProviderMessage(string(pid)))
	}

	// The provider table in builtin_providers.go is the only place a concrete
	// provider is named, so the snapshot comes back from the one introspector
	// this binary carries for pid.
	snap, err := introspectFor(ctx, pid, dsn, databaseDefinition)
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
