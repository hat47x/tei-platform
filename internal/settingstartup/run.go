// Package settingstartup performs the settings check a generated application
// must pass before it starts serving.
//
// A Workspace declares its settings sheets three ways (see
// plan/design/SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md):
//
//   - owner=design: the value travels with the generated code and needs no read.
//   - owner=operation: the value lives in the application's store and is read
//     per operation, so a missing one is not a startup failure.
//   - owner=environment: the value belongs to the deployment and must be present
//     before the application can serve anything.
//
// This package performs the last check and reports the middle one. It exists so
// that every generator, not just one reference Target, starts with the same
// answer to the same question.
//
// The rule it enforces is one sentence: an application that cannot configure
// itself must not tell its caller it is healthy. Starting a listener and then
// discovering the database URL is absent is worse than refusing to start,
// because the caller has already been told the port answers.
//
// What this package is not:
//
//   - It is not a configuration parser. The caller supplies the Source.
//   - It is not a type checker. A value's declared type is checked by the type
//     reader; this package checks presence and whether a secret may be
//     collected through the caller's channel.
//   - It is not a Host. It reads nothing on its own and runs nothing. A caller
//     that wants a process-environment source builds one.
package settingstartup

import (
	"fmt"

	"tei/internal/messagedecl"
	"tei/internal/settingsenv"
	"tei/internal/settingsop"
)

// Result is what a generated application learned about its settings before it
// started.
type Result struct {
	// Environment is every environment-owned value the deployment supplied. It
	// is empty when the Workspace declares none.
	Environment settingsenv.Result
	// EnvironmentSheets is how many environment-owned sheets the design
	// declares. Zero means this application has nothing the deployment must
	// supply, which is different from "the check was skipped".
	EnvironmentSheets int
	// OperationSheets is how many operation-owned sheets the design declares.
	// The values are not read here: they are read per operation, and a missing
	// one is reported when the operation runs.
	OperationSheets int
	// DesignSheets is how many design-owned sheets the design declares. Their
	// values are compiled in and were already checked when the application was
	// built.
	DesignSheets int
	// FrozenWorld reports whether the caller had no Workspace to inspect. A
	// frozen-World build cannot check deployment settings, and the caller must
	// not read "no error" as "the check passed".
	FrozenWorld bool
}

// Checked reports whether the deployment check actually ran against a
// Workspace. A caller that logs this can tell "nothing to supply" from "never
// looked".
func (r Result) Checked() bool { return !r.FrozenWorld }

// Options control one check.
type Options struct {
	// Source supplies the deployment's values. It may be nil only when the
	// Workspace declares no environment-owned sheet: an application with
	// nothing to read should not be forced to build a source.
	Source settingsenv.Source
	// SecretDelivery names the channel through which Source delivers secrets.
	// It is the vocabulary the environment's resource bindings already use, so a
	// deployment states the channel once. The empty value means no secret may
	// be collected; a Source built from a plain environment variable map must
	// leave it empty, because a secret there is visible in a process listing.
	SecretDelivery settingsenv.SecretDelivery
}

// Input is the copy of the declarations that Run reads. It does not depend on
// the Workspace type. The zero value means there is no Workspace (a frozen
// World).
type Input struct {
	Loaded            bool
	DesignSheets      int
	OperationSheets   int
	OperationError    error // set when an operation sheet's refresh could not be read
	EnvironmentSheets []settingsenv.Sheet
	// OperationDeclarations carries the operation-owned sheets themselves, so a
	// caller that reads an operator's value later does not need the Workspace
	// loader. The count above is what the startup check reports; this list is
	// what the runtime reader needs.
	//
	// It is the leaf type internal/settingsop declares, not the Workspace's own
	// sheet, so a frozen-World build that excludes the loader can still carry
	// the reader (#6871).
	OperationDeclarations []settingsop.Sheet
	// MessageDeclarations carries every message table's leaf shape, so a caller
	// that resolves a display text later does not need the Workspace loader.
	// The shape is internal/messagedecl's, which the loader projects into
	// (workspace.Result.ProjectMessageTables) and the resolver reads
	// (messageresolve.ResolveForLanguage / DisplayText). Neither side imports
	// the other, so the resolver's dependencies stay out of the transport-
	// neutral Operation boundary.
	MessageDeclarations []messagedecl.Table
}

// Run performs the settings check for one loaded Workspace's declarations.
//
// A frozen-World caller passes a zero Input and sets Options.Source to nil;
// the result reports FrozenWorld so the caller can say the check did not run
// rather than that it passed.
func Run(in Input, options Options) (Result, error) {
	if !in.Loaded {
		return Result{FrozenWorld: true}, nil
	}
	if in.OperationError != nil {
		// The declaration's refresh word could not be read. That is a design
		// error the application must not start with: it would have no cadence
		// for a value an operator can change.
		return Result{}, fmt.Errorf("operation-owned settings cannot be read: %w", in.OperationError)
	}
	result := Result{
		DesignSheets:      in.DesignSheets,
		OperationSheets:   in.OperationSheets,
		EnvironmentSheets: len(in.EnvironmentSheets),
	}
	sheets := in.EnvironmentSheets
	if len(sheets) == 0 {
		return result, nil
	}
	if options.Source == nil {
		return Result{}, fmt.Errorf(
			"this application declares %d environment-owned settings sheet(s), but no deployment source was supplied",
			len(sheets))
	}
	resolved, err := settingsenv.Resolve(sheets, options.Source, settingsenv.Options{
		SecretDelivery: options.SecretDelivery,
	})
	if err != nil {
		return Result{}, err
	}
	result.Environment = resolved
	return result, nil
}

// Summary renders one sentence a startup log can carry. It names counts, never
// a value, so a startup log does not become a configuration dump.
func (r Result) Summary() string {
	if r.FrozenWorld {
		return "frozen-World build has no Workspace, so no deployment settings were resolved"
	}
	if r.EnvironmentSheets == 0 {
		return "no environment-owned settings; nothing for the deployment to supply"
	}
	return fmt.Sprintf("%d environment-owned settings sheet(s) resolved from the deployment",
		r.EnvironmentSheets)
}
