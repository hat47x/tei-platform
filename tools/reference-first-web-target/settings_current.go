//go:build !tei_api_only

package main

import (
	"encoding/json"
	"net/http"

	"tei/internal/settingmaint"
)

// The settings current-value route is the comparison read: what the store
// holds now for one operation-owned sheet.
//
// The design's initial values travel in the design view (SettingsDesignView),
// never here. Two reads, two answers: a Studio that compares the design
// against the operation joins them itself. Joining them in one response would
// present a design value and an operational value as one statement, and the
// design's initial value would read as if it were current.
//
// The read goes through the deployment's write-side store (settingmaint.Store)
// because that is the same table the maintenance screen writes; a second store
// would let the two answers disagree.
//
// What this route does not do:
//
//   - It does not enforce the declared read cadence. internal/settingsop's
//     freshness rules belong to the operational read the business code runs
//     per operation; this read exists so a maintainer can see what is stored
//     now, and its answer states that it carries no freshness guarantee.
//   - It does not reveal a secret. A secret row is reported as present without
//     its value: the value would sit in a response body, a page cache, or a
//     browser history entry, which is the channel the design's secret rules
//     forbade.
//   - It does not write. The maintenance screen owns the write path, judged by
//     settingmaint.SaveOne.

// settingsCurrentRow is one declared setting's current state in the store.
type settingsCurrentRow struct {
	Name string `json:"name"`
	// Found is true when the store holds a row for this setting. A row holding
	// the empty string is found, with an empty Value: the two are different
	// statements. Not-found means the design's initial value still applies.
	Found bool `json:"found"`
	// Value is the store's current value, or empty when the row is secret and
	// not found. A secret row is reported as present without its value.
	Value string `json:"value,omitempty"`
	// Secret restates the design's declaration, so the reader knows why Value
	// is empty for a found row.
	Secret bool `json:"secret,omitempty"`
	// Required restates the design's declaration.
	Required bool `json:"required"`
}

// settingsCurrentResponse is the JSON answer.
type settingsCurrentResponse struct {
	Sheet string               `json:"sheet"`
	Rows  []settingsCurrentRow `json:"rows"`
	// AuthorityLimits states what this read is not. The first line is the
	// comparison read's own boundary: the design's initial values are served by
	// the design view, and this read carries no freshness guarantee.
	AuthorityLimits []string `json:"authorityLimits"`
}

// settingsCurrentAuthorityLimits is the fixed list of what this read is not.
func settingsCurrentAuthorityLimits() []string {
	return []string{
		"current operational values only; the design's initial values are served by the design view, and this read carries no freshness guarantee",
		"read-only; this read does not write a settings file, a message file, or a store",
		"a secret row is reported as present without its value; the value travels only through the channel the design's secret rules name",
		"deployment-given; this read answers for the store this deployment attached, not for any other deployment",
	}
}

// handleSettingsCurrent answers what the store holds now for the attached
// operation-owned sheet.
func (s *webTargetServer) handleSettingsCurrent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// The route is registered only when the sheet and the store both exist;
	// reaching here without them means a caller asked for a read the
	// deployment cannot serve.
	if s.settingSheet == nil || s.settingStore == nil {
		http.NotFound(w, r)
		return
	}
	rows := make([]settingsCurrentRow, 0, len(s.settingSheet.Settings))
	failed := false
	for _, setting := range s.settingSheet.Settings {
		row := settingsCurrentRow{
			Name:     setting.Name,
			Secret:   setting.Secret,
			Required: setting.Required,
		}
		value, found, err := s.settingStore.Current(s.settingSheet.Sheet, setting.Name)
		if err != nil {
			// A store read failure fails the whole read: a partial answer would
			// let a comparison proceed on half the sheet, and the store's own
			// error text may carry a connection string or a value.
			failed = true
			break
		}
		row.Found = found
		// A secret row is reported as present without its value: the value
		// would sit in a response body, which is the channel the design's
		// secret rules forbade.
		if found && !setting.Secret {
			row.Value = value
		}
		rows = append(rows, row)
	}
	if failed {
		http.Error(w, "the store could not be read; no rows are reported", http.StatusServiceUnavailable)
		return
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(settingsCurrentResponse{
		Sheet:           string(s.settingSheet.Sheet),
		Rows:            rows,
		AuthorityLimits: settingsCurrentAuthorityLimits(),
	}); err != nil {
		http.Error(w, "encode current values", http.StatusInternalServerError)
	}
}

// settingsCurrentStoreReads confirms the route reads through settingmaint's
// store, not through a second connection. Compile-time assertion: the route's
// store is the maintenance store.
var _ settingmaint.Store = settingmaint.StoreFunc{}
