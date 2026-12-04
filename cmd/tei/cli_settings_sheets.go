package main

import (
	"io"

	"tei/internal/core"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// settings-sheets is a read-only projection of the Workspace's settings tables.
//
// It answers one question: which values does this Workspace declare, what type
// is each of them, and who holds their values. It does not read any current
// operational value, any deployment's configuration, or any secret. A sheet
// owned by the operation or the environment says where its values live; the
// values themselves are not in the Workspace, so a caller that asked this
// command for a value would be asking the wrong component.
//
// The projection is target-neutral. It does not run a generator, choose a
// store, or decide whether a Target can honour the declared refresh.

// settingsSheetsValue is the settings-sheets result.
type settingsSheetsValue struct {
	// Sheets is every settings table of the Workspace, in Source order.
	Sheets []settingsSheetProjection `json:"sheets"`
	// Workspace identifies which Workspace the sheets came from. The same sheet
	// name may exist in two Workspaces with different owners.
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
	// AuthorityLimits states what this projection is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// settingsSheetProjection is one sheet as this command reports it. It names the
// declared structure and the owner, not any current value.
type settingsSheetProjection struct {
	Sheet core.CanonicalID `json:"sheet"`
	Owner string           `json:"owner"`
	// Refresh is the stated read time of a delegated value. It is absent for a
	// design-owned sheet, whose values travel with the application.
	Refresh string `json:"refresh,omitempty"`
	// Delegated reports whether the values are outside the generated
	// application's code. It is derived from Owner so a caller that only needs
	// the yes/no does not have to know the owner vocabulary.
	Delegated bool `json:"delegated"`
	// File is the Workspace-relative path of the document that declares it.
	File    string                 `json:"file"`
	Setting []settingRowProjection `json:"settings"`
}

// settingRowProjection is one declared setting.
//
// The initial value is reported where the design states one. An absent initial
// value is a missing field, never an empty string: the two are different
// statements and a caller must be able to tell them apart. A secret's value is
// never reported, because a secret has no stated value by construction.
type settingRowProjection struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Secret   bool   `json:"secret,omitempty"`
	Initial  string `json:"initial,omitempty"`
	Note     string `json:"note,omitempty"`
}

// settingsAuthorityLimits is the fixed list of what this projection is not.
// It is the same list every call, so a caller cannot read a per-sheet absence
// as a per-sheet qualification.
func settingsAuthorityLimits() []string {
	return []string{
		"declared settings structure only; no current operational value, deployment configuration, or secret is read",
		"read-only; this command does not write a settings file, choose a store, or generate a migration",
		"authoring candidate; a sheet is not accepted meaning and carries no Owner acceptance",
		"refresh is a declared read time, not an observation of when the application actually read a value",
	}
}

// settingsSheetsJSON serves `tei settings-sheets -workspace <dir>`.
func settingsSheetsJSON(out io.Writer, workspacePath, worldPath string, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "settings-sheets", "settings-sheets requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "settings-sheets", "settings-sheets does not accept positional arguments")
	}
	r, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "settings-sheets", err)
	}
	sheets := make([]settingsSheetProjection, 0, len(r.SettingsSheets))
	for _, sheet := range r.SettingsSheets {
		projected := settingsSheetProjection{
			Sheet:     sheet.Sheet,
			Owner:     string(sheet.Owner),
			Refresh:   string(sheet.Refresh),
			Delegated: sheet.Owner != syntax.SettingOwnerDesign,
			File:      sheet.File,
		}
		for _, setting := range sheet.Settings {
			row := settingRowProjection{
				Name:     setting.Name,
				Type:     string(setting.TypeName),
				Required: setting.Required,
				Secret:   setting.Secret,
				Note:     setting.Note,
			}
			if setting.HasInitial {
				row.Initial = setting.Initial
			}
			projected.Setting = append(projected.Setting, row)
		}
		sheets = append(sheets, projected)
	}
	return emitResult(out, resultEnvelope("settings-sheets", "", settingsSheetsValue{
		Sheets:          sheets,
		Workspace:       workspaceIdentityPointer(r),
		AuthorityLimits: settingsAuthorityLimits(),
	}), 0)
}
