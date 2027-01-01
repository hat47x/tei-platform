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
	"adoption-plan": {"workspace", "observed", "aspect", "previous", "candidate-set", "format"},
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
}

// repeatableFlags lists the flags that collect several values by design. They
// are registered with flag.Var rather than flag.String/Int, so repeating them
// appends instead of overwriting. Every other advertised flag holds one value:
// a second occurrence would silently replace the first, so it is refused
// (#3675).
var repeatableFlags = map[string]map[string]bool{
	"view":                                   {"input": true, "allow-capability": true},
	"operation-dialogue-session":             {"dialogue-answer": true},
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
	"plugin-package-sign":                    {},
	"plugin-package-verify":                  {"trusted-key": true},
	"plugin-package-adoption":                {"trusted-key": true},
	"plugin-package-switch":                  {"trusted-key": true},
	"plugin-catalog-search":                  {},
	"plugin-package-conformance":             {"trusted-key": true},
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
	"adoption-plan":                          {"observed": true, "format": true},
	"graph":                                  {"nodes": true},
	"run-plan":                               {"input": true, "operation-input": true, "breakpoint": true},
	"external-call":                          {"input": true, "path-param": true, "query-param": true},
	"application-release-compatibility":      {"state": true},
	"database-compatibility":                 {"state": true},
	"db-realization-plan":                    {"measurement": true},
	"deployment-reconcile":                   {"evidence": true},
	"observed-index":                         {"analysis": true, "plan": true, "schema": true},
	"plugin-revocation-list":                 {"revoked-key": true},
	"plugin-trust-directory":                 {"entry": true},
	"release-graph":                          {"state": true},
	"workbench-model":                        {"analysis": true, "plan": true, "schema": true},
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
		return nil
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
	"plugin-package-sign": {"signed-at": true},
	// An empty -from would drop the existing list from the new document (#7155).
	"plugin-trust-directory": {"from": true},
	"plugin-revocation-list": {"from": true},
	// Trust material given as "" would be dropped, and the check it asks for
	// silently not made (#7155).
	"plugin-package-verify":      {"signature": true, "trusted-keys": true, "revocations": true},
	"plugin-package-adoption":    {"signature": true, "trusted-keys": true, "revocations": true},
	"plugin-package-switch":      {"signature": true, "trusted-keys": true, "revocations": true},
	"plugin-package-conformance": {"signature": true, "trusted-keys": true, "revocations": true},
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
		"candidate-set": true, "format": true,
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
