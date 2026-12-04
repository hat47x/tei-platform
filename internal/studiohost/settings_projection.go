package studiohost

import (
	"tei/internal/core"
	"tei/internal/settingsenv"
	"tei/internal/workspace"
)

// This file projects the Workspace's settings sheets and message tables for
// Studio.
//
// Studio is a design surface. What it needs is the *declaration*: which values
// the design fixes, which ones an operator maintains, which ones a deployment
// supplies, and which language texts are delegated. It does not need the
// current operational value or the current deployment's configuration, and it
// must not receive them: Studio is not the deployment, and a value shown in a
// design tool would read as the design.
//
// The projection is therefore deliberately narrower than the CLI's: it returns
// the declared structure and the owner, with no value at all. A Studio that
// wants to compare a live value against the design has to say so as a separate
// read, against a deployment it was given, and that is a different request.

// SettingsSheetProjection is one settings sheet as Studio reads it.
type SettingsSheetProjection struct {
	Sheet core.CanonicalID `json:"sheet"`
	// Owner is design, operation or environment.
	Owner string `json:"owner"`
	// Refresh is the stated read time. It is empty for a design-owned sheet.
	Refresh string `json:"refresh,omitempty"`
	// Delegated is true when the values are not the design's to fix.
	Delegated bool `json:"delegated"`
	// File is the Workspace-relative path of the declaring document.
	File string `json:"file"`
	// Settings is the declared structure, in table order.
	Settings []SettingsRowProjection `json:"settings"`
}

// SettingsRowProjection is one declared setting. It carries no value: the
// initial value is design data the design Source already holds, and Studio
// reads the Source for it.
type SettingsRowProjection struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Secret   bool   `json:"secret,omitempty"`
	Note     string `json:"note,omitempty"`
}

// MessageTableProjection is one message table as Studio reads it.
type MessageTableProjection struct {
	Sheet     core.CanonicalID     `json:"sheet"`
	Delegated bool                 `json:"delegated"`
	Refresh   string               `json:"refresh,omitempty"`
	File      string               `json:"file"`
	Languages []LanguageProjection `json:"languages"`
	Messages  []MessageProjection  `json:"messages"`
}

// LanguageProjection is one language column.
type LanguageProjection struct {
	Tag      string `json:"tag"`
	Editable bool   `json:"editable"`
}

// MessageProjection is one declared message with its source texts. The source
// text is the design's, so Studio may show it; it is not a current translation.
type MessageProjection struct {
	ID    core.CanonicalID  `json:"id"`
	Kind  string            `json:"kind"`
	Texts map[string]string `json:"texts"`
}

// SettingsProjection is the settings-and-messages projection for one Workspace.
type SettingsProjection struct {
	Sheets []SettingsSheetProjection `json:"sheets"`
	// Messages are the message tables. They are reported here rather than in a
	// separate call because a Studio screen that shows one usually shows the
	// other: both answer "what can an operator change without a release".
	Messages []MessageTableProjection `json:"messages"`
	// EnvironmentSheets names the declared structure the deployment supplies.
	// It carries no value: Studio has no deployment to read.
	EnvironmentSheets []SettingsSheetProjection `json:"environmentSheets"`
	// AuthorityLimits states what this projection is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// settingsProjectionAuthorityLimits is the fixed list of what Studio's
// projection is not. It is the same list every call.
func settingsProjectionAuthorityLimits() []string {
	return []string{
		"declared structure only; no current operational value, deployment configuration, or secret is read",
		"read-only; this projection does not write a settings file, a message file, or a store",
		"a message text is a display resource, not a business rule, and not a current translation",
		"authoring candidate; the projection is not accepted meaning and carries no Owner acceptance",
	}
}

// ProjectSettings reads one loaded Workspace into the Studio projection. It
// performs no I/O of its own beyond what Load already did.
func ProjectSettings(loaded workspace.Result) SettingsProjection {
	projection := SettingsProjection{AuthorityLimits: settingsProjectionAuthorityLimits()}
	for _, sheet := range loaded.SettingsSheets {
		projected := settingsSheetProjection(sheet)
		projection.Sheets = append(projection.Sheets, projected)
		if string(sheet.Owner) == "environment" {
			projection.EnvironmentSheets = append(projection.EnvironmentSheets, projected)
		}
	}
	for _, table := range loaded.MessageTables {
		projected := MessageTableProjection{
			Sheet:     table.Sheet,
			Delegated: table.Delegated,
			Refresh:   string(table.Refresh),
			File:      table.File,
		}
		for _, language := range table.Languages {
			projected.Languages = append(projected.Languages, LanguageProjection{
				Tag: language.Tag, Editable: language.Editable,
			})
		}
		for _, message := range table.Messages {
			texts := make(map[string]string, len(message.Texts))
			for tag, text := range message.Texts {
				texts[tag] = text
			}
			projected.Messages = append(projected.Messages, MessageProjection{
				ID: message.ID, Kind: message.Kind, Texts: texts,
			})
		}
		projection.Messages = append(projection.Messages, projected)
	}
	return projection
}

// settingsSheetProjection converts one loaded sheet. It reads no value.
func settingsSheetProjection(sheet workspace.SettingsSheet) SettingsSheetProjection {
	projected := SettingsSheetProjection{
		Sheet:     sheet.Sheet,
		Owner:     string(sheet.Owner),
		Refresh:   string(sheet.Refresh),
		Delegated: string(sheet.Owner) != "design",
		File:      sheet.File,
	}
	for _, setting := range sheet.Settings {
		projected.Settings = append(projected.Settings, SettingsRowProjection{
			Name:     setting.Name,
			Type:     string(setting.TypeName),
			Required: setting.Required,
			Secret:   setting.Secret,
			Note:     setting.Note,
		})
	}
	return projected
}

// SettingsProjection is served to Studio as a ReadOnly method, so a Studio
// screen asks for it by workspace ID like every other read.
func (h *ReadOnly) SettingsProjection(id string) SettingsProjectionResponse {
	root, denied := h.workspace(id)
	if denied != nil {
		return SettingsProjectionResponse{Failure: denied}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return SettingsProjectionResponse{Failure: operationFailure(err)}
	}
	value := ProjectSettings(loaded)
	return SettingsProjectionResponse{OK: true, Value: &value}
}

// SettingsProjectionResponse is the envelope Studio's Bridge returns. It mirrors
// the shape of the other ReadOnly responses: a failure or a value, never both.
type SettingsProjectionResponse struct {
	OK      bool                `json:"ok"`
	Value   *SettingsProjection `json:"value,omitempty"`
	Failure *Failure            `json:"failure,omitempty"`
}

// environmentSettingNames is the declared structure a deployment must supply,
// for a Studio screen that wants to tell a designer which values are not theirs
// to fix. It is a name list and carries no value.
func environmentSettingNames(sheets []SettingsSheetProjection) []string {
	var names []string
	for _, sheet := range sheets {
		for _, setting := range sheet.Settings {
			names = append(names, setting.Name)
		}
	}
	return names
}

// settingsenvSheetsFor is the bridge from a loaded Workspace to the runtime
// resolver's input, kept here so Studio and a generated application agree on
// which sheets the deployment supplies. Studio itself does not resolve a value.
func settingsenvSheetsFor(loaded workspace.Result) []settingsenv.Sheet {
	return loaded.EnvironmentSheets()
}
