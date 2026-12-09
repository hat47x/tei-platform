package workspace

import (
	"tei/internal/core"
	"tei/internal/settingsop"
	"tei/internal/syntax"
)

// OperationSheets returns the Workspace's settings sheets whose values an
// operator maintains, projected into the shape the runtime reader needs.
//
// A sheet owned by the design is not returned: its values travel with the
// generated application and cannot change without a rebuild. A sheet owned by
// the environment is not returned either: its values belong to the deployment
// and are read by internal/settingsenv. Only operation-owned sheets belong
// here, and the separation is what keeps a deployment from overriding a value
// the design fixed, and an operator from overriding a value the deployment
// supplies.
//
// The projection carries the structure and the design's initial value. It does
// not carry a current value: the current value is in the application's store,
// and the whole point of an operation-owned sheet is that the design does not
// know it.
func (r Result) OperationSheets() ([]settingsop.Sheet, error) {
	var sheets []settingsop.Sheet
	for _, sheet := range r.SettingsSheets {
		if sheet.Owner != syntax.SettingOwnerOperation {
			continue
		}
		mode, interval, err := settingsop.ParseReadMode(string(sheet.Refresh))
		if err != nil {
			// The parser already refused an unreadable refresh, so reaching
			// here means a caller built a Result without the parser. Refuse
			// rather than guess a cadence.
			return nil, err
		}
		projected := settingsop.Sheet{
			Sheet:           sheet.Sheet,
			Mode:            mode,
			Interval:        interval,
			DeclaredRefresh: string(sheet.Refresh),
		}
		for _, setting := range sheet.Settings {
			projected.Settings = append(projected.Settings, settingsop.Setting{
				Name:       setting.Name,
				Type:       setting.TypeName,
				Required:   setting.Required,
				Initial:    setting.Initial,
				HasInitial: setting.HasInitial,
				Secret:     setting.Secret,
			})
		}
		sheets = append(sheets, projected)
	}
	return sheets, nil
}

// ResolveOperation reads every operation-owned sheet from store and applies
// the design's required rule.
//
// It is the read a generated application performs before using a value whose
// owner is the operation. The caller owns when the read happens and how long
// the value is served; Judge and JudgeAll answer the second question.
func (r Result) ResolveOperation(store settingsop.Store, options settingsop.Options) (settingsop.Result, error) {
	sheets, err := r.OperationSheets()
	if err != nil {
		return settingsop.Result{}, err
	}
	return settingsop.ReadValues(sheets, store, options)
}

// OperationSheetByName returns one operation-owned sheet's declaration.
func (r Result) OperationSheetByName(name core.CanonicalID) (settingsop.Sheet, bool, error) {
	sheets, err := r.OperationSheets()
	if err != nil {
		return settingsop.Sheet{}, false, err
	}
	for _, sheet := range sheets {
		if sheet.Sheet == name {
			return sheet, true, nil
		}
	}
	return settingsop.Sheet{}, false, nil
}
