package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/standardadapter"
	"tei/internal/workspace"
	"tei/internal/writeentry"
)

// runCollectionSaveCommand runs one save_collection through the SAME path the
// Studio uses (#8095, Owner decision of 2026-12-12): the operation contract's
// detail set names the relation and target, the standardadapter.CollectionAdapter
// replaces the set in one transaction, and the detailGuard digest is compared
// inside that transaction. The display pattern is not involved: the CLI does not
// reach a write through `tei view`'s pattern path.
//
// The record is the adapter's own input shape, stated in the caller's words: the
// parent key attributes, the replacement detail set under the relation the
// contract names, and the digest of the set the caller read. Which Data the rows
// belong to is never a caller-supplied field - the declaration is the only source
// (the measured consequence recorded in the design document, §12).
//
// Environment: TEI_COMMAND_STORE_PG_DSN states the database, the same convention
// the CLI's other business-data entrances use. A missing DSN is a refusal, not a
// silent no-op.
func runCollectionSaveCommand(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("collection-save", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspacePath := fs.String("workspace", "", "TEI workspace directory")
	applicationID := fs.String("application", "", "application canonical ID; optional because the operation ID names it")
	operationID := fs.String("operation", "", "derived save_collection operation ID")
	recordText := fs.String("record", "", "JSON object: the parent key attributes, the replacement detail set under the declared relation ID, and detail_digest")
	receiptTable := fs.String("receipts", "", "confirmed-result table this deployment created (startup setting); required when the capability declares receipt required")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(out, "usage: tei collection-save [options]")
			fs.SetOutput(out)
			fs.PrintDefaults()
			return 0, nil
		}
		return failCollectionSave(out, "INVALID_ARGUMENT", err.Error(), 2)
	}
	switch {
	case *workspacePath == "":
		return failCollectionSave(out, "INVALID_ARGUMENT", "collection-save requires -workspace", 2)
	case *operationID == "":
		return failCollectionSave(out, "INVALID_ARGUMENT", "collection-save requires -operation", 2)
	case *recordText == "":
		return failCollectionSave(out, "INVALID_ARGUMENT", "collection-save requires -record", 2)
	}
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		return failCollectionSave(out, "POSTGRES_STORE_UNCONFIGURED",
			"TEI_COMMAND_STORE_PG_DSN is not set, so no database is reached; the save did not run", 2)
	}

	loaded, err := workspace.Load(*workspacePath)
	if err != nil {
		return failCollectionSave(out, "WORKSPACE_LOAD_FAILED", err.Error(), 1)
	}
	application, operation, contract, err := findCollectionSaveOperation(loaded.World, *applicationID, *operationID)
	if err != nil {
		return failCollectionSave(out, "OPERATION_NOT_DERIVED", err.Error(), 1)
	}
	if contract.DetailSet == nil {
		return failCollectionSave(out, "COLLECTION_DETAIL_SET_MISSING",
			fmt.Sprintf("the operation %s declares no detail set, so there is no set to replace", operation.ID), 1)
	}
	if operation.Binding == "" {
		return failCollectionSave(out, "OPERATION_UNBOUND",
			fmt.Sprintf("the operation %s names no capability to run", operation.ID), 1)
	}

	var record map[string]any
	decoder := json.NewDecoder(strings.NewReader(*recordText))
	decoder.UseNumber()
	if err := decoder.Decode(&record); err != nil {
		return failCollectionSave(out, "INVALID_ARGUMENT", "collection-save -record must be a JSON object: "+err.Error(), 2)
	}
	if _, ok := record[string(contract.DetailSet.Relation)].([]any); !ok {
		return failCollectionSave(out, "COLLECTION_DETAIL_SET_SHAPE",
			fmt.Sprintf("the record must carry the replacement detail set as an array under %q", contract.DetailSet.Relation), 2)
	}
	if _, ok := record["detail_digest"].(string); !ok {
		return failCollectionSave(out, "COLLECTION_DIGEST_REQUIRED",
			"the operation declares detailGuard digest, so the record must state detail_digest", 2)
	}
	input, err := normaliseRecord(record)
	if err != nil {
		return failCollectionSave(out, "INVALID_ARGUMENT", err.Error(), 2)
	}

	entry, err := writeentry.Compose(context.Background(), dsn, loaded.World, writeentry.WithReceiptTable(*receiptTable))
	if err != nil {
		return failCollectionSave(out, "POSTGRES_STORE_COMPOSE_FAILED", err.Error(), 1)
	}
	defer entry.Close()

	result, err := entry.Service().Invoke(context.Background(), application, core.CanonicalID(operation.Binding), input)
	if err != nil {
		// The standard write composition runs here with nothing wrapped around
		// it, so the failure contract its error carries can be read. Without one,
		// the save may have been stored: exit 1 would read as a refusal (#8350).
		if failure.IsBusinessRejection(err) && !failure.EffectMayBeUnknown(err) {
			return writeCollectionSaveFailure(out, &cliInspectionFailure{
				Code: "COMMAND_BUSINESS_DENIED", Message: err.Error(),
				Kind: string(failure.BusinessRejection), Retryable: string(failure.NotRetryable),
			}, nil, 1)
		}
		return writeCollectionSaveFailure(out, &cliInspectionFailure{
			Code: "COMMAND_EFFECT_UNKNOWN", Message: err.Error(),
			Kind: string(failure.TechnicalFailure), Retryable: string(failure.LookupFirst), EffectUnknown: true,
		}, nil, 2)
	}
	report := struct {
		SchemaVersion string         `json:"schemaVersion"`
		OK            bool           `json:"ok"`
		Operation     string         `json:"operation"`
		Capability    string         `json:"capability"`
		Result        map[string]any `json:"result"`
	}{SchemaVersion: "tei.cli.collection-save/v1", OK: true, Operation: operation.ID, Capability: operation.Binding}

	// The business result is copied as it answered; the words are the
	// declaration's, not this command's.
	report.Result = map[string]any{
		"capability": string(result.Capability),
		"mode":       string(result.Mode),
		"outcome":    string(result.Outcome),
	}
	if result.Payload != nil {
		report.Result["payload"] = result.Payload
	}
	// writeentry composes the adapter with its default outcome words.
	if result.Outcome == standardadapter.OutcomeConflict {
		return writeCollectionSaveFailure(out, &cliInspectionFailure{
			Code: "COMMAND_RESOURCE_CONFLICT", Message: "nothing was stored; read the current state again before saving",
			Kind: string(failure.BusinessRejection), Retryable: string(failure.NotRetryable),
		}, report.Result, 1)
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(report); err != nil {
		return 1, err
	}
	return 0, nil
}

// findCollectionSaveOperation finds the operation by ID and returns its
// application, the derived operation, and its contract. An ambiguous
// declaration derives no operation at all (#8095 S-8095-ID1), so an absence is
// reported rather than guessed.
func findCollectionSaveOperation(world ir.World, applicationFilter, operationID string) (core.CanonicalID, operations.Operation, operations.OperationContract, error) {
	for _, app := range world.Applications {
		if applicationFilter != "" && string(app.ID) != applicationFilter {
			continue
		}
		surface := operations.DeriveOperationSurface(world, string(app.ID))
		for _, operation := range surface.Operations {
			if operation.ID != operationID {
				continue
			}
			contract, err := operations.BuildOperationContract(world, app.ID, core.CanonicalID(operation.ID))
			if err != nil {
				return "", operations.Operation{}, operations.OperationContract{}, err
			}
			return app.ID, operation, contract, nil
		}
	}
	return "", operations.Operation{}, operations.OperationContract{}, fmt.Errorf(
		"the operation %s is not derived: an ambiguous declaration derives no operation and a missing one is not guessed", operationID)
}

// normaliseRecord converts JSON numbers to the values a SQL statement binds: an
// integer stays an integer, and anything with a fractional part or an exponent
// must have been stated as a string by the caller (the record's decimals are
// business values, whose canonical text the model decides).
func normaliseRecord(record map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(record))
	for key, value := range record {
		normalised, err := normaliseValue(value)
		if err != nil {
			return nil, fmt.Errorf("record field %q: %w", key, err)
		}
		out[key] = normalised
	}
	return out, nil
}

func normaliseValue(value any) (any, error) {
	switch typed := value.(type) {
	case json.Number:
		text := typed.String()
		if strings.ContainsAny(text, ".eE") {
			return nil, fmt.Errorf("a decimal or exponent is stated as a JSON number (%s); state it as a string so the model decides its text", text)
		}
		parsed, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s is not an integer this command can bind", text)
		}
		return parsed, nil
	case map[string]any:
		return normaliseRecord(typed)
	case []any:
		rows := make([]any, 0, len(typed))
		for index, row := range typed {
			normalised, err := normaliseValue(row)
			if err != nil {
				return nil, fmt.Errorf("row %d: %w", index+1, err)
			}
			rows = append(rows, normalised)
		}
		return rows, nil
	default:
		return value, nil
	}
}

// failCollectionSave writes the refusal envelope and returns the exit code.
func failCollectionSave(out io.Writer, code, message string, exitCode int) (int, error) {
	return writeCollectionSaveFailure(out, &cliInspectionFailure{Code: code, Message: message}, nil, exitCode)
}

// writeCollectionSaveFailure keeps the business result beside the error when the
// operation answered one, so a conflict still states the stored digest.
func writeCollectionSaveFailure(out io.Writer, failed *cliInspectionFailure, result map[string]any, exitCode int) (int, error) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(struct {
		SchemaVersion string                `json:"schemaVersion"`
		OK            bool                  `json:"ok"`
		Error         *cliInspectionFailure `json:"error"`
		Result        map[string]any        `json:"result,omitempty"`
	}{SchemaVersion: "tei.cli.collection-save/v1", Error: failed, Result: result})
	return exitCode, err
}
