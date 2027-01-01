package main

import (
	"bytes"
	"strings"
	"testing"
)

// The HTML form of a read and the text form describe one read (§84). A decision
// the read did not apply must appear in both, with the same reason, or a reader
// of one form is told less than a reader of the other.
//
// The expected words are written here from the meaning, not read back from the
// renderer.

// A read that did not apply a decision states it on the page, names the decision
// and gives the reason a reader can act on.
func TestHTMLStatesTheDecisionsTheReadDidNotApply(t *testing.T) {
	var out bytes.Buffer
	read := destinationRead{
		Application: "order_entry",
		Pattern:     "order_entry.order_lines",
		Environment: "development",
		Relation:    "sales.order_line",
		Coverage:    "complete",
		DecisionNotApplied: []destinationDecisionNotApplied{
			{
				Operator: "sales.final_rate",
				File:     "semantic/sales/decisions.tei.md",
				Input:    "band",
				Reason:   "the input band is fed by the earlier decision sales.rate, and this read decides each table on its own; reading the rows cannot supply it",
			},
		},
	}
	if code, err := writeDestinationReadHTML(&out, read); err != nil || code != 0 {
		t.Fatalf("render: code=%d err=%v", code, err)
	}
	page := out.String()
	for _, want := range []string{
		"当てなかった決定",
		"次の決定は、下の理由で、読んだ行に当てていない。",
		"sales.final_rate",
		"sales.rate",
		"reading the rows cannot supply it",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not contain %q:\n%s", want, page)
		}
	}
}

// A read that applied every decision states nothing about decisions it did not
// apply: the section is not written when there is nothing to say.
func TestHTMLStaysQuietWhenEveryDecisionWasApplied(t *testing.T) {
	var out bytes.Buffer
	read := destinationRead{
		Application: "order_entry",
		Pattern:     "order_entry.order_lines",
		Environment: "development",
		Relation:    "sales.order_line",
		Coverage:    "complete",
	}
	if code, err := writeDestinationReadHTML(&out, read); err != nil || code != 0 {
		t.Fatalf("render: code=%d err=%v", code, err)
	}
	if strings.Contains(out.String(), "当てなかった決定") {
		t.Fatalf("the page states a section about decisions it did not apply when it applied all of them")
	}
}

// The page says the skip is not agreement: a reader must not take a missing
// answer as a passed decision.
func TestHTMLSaysTheSkipIsNotAgreement(t *testing.T) {
	var out bytes.Buffer
	read := destinationRead{
		Application:        "order_entry",
		Pattern:            "order_entry.order_lines",
		Environment:        "development",
		Relation:           "sales.order_line",
		Coverage:           "complete",
		DecisionNotApplied: []destinationDecisionNotApplied{{Operator: "sales.final_rate", Reason: "reason"}},
	}
	if code, err := writeDestinationReadHTML(&out, read); err != nil || code != 0 {
		t.Fatalf("render: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "その決定が一致したことではない") {
		t.Fatalf("the page does not say the skip is not agreement:\n%s", out.String())
	}
}
