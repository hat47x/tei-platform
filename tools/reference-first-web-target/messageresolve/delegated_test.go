package messageresolve

import (
	"strings"
	"testing"

	"tei/core/identity"
)

// settingsopMapStore is a settingsop.Store over a fixed map, adapted to this
// package's Store by prefixing the message text's key with the language. The
// adapter itself is settingsopSheetStore; this type keeps the map so the tests
// can name the values they expect.
type settingsopMapStore map[string]string

// Lookup implements settingsop.Store.
func (m settingsopMapStore) Lookup(sheet identity.CanonicalID, name string) (string, bool, error) {
	text, ok := m[name]
	return text, ok, nil
}

// delegatedTables is one message table whose Japanese column the design
// delegated, and whose English column the design fixed.
func delegatedTables() []Table {
	return []Table{
		{
			Sheet: "sales.messages",
			Languages: []Language{
				{Tag: "ja", Editable: true},
				{Tag: "en", Editable: false},
			},
			Messages: []Message{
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
	store := StoreFunc(func(identity.CanonicalID, identity.CanonicalID, string) (string, bool, error) {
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

// reviewDisplayStore is a store that tracks the approval of each cell, so the
// review-state tests can name real approved and unapproved columns.
type reviewDisplayStore struct {
	texts    map[string]string
	approved map[string]bool
}

func (s *reviewDisplayStore) LookupText(sheet, message identity.CanonicalID, language string) (string, bool, error) {
	text, ok := s.texts[language]
	return text, ok, nil
}

func (s *reviewDisplayStore) Approved(sheet, message identity.CanonicalID, language string) (bool, bool, error) {
	approved, ok := s.approved[language]
	return approved, ok, nil
}

// An approved change is shown: the operator's wording replaces the design's
// initial text.
func TestCurrentTextShowsAnApprovedChange(t *testing.T) {
	store := &reviewDisplayStore{
		texts:    map[string]string{"ja": "先に更新した人がいます"},
		approved: map[string]bool{"ja": true},
	}
	text, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err != nil {
		t.Fatalf("the approved change was refused: %v", err)
	}
	if text.Text != "先に更新した人がいます" || !text.IsDelegated {
		t.Fatalf("text=%+v", text)
	}
}

// An unapproved change is a proposal: it never reaches the display, and the
// design's initial text is served instead.
func TestCurrentTextKeepsAnUnapprovedChangeFromTheDisplay(t *testing.T) {
	store := &reviewDisplayStore{
		texts:    map[string]string{"ja": "レビュー前の仮の文面"},
		approved: map[string]bool{"ja": false},
	}
	text, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err != nil {
		t.Fatalf("the unapproved change was refused: %v", err)
	}
	// No operator text is returned: the caller serves the design's initial text.
	if text.Text != "" || !text.IsDelegated {
		t.Fatalf("text=%+v, want the delegated-but-empty answer", text)
	}
}

// A store that tracks no approval for a column treats its stored text as
// approved: the review state is optional, not a second gate every cell must
// pass.
func TestCurrentTextTreatsAnUnreviewedColumnAsApproved(t *testing.T) {
	store := &reviewDisplayStore{
		texts:    map[string]string{"ja": "先に更新した人がいます"},
		approved: map[string]bool{},
	}
	text, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err != nil {
		t.Fatalf("the unreviewed text was refused: %v", err)
	}
	if text.Text != "先に更新した人がいます" {
		t.Fatalf("text=%q, want the operator's wording", text.Text)
	}
}

// A store that does not track the approval at all keeps showing its texts, so
// adding the review interface is opt-in per store.
func TestCurrentTextKeepsWorkingWithoutAReviewStore(t *testing.T) {
	store := settingsopSheetStore{store: settingsopMapStore{
		"sales.conflict@ja": "先に更新した人がいます",
	}}
	text, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err != nil {
		t.Fatalf("the plain store was refused: %v", err)
	}
	if text.Text != "先に更新した人がいます" {
		t.Fatalf("text=%q", text.Text)
	}
}

// A review-state read failure stops the display, like a store read failure:
// silently showing the design's text would hide the operator's correction.
func TestCurrentTextRefusesAReviewReadFailure(t *testing.T) {
	store := &failingReviewStore{failApproved: true}
	_, err := CurrentText(delegatedTables(), "sales.messages", "sales.conflict", "ja", store)
	if err == nil {
		t.Fatal("a review-state read failure was accepted")
	}
	if !strings.Contains(err.Error(), string(FailureReadFailed)) {
		t.Fatalf("error=%q", err)
	}
	if !strings.Contains(err.Error(), "review state") {
		t.Fatalf("error=%q does not name the review state", err)
	}
}

// failingReviewStore fails only the approval read.
type failingReviewStore struct{ failApproved bool }

func (s *failingReviewStore) LookupText(identity.CanonicalID, identity.CanonicalID, string) (string, bool, error) {
	return "先に更新した人がいます", true, nil
}

func (s *failingReviewStore) Approved(identity.CanonicalID, identity.CanonicalID, string) (bool, bool, error) {
	if s.failApproved {
		return false, false, &storeError{message: "review table locked"}
	}
	return true, false, nil
}
