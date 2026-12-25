package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// targetReadersCommand is the name this CLI dispatches the reader listing under.
const targetReadersCommand = "target-readers"

// targetReadersArgs are the flags the command reads.
type targetReadersArgs struct {
	workspace string
}

// targetReadersFlagSet returns the FlagSet the command parses.
func targetReadersFlagSet(args *targetReadersArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(targetReadersCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory")
	return fs
}

// targetReaderSummary is one declared reader as the command reports it.
type targetReaderSummary struct {
	// ID is the name to pass to `tei target -reader`.
	ID string `json:"id"`
	// Database is the Database definition the query belongs to.
	Database string `json:"database"`
	// Contract is the Database Contract the query is declared on.
	Contract string `json:"contract"`
	// Query is the Contract Query name.
	Query string `json:"query"`
	// Provider is the database provider the SQL targets.
	Provider string `json:"provider"`
	// Inputs are the inputs the SQL takes, as name=parameter pairs.
	Inputs []targetReaderInput `json:"inputs"`
	// Attributes are the Attributes the reader fills, sorted.
	Attributes []string `json:"attributes"`
	// KeyAttributes are the Attributes the persistence mapping names as the
	// row's business key, when this read fills every one of them. The display
	// position is not a key, and this list never invents a key the read cannot
	// supply.
	KeyAttributes []string `json:"keyAttributes,omitempty"`
	// SQL is the declared SQL, so a caller can see what the reader reads.
	SQL string `json:"sql"`
}

// targetReaderInput is one input the declared SQL takes.
type targetReaderInput struct {
	Input     string `json:"input"`
	Parameter string `json:"parameter"`
	Nullable  bool   `json:"nullable"`
}

// targetReadersResult is what the command reports.
type targetReadersResult struct {
	// Workspace is the Workspace the listing read.
	Workspace string `json:"workspace"`
	// Readers are the declared readers, sorted by ID.
	Readers []targetReaderSummary `json:"readers"`
	// Boundary states what this result does not claim.
	Boundary string `json:"boundary"`
}

// targetReadersBoundary states the limit of the result: listing what a
// Workspace declares is not choosing one, and not proof the SQL runs.
const targetReadersBoundary = "these are the readers the Workspace declares; listing them does not choose one, does not prove the SQL runs against a database, and is not Owner acceptance"

// runTargetReadersCommand lists the readers a Workspace declares.
//
// A generation that finds more than one fitting reader refuses and names the
// candidates. Naming one is the caller's decision, so the candidates have to
// be readable without opening the Workspace's files by hand — that is what
// this command answers.
func runTargetReadersCommand(args []string, out io.Writer) (int, error) {
	var cli targetReadersArgs
	fs := targetReadersFlagSet(&cli)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, targetReadersCommand)
			return 0, nil
		}
		return resultInvalidArgument(out, targetReadersCommand, err.Error())
	}
	if fs.NArg() != 0 {
		return resultInvalidArgument(out, targetReadersCommand, "target-readers does not accept positional arguments")
	}
	if strings.TrimSpace(cli.workspace) == "" {
		return resultInvalidArgument(out, targetReadersCommand, "-workspace is required")
	}
	loaded, err := workspace.Load(cli.workspace)
	if err != nil {
		return emitResult(out, resultFailure(targetReadersCommand, resultCodeWorkspaceLoadFailed, err), 2)
	}
	// A Workspace the product refuses to read is not one to list readers from:
	// the same refusal a generation makes, so the two commands agree about
	// which Workspaces are usable.
	if _, err := targetgen.ValidateWorkspace(loaded); err != nil {
		return emitResult(out, resultFailure(targetReadersCommand, resultCodeValidationFailed, err), 1)
	}
	readers, err := targetgen.DeclaredReaders(loaded)
	if err != nil {
		return emitResult(out, resultFailure(targetReadersCommand, resultCodeWorkspaceLoadFailed, err), 1)
	}
	result := targetReadersResult{
		Workspace: cli.workspace,
		Readers:   make([]targetReaderSummary, 0, len(readers)),
		Boundary:  targetReadersBoundary,
	}
	for _, reader := range readers {
		summary := targetReaderSummary{
			ID:       reader.ID,
			Database: string(reader.Database),
			Contract: string(reader.Contract),
			Query:    reader.Query,
			Provider: string(reader.Provider),
			SQL:      reader.Source,
		}
		for _, input := range reader.Inputs {
			summary.Inputs = append(summary.Inputs, targetReaderInput{
				Input:     input.Input,
				Parameter: input.Parameter,
				Nullable:  input.Nullable,
			})
		}
		for _, attribute := range reader.Attributes() {
			summary.Attributes = append(summary.Attributes, string(attribute))
		}
		for _, key := range reader.KeyAttributes {
			summary.KeyAttributes = append(summary.KeyAttributes, string(key))
		}
		result.Readers = append(result.Readers, summary)
	}
	return emitResult(out, resultEnvelope(targetReadersCommand, "declared", result), 0)
}
