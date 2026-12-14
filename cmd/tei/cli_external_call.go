package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"tei/internal/externalcall"
	"tei/internal/operations"
)

// externalCallArgs is the grammar of `tei external-call`.
type externalCallArgs struct {
	documentPath   string
	bindingPath    string
	operation      string
	requestPath    string
	idempotencyKey string
	journalPath    string
	outPath        string
	inputs         []string
	pathParams     []string
	queryParams    []string
	lookup         bool
	rerun          bool
	dryRun         bool
}

// runExternalCallCommand sends one imported external operation, or reads what a
// send would be without sending it.
//
// The envelope keeps the same `ok`/`result`/`error` shape as the other CLI
// commands. A pre-send refusal answers exit 2 with ok false; a received but
// nonconforming response answers exit 1 with ok true, because the call itself
// returned an answer and the defect is in the contract it broke.
func runExternalCallCommand(out io.Writer, args externalCallArgs) (int, error) {
	failure := func(code string, err error) (int, error) {
		envelope := cliResultEnvelope{
			SchemaVersion: "tei.cli.external-call/v0",
			OK:            false,
			Error:         &cliFailure{Code: code, Message: err.Error()},
		}
		if writeErr := writeExternalCallEnvelope(out, envelope); writeErr != nil {
			return 2, writeErr
		}
		return 2, nil
	}

	if args.documentPath == "" {
		return failure("INVALID_ARGUMENT", fmt.Errorf("external-call requires -document"))
	}
	if args.bindingPath == "" {
		return failure("INVALID_ARGUMENT", fmt.Errorf("external-call requires -binding"))
	}
	if args.operation == "" {
		return failure("INVALID_ARGUMENT", fmt.Errorf("external-call requires -operation"))
	}
	if args.lookup && args.rerun {
		return failure("INVALID_ARGUMENT", fmt.Errorf("-lookup and -rerun are different operations and cannot be combined"))
	}
	if args.dryRun && (args.lookup || args.rerun) {
		return failure("INVALID_ARGUMENT", fmt.Errorf("-dry-run cannot be combined with -lookup or -rerun"))
	}
	if args.rerun && args.idempotencyKey == "" {
		return failure("RERUN_REQUIRES_IDEMPOTENCY_KEY", fmt.Errorf("a rerun needs -idempotency-key"))
	}
	if args.lookup && args.idempotencyKey == "" {
		return failure("LOOKUP_REQUIRES_IDEMPOTENCY_KEY", fmt.Errorf("a lookup needs -idempotency-key"))
	}

	document, err := os.ReadFile(args.documentPath)
	if err != nil {
		return failure("DOCUMENT_READ_FAILED", fmt.Errorf("read the external contract: %w", err))
	}
	contract, err := operations.ReadExternalContract(document)
	if err != nil {
		return failure("DOCUMENT_READ_FAILED", err)
	}
	bindingBody, err := os.ReadFile(args.bindingPath)
	if err != nil {
		return failure("BINDING_READ_FAILED", fmt.Errorf("read the binding: %w", err))
	}
	binding, err := externalcall.ReadBinding(bindingBody)
	if err != nil {
		return failure("BINDING_INVALID", err)
	}
	var requestBody []byte
	if args.requestPath != "" {
		requestBody, err = os.ReadFile(args.requestPath)
		if err != nil {
			return failure("REQUEST_READ_FAILED", fmt.Errorf("read the request body: %w", err))
		}
	}

	plan, err := externalcall.BuildPlan(contract, binding, args.operation,
		args.inputs, args.pathParams, args.queryParams, requestBody, args.idempotencyKey)
	if err != nil && !args.lookup {
		return failure(externalCallCode(err), err)
	}

	records, err := externalcall.ReadJournal(args.journalPath)
	if err != nil {
		return failure("JOURNAL_READ_FAILED", err)
	}

	secret := ""
	if binding.Credential != nil && binding.Credential.Scheme != "none" {
		secret = os.Getenv(binding.Credential.Env)
		if secret == "" && !args.dryRun {
			message := fmt.Sprintf("credential env %s is empty; set it or choose a binding whose credential is not needed", binding.Credential.Env)
			return failure("CREDENTIAL_ENV_MISSING", fmt.Errorf("%s", message))
		}
	}

	var result externalcall.Result
	switch {
	case args.dryRun:
		result = notSentResult(plan)
	case args.lookup:
		plan, err = externalcall.BuildLookupPlan(contract, binding, args.operation, args.idempotencyKey)
		if err != nil {
			return failure(externalCallCode(err), err)
		}
		result, err = externalcall.PerformLookup(context.Background(), contract, binding, plan, secret, nil)
		if err != nil {
			return failure(externalCallCode(err), err)
		}
	case args.rerun:
		replay, checkErr := externalcall.CheckRerun(records, plan)
		if checkErr != nil {
			return failure(externalCallCode(checkErr), checkErr)
		}
		result, err = externalcall.Execute(context.Background(), contract, binding, plan, externalcall.ExecuteOptions{
			Secret:        secret,
			Mode:          "rerun",
			AttemptNumber: externalcall.AttemptNumberFor(records, args.idempotencyKey),
			Replay:        replay,
		})
		if err != nil {
			return failure(externalCallCode(err), err)
		}
	default:
		result, err = externalcall.Execute(context.Background(), contract, binding, plan, externalcall.ExecuteOptions{
			Secret:        secret,
			Mode:          "send",
			AttemptNumber: externalcall.AttemptNumberFor(records, args.idempotencyKey),
			Replay:        externalcall.ReplayFirst,
		})
		if err != nil {
			return failure(externalCallCode(err), err)
		}
	}

	if args.journalPath != "" && !args.dryRun && !args.lookup {
		now := time.Now()
		record := externalcall.NewRecord(plan, result, now)
		if appendErr := externalcall.AppendJournal(args.journalPath, record); appendErr != nil {
			return failure("JOURNAL_WRITE_FAILED", appendErr)
		}
		result.Receipt = &externalcall.Receipt{
			SchemaVersion: externalcall.JournalSchemaVersion,
			RecordedAt:    record.RecordedAt,
			Journal:       args.journalPath,
		}
	}

	if args.outPath != "" {
		if writeErr := writeExternalCallDocument(args.outPath, result); writeErr != nil {
			return failure("OUTPUT_WRITE_FAILED", writeErr)
		}
	}

	envelope := cliResultEnvelope{
		SchemaVersion: "tei.cli.external-call/v0",
		OK:            true,
		Result:        result,
	}
	if writeErr := writeExternalCallEnvelope(out, envelope); writeErr != nil {
		return 2, writeErr
	}
	if result.Outcome == externalcall.OutcomeResponseNonconforming {
		return 1, nil
	}
	return 0, nil
}

// notSentResult answers what a send would be. It deliberately has no response
// and says the effect is unknown rather than "no effect".
func notSentResult(plan externalcall.RequestPlan) externalcall.Result {
	return externalcall.Result{
		SchemaVersion:   externalcall.SchemaVersion,
		Effect:          "external-call",
		Mode:            "dry-run",
		Operation:       plan.Operation,
		Request:         plan,
		Attempt:         externalcall.Attempt{Number: 0, Replay: "first"},
		Outcome:         "not-sent",
		ExternalEffect:  "unknown",
		Retry:           externalcall.Retry{Policy: "not_retryable", Reason: "a dry run sends nothing; there is no attempt to retry"},
		AuthorityLimits: externalcall.AuthorityLimits(),
	}
}

func externalCallCode(err error) string {
	if code := externalcall.Code(err); code != "" {
		return code
	}
	return "EXTERNAL_CALL_FAILED"
}

func writeExternalCallEnvelope(out io.Writer, envelope cliResultEnvelope) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(envelope)
}

func writeExternalCallDocument(path string, result externalcall.Result) error {
	encoded, err := externalcall.MarshalResult(result)
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, byte(10)), 0o644)
}
