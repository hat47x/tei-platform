package studiohost

import (
	"tei/internal/core"
	"tei/internal/workspace"
)

// This file adds the settings table's design view: the owner marks and the
// initial values, as one screen reads them.
//
// The design's settings split three ways: design fixes, operation maintains,
// environment supplies. A Studio screen that shows the table has to state
// which is which, because the owner is the screen's whole point — a designer
// reading "sales.tax_rate" without a mark cannot tell "this is a constant" from
// "this is an operator's value I am looking at".
//
// It also carries the design's initial values. The first projection stopped at
// the structure because the initial value is design data the design Source
// already holds; but a table that reads "structure only" cannot show the
// designer what the application starts with, and "what it starts with" is the
// other half of the screen's question. The initial value is still the design's
// own data — nothing operational is read — so carrying it keeps the projection
// inside the same authority limits.
//
// What this view does not do:
//
//   - It does not read a current operational value or a deployment's
//     configuration. The comparison against a live value is a separate read
//     against a deployment Studio was given, not part of this projection.
//   - It does not write. The initial value is shown, not edited; changing it
//     goes through the design Source's own editor.

// OwnerMark is the three-way owner mark a settings table carries.
type OwnerMark string

const (
	// OwnerMarkDesign fixes the value: it travels with the application.
	OwnerMarkDesign OwnerMark = "design"
	// OwnerMarkOperation maintains the value: an operator changes it on the
	// maintenance screen, and the design states the initial value.
	OwnerMarkOperation OwnerMark = "operation"
	// OwnerMarkEnvironment supplies the value: the deployment states it, and
	// the design states only that it is required.
	OwnerMarkEnvironment OwnerMark = "environment"
)

// SettingsTableRowView is one row of the settings table as the design view
// shows it.
type SettingsTableRowView struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Secret   bool   `json:"secret,omitempty"`
	Note     string `json:"note,omitempty"`
	// Initial is the design's initial value, or empty when the design states
	// none. HasInitial distinguishes "no initial value" from "the empty text":
	// the screen renders the first as a dash and the second as an empty input.
	Initial    string `json:"initial,omitempty"`
	HasInitial bool   `json:"hasInitial"`
}

// SettingsTableView is one settings table as the design view shows it.
type SettingsTableView struct {
	Sheet core.CanonicalID `json:"sheet"`
	// Owner is the three-way mark. The screen renders it as the row's badge,
	// and the authority limits say what each mark means.
	Owner OwnerMark `json:"owner"`
	// Refresh is the stated read time. It is empty for a design-owned sheet,
	// which is itself a mark: the screen may show "no refresh" where the other
	// two owners state one.
	Refresh string `json:"refresh,omitempty"`
	// Delegated is true when the values are not the design's to fix.
	Delegated bool `json:"delegated"`
	// InitialCount is how many rows state an initial value. A screen that
	// summarizes the table reads this rather than counting the rows again.
	InitialCount int `json:"initialCount"`
	// RequiredCount is how many rows the design marks required.
	RequiredCount int `json:"requiredCount"`
	// SecretCount is how many rows the design marks secret.
	SecretCount int `json:"secretCount"`
	// Rows are the declared settings, in table order, each with its initial
	// value.
	Rows []SettingsTableRowView `json:"rows"`
}

// SettingsDesignView is the design view of every settings table in one
// Workspace, as a Studio screen reads it.
type SettingsDesignView struct {
	// Tables are the settings tables, in declaration order.
	Tables []SettingsTableView `json:"tables"`
	// AuthorityLimits states what this view is not. It repeats the projection's
	// limits plus the one this view adds: the initial value is design data,
	// shown for reading, and the current operational value is not part of this
	// view.
	AuthorityLimits []string `json:"authorityLimits"`
}

// settingsDesignViewAuthorityLimits is the fixed list of what the design view
// is not. It is the same list every call.
func settingsDesignViewAuthorityLimits() []string {
	return []string{
		"declared structure and the design's initial values only; no current operational value, deployment configuration, or secret is read",
		"read-only; this view does not write a settings file, a message file, or a store",
		"the initial value is design data shown for reading; editing it goes through the design Source's editor",
		"authoring candidate; this view is not accepted meaning and carries no Owner acceptance",
	}
}

// BuildSettingsDesignView builds the design view of the settings tables from
// one loaded Workspace. It performs no I/O of its own beyond what Load already
// did.
func BuildSettingsDesignView(loaded workspace.Result) SettingsDesignView {
	view := SettingsDesignView{
		Tables:          make([]SettingsTableView, 0, len(loaded.SettingsSheets)),
		AuthorityLimits: settingsDesignViewAuthorityLimits(),
	}
	for _, sheet := range loaded.SettingsSheets {
		view.Tables = append(view.Tables, settingsTableView(sheet))
	}
	return view
}

// SettingsDesignViewResponse is the envelope Studio's Bridge returns. It mirrors
// the shape of the other ReadOnly responses: a failure or a value, never both.
type SettingsDesignViewResponse struct {
	OK      bool                `json:"ok"`
	Value   *SettingsDesignView `json:"value,omitempty"`
	Failure *Failure            `json:"failure,omitempty"`
}

// SettingsDesignView serves the design view to Studio as a ReadOnly method, so
// a Studio screen asks for it by workspace ID like every other read.
func (h *ReadOnly) SettingsDesignView(id string) SettingsDesignViewResponse {
	root, denied := h.workspace(id)
	if denied != nil {
		return SettingsDesignViewResponse{Failure: denied}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return SettingsDesignViewResponse{Failure: operationFailure(err)}
	}
	value := BuildSettingsDesignView(loaded)
	return SettingsDesignViewResponse{OK: true, Value: &value}
}

// settingsTableView converts one loaded sheet into the design view's table.
func settingsTableView(sheet workspace.SettingsSheet) SettingsTableView {
	owner := OwnerMark(sheet.Owner)
	table := SettingsTableView{
		Sheet:     sheet.Sheet,
		Owner:     owner,
		Refresh:   string(sheet.Refresh),
		Delegated: owner != OwnerMarkDesign,
		Rows:      make([]SettingsTableRowView, 0, len(sheet.Settings)),
	}
	for _, setting := range sheet.Settings {
		row := SettingsTableRowView{
			Name:       setting.Name,
			Type:       string(setting.TypeName),
			Required:   setting.Required,
			Secret:     setting.Secret,
			Note:       setting.Note,
			Initial:    setting.Initial,
			HasInitial: setting.HasInitial,
		}
		if setting.HasInitial {
			table.InitialCount++
		}
		if setting.Required {
			table.RequiredCount++
		}
		if setting.Secret {
			table.SecretCount++
		}
		table.Rows = append(table.Rows, row)
	}
	return table
}
