//go:build (tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only)

package main

import (
	"fmt"
	"os"

	"tei/internal/settingsenv"
	"tei/internal/workspace"
)

// startupSettings is the settings a generated application resolves before it
// starts serving.
//
// The design's settings sheets split three ways (see
// plan/design/SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md):
//
//   - design: the value travels with this binary and needs no read.
//   - operation: the value lives in the application's store and is read per
//     operation, so a missing one is not a startup failure.
//   - environment: the value belongs to the deployment and must be present
//     before the application can serve anything.
//
// This file performs only the last check. It does so *before* the server binds
// a port, because an application that starts listening and then discovers it
// cannot reach its database has told the caller it is healthy when it is not.
//
// What it deliberately does not do:
//
//   - It does not read an operation-owned value. Those are read per operation
//     through internal/settingsop, and their absence is reported when the
//     operation runs, not at startup.
//   - It does not pick a source for the environment values. The caller names
//     the source, so this function cannot silently invent a configuration.
//   - It does not verify a value's declared type. That belongs to the type
//     reader, and doing it twice would create a second type system.
type startupSettings struct {
	// Resolved is every environment-owned value this deployment supplied.
	Resolved settingsenv.Result
	// Declared is how many environment-owned sheets the Workspace declares.
	// Zero means this application has nothing the deployment must supply.
	Declared int
}

// resolveStartupSettings reads the deployment's environment-owned values and
// refuses to start when one is missing or is a secret collected through a
// channel the design forbids.
//
// source may be nil when the Workspace declares no environment-owned sheet: an
// application with nothing to read from the deployment should not be forced to
// build a source it will never consult.
func resolveStartupSettings(loaded workspace.Result, source settingsenv.Source, allowSecrets bool) (startupSettings, error) {
	sheets := loaded.EnvironmentSheets()
	settings := startupSettings{Declared: len(sheets)}
	if len(sheets) == 0 {
		// Nothing to resolve. A nil source is correct here; passing one would
		// imply the application has configuration it does not have.
		return settings, nil
	}
	if source == nil {
		return startupSettings{}, fmt.Errorf(
			"this application declares %d environment-owned settings sheet(s), but no deployment source was supplied",
			len(sheets))
	}
	resolved, err := settingsenv.Resolve(sheets, source, settingsenv.Options{
		AllowSecretValues: allowSecrets,
	})
	if err != nil {
		return startupSettings{}, err
	}
	settings.Resolved = resolved
	return settings, nil
}

// environmentSourceFromProcess reads the deployment's values from the process
// environment by setting name.
//
// It is the default source a generated application uses, and it is deliberately
// the *plain* one: AllowSecretValues must stay false when it is used, because a
// secret in a process environment is visible in a process listing. A deployment
// that needs to supply a secret uses a different source.
//
// The mapping is the setting name itself as the variable name, upper-cased and
// with dots turned into underscores, so `db.url` is `DB_URL`. That mapping is
// stated here rather than inferred at every call site.
func environmentSourceFromProcess(names []string) settingsenv.Source {
	wanted := make(map[string]string, len(names))
	for _, name := range names {
		wanted[envVariableFor(name)] = name
	}
	return settingsenv.SourceFunc(func(name string) (settingsenv.Value, bool) {
		text, ok := os.LookupEnv(envVariableFor(name))
		if !ok {
			return settingsenv.Value{}, false
		}
		return settingsenv.Value{Text: text, Stated: true}, true
	})
}

// envVariableFor maps a setting name to the process variable that carries it.
func envVariableFor(name string) string {
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		switch c := name[i]; {
		case c >= 'a' && c <= 'z':
			out = append(out, c-32)
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			out = append(out, c)
		default:
			// A dot, a dash and an underscore all map to one underscore, so
			// `db.url` and `db-url` reach the same variable. The design should
			// not declare both, and the duplicate check in the parser refuses
			// it if it does.
			out = append(out, '_')
		}
	}
	return string(out)
}

// environmentSettingNames collects the names a deployment must supply, so the
// startup source is asked only for values the application actually declares.
func environmentSettingNames(loaded workspace.Result) []string {
	var names []string
	for _, sheet := range loaded.EnvironmentSheets() {
		for _, setting := range sheet.Settings {
			names = append(names, setting.Name)
		}
	}
	return names
}

// startupEnvironmentSource builds the default deployment source for loaded.
// It returns nil when the Workspace declares no environment-owned setting, so
// the caller does not carry a source it never consults.
func startupEnvironmentSource(loaded workspace.Result) settingsenv.Source {
	names := environmentSettingNames(loaded)
	if len(names) == 0 {
		return nil
	}
	return environmentSourceFromProcess(names)
}
