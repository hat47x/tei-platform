package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/workspace"
)

type cliRelationQueryResponse struct {
	SchemaVersion string                         `json:"schemaVersion"`
	OK            bool                           `json:"ok"`
	Query         *driver.RelationQueryExecution `json:"query,omitempty"`
}

// #6961: use one parser and one load. The shared dispatcher previously
// loaded the input before this command could return its JSON diagnostic.
func runRelationQueryCommand(args []string, out io.Writer) (int, error) {
	const command = "relation-query"
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspacePath := fs.String("workspace", "", "TEI workspace directory")
	applicationID := fs.String("application", "", "application canonical ID")
	queryID := fs.String("query", "", "relation query canonical ID")
	worldPath := fs.String("world", "", "normalized M0 IR JSON")

	fail := func(code string, cause error) (int, error) {
		return emitResult(out, resultFailure(command, code, cause), envelopeExitCode(code))
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, command)
			return 0, nil
		}
		return fail(resultCodeInvalidArgument, err)
	}
	if err := validateRepeatableArguments(command, args); err != nil {
		return fail(resultCodeInvalidArgument, err)
	}
	if err := rejectPositionalArguments(fs, command); err != nil {
		return fail(resultCodeInvalidArgument, err)
	}
	if name := emptyStringFlag(fs, []string{"workspace", "world"}); name != "" {
		return fail(resultCodeInvalidArgument, fmt.Errorf("-%s must not be an empty string", name))
	}
	if (*workspacePath == "") == (*worldPath == "") {
		return fail(resultCodeInvalidArgument, errors.New("relation-query requires exactly one of -workspace or -world"))
	}
	if *applicationID == "" || *queryID == "" {
		return fail(resultCodeInvalidArgument, errors.New("relation-query requires -application and -query"))
	}
	app, err := core.ParseCanonicalID(*applicationID)
	if err != nil {
		return fail(resultCodeInvalidArgument, fmt.Errorf("invalid -application: %w", err))
	}
	queryIDValue, err := core.ParseCanonicalID(*queryID)
	if err != nil {
		return fail(resultCodeInvalidArgument, fmt.Errorf("invalid -query: %w", err))
	}

	var w ir.World
	if *worldPath != "" {
		data, err := os.ReadFile(*worldPath)
		if err != nil {
			return fail("INVALID_WORLD", err)
		}
		if err := json.Unmarshal(data, &w); err != nil {
			return fail("INVALID_WORLD", err)
		}
	} else {
		loaded, err := workspace.Load(*workspacePath)
		if err != nil {
			return fail(resultCodeWorkspaceLoadFailed, err)
		}
		w = loaded.World
	}

	resolver := driver.NewResolver(w)
	execution, err := resolver.ExecuteRelationQuery(context.Background(), app, queryIDValue, noopRelationQueryExecutor{}, nil)
	if err != nil {
		return fail("RESOLUTION_FAILED", err)
	}

	// v0 uses query, not the generic result field, on success.
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(cliRelationQueryResponse{
		SchemaVersion: resultSchemaVersion(command), OK: true, Query: &execution,
	}); err != nil {
		return 2, err
	}
	return 0, nil
}

type noopRelationQueryExecutor struct{}

func (noopRelationQueryExecutor) ExecuteRelationQuery(
	ctx context.Context,
	resolved query.ResolvedRelationQuery,
	_ application.DatabaseRequirement,
	parameters map[string]any,
) (driver.RelationQueryResult, error) {
	_ = parameters
	return driver.RelationQueryResult{
		Raw:     queryresult.RawResult{},
		Mapped:  queryresult.MappedResult{},
		Payload: map[string]string{"sql": resolved.SQL},
	}, nil
}
