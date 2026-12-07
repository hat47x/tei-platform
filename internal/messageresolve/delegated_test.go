package messageresolve

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/workspace"
)

// settingsopMapStore is a settingsop.Store over a fixed map, adapted to this
// package's Store by prefixing the message text's key with the language. The
// adapter itself is settingsopSheetStore; this type keeps the map so the tests
// can name the values they expect.
type settingsopMapStore map[string]string

// Lookup implements settingsop.Store.
func (m settingsopMapStore) Lookup(sheet core.CanonicalID, name string) (string, bool, error) {
	text, ok := m[name]
	return text, ok, nil
}

// delegatedTables is one message table whose Japanese column the design
// delegated, and whose English column the design fixed.
func delegatedTables() []workspace.MessageTable {
	return []workspace.MessageTable{
		{
			Sheet: "sales.messages",
			Languages: []workspace.MessageLanguage{
				{Tag: "ja", Editable: true},
				{Tag: "en", Editable: false},
			},
			Messages: []workspace.MessageDefinition{
				{
					ID:   "sales.conflict",
					Kind: "conflict",
					Texts: map[string]string{
						"ja": "他の人が先に更新しました",
						"en": "Someone else updated this first",
					},
				},
			},
		},
	}
}

// A delegated column's operator text is returned when the store holds one.
func TestCurrentTextReturnsTheOperatorText(t *testing.T) {
	store := settingsopSheetStore{store: settingsopMapStore{
		"sales.conflict@ja": "先に更新した人がいます",
	}}
	text, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err != nil {
		t.Fatalf("the operator text was refused: %v", err)
	}
	if !text.IsDelegated || text.Text != "先に更新した人がいます" {
		t.Fatalf("text=%+v", text)
	}
}

// A delegated column the operator has not changed yet is a valid answer with no
// operator text: the design's initial text still applies.
func TestCurrentTextKeepsAnUnchangedColumnApartFromAChangedOne(t *testing.T) {
	store := settingsopSheetStore{store: settingsopMapStore{}}
	text, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err != nil {
		t.Fatalf("an unchanged delegated column was refused: %v", err)
	}
	if !text.IsDelegated {
		t.Fatal("the column is not reported as delegated")
	}
	if text.Text != "" {
		t.Fatalf("text=%q, want no operator text", text.Text)
	}
}

// A column the design did not delegate is refused: reading the store for it
// would let an operator change a text the design fixed.
func TestCurrentTextRefusesAColumnTheDesignDidNotDelegate(t *testing.T) {
	store := settingsopSheetStore{store: settingsopMapStore{
		"sales.conflict@en": "someone else updated"},
	}
	_, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "en", store)
	if err == nil {
		t.Fatal("a non-delegated column was read from the store")
	}
	if !strings.Contains(err.Error(), string(FailureNotDelegated)) {
		t.Fatalf("error=%q", err)
	}
	if !strings.Contains(err.Error(), "the design did not delegate") {
		t.Fatalf("error=%q does not say why", err)
	}
}

// An unknown sheet is refused, not read from the store.
func TestCurrentTextRefusesAnUnknownSheet(t *testing.T) {
	store := settingsopSheetStore{store: settingsopMapStore{}}
	_, err := CurrentText(delegatedTables(), "nosuch.sheet", "sales.conflict", "ja", store)
	if err == nil {
		t.Fatal("an unknown sheet was read from the store")
	}
	if !strings.Contains(err.Error(), string(FailureNotDelegated)) {
		t.Fatalf("error=%q", err)
	}
}

// A store error is refused without forwarding the store's text, which may
// contain a value.
func TestCurrentTextRefusesAStoreErrorWithoutLeaking(t *testing.T) {
	store := StoreFunc(func(core.CanonicalID, core.CanonicalID, string) (string, bool, error) {
		return "", false, &storeError{message: "dial tcp password=hunter2 failed"}
	})
	_, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err == nil {
		t.Fatal("a store error was accepted")
	}
	if !strings.Contains(err.Error(), string(FailureReadFailed)) {
		t.Fatalf("error=%q", err)
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains the store's error text")
	}
}

type storeError struct{ message string }

func (e *storeError) Error() string { return e.message }

// DisplayText joins the two answers: which language the design says to show,
// and whether the operator currently owns that language's text.
func TestDisplayTextSubstitutesOnlyTheDelegatedLanguage(t *testing.T) {
	store := settingsopSheetStore{store: settingsopMapStore{
		"sales.conflict@ja": "先に更新した人がいます"},
	}
	// The requested language is English, whose column the design fixed: the
	// design's text is shown, and the operator's Japanese correction is not
	// substituted into it.
	resolved, err := DisplayText(delegatedTables(), Request{
		Sheet: "sales.messages", Message: "sales.conflict",
		Locale: "en",
	}, store)
	if err != nil {
		t.Fatalf("the display text was refused: %v", err)
	}
	if resolved.Text != "Someone else updated this first" {
		t.Fatalf("text=%q, want the design's English text", resolved.Text)
	}
	// The requested language is Japanese, whose column the design delegated: the
	// operator's current text is shown instead of the design's initial text.
	resolved, err = DisplayText(delegatedTables(), Request{
		Sheet: "sales.messages", Message: "sales.conflict",
		Locale: "ja",
	}, store)
	if err != nil {
		t.Fatalf("the display text was refused: %v", err)
	}
	if resolved.Text != "先に更新した人がいます" {
		t.Fatalf("text=%q, want the operator's current text", resolved.Text)
	}
}

// A store that holds no operator text shows the design's initial text.
func TestDisplayTextShowsTheInitialTextWhenTheOperatorHasNotChangedIt(t *testing.T) {
	resolved, err := DisplayText(delegatedTables(), Request{
		Sheet: "sales.messages", Message: "sales.conflict",
		Locale: "ja",
	}, settingsopSheetStore{store: settingsopMapStore{}})
	if err != nil {
		t.Fatalf("the display text was refused: %v", err)
	}
	if resolved.Text != "他の人が先に更新しました" {
		t.Fatalf("text=%q, want the design's initial text", resolved.Text)
	}
}

// A nil store means every column is the design's: the display text is the
// design's, and no failure occurs.
func TestDisplayTextWithNoStoreShowsTheDesignText(t *testing.T) {
	resolved, err := DisplayText(delegatedTables(), Request{
		Sheet: "sales.messages", Message: "sales.conflict",
		Locale: "ja",
	}, nil)
	if err != nil {
		t.Fatalf("a nil store was refused: %v", err)
	}
	if resolved.Text != "他の人が先に更新しました" {
		t.Fatalf("text=%q", resolved.Text)
	}
}

// DelegatedColumnsFor names the delegated language columns of one sheet.
func TestDelegatedColumnsForNamesTheDelegatedColumns(t *testing.T) {
	tags, err := DelegatedColumnsFor(delegatedTables(), "sales.messages")
	if err != nil {
		t.Fatalf("the delegated columns were refused: %v", err)
	}
	if len(tags) != 1 || tags[0] != "ja" {
		t.Fatalf("tags=%v, want [ja]", tags)
	}
	if _, err := DelegatedColumnsFor(delegatedTables(), "nosuch.sheet"); err == nil {
		t.Fatal("an unknown sheet returned no error")
	}
}

// The store adapter serves both kinds of operation-owned values from one table:
// a settings value by its name, a message text by its message and language.
func TestSettingsopSheetStorePrefixesMessageTexts(t *testing.T) {
	store := settingsopSheetStore{store: settingsopMapStore{
		"damaged":               "破損",
		"sales.conflict@ja":     "先に更新した人がいます",
		"sales.out_of_stock@ja": "在庫が足りません",
	}}
	// A settings value is read by its name.
	setting, ok, err := store.store.Lookup("sales.messages", "damaged")
	if err != nil || !ok || setting != "破損" {
		t.Fatalf("setting=%q ok=%v err=%v", setting, ok, err)
	}
	// A message text is read by its message and language.
	text, ok, err := store.LookupText("sales.messages", "sales.conflict", "ja")
	if err != nil || !ok || text != "先に更新した人がいます" {
		t.Fatalf("text=%q ok=%v err=%v", text, ok, err)
	}
	// A language the row does not state is absent.
	if _, ok, _ := store.LookupText("sales.messages", "sales.conflict", "ko"); ok {
		t.Fatal("a stated language was reported as present")
	}
}
