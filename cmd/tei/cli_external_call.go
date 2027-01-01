package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	if args.journalPath != "" {
		canonical, err := externalcall.CanonicalJournalPath(args.journalPath)
		if err != nil {
			return failure("JOURNAL_PATH_INVALID", err)
		}
		args.journalPath = canonical
	}
	if err := rejectExternalCallOverwrite(args); err != nil {
		return failure("OUTPUT_OVERWRITES_INPUT", err)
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

	if args.journalPath != "" && !args.dryRun {
		release, lockErr := externalcall.AcquireJournalLock(args.journalPath)
		if lockErr != nil {
			return failure(externalCallCode(lockErr), lockErr)
		}
		defer release()
	}
	// Read under the lock, not from an earlier snapshot.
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

	// What the imported contract says about the identity a resend would reuse.
	// A contract that names a different idempotency header is a contradiction
	// the resend cannot resolve, so it is refused below; a silent contract is
	// reported as the caller's assertion rather than treated as a declaration.
	keyHeader := ""
	if binding.Idempotency != nil {
		keyHeader = binding.Idempotency.Header
	}
	declaration, declarationErr := externalcall.KeyDeclarationFor(contract, args.operation, keyHeader)
	if declarationErr != nil {
		return failure(externalCallCode(declarationErr), declarationErr)
	}

	var result externalcall.Result
	recordExit := 0
	receiptWritten := false
	switch {
	case args.dryRun:
		result = notSentResult(plan)
	case args.lookup:
		plan, err = externalcall.BuildLookupPlan(contract, binding, args.operation, args.idempotencyKey)
		if err != nil {
			return failure(externalCallCode(err), err)
		}
		prior, priorFound := externalcall.PriorAttempt(records, plan)
		if checkErr := externalcall.CheckLookupBinding(prior, priorFound, plan); checkErr != nil {
			return failure(externalCallCode(checkErr), checkErr)
		}
		result, err = externalcall.PerformLookup(context.Background(), contract, binding, plan, secret, nil)
		if err != nil {
			return failure(externalCallCode(err), err)
		}
		if args.journalPath != "" {
			record := externalcall.NewLookupRecord(prior, priorFound, plan, result, time.Now())
			if appendErr := externalcall.AppendJournal(args.journalPath, record); appendErr != nil {
				result.JournalError = appendErr.Error()
				recordExit = 1
			} else {
				receiptWritten = true
			}
		}
	case args.rerun:
		if declaration.Basis == externalcall.KeyBasisContractNamesOther {
			return failure("RERUN_KEY_NOT_DECLARED_BY_CONTRACT",
				fmt.Errorf("%s; choose the header the contract declares, or decide under another identity", declaration.Detail))
		}
		replay, checkErr := externalcall.CheckRerun(records, plan)
		if checkErr != nil {
			return failure(externalCallCode(checkErr), checkErr)
		}
		attempt := externalcall.AttemptNumberFor(records, args.idempotencyKey)
		if args.journalPath != "" {
			intent := externalcall.NewIntentRecord(plan, replay, attempt, time.Now())
			if appendErr := externalcall.AppendJournal(args.journalPath, intent); appendErr != nil {
				return failure("JOURNAL_WRITE_FAILED",
					fmt.Errorf("record the attempt before sending: %w", appendErr))
			}
		}
		result, err = externalcall.Execute(context.Background(), contract, binding, plan, externalcall.ExecuteOptions{
			Secret:        secret,
			Mode:          "rerun",
			AttemptNumber: attempt,
			Replay:        replay,
		})
		if err != nil {
			return failure(externalCallCode(err), err)
		}
		if args.journalPath != "" {
			record := externalcall.NewRecord(plan, result, time.Now())
			if appendErr := externalcall.AppendJournal(args.journalPath, record); appendErr != nil {
				result.JournalError = appendErr.Error()
				recordExit = 1
			} else {
				receiptWritten = true
			}
		}
	default:
		if sendErr := externalcall.CheckSend(records, plan); sendErr != nil {
			return failure(externalCallCode(sendErr), sendErr)
		}
		attempt := externalcall.AttemptNumberFor(records, args.idempotencyKey)
		if args.journalPath != "" {
			intent := externalcall.NewIntentRecord(plan, externalcall.ReplayFirst, attempt, time.Now())
			if appendErr := externalcall.AppendJournal(args.journalPath, intent); appendErr != nil {
				return failure("JOURNAL_WRITE_FAILED",
					fmt.Errorf("record the attempt before sending: %w", appendErr))
			}
		}
		result, err = externalcall.Execute(context.Background(), contract, binding, plan, externalcall.ExecuteOptions{
			Secret:        secret,
			Mode:          "send",
			AttemptNumber: attempt,
			Replay:        externalcall.ReplayFirst,
		})
		if err != nil {
			return failure(externalCallCode(err), err)
		}
		if args.journalPath != "" {
			record := externalcall.NewRecord(plan, result, time.Now())
			if appendErr := externalcall.AppendJournal(args.journalPath, record); appendErr != nil {
				result.JournalError = appendErr.Error()
				recordExit = 1
			} else {
				receiptWritten = true
			}
		}
	}

	// The basis is the same for every mode: it describes the request identity,
	// not the attempt. A dry run reports it too, because the question "would a
	// resend of this identity be backed by the document?" is part of what the
	// dry run answers.
	result.Retry.KeyBasis = declaration.Basis
	result.Retry.KeyBasisDetail = declaration.Detail

	if receiptWritten && args.journalPath != "" {
		result.Receipt = &externalcall.Receipt{
			SchemaVersion: externalcall.JournalSchemaVersion,
			RecordedAt:    time.Now().UTC().Format(time.RFC3339Nano),
			Journal:       args.journalPath,
		}
	}

	if args.outPath != "" {
		if writeErr := writeExternalCallDocument(args.outPath, result); writeErr != nil {
			if args.dryRun {
				return failure("OUTPUT_WRITE_FAILED", writeErr)
			}
			// The request has already been attempted. Preserve the observation
			// and journal receipt in stdout even if the optional file fails.
			result.OutputError = writeErr.Error()
			recordExit = 1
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
	if recordExit != 0 {
		return recordExit, nil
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

// rejectExternalCallOverwrite refuses an output path that is also the journal
// or one of the inputs. A result written over the journal would destroy the
// attempt record it describes; writing over an input would make a repeat of the
// call read different bytes.
func rejectExternalCallOverwrite(args externalCallArgs) error {
	inputs := []struct {
		name string
		path string
	}{
		{"document", args.documentPath},
		{"binding", args.bindingPath},
		{"request", args.requestPath},
	}
	if args.outPath != "" {
		if args.journalPath != "" && sameFilesystemPath(args.outPath, args.journalPath+".lock") {
			return fmt.Errorf("-out names the journal lock; refusing to overwrite it")
		}
		if args.journalPath != "" && sameFilesystemPath(args.outPath, args.journalPath) {
			return fmt.Errorf("-out and -journal name the same file; refusing to overwrite the journal")
		}
		for _, input := range inputs {
			if input.path != "" && sameFilesystemPath(args.outPath, input.path) {
				return fmt.Errorf("-out and -%s name the same file; refusing to overwrite the %s", input.name, input.name)
			}
		}
	}
	if args.journalPath != "" {
		for _, input := range inputs {
			if input.path != "" && sameFilesystemPath(args.journalPath+".lock", input.path) {
				return fmt.Errorf("-journal lock and -%s name the same file", input.name)
			}
			if input.path != "" && sameFilesystemPath(args.journalPath, input.path) {
				return fmt.Errorf("-journal and -%s name the same file; refusing to append attempt records to the %s", input.name, input.name)
			}
		}
	}
	return nil
}

func sameFilesystemPath(a, b string) bool {
	absoluteA, errA := filepath.Abs(a)
	absoluteB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	if filepath.Clean(absoluteA) == filepath.Clean(absoluteB) {
		return true
	}
	// Parent symlinks can alias a not-yet-created journal or output.
	canonicalA, resolveA := externalcall.CanonicalJournalPath(absoluteA)
	canonicalB, resolveB := externalcall.CanonicalJournalPath(absoluteB)
	if resolveA == nil && resolveB == nil && canonicalA == canonicalB {
		return true
	}
	infoA, statA := os.Stat(absoluteA)
	infoB, statB := os.Stat(absoluteB)
	if statA == nil && statB == nil {
		return os.SameFile(infoA, infoB)
	}
	return false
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
