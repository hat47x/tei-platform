package settingmaint

import (
	"strings"
	"testing"

	"tei/internal/core"
)

// messageMemoryStore records what the save flow wrote and the approval state,
// so the tests can prove the judgment stood between the form and the store.
type messageMemoryStore struct {
	texts    map[string]string
	approved map[string]bool
	saves    int
}

func (m *messageMemoryStore) SaveText(sheet, message core.CanonicalID, language string, text string) error {
	m.saves++
	key := string(message) + "@" + language
	m.texts[key] = text
	m.approved[key] = false
	return nil
}

func (m *messageMemoryStore) Approve(sheet, message core.CanonicalID, language string) error {
	m.approved[string(message)+"@"+language] = true
	return nil
}

// An accepted save reaches the store recorded as unapproved: the display shows
// it only after a reviewer approves it (PR #7557's rule).
func TestSaveMessageTextStoresAnAcceptedSaveUnapproved(t *testing.T) {
	store := &messageMemoryStore{texts: map[string]string{}, approved: map[string]bool{}}
	result, err := SaveMessageText(messageTextTables(), store, "sales.messages", "sales.out_of_stock", "ja", "在庫が{shortage}個しか足りませんでした")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Decision != DecisionAccept {
		t.Fatalf("result=%+v", result)
	}
	if store.saves != 1 {
		t.Fatalf("saves=%d", store.saves)
	}
	if store.texts["sales.out_of_stock@ja"] != "在庫が{shortage}個しか足りませんでした" {
		t.Fatalf("text=%q", store.texts["sales.out_of_stock@ja"])
	}
	if store.approved["sales.out_of_stock@ja"] {
		t.Fatal("a save landed approved; the display would show it before review")
	}
}

// A refused save never reaches the store: the judgment is what performs the
// write.
func TestSaveMessageTextRefusesWithoutStoring(t *testing.T) {
	store := &messageMemoryStore{texts: map[string]string{}, approved: map[string]bool{}}
	result, err := SaveMessageText(messageTextTables(), store, "sales.messages", "sales.out_of_stock", "ja", "在庫が足りません")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Decision != DecisionRefuse || result.Refusal == nil {
		t.Fatalf("result=%+v", result)
	}
	if store.saves != 0 {
		t.Fatalf("saves=%d after a refusal, want 0", store.saves)
	}
	if !strings.Contains(result.Refusal.Detail, "dropped: shortage") {
		t.Fatalf("refusal detail=%q", result.Refusal.Detail)
	}
}

// A fixed language column is refused, and the store is untouched.
func TestSaveMessageTextRefusesAFixedColumn(t *testing.T) {
	store := &messageMemoryStore{texts: map[string]string{}, approved: map[string]bool{}}
	result, err := SaveMessageText(messageTextTables(), store, "sales.messages", "sales.out_of_stock", "en", "{shortage} short")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Decision != DecisionRefuse {
		t.Fatal("a fixed column was accepted")
	}
	if store.saves != 0 {
		t.Fatalf("saves=%d after refusing a fixed column, want 0", store.saves)
	}
}

// Approval flips the review state, so tools/reference-first-web-target/messageresolve substitutes the
// operator's text for the design's.
func TestApproveMessageTextFlipsTheReviewState(t *testing.T) {
	store := &messageMemoryStore{texts: map[string]string{}, approved: map[string]bool{}}
	if _, err := SaveMessageText(messageTextTables(), store, "sales.messages", "sales.out_of_stock", "ja", "在庫が{shortage}個しか足りませんでした"); err != nil {
		t.Fatalf("save: %v", err)
	}
	if store.approved["sales.out_of_stock@ja"] {
		t.Fatal("the save landed approved")
	}
	if refusal, err := ApproveMessageText(messageTextTables(), store, "sales.messages", "sales.out_of_stock", "ja"); refusal != nil || err != nil {
		t.Fatalf("approve: %v %v", refusal, err)
	}
	// A column the design did not delegate is refused before the store.
	if refusal, err := ApproveMessageText(messageTextTables(), store, "sales.messages", "sales.out_of_stock", "en"); refusal == nil || err != nil || store.approved["sales.out_of_stock@en"] {
		t.Fatalf("approve fixed column: %v %v", refusal, err)
	}
	if !store.approved["sales.out_of_stock@ja"] {
		t.Fatal("the approval did not flip the state")
	}
}

// A save that lands in the store must satisfy the contract the design stated:
// the judgment and the stored text agree, which the round trip proves.
func TestSaveMessageTextRoundTripSatisfiesTheContract(t *testing.T) {
	store := &messageMemoryStore{texts: map[string]string{}, approved: map[string]bool{}}
	text := "在庫が{shortage}個しか足りませんでした"
	if _, err := SaveMessageText(messageTextTables(), store, "sales.messages", "sales.out_of_stock", "ja", text); err != nil {
		t.Fatalf("save: %v", err)
	}
	// Re-judge the stored text: the contract still holds.
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.out_of_stock", "ja", store.texts["sales.out_of_stock@ja"])
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal != nil {
		t.Fatalf("the stored text broke the contract: %+v", refusal)
	}
}
