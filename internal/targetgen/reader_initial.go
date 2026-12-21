package targetgen

import (
	"fmt"
	"strings"

	"tei/internal/syntax"
	"tei/internal/workspace"
)

// validateReaderInputInitials checks the two Settings an input's Draft initial
// declaration names. The generator resolves the declaration only; the generated
// server reads the deployment's values when it starts.
//
// The declaration is intentionally narrow: both settings are required,
// non-secret, environment-owned, restart-read std.date and std.integer values.
// Anything else would make the screen show a value the deployment did not give
// it, or a value whose change cadence the generated server cannot honour.
func validateReaderInputInitials(loaded workspace.Result, reader *Reader) error {
	if reader == nil {
		return nil
	}
	for _, input := range reader.Inputs {
		if input.Initial == nil {
			continue
		}
		dateName := strings.TrimSpace(input.Initial.DateSetting)
		daysName := strings.TrimSpace(input.Initial.SubtractDaysSetting)
		if dateName == "" || daysName == "" {
			return fmt.Errorf("reader %s input %s declares an initial date without both setting names", reader.ID, input.Parameter)
		}
		if _, err := readerInitialSetting(loaded, dateName, "std.date"); err != nil {
			return fmt.Errorf("reader %s input %s initial date: %w", reader.ID, input.Parameter, err)
		}
		if _, err := readerInitialSetting(loaded, daysName, "std.integer"); err != nil {
			return fmt.Errorf("reader %s input %s initial offset: %w", reader.ID, input.Parameter, err)
		}
	}
	return nil
}

// readerHasInputInitials reports whether the primary screen has a generated
// settings-derived initial value to read at startup.
func readerHasInputInitials(reader *Reader) bool {
	if reader == nil {
		return false
	}
	for _, input := range reader.Inputs {
		if input.Initial != nil {
			return true
		}
	}
	return false
}

// readerInitialSetting returns the one environment-owned restart setting with
// this name, after checking that its declaration can safely supply an initial
// screen value of the expected type.
func readerInitialSetting(loaded workspace.Result, name, wantType string) (workspace.SettingDefinition, error) {
	var found []workspace.SettingDefinition
	for _, sheet := range loaded.SettingsSheets {
		for _, setting := range sheet.Settings {
			if setting.Name == name {
				found = append(found, setting)
			}
		}
	}
	if len(found) == 0 {
		return workspace.SettingDefinition{}, fmt.Errorf("setting %q is not declared", name)
	}
	if len(found) != 1 {
		return workspace.SettingDefinition{}, fmt.Errorf("setting %q is declared %d times; an initial value needs one declaration", name, len(found))
	}
	setting := found[0]
	var owner syntax.SettingOwner
	var refresh syntax.SettingRefresh
	for _, sheet := range loaded.SettingsSheets {
		matches := 0
		for _, candidate := range sheet.Settings {
			if candidate.Name == name {
				matches++
			}
		}
		if matches != 0 {
			owner, refresh = sheet.Owner, sheet.Refresh
		}
	}
	if owner != syntax.SettingOwnerEnvironment || refresh != syntax.SettingRefreshRestart {
		return workspace.SettingDefinition{}, fmt.Errorf("setting %q must be owner=environment refresh=restart", name)
	}
	if !setting.Required {
		return workspace.SettingDefinition{}, fmt.Errorf("setting %q must be required for an initial screen value", name)
	}
	if setting.Secret {
		return workspace.SettingDefinition{}, fmt.Errorf("setting %q is secret and cannot be shown as a screen initial value", name)
	}
	if string(setting.TypeName) != wantType {
		return workspace.SettingDefinition{}, fmt.Errorf("setting %q has type %s, want %s", name, setting.TypeName, wantType)
	}
	return setting, nil
}

// settingEnvironmentVariable is the process-environment spelling used by the
// existing deployment source: letters upper-cased, everything else one
// underscore. The generated server reads the same spelling for the two settings
// that seed a screen.
func settingEnvironmentVariable(name string) string {
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z':
			out = append(out, c-32)
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			out = append(out, c)
		default:
			out = append(out, '_')
		}
	}
	return string(out)
}
