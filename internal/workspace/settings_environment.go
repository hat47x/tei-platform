package workspace

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/settingsenv"
	"tei/internal/syntax"
)

// EnvironmentSheets returns the Workspace's settings sheets whose values the
// deployment supplies, projected into the shape the runtime resolver reads.
//
// A sheet owned by the design or the operation is not returned: its values are
// not the deployment's to supply, and passing it here would let a deployment
// override a value the design deliberately fixed. A sheet owned by the
// environment is returned with its declaration, and the caller supplies the
// values.
//
// The projection carries no value. It is the design's structure, and the whole
// point of an environment-owned sheet is that the value is not in the design.
func (r Result) EnvironmentSheets() []settingsenv.Sheet {
	types := semantic.TypeIndex(r.World.Semantics)
	var sheets []settingsenv.Sheet
	for _, sheet := range r.SettingsSheets {
		if sheet.Owner != syntax.SettingOwnerEnvironment {
			continue
		}
		projected := settingsenv.Sheet{Sheet: sheet.Sheet}
		for _, setting := range sheet.Settings {
			values, _ := semantic.EffectiveTypeValues(types, setting.TypeName)
			projected.Settings = append(projected.Settings, settingsenv.Setting{
				Name:     setting.Name,
				Type:     rootType(types, setting.TypeName),
				Values:   values,
				Required: setting.Required,
				Secret:   setting.Secret,
			})
		}
		sheets = append(sheets, projected)
	}
	return sheets
}

// rootType follows an alias to the type it stands for. An unknown type, or a
// cycle of aliases, answers the last type reached.
func rootType(types map[core.CanonicalID]semantic.Type, id core.CanonicalID) core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	for !seen[id] {
		seen[id] = true
		typ, known := types[id]
		if !known || typ.Kind != semantic.TypeAlias || typ.Underlying == "" {
			break
		}
		id = typ.Underlying
	}
	return id
}

// DeclaredSettingNames returns every setting name any sheet declares, whatever
// its owner. A deployment that states a value for a name in this set is
// supplying a declared setting; a name outside it is undeclared.
func (r Result) DeclaredSettingNames() map[string]bool {
	names := map[string]bool{}
	for _, sheet := range r.SettingsSheets {
		for _, setting := range sheet.Settings {
			names[setting.Name] = true
		}
	}
	for _, table := range r.MessageTables {
		for _, message := range table.Messages {
			names[string(message.ID)] = true
		}
	}
	return names
}

// ResolveEnvironment reads the deployment's values for every environment-owned
// sheet and applies the design's required and secret rules.
//
// It is the one call a generated application makes at start-up. A refusal means
// the application must not start: a missing required value or a secret collected
// through a forbidden channel is a configuration the design does not permit.
func (r Result) ResolveEnvironment(source settingsenv.Source, options settingsenv.Options) (settingsenv.Result, error) {
	return settingsenv.Resolve(r.EnvironmentSheets(), source, options)
}

// environmentSettingsDeclared is a small consistency check used by tests and by
// a caller that wants to know whether this Workspace declares any
// environment-owned setting at all. A Workspace with none has nothing to
// resolve, which is different from a Workspace whose values all resolved.
func environmentSettingsDeclared(r Result) bool {
	for _, sheet := range r.SettingsSheets {
		if sheet.Owner == syntax.SettingOwnerEnvironment {
			return true
		}
	}
	return false
}

// settingLookupByName is a helper for a caller that has a settings sheet name
// and wants the declaration. It exists so the CLI's projection and the runtime
// resolver agree on what "the sheet with this name" means.
func settingSheetByName(r Result, name core.CanonicalID) (SettingsSheet, bool) {
	for _, sheet := range r.SettingsSheets {
		if sheet.Sheet == name {
			return sheet, true
		}
	}
	return SettingsSheet{}, false
}

// describeEnvironmentSheets renders a short count for a diagnostic. It does not
// include values.
func describeEnvironmentSheets(r Result) string {
	count := len(r.EnvironmentSheets())
	if count == 0 {
		return "no environment-owned settings sheet"
	}
	return fmt.Sprintf("%d environment-owned settings sheet(s)", count)
}
