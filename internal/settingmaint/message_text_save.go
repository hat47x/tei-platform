package settingmaint

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/messagedecl"
)

// MessageTextStore is the write half of the delegated message-text store.
//
// The read half is tools/reference-first-web-target/messageresolve's Store and ReviewStore: they answer
// what the store holds and whether a saved change has been approved. This
// interface is what the maintenance surface writes through, after the design's
// rules accepted the save.
//
// The review state is the bridge between the two halves: a save lands
// unapproved, and tools/reference-first-web-target/messageresolve refuses to substitute an unapproved
// change for the design's text. So a typo an operator regrets is invisible
// until a reviewer approves it, rather than shown to every reader.
type MessageTextStore interface {
	// SaveText stores the operator's text for one delegated language column,
	// recorded as unapproved. The caller has already judged the save.
	SaveText(sheet core.CanonicalID, message core.CanonicalID, language string, text string) error
	// Approve flips the review state of a saved text to approved, so
	// tools/reference-first-web-target/messageresolve substitutes it for the design's text.
	Approve(sheet core.CanonicalID, message core.CanonicalID, language string) error
}

// MessageTextSaveResult is what one message-text save attempt produced.
type MessageTextSaveResult struct {
	// Decision is accept when the value was stored (unapproved), refuse when
	// the design's rules rejected it.
	Decision Decision
	Refusal  *MessageTextRefusal
}

// SaveMessageText judges one delegated message-text save and, only when the
// design's rules accept it, stores the text unapproved.
//
// The flow is one call so a save that breaks a rule never reaches the store:
// the judgment is what performs the write. A store error is a technical
// failure, not a refusal, and does not say whether the text was stored.
func SaveMessageText(tables []messagedecl.Table, store MessageTextStore, sheet core.CanonicalID, message core.CanonicalID, language string, text string) (MessageTextSaveResult, error) {
	refusal, err := JudgeMessageText(tables, sheet, message, language, text)
	if err != nil {
		return MessageTextSaveResult{}, err
	}
	if refusal != nil {
		return MessageTextSaveResult{Decision: DecisionRefuse, Refusal: refusal}, nil
	}
	if err := store.SaveText(sheet, message, language, text); err != nil {
		// The store's own error text may carry a connection string or a value.
		// Wrap it for the caller's log; the screen's report must not quote it.
		return MessageTextSaveResult{}, fmt.Errorf("the store refused the save: %w", err)
	}
	return MessageTextSaveResult{Decision: DecisionAccept}, nil
}

// ApproveMessageText flips the review state of a saved text, so
// tools/reference-first-web-target/messageresolve substitutes it for the design's text.
//
// The wording is not re-judged: the save was judged when it landed. The target
// is, because a posted request can name a column no save could have written. A
// refusal never reaches the store; a store error is a technical failure and
// does not say whether the approval was recorded.
func ApproveMessageText(tables []messagedecl.Table, store MessageTextStore, sheet core.CanonicalID, message core.CanonicalID, language string) (*MessageTextRefusal, error) {
	if _, refusal := judgeMessageTarget(tables, sheet, message, language); refusal != nil {
		return refusal, nil
	}
	return nil, store.Approve(sheet, message, language)
}
