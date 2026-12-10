package settingmaint

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/settingsop"
)

// SaveResult is what one save attempt produced.
type SaveResult struct {
	// Decision is accept when the value was stored, refuse when the design's
	// rules rejected it.
	Decision Decision
	// Refusal is set when Decision is refuse. It names the rule, not the value.
	Refusal *Refusal
}

// SaveOne judges one save and, only when the design's rules accept it, stores
// the value.
//
// The flow is the whole point of separating the judgment from the write: the
// screen cannot skip the judgment, because the judgment is what performs the
// write. An operator typing a value into a form reaches the store only through
// this function, so a save that breaks a rule never lands.
//
// A store write error is not a business refusal. The store may have applied
// the write before returning an error; its outcome is not established.
func SaveOne(sheet settingsop.Sheet, store Store, name string, value string) (SaveResult, error) {
	decision, refusal := Judge(sheet, name, value)
	if decision == DecisionRefuse {
		return SaveResult{Decision: DecisionRefuse, Refusal: refusal}, nil
	}
	if err := store.Save(core.CanonicalID(sheet.Sheet), name, value); err != nil {
		// The store's own error text may carry a connection string or a value.
		// Preserve the cause for trusted handling, not display or ordinary logs.
		return SaveResult{}, fmt.Errorf("the store save outcome is unconfirmed: %w", err)
	}
	return SaveResult{Decision: DecisionAccept}, nil
}

// ScreenRow is one row the maintenance screen shows.
type ScreenRow struct {
	Name string
	// Current is the non-secret stored value. Found is meaningful only
	// when a store was supplied and the read succeeded. An absent row does
	// not establish an effective initial value.
	Current    string
	Found      bool
	ReadFailed bool
	// Initial is the design's initial value, shown so the operator can tell
	// "I changed this" from "this is still what the design stated".
	Initial    string
	HasInitial bool
	// Required and Secret restate the design's declaration. The screen renders
	// a required marker and never renders an input for a secret.
	Required bool
	Secret   bool
}

// ScreenRows reads what the screen shows for one sheet, one row per declared
// setting in declaration order.
//
// It reads through the write-side Store's Current, not through settingsop: the
// screen's read is the same table the save writes, and reading through the
// write-side store keeps one connection per screen. A read error for one row
// is reported for that row and does not hide the others. With a nil store,
// only the declared rows are projected; no current value has been observed.
func ScreenRows(sheet settingsop.Sheet, store Store) ([]ScreenRow, []error) {
	rows := make([]ScreenRow, 0, len(sheet.Settings))
	var errors []error
	for _, setting := range sheet.Settings {
		row := ScreenRow{
			Name:       setting.Name,
			Initial:    setting.Initial,
			HasInitial: setting.HasInitial,
			Required:   setting.Required,
			Secret:     setting.Secret,
		}
		// The maintenance view may report whether a secret exists, not its
		// value. Keep even a malformed secret initial out of the view.
		if setting.Secret {
			row.Initial, row.HasInitial = "", false
		}
		if store == nil {
			rows = append(rows, row)
			continue
		}
		value, found, err := store.Current(core.CanonicalID(sheet.Sheet), setting.Name)
		if err != nil {
			errors = append(errors, err)
			row.ReadFailed = true
		} else {
			row.Found = found
			if found && !setting.Secret {
				row.Current = value
			}
		}
		rows = append(rows, row)
	}
	return rows, errors
}
