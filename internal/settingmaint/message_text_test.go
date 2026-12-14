package settingmaint

import (
	"strings"
	"testing"

	"tei/internal/messagedecl"
)

// messageTextTables is one leaf message table whose Japanese column the design
// delegated, with a placeholder contract the syntax reader would have checked
// at design time: every language states the same names.
func messageTextTables() []messagedecl.Table {
	return []messagedecl.Table{
		{
			Sheet: "sales.messages",
			Languages: []messagedecl.Language{
				{Tag: "ja", Editable: true},
				{Tag: "en", Editable: false},
			},
			Messages: []messagedecl.Message{
				{
					ID:   "sales.out_of_stock",
					Kind: "rejected",
					Texts: map[string]string{
						"ja": "在庫が{shortage}個足りません",
						"en": "{shortage} item(s) short in stock",
					},
				},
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

// A save whose placeholder names match the design's contract is accepted.
func TestJudgeMessageTextAcceptsTheDesignContract(t *testing.T) {
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.out_of_stock", "ja", "在庫が{shortage}個しか足りませんでした")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal != nil {
		t.Fatalf("refusal=%+v", refusal)
	}
}

// A save from a message with no placeholders judges against the empty
// contract: the operator may reword the sentence but not introduce a name.
func TestJudgeMessageTextAcceptsARewordingWithoutPlaceholders(t *testing.T) {
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.conflict", "ja", "先に更新した人がいます")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal != nil {
		t.Fatalf("refusal=%+v", refusal)
	}
}

// A save that drops a placeholder is refused: the value the code fills would
// have nowhere to go, and the shortage count would not reach the reader.
func TestJudgeMessageTextRefusesADroppedPlaceholder(t *testing.T) {
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.out_of_stock", "ja", "在庫が足りません")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal == nil {
		t.Fatal("a dropped placeholder was accepted")
	}
	if !strings.Contains(refusal.Rule, "the placeholder names must be the design's") {
		t.Fatalf("rule=%q", refusal.Rule)
	}
	if !strings.Contains(refusal.Detail, "dropped: shortage") {
		t.Fatalf("detail=%q does not name the dropped name", refusal.Detail)
	}
}

// A save that adds a placeholder the design does not state is refused too.
func TestJudgeMessageTextRefusesAnAddedPlaceholder(t *testing.T) {
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.out_of_stock", "ja", "在庫が{shortage}個、{warehouse}から足りません")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal == nil {
		t.Fatal("an added placeholder was accepted")
	}
	if !strings.Contains(refusal.Detail, "added: warehouse") {
		t.Fatalf("detail=%q does not name the added name", refusal.Detail)
	}
}

// The check covers every language of the message, delegated or not: the
// placeholder names are one design contract, so a Japanese save is judged
// against the same set an English translation keeps.
func TestJudgeMessageTextJudgesAgainstEveryLanguage(t *testing.T) {
	// The English column is fixed, but its contract names {shortage}; the
	// Japanese save is judged against the same set.
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.out_of_stock", "ja", "{shortage} short")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal != nil {
		t.Fatalf("refusal=%+v — the contract spans every language, delegated or not", refusal)
	}
}

// A malformed placeholder is refused where it is written.
func TestJudgeMessageTextRefusesAMalformedPlaceholder(t *testing.T) {
	for _, text := range []string{
		"在庫が{shortage個足りません",   // unclosed
		"在庫がshortage}個足りません",   // unbalanced
		"在庫が{}個足りません",          // empty name
		"在庫が{9shortage}個足りません", // digit-led name
	} {
		refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.out_of_stock", "ja", text)
		if err != nil {
			t.Fatalf("judge: %v", err)
		}
		if refusal == nil {
			t.Fatalf("text=%q was accepted", text)
		}
		if !strings.Contains(refusal.Rule, "{name}") {
			t.Fatalf("rule=%q does not state the shape", refusal.Rule)
		}
	}
}

// A fixed language column cannot be written: its text is the design's.
func TestJudgeMessageTextRefusesAFixedColumn(t *testing.T) {
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.out_of_stock", "en", "{shortage} short")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal == nil {
		t.Fatal("a fixed column was accepted")
	}
	if !strings.Contains(refusal.Rule, "delegated language columns only") {
		t.Fatalf("rule=%q", refusal.Rule)
	}
}

// A message the table does not declare cannot be written: the key set is the
// design's.
func TestJudgeMessageTextRefusesAnUnknownMessage(t *testing.T) {
	refusal, err := JudgeMessageText(messageTextTables(), "sales.messages", "sales.nosuch", "ja", "任意の本文")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal == nil {
		t.Fatal("an unknown message was accepted")
	}
	if !strings.Contains(refusal.Rule, "the key set is the design's") {
		t.Fatalf("rule=%q", refusal.Rule)
	}
}

// An unknown sheet is refused.
func TestJudgeMessageTextRefusesAnUnknownSheet(t *testing.T) {
	refusal, err := JudgeMessageText(messageTextTables(), "nosuch.sheet", "sales.conflict", "ja", "任意の本文")
	if err != nil {
		t.Fatalf("judge: %v", err)
	}
	if refusal == nil {
		t.Fatal("an unknown sheet was accepted")
	}
	if !strings.Contains(refusal.Rule, "declared tables only") {
		t.Fatalf("rule=%q", refusal.Rule)
	}
}
