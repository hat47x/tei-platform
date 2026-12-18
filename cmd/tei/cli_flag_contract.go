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

// selectedReadOnlyFlagAllowlist is derived from the single command declarations
// (C5): AcceptedFlags is the whole accepted flag set, written once per command.
// Commands that parse their own FlagSet have no entry; their grammar is named
// by selfParsedFlagNames. `model catalog` is not listed here because it parses
// its own arguments instead of the shared FlagSet.
var selectedReadOnlyFlagAllowlist = declaredAcceptedFlags()

func declaredAcceptedFlags() map[string][]string {
	out := map[string][]string{}
	for _, declaration := range declaredCommandDecls() {
		if len(declaration.AcceptedFlags) == 0 {
			continue
		}
		out[declaration.Name] = append([]string(nil), declaration.AcceptedFlags...)
	}
	return out
}

// repeatableFlags is derived from the single command declarations (C5): a
// declaration's RepeatableFlags is the only list of flags that collect several
// values by design. They are registered with flag.Var rather than
// flag.String/Int, so repeating them appends instead of overwriting. Every
// other advertised flag holds one value: a second occurrence would silently
// replace the first, so it is refused (#3675). A command with no repeatable
// flag gets an empty set, which `validateRepeatableArguments` reads the same as
// "holds one value".
var repeatableFlags = declaredRepeatableFlags()

func declaredRepeatableFlags() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, declaration := range declaredCommandDecls() {
		set := map[string]bool{}
		for _, flag := range declaration.RepeatableFlags {
			set[strings.TrimPrefix(flag, "-")] = true
		}
		out[declaration.Name] = set
	}
	return out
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
// emptyStringGuardedFlags is derived from the single command declarations
// (C5): EmptyStringGuards names the flags for which an explicit empty string is
// a different claim than an omitted flag. A command with no entry accepts "" as
// "not given" and reports its own required-argument error.
var emptyStringGuardedFlags = declaredEmptyStringGuardedFlags()

func declaredEmptyStringGuardedFlags() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, declaration := range declaredCommandDecls() {
		if len(declaration.EmptyStringGuards) == 0 {
			continue
		}
		set := map[string]bool{}
		for _, flag := range declaration.EmptyStringGuards {
			set[strings.TrimPrefix(flag, "-")] = true
		}
		out[declaration.Name] = set
	}
	return out
}
