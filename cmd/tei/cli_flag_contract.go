package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// selectedReadOnlyFlagError returns a machine-readable argument error for the
// C1 commands. It does not interpret the error as a semantic finding or print
// a second stderr-only diagnostic.
func selectedReadOnlyFlagError(out io.Writer, command string, err error) (int, error) {
	failure := &cliInspectionFailure{Code: "INVALID_ARGUMENT", Message: err.Error()}
	switch command {
	case "inspect":
		return writeInspectionReport(out, cliInspectionReport{
			SchemaVersion: "tei.cli.inspect/v0",
			Error:         failure,
		}, 2)
	case "inspect-rule-dependencies":
		return writeRuleDependencyReport(out, cliRuleDependencyReport{
			SchemaVersion: cliRuleDependencySchema,
			Error:         failure,
		}, 2)
	case "trace":
		return writeTraceReport(out, cliTraceReport{
			SchemaVersion: "tei.cli.trace/v0",
			Error:         failure,
		}, 2)
	default:
		return 2, fmt.Errorf("unsupported JSON argument-error command %q", command)
	}
}

// refuseArgumentError answers an argument error the same way for every command
// (#8509): one INVALID_ARGUMENT answer that names the offending word, and exit
// 2. An envelope command writes that answer on standard output; a text command
// keeps standard output empty and writes the reason to standard error, which is
// the stream rule the CLI already follows. The C1 commands that predate the envelope
// keep their own report schema, so their contract does not change here.
func refuseArgumentError(command string, err error) {
	switch command {
	case "inspect", "inspect-rule-dependencies", "trace":
		code, writeErr := selectedReadOnlyFlagError(os.Stdout, command, err)
		if writeErr != nil {
			fmt.Fprintln(os.Stderr, writeErr)
		}
		os.Exit(code)
	}
	if isResultEnvelopeCommand(command) {
		code, writeErr := emitResult(os.Stdout, resultFailure(command, resultCodeInvalidArgument, err), 2)
		if writeErr != nil {
			fmt.Fprintln(os.Stderr, writeErr)
		}
		os.Exit(code)
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

// selectedReadOnlyFlagAllowlist lists, per command, every flag the command
// reads. commandCatalog advertises the same flags, and a table-driven test
// keeps the two in agreement. `model catalog` is not listed here because it
// parses its own arguments instead of the shared FlagSet.
var selectedReadOnlyFlagAllowlist = map[string][]string{
	"plugin-inventory":             {"workspace", "world", "environment", "plugin-lock", "plugin", "diagnose"},
	"plugin-plan":                  {"workspace", "world", "environment", "action", "plugin", "plugin-lock", "target-lock", "source-index"},
	"plugin-plan-recheck":          {"plan", "workspace", "world", "plugin-lock", "target-lock", "source-index"},
	"plugin-package-sign":          {"package", "publisher", "key", "out", "signed-at"},
	"plugin-trust-directory":       {"from", "entry", "out", "added-at"},
	"plugin-revocation-list":       {"from", "revoked-key", "out", "revoked-at"},
	"plugin-package-verify":        {"package", "expected-build-plan-fingerprint", "expected-definition-fingerprint", "expected-artifact-digest", "signature", "trusted-key", "trusted-keys", "revocations"},
	"plugin-package-adoption":      {"package", "workspace", "world", "environment", "expected-build-plan-fingerprint", "signature", "trusted-key", "trusted-keys", "revocations"},
	"plugin-package-switch":        {"current", "target", "workspace", "world", "environment", "signature", "trusted-key", "trusted-keys", "revocations"},
	"plugin-catalog-search":        {"workspace", "world", "plugin", "version", "capability-kind", "capability-id", "plugin-feature", "database-provider", "permission-kind", "runtime", "requires-plugin", "term", "catalog-limit"},
	"plugin-package-conformance":   {"package", "current", "workspace", "world", "environment", "signature", "trusted-key", "trusted-keys", "revocations"},
	"plugin-dependency-closure":    {"package", "workspace", "world"},
	"plugin-package-materialize":   {"build-intent", "build-catalog", "out", "write"},
	"plugin-version-compatibility": {"package"},
	"plugin-dependency-coupling":   {"package", "workspace", "world"},
	"plugin-candidate-set":         {"package", "workspace", "world", "capability-kind", "capability-id"},
	"external-candidates":          {"evidence-path", "tool-version", "observation-id", "relation-id", "expected-evidence-id", "expected-received-digest", "expected-source-revision"},
	"inspect":                      {"workspace", "subject-kind", "subject-id", "expected-fingerprint"},
	"inspect-rule-dependencies":    {"workspace", "subject-kind", "subject-id", "expected-fingerprint"},
	"view":                         {"workspace", "application", "pattern", "package", "format", "command", "input", "execute", "reference-store", "postgres-store", "period-state", "row-limit", "allow-capability", "operation-log", "lifecycle-state", "lifecycle-command", "lifecycle-owner", "lifecycle-generation", "lifecycle-takeover", "environment", "report-book", "report-font", "report-template-place", "report-issued-at", "report-inquiry", "report-delivery-id", "report-delivery-chain", "report-issuance-chain"},
	"trace": {
		"workspace", "scope", "subject-kind", "subject-id",
		"direction", "mode", "offset", "limit", "expected-fingerprint",
	},
	"workspace-files":   {"workspace"},
	"project-index":     {"workspace", "format", "json", "trace", "recorded"},
	"recipes":           {"workspace", "application"},
	"settings-sheets":   {"workspace"},
	"messages":          {"workspace"},
	"source-index":      {"workspace", "subject-kind", "subject-id"},
	"okf-bundle":        {"root", "concept", "workspace", "expected-bundle-revision", "max-file-bytes", "max-bundle-bytes", "max-concepts", "project"},
	"operations-manual": {"root", "workspace", "governance-workspace"},
	"knowledge-context": {
		"workspace", "subject-kind", "subject-id", "disclose",
		"expected-data-design-fingerprint", "expected-disclosure-fingerprint",
	},
	"knowledge-qualify": {"workspace", "subject-kind", "subject-id", "qualification-requirements"},
	"knowledge-review-plan": {"workspace", "subject-kind", "subject-id",
		"expected-review-plan-fingerprint"},
	"knowledge-review-handoff": {"workspace", "subject-kind", "subject-id",
		"qualification-requirements", "expected-review-handoff-fingerprint"},
	"knowledge-review-disclose": {"workspace", "subject-kind", "subject-id",
		"review-handoff", "expected-review-handoff-fingerprint", "expected-disclosure-fingerprint"},
	"knowledge-data-design-candidate-review": {"workspace", "subject-kind", "subject-id",
		"data-design-candidate-kind", "data-design-candidate-fingerprint",
		"expected-data-design-fingerprint",
		"expected-data-design-candidate-evidence-requirement-fingerprint",
		"expected-data-design-candidate-review-fingerprint"},
	"adoption-plan": {"workspace", "observed", "aspect", "previous", "candidate-set"},
	"graph":         {"workspace", "figure", "layout", "width", "height", "padding", "declarations", "graph-op", "to-subject-kind", "to-subject-id", "direction", "depth", "max-depth", "max-paths", "nodes", "subject-kind", "subject-id", "scope", "diagram", "edit", "placement", "layout-ops", "intent"},
	"version":       {"json"},
	"validate":      {"workspace", "world", "json"},
	"decide":        {"workspace", "operator", "values", "records", "format"},
	"decisions":     {"workspace", "operator", "format"},
	"world":         {"workspace", "world"},
	"requirements":  {"workspace", "world"},
	"run-plan": {
		"workspace", "run-plan", "input", "period-states", "period-state-file", "run-log",
		"business-date", "time-zone", "holidays", "output-dsn", "lifecycle", "execute", "application", "operation-input", "store-dsn", "store-confirm", "grant-env",
		"lookup-binding", "lookup-document", "lookup-operation", "lookup-key-template", "lookup-observed-means",
	},
	"plugin-lock":         {"workspace", "world", "environment", "out", "pin-generator"},
	"plugin-resolve":      {"workspace", "world", "environment", "plugin-lock", "diagnostic-candidates"},
	"plugin-runtime-plan": {"workspace", "world", "environment", "plugin-lock"},
	// `three-element` is deliberately absent. Its subcommands parse their own
	// FlagSets, and `runThreeElementCommand` returns from main() before the
	// shared FlagSet is built, so no shared allowlist governs its flags. An
	// entry here advertised a flag set that nothing enforced and that `tei
	// commands` did not list (#2332 checked the two tables against each other
	// and failed on exactly that).
	"rea-evidence": {
		"analysis-output", "view", "request", "provider-version",
		"expected-evidence-id", "expected-evidence-fingerprint", "expected-source-revision",
		"request-out", "tool-path",
	},
	// The commands below accepted flags before this table had a row for them:
	// the shared guard skipped commands it had no row for, so a recognized but
	// unrelated flag was dropped instead of refused (#8509). The rows are seeded
	// from sharedFlagNamesForDispatch (the flags the dispatch case names) plus the
	// two universal scoping flags -workspace and -world, which some dispatch rows
	// omit (12-16 note). They are a starting point, not a second source of truth:
	// #6961 C5 replaces this table with a set derived from the declarations, and
	// the handout of the dispatch list goes away with it.
	"application-api":                   {"application", "out", "workspace", "world"},
	"application-release-compatibility": {"application", "deployment", "state", "version", "workspace", "world"},
	"application-screen":                {"application", "command-base", "out", "workspace", "world"},
	"artifacts":                         {"application", "check", "out", "verification-output", "workspace", "world"},
	"change-classification":             {"actual", "desired", "observation", "workspace", "world"},
	"consumer-impact":                   {"database", "deployment", "version", "workspace", "world"},
	"data-linkage":                      {"application", "out", "workspace", "world"},
	"database-compatibility":            {"application", "deployment", "state", "workspace", "world"},
	"database-reconcile":                {"actual", "database", "history", "history-dsn", "observation", "provider", "workspace", "world"},
	"db-call":                           {"database", "input-json", "out", "provider", "query", "workspace", "world"},
	"db-callables":                      {"catalog-schema", "check-declarations", "out", "workspace", "world"},
	"db-measure":                        {"database", "dataset-digest", "expected-rows", "input-json", "out", "provider", "query", "records-dir", "samples", "workload-digest", "workspace", "world"},
	"db-realization-plan":               {"database", "measurement", "out", "provider", "query", "workspace", "world"},
	"dbcheck":                           {"dsn", "workspace", "world"},
	"deployment-abort":                  {"expected-revision", "plugin-lock", "reason", "run", "solution", "version", "workspace", "world"},
	"deployment-pause":                  {"expected-revision", "plugin-lock", "reason", "run", "solution", "version", "workspace", "world"},
	"deployment-provider-plan":          {"expected-revision", "plugin-lock", "run", "solution", "version", "workspace", "world"},
	"deployment-ready-commands":         {"expected-revision", "plugin-lock", "run", "solution", "version", "workspace", "world"},
	"deployment-reconcile":              {"deployment", "evidence", "expected-revision", "plugin-lock", "run", "solution", "version", "workspace", "world"},
	"deployment-record-attempt":         {"attempt", "expected-revision", "plugin-lock", "run", "solution", "version", "workspace", "world"},
	"deployment-recovery":               {"action", "expected-revision", "plugin-lock", "reason", "run", "solution", "strategy", "target-solution", "target-version", "version", "workspace", "world"},
	"deployment-resume":                 {"expected-revision", "plugin-lock", "run", "solution", "version", "workspace", "world"},
	"deployment-retry":                  {"action", "expected-revision", "plugin-lock", "reason", "run", "solution", "version", "workspace", "world"},
	"deployment-simulate":               {"deployment", "solution", "version", "workspace", "world"},
	"deployment-start":                  {"deployment", "plugin-lock", "run-id", "solution", "version", "workspace", "world"},
	"deployment-start-recovery":         {"expected-revision", "plugin-lock", "run", "run-id", "solution", "target-plugin-lock", "version", "workspace", "world"},
	"desired-schema":                    {"database", "format", "provider", "workspace", "world"},
	"event-envelope":                    {"application", "out", "workspace", "world"},
	"external-call":                     {"binding", "document", "dry-run", "idempotency-key", "input", "journal", "lookup", "operation", "out", "path-param", "query-param", "request", "rerun", "workspace", "world"},
	"external-contract":                 {"document", "out", "workspace", "world"},
	"external-utilization":              {"document", "out", "workspace", "world"},
	"grants":                            {"application", "grants-out", "workspace", "world"},
	"index":                             {"workspace", "world"},
	"init":                              {"workspace", "world"},
	"integration-surface":               {"application", "out", "workspace", "world"},
	"issue-grant":                       {"grant-access", "grant-capability", "grant-declaration", "grant-declared-scope", "grant-issuer", "grant-kind", "grant-out", "grant-reason", "grant-resolved-root", "grant-run-key", "grant-scope", "issue-log", "workspace", "world"},
	"migration-fingerprint":             {"database", "version", "workspace", "world"},
	"normalize-postgres-plan":           {"database", "explain", "query", "schema", "workspace", "world"},
	"observed-index":                    {"analysis", "plan", "schema", "workspace", "world"},
	"operation-api":                     {"application", "operation", "out", "workspace", "world"},
	"operation-contract":                {"application", "operation", "out", "workspace", "world"},
	"operation-dialogue":                {"application", "dialogue-channel", "dialogue-format", "operation", "out", "workspace", "world"},
	"operation-dialogue-index":          {"application", "dialogue-channel", "dialogue-format", "out", "workspace", "world"},
	"operation-dialogue-session":        {"application", "dialogue-answer", "dialogue-channel", "dialogue-format", "operation", "out", "workspace", "world"},
	"operation-form":                    {"application", "operation", "out", "workspace", "world"},
	"operations":                        {"application", "out", "workspace", "world"},
	"periods":                           {"advance", "application", "close-capability", "period-state-file", "period-states", "workspace", "world"},
	"plan-migration":                    {"actual", "database", "plan-out", "plan-source", "provider", "version", "workspace", "world", "write-version"},
	"provider-capabilities":             {"out", "workspace", "world"},
	"relation-query":                    {"workspace", "world"},
	"release-graph":                     {"application", "deployment", "state", "version", "workspace", "world"},
	"rename-plan":                       {"apply", "new-name", "subject-id", "subject-kind", "workspace", "world"},
	"rule-constraint-plan":              {"format", "out", "workspace", "world"},
	"schema-diff":                       {"actual", "desired", "workspace", "world"},
	"solution-release-graph":            {"deployment", "solution", "version", "workspace", "world"},
	"standard-bindings":                 {"application", "bindings", "components", "form", "pretty", "workspace", "world"},
	"test-cases":                        {"workspace", "world"},
	"workbench-model":                   {"analysis", "plan", "schema", "workspace", "world"},
}

// repeatableFlags lists the flags that collect several values by design. They
// are registered with flag.Var rather than flag.String/Int, so repeating them
// appends instead of overwriting. Every other advertised flag holds one value:
// a second occurrence would silently replace the first, so it is refused
// (#3675).
var repeatableFlags = map[string]map[string]bool{
	"view":                                   {"input": true, "allow-capability": true},
	"validate":                               {},
	"decide":                                 {},
	"decisions":                              {},
	"knowledge-context":                      {},
	"inspect":                                {},
	"inspect-rule-dependencies":              {},
	"trace":                                  {},
	"source-index":                           {},
	"okf-bundle":                             {},
	"operations-manual":                      {},
	"workspace-files":                        {},
	"recipes":                                {},
	"settings-sheets":                        {},
	"messages":                               {},
	"requirements":                           {},
	"plugin-lock":                            {},
	"plugin-resolve":                         {},
	"plugin-runtime-plan":                    {},
	"plugin-inventory":                       {},
	"plugin-plan":                            {},
	"plugin-package-verify":                  {"trusted-key": true},
	"plugin-package-adoption":                {},
	"plugin-package-switch":                  {},
	"plugin-catalog-search":                  {},
	"plugin-package-conformance":             {},
	"plugin-dependency-closure":              {},
	"plugin-package-materialize":             {},
	"plugin-version-compatibility":           {},
	"plugin-dependency-coupling":             {},
	"plugin-candidate-set":                   {},
	"knowledge-qualify":                      {},
	"knowledge-review-plan":                  {},
	"knowledge-review-handoff":               {},
	"knowledge-review-disclose":              {},
	"knowledge-data-design-candidate-review": {},
	"model catalog":                          {},
	"model locate":                           {},
	"model overview":                         {},
	"model search":                           {},
	"model document-draft":                   {"section": true},
	"business-procedure":                     {},
	"adoption-plan":                          {"observed": true},
	"graph":                                  {"nodes": true},
	"run-plan":                               {"input": true, "operation-input": true},
	"external-call":                          {"input": true, "path-param": true, "query-param": true},
}

// validateRepeatableArguments refuses a flag that was supplied more than once
// when the flag holds one value. Go's flag package keeps the last value and
// reports nothing, so a caller that concatenates arguments (an environment
// default plus an explicit override, for example) loses the earlier one without
// a trace. Repeats of a documented repeatable flag are fine.
func validateRepeatableArguments(command string, args []string) error {
	repeatable := repeatableFlags[command]
	seen := map[string]bool{}
	afterValue := false
	for _, arg := range args {
		if afterValue {
			// The previous argument was a flag that takes its value as the next
			// argument, so this one is that value, not a flag.
			afterValue = false
			continue
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" || arg == "--" {
			break // flag parsing stops at the first positional argument
		}
		name := strings.TrimPrefix(arg, "-")
		name = strings.TrimPrefix(name, "-")
		if index := strings.IndexByte(name, '='); index >= 0 {
			name = name[:index]
		} else {
			afterValue = true
		}
		if seen[name] && !repeatable[name] {
			return fmt.Errorf("%s: -%s was given more than once; it holds one value (omit the earlier one)", command, name)
		}
		seen[name] = true
	}
	return nil
}

// Each selected read-only CLI command owns its advertised flags, even though
// the older tei binary shares one FlagSet across many commands. Rejecting an
// unrelated *recognized* flag prevents silent loss of caller intent.
// rejectPositionalArguments turns an unexpected bare word into an argument
// error. Every command reads its inputs from flags, so a positional argument is
// a typo. `validate` and `world` used to ignore them and still report success,
// which makes a mistyped run look like a clean one (#4129).
func rejectPositionalArguments(fs *flag.FlagSet, command string) error {
	if fs.NArg() == 0 {
		return nil
	}
	return fmt.Errorf("%s does not take positional arguments: %s",
		command, strings.Join(fs.Args(), " "))
}

func validateSelectedReadOnlyFlags(fs *flag.FlagSet, command string) error {
	names, ok := selectedReadOnlyFlagAllowlist[command]
	if !ok {
		// #8509: a command the table does not describe accepts no flag. Before
		// this change a missing row meant "skip the check", so a command outside
		// the table silently dropped whatever flag the caller passed. The table
		// is the one source of which flags a command reads, so a missing row is
		// a missing entry, not permission. A flag the caller set is refused and
		// the refusal names it.
		var missingRowErr error
		fs.Visit(func(f *flag.Flag) {
			if missingRowErr == nil {
				missingRowErr = fmt.Errorf("%s does not accept -%s", command, f.Name)
			}
		})
		return missingRowErr
	}
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	var err error
	fs.Visit(func(f *flag.Flag) {
		if !allowed[f.Name] && err == nil {
			err = fmt.Errorf("%s does not accept -%s", command, f.Name)
		}
	})
	if err != nil {
		return err
	}
	// A string flag given as "" is not the same claim as an omitted flag (#3605).
	// The flag default is what an omitted flag means; an explicit empty string
	// used to fall through to a different value inside the operation (for
	// example trace -mode "" became "full" while the advertised default is
	// "summary"). Reject it here so the advertised default and the applied
	// value stay the same value.
	return validateNoEmptyStringArguments(fs, command)
}

// validateNoEmptyStringArguments rejects an explicitly supplied empty string for
// the read-only commands whose flags feed a closed vocabulary or a fingerprint.
// Only flags that were actually set are inspected, so omitting a flag keeps its
// advertised default.
func validateNoEmptyStringArguments(fs *flag.FlagSet, command string) error {
	guarded := emptyStringGuardedFlags[command]
	if len(guarded) == 0 {
		return nil
	}
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err != nil {
			return
		}
		if guarded[f.Name] && f.Value.String() == "" {
			err = fmt.Errorf("%s: -%s must not be an empty string; omit the flag to use its default", command, f.Name)
		}
	})
	return err
}

// emptyStringGuardedFlags lists, per command, the flags for which an explicit
// empty string is a different claim than an omitted flag: a closed value set
// (-mode, -direction, -format), an exact selector (-scope, -subject-kind,
// -subject-id, -namespace, -application), or a fingerprint that switches on a
// comparison (-expected-fingerprint and friends). A path or an output target
// stays out of this list, because "" there already means "not given" and the
// command reports its own required-argument error.
var emptyStringGuardedFlags = map[string]map[string]bool{
	"external-candidates": {
		"expected-evidence-id": true, "expected-received-digest": true, "expected-source-revision": true,
	},
	"inspect": {
		"subject-kind": true, "subject-id": true, "workspace": true,
		"expected-fingerprint": true,
	},
	"inspect-rule-dependencies": {
		"workspace": true, "subject-kind": true, "subject-id": true, "expected-fingerprint": true,
	},
	"trace": {
		"workspace": true, "scope": true, "subject-kind": true, "subject-id": true,
		"direction": true, "mode": true, "expected-fingerprint": true,
	},
	"okf-bundle": {
		"root": true, "concept": true, "workspace": true,
		"expected-bundle-revision": true,
	},
	"operations-manual": {
		"root": true, "workspace": true, "governance-workspace": true,
	},
	"source-index": {
		"workspace": true, "subject-kind": true, "subject-id": true,
	},
	"workspace-files": {"workspace": true},
	"project-index":   {"trace": true},
	"recipes":         {"workspace": true, "application": true},
	"settings-sheets": {"workspace": true},
	"messages":        {"workspace": true},
	"knowledge-context": {
		"workspace": true, "subject-kind": true, "subject-id": true,
		"disclose":                         true,
		"expected-data-design-fingerprint": true,
		"expected-disclosure-fingerprint":  true,
	},
	"knowledge-qualify": {
		"workspace": true, "subject-kind": true, "subject-id": true,
		"qualification-requirements": true,
	},
	"knowledge-review-plan": {
		"workspace": true, "subject-kind": true, "subject-id": true,
		"expected-review-plan-fingerprint": true,
	},
	"knowledge-review-handoff": {
		"workspace": true, "subject-kind": true, "subject-id": true,
		"qualification-requirements":          true,
		"expected-review-handoff-fingerprint": true,
	},
	"knowledge-review-disclose": {
		"workspace": true, "subject-kind": true, "subject-id": true,
		"review-handoff":                      true,
		"expected-review-handoff-fingerprint": true,
		"expected-disclosure-fingerprint":     true,
	},
	"knowledge-data-design-candidate-review": {
		"workspace": true, "subject-kind": true, "subject-id": true,
		"data-design-candidate-kind":                                      true,
		"data-design-candidate-fingerprint":                               true,
		"expected-data-design-fingerprint":                                true,
		"expected-data-design-candidate-evidence-requirement-fingerprint": true,
		"expected-data-design-candidate-review-fingerprint":               true,
	},
	"requirements": {"workspace": true},
	"adoption-plan": {
		"workspace": true, "observed": true, "aspect": true, "previous": true,
		"candidate-set": true,
	},
	"graph": {
		"workspace": true, "figure": true, "layout": true,
		"width": true, "height": true, "padding": true,
		"declarations": true,
		"graph-op":     true, "to-subject-kind": true, "to-subject-id": true, "direction": true,
		"depth": true, "max-depth": true, "max-paths": true, "nodes": true,
		"subject-kind": true, "subject-id": true, "scope": true, "diagram": true,
		"edit": true, "placement": true, "layout-ops": true, "intent": true,
	},
	"run-plan": {
		"workspace": true, "run-plan": true, "input": true,
		"period-states": true, "period-state-file": true, "run-log": true,
		"business-date": true, "time-zone": true, "holidays": true, "output-dsn": true, "lifecycle": true, "execute": true, "application": true, "operation-input": true, "store-dsn": true, "store-confirm": true, "grant-env": true,
		"lookup-binding": true, "lookup-document": true, "lookup-operation": true, "lookup-key-template": true, "lookup-observed-means": true,
	},
	"plugin-lock": {"workspace": true, "environment": true, "out": true, "pin-generator": true},
	"plugin-resolve": {
		"workspace": true, "environment": true, "plugin-lock": true,
	},
	"plugin-runtime-plan": {
		"workspace": true, "environment": true, "plugin-lock": true,
	},
}
