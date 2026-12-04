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

	"tei/internal/settingsenv"
	"tei/internal/workspace"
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
	// AllowSecretValues must stay false when Source reads a plain channel such
	// as a process environment map or an unsealed file. A secret there is
	// visible to anything that can list processes or read the file.
	AllowSecretValues bool
}

// Run performs the settings check for one loaded Workspace.
//
// A frozen-World caller passes a zero workspace.Result and sets
// Options.Source to nil; the result reports FrozenWorld so the caller can say
// the check did not run rather than that it passed.
func Run(loaded workspace.Result, options Options) (Result, error) {
	result := countOwners(loaded)
	if len(loaded.ManagedFiles) == 0 && loaded.Identity().Name == "" {
		// The loader returned an empty Result. A frozen-World build uses that
		// to say "there is no Workspace here"; an empty Workspace that a
		// builder failed to load is indistinguishable at this layer, so both
		// are reported as un-checked rather than as a pass.
		result.FrozenWorld = true
		return result, nil
	}
	sheetProjection, err := loaded.OperationSheets()
	if err != nil {
		// The declaration's refresh word could not be read. That is a design
		// error the application must not start with: it would have no cadence
		// for a value an operator can change.
		return Result{}, fmt.Errorf("operation-owned settings cannot be read: %w", err)
	}
	result.OperationSheets = len(sheetProjection)

	sheets := loaded.EnvironmentSheets()
	result.EnvironmentSheets = len(sheets)
	if len(sheets) == 0 {
		return result, nil
	}
	if options.Source == nil {
		return Result{}, fmt.Errorf(
			"this application declares %d environment-owned settings sheet(s), but no deployment source was supplied",
			len(sheets))
	}
	resolved, err := settingsenv.Resolve(sheets, options.Source, settingsenv.Options{
		AllowSecretValues: options.AllowSecretValues,
	})
	if err != nil {
		return Result{}, err
	}
	result.Environment = resolved
	return result, nil
}

// countOwners counts the sheets of each owner without reading any value.
func countOwners(loaded workspace.Result) Result {
	var result Result
	for _, sheet := range loaded.SettingsSheets {
		switch string(sheet.Owner) {
		case "design":
			result.DesignSheets++
		case "operation":
			result.OperationSheets++
		case "environment":
			result.EnvironmentSheets++
		}
	}
	return result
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
