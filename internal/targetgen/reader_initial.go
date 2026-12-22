package targetgen

import (
	"fmt"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// bindReaderInputInitials connects one browse Application Pattern's Filter
// initial values to the generated screen's reader inputs. The binding is
// explicit and screen-level: only Filter.Parameter matching ReaderInput.Input
// is used. The Query SQL realization and other consumers of the Query carry no
// initial value and are not changed by this option.
//
// rootType follows a type alias to the type it stands for, so an alias of
// std.date is a date here as it is everywhere else in the generation.
func bindReaderInputInitials(loaded workspace.Result, rootType func(core.CanonicalID) core.CanonicalID, reader *Reader, patternID string) error {
	patternID = strings.TrimSpace(patternID)
	if patternID == "" {
		return nil
	}
	if reader == nil {
		return fmt.Errorf("initial filter pattern %s needs a primary reader", patternID)
	}
	var pattern *application.Pattern
	for _, app := range loaded.World.Applications {
		for i := range app.Patterns {
			if string(app.Patterns[i].ID) != patternID {
				continue
			}
			if pattern != nil {
				return fmt.Errorf("initial filter pattern %s is declared more than once", patternID)
			}
			pattern = &app.Patterns[i]
		}
	}
	if pattern == nil {
		return fmt.Errorf("initial filter pattern %s is not a declared application pattern", patternID)
	}
	if pattern.Kind != application.PatternBrowse {
		return fmt.Errorf("initial filter pattern %s is %s, not browse", patternID, pattern.Kind)
	}
	bound := 0
	for _, filter := range pattern.Filters {
		if filter.Initial == nil {
			continue
		}
		if filter.Parameter == "" {
			return fmt.Errorf("initial filter pattern %s filter %s has no parameter to bind", patternID, filter.Attribute)
		}
		var matches []int
		for i, input := range reader.Inputs {
			if input.Input == filter.Parameter {
				matches = append(matches, i)
			}
		}
		if len(matches) == 0 {
			return fmt.Errorf("initial filter pattern %s filter %s names parameter %q, which reader %s does not take as an input", patternID, filter.Attribute, filter.Parameter, reader.ID)
		}
		if len(matches) != 1 {
			return fmt.Errorf("initial filter pattern %s filter %s names parameter %q %d times in reader %s; the screen binding needs one input", patternID, filter.Attribute, filter.Parameter, len(matches), reader.ID)
		}
		index := matches[0]
		if reader.Inputs[index].Initial != nil {
			return fmt.Errorf("initial filter pattern %s binds reader %s input %s more than once", patternID, reader.ID, filter.Parameter)
		}
		// The initial value is a date, so the input it seeds has to be declared
		// std.date, or an alias of it, by the Contract Query this reader realizes.
		declared, ok := contractQueryInputType(loaded, reader, filter.Parameter)
		if !ok {
			return fmt.Errorf("initial filter pattern %s filter %s names reader %s input %s, whose declared type the workspace does not resolve", patternID, filter.Attribute, reader.ID, filter.Parameter)
		}
		if rootType(declared) != "std.date" {
			return fmt.Errorf("initial filter pattern %s filter %s names reader %s input %s, declared %s; an initial date needs a std.date input", patternID, filter.Attribute, reader.ID, filter.Parameter, declared)
		}
		// The Filter owns the initial value; the generated reader only takes a
		// copy for the screen's display. The Query mapping is not changed.
		reader.Inputs[index].Initial = filter.Initial
		bound++
	}
	if bound == 0 {
		return fmt.Errorf("initial filter pattern %s declares no Filter initial values", patternID)
	}
	return nil
}

// contractQueryInputType returns the type the reader's Contract Query declares
// for the named input. It reports false when the workspace declares no such
// input or declares no type for it.
func contractQueryInputType(loaded workspace.Result, reader *Reader, name string) (core.CanonicalID, bool) {
	for _, database := range loaded.World.Databases {
		if database.ID != reader.Database {
			continue
		}
		for _, contract := range database.Contracts {
			if contract.ID != reader.Contract {
				continue
			}
			for _, query := range contract.Queries {
				if query.Name != reader.Query {
					continue
				}
				for _, input := range query.Inputs {
					if string(input.Name) == name {
						return input.Type, input.Type != ""
					}
				}
			}
		}
	}
	return "", false
}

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
