package main

import (
	"errors"
	"io"
	"strings"
)

// The responses of `decide` and `decisions` moved into the result envelope at
// v1 (order 6 of #6961). A failure has two shapes: when the invocation asked
// for JSON with -format json, the command writes one failure envelope on
// standard output and returns no error, so main does not add a second stderr
// message; otherwise it returns the error and main writes it as free text, as
// before.
//
// Failures are stamped where they originate, because only the origin knows
// whether the caller passed a wrong argument, named a decision the Workspace
// does not state, or asked a question the evaluation could not answer. The
// pre-envelope exit code is kept by the wrapper's text path; the typed exit is
// the one the JSON contract documents.

// cliDecideFailure is a failure with the envelope code and exit status the
// command reports when the caller asked for JSON. Its message, and the error it
// unwraps to, is the cause's own message, so the text form reads as it did.
type cliDecideFailure struct {
	Code  string
	Exit  int
	Cause error
}

func (f *cliDecideFailure) Error() string { return f.Cause.Error() }
func (f *cliDecideFailure) Unwrap() error { return f.Cause }

// decideFailure stamps an envelope code and exit status on a failure.
func decideFailure(code string, exit int, cause error) error {
	return &cliDecideFailure{Code: code, Exit: exit, Cause: cause}
}

// argvRequestsDecideJSON reports whether the invocation asked for JSON output.
// The wrapper has to know before it parses, because an argument failure still
// owes the caller the form it asked for. Both `-format json` and
// `-format=json` count, in any position. A later -format replaces an earlier
// one, the way the FlagSet's own last-wins parsing does, so `-format json
// -format text` is a text invocation. The `--format` spelling is accepted
// because the flag package accepts it.
func argvRequestsDecideJSON(args []string) bool {
	format := ""
	for i := 0; i < len(args); i++ {
		argument := args[i]
		switch {
		case argument == "-format" || argument == "--format":
			if i+1 < len(args) {
				format = args[i+1]
				i++
			} else {
				format = ""
			}
		case strings.HasPrefix(argument, "-format="):
			format = strings.TrimPrefix(argument, "-format=")
		case strings.HasPrefix(argument, "--format="):
			format = strings.TrimPrefix(argument, "--format=")
		}
	}
	return format == "json"
}

// finishDecideCommandLine answers one wrapper's failure in the form the caller
// asked for. textExit is the exit code the command returned before the envelope
// was added (2 for an argument failure, 1 for a failure of the read itself),
// so a text invocation keeps its old exit code and its stderr message. With
// JSON requested the typed failure's own code and exit are used, and the
// returned error is nil so main leaves standard error empty.
func finishDecideCommandLine(command string, jsonRequested bool, out io.Writer, textExit int, cause error) (int, error) {
	if !jsonRequested {
		return textExit, cause
	}
	var failure *cliDecideFailure
	if !errors.As(cause, &failure) {
		// Every origin is supposed to stamp its failure. If one did not, the
		// command's own failure code keeps the response machine-readable instead
		// of letting a bare cause escape the envelope, and the argument exit
		// says nothing was run.
		failure = &cliDecideFailure{Code: defaultDecideFailureCode(command), Exit: 2, Cause: cause}
	}
	if _, err := emitResult(out, resultFailure(command, failure.Code, failure.Cause), failure.Exit); err != nil {
		// The failure envelope itself could not be written. Main may still
		// report this error on standard error; there is no second channel to
		// report the failure of the failure path.
		return 2, err
	}
	return failure.Exit, nil
}

// defaultDecideFailureCode names the code a command uses when a failure
// reaches the wrapper without a classification.
func defaultDecideFailureCode(command string) string {
	if command == "decisions" {
		return resultCodeDecisionsFailed
	}
	return resultCodeDecideFailed
}
