package settingmaint

import (
	"tei/internal/core"
)

// Store is the write half of the operation-owned settings store.
//
// The read half is internal/settingsop's Store: it answers what the store
// holds now. This interface answers what the screen may change. Keeping the
// two apart is what lets settingsop promise it never writes, while the
// maintenance screen changes a value only after the design's rules accepted
// the save.
//
// An implementation backs it with the generated application's own table. The
// screen calls Judge first; only an accepted save reaches here.
type Store interface {
	// Save writes the operator's value for one declared setting. The caller
	// has already judged the save; this call applies it.
	Save(sheet core.CanonicalID, name string, value string) error
	// Current returns the value the store holds for one declared setting.
	// found is false when no row exists yet, which means the design's initial
	// value is still the effective one. The screen shows the current value so
	// the operator edits what is there, not what the design started with.
	Current(sheet core.CanonicalID, name string) (value string, found bool, err error)
}

// StoreFunc adapts two functions to Store.
type StoreFunc struct {
	SaveFunc    func(sheet core.CanonicalID, name string, value string) error
	CurrentFunc func(sheet core.CanonicalID, name string) (string, bool, error)
}

// Save implements Store.
func (f StoreFunc) Save(sheet core.CanonicalID, name string, value string) error {
	return f.SaveFunc(sheet, name, value)
}

// Current implements Store.
func (f StoreFunc) Current(sheet core.CanonicalID, name string) (string, bool, error) {
	return f.CurrentFunc(sheet, name)
}
