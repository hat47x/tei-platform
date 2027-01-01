package main

import (
	"fmt"
	"os"
	"slices"

	"tei/internal/settingsenv"
	"tei/internal/settingstartup"
	"tei/internal/settingtype"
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

// resolveStartupSettings runs the generic check against the declarations of one loaded Workspace.
//
// A frozen-World build has no Workspace and passes a zero Input; the generic
// package reports that as un-checked rather than as a pass.
//
// delivery names the channel through which the source delivers secrets. The
// process-environment source this Target uses by default is plain, so its caller
// passes the empty value: a secret there is visible in a process listing.
func resolveStartupSettings(in settingstartup.Input, source settingsenv.Source, delivery settingsenv.SecretDelivery) (startupSettings, error) {
	result, err := settingstartup.Run(in, settingstartup.Options{
		Source:         source,
		SecretDelivery: delivery,
	})
	if err != nil {
		return startupSettings{}, err
	}
	// The type check is the caller's job, through the type reader. A value the
	// design's declared type cannot read is a startup refusal: an application
	// that starts with a value its own design cannot parse would fail later,
	// mid-operation, where the refusal reaches the caller of the operation
	// instead of the deployment.
	if refusal := checkEnvironmentTypes(result.Environment); refusal != nil {
		return startupSettings{}, refusal
	}
	return startupSettings{Startup: result}, nil
}

// resolveProcessSettings runs the check against this process's environment. It
// is what a Host calls before it binds. Two settings that share one variable
// are refused: the deployment could not give them different values.
func resolveProcessSettings(in settingstartup.Input) (startupSettings, error) {
	readers := map[string]string{}
	for _, sheet := range in.EnvironmentSheets {
		for _, setting := range sheet.Settings {
			variable, reader := envVariableFor(setting.Name), fmt.Sprintf("%s (sheet %s)", setting.Name, sheet.Sheet)
			if prior, taken := readers[variable]; taken {
				return startupSettings{}, fmt.Errorf("settings %s and %s are both read from the environment variable %s; rename one", prior, reader, variable)
			}
			readers[variable] = reader
		}
	}
	return resolveStartupSettings(in, startupEnvironmentSource(in), settingsenv.SecretDelivery(""))
}

// checkEnvironmentTypes reads every resolved environment value as its declared
// type. It returns the first refusal in declaration order; a refusal names the
// setting and the type and never quotes the value, so a secret's value cannot
// leak into the startup failure.
func checkEnvironmentTypes(resolved settingsenv.Result) error {
	for _, sheet := range resolved.Sheets {
		for _, setting := range sheet.Settings {
			if refusal := settingtype.Check(string(setting.Type), setting.Name, setting.Value); refusal != nil {
				return refusal
			}
			if len(setting.Values) > 0 && !slices.Contains(setting.Values, setting.Value) {
				return fmt.Errorf("setting %s states a value its declared type does not list", setting.Name)
			}
		}
	}
	return nil
}

// environmentSourceFromProcess reads the deployment's values from the process
// environment by setting name.
//
// It is the default source a generated application uses, and it is deliberately
// the *plain* one: the caller must not declare the process environment as a
// channel that may carry secrets, because a secret there is visible in a
// process listing. A deployment that needs to supply a secret uses a different
// source and names its channel.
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
			// `db.url` and `db-url` reach the same variable.
			// resolveProcessSettings refuses a design that declares both.
			out = append(out, '_')
		}
	}
	return string(out)
}

// environmentSettingNames collects the names a deployment must supply, so the
// startup source is asked only for values the application actually declares.
func environmentSettingNames(in settingstartup.Input) []string {
	var names []string
	for _, sheet := range in.EnvironmentSheets {
		for _, setting := range sheet.Settings {
			names = append(names, setting.Name)
		}
	}
	return names
}

// startupEnvironmentSource builds the default deployment source for in.
// It returns nil when the Workspace declares no environment-owned setting, so
// the caller does not carry a source it never consults.
func startupEnvironmentSource(in settingstartup.Input) settingsenv.Source {
	names := environmentSettingNames(in)
	if len(names) == 0 {
		return nil
	}
	return environmentSourceFromProcess(names)
}
