//go:build (tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only)

package main

import (
	"os"

	"tei/internal/settingsenv"
	"tei/internal/settingstartup"
	"tei/internal/workspace"
)

// This file adapts the reference Web Target to the generic settings startup
// check in internal/settingstartup. The check itself lives in that package so
// every generator answers the same question the same way; this file supplies
// only what is Target-specific: the deployment source and the Workspace
// observation.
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
// Only the last is a startup condition, and that is what settingstartup checks.

// startupSettings is the reference Target's view of the generic result. It
// exists so the startup function keeps a named type rather than threading the
// generic one through its signature.
type startupSettings struct {
	Startup settingstartup.Result
}

// resolveStartupSettings runs the generic check against one loaded Workspace.
//
// A frozen-World build has no Workspace and passes an empty Result; the generic
// package reports that as un-checked rather than as a pass.
func resolveStartupSettings(loaded workspace.Result, source settingsenv.Source, allowSecrets bool) (startupSettings, error) {
	result, err := settingstartup.Run(loaded, settingstartup.Options{
		Source:            source,
		AllowSecretValues: allowSecrets,
	})
	if err != nil {
		return startupSettings{}, err
	}
	return startupSettings{Startup: result}, nil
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
