package reportmedia

import (
	"fmt"
	"strings"
)

// The issuance outcome contract records what an issuance produced, so the
// record of the act and the facts about its result cannot drift apart.
//
// An issuance says an act happened. The outcome says what the act produced:
// the medium, the size, and whether the rendered bytes were kept within the
// budget the caller reserved. A record that says an act happened but not what
// it produced leaves a reader unable to tell whether the file they hold is the
// one the act issued.

// IssuanceOutcome records the facts about what an issuance produced.
type IssuanceOutcome struct {
	// Medium is the medium the act produced.
	Medium string `json:"medium"`
	// Face names the face the renderer used for the text.
	Face string `json:"face,omitempty"`
	// Bytes is the size of the rendered file, in bytes.
	Bytes int `json:"bytes"`
	// Pages is the number of pages the file occupies, when the medium has
	// pages. A workbook has none and reports 0.
	Pages int `json:"pages,omitempty"`
	// WithinBudget reports whether the size stayed within the budget the
	// caller reserved. A render that exceeded its budget produced no file at
	// all, so an outcome with WithinBudget false has no file to deliver.
	WithinBudget bool `json:"withinBudget"`
}

// PlanIssuanceOutcome measures what a render produced and reports the outcome.
//
// The outcome is computed from the bytes the render produced, so the record
// says what the file actually is rather than what the caller expected it to
// be. A caller that reserved a budget learns here whether the render fit.
func PlanIssuanceOutcome(rendered Rendered, budgetBytes int, pages int) (IssuanceOutcome, error) {
	if rendered.Format == "" {
		return IssuanceOutcome{}, fmt.Errorf("%w: the render named no medium", ErrInvalidIssuance)
	}
	if rendered.Bytes == nil {
		return IssuanceOutcome{}, fmt.Errorf("%w: the render produced no bytes", ErrInvalidIssuance)
	}
	if strings.TrimSpace(budgetNote(budgetBytes)) == "" {
		return IssuanceOutcome{}, fmt.Errorf("%w: the budget is required", ErrInvalidIssuance)
	}
	return IssuanceOutcome{
		Medium:       rendered.Format,
		Face:         rendered.Face,
		Bytes:        len(rendered.Bytes),
		Pages:        pages,
		WithinBudget: len(rendered.Bytes) <= budgetBytes,
	}, nil
}

// budgetNote exists so the budget check reads as a fact about the reservation
// rather than an arithmetic accident.
func budgetNote(budgetBytes int) string {
	if budgetBytes <= 0 {
		return ""
	}
	return "reserved"
}

// AssertBudget reports whether the outcome stayed within the budget, and the
// reason it did not when it did not. A caller that refuses an over-budget
// render needs the reason in its own record.
func (o IssuanceOutcome) AssertBudget(budgetBytes int) error {
	if !o.WithinBudget {
		return fmt.Errorf("%w: the render produced %d bytes for a budget of %d", ErrRenderBudget, o.Bytes, budgetBytes)
	}
	return nil
}
