package execution

import (
	"strconv"
	"strings"
)

// RunEvidence is what a run of one plan would leave behind, stated before the
// run starts. It is a projection of what the caller supplied: this package does
// not choose a store, and it does not claim an attempt was recorded when the
// answer is merely that one would be.
//
// The fields exist because "the run happened" and "there is a record of it"
// are different statements. A plan can run with no journal and no lifecycle,
// and then nothing but the caller's own observation says the attempt occurred;
// that is a fact worth reading before running, not after.
type RunEvidence struct {
	// Journal states whether the caller supplied a run journal.
	Journal bool `json:"journal"`
	// Lifecycle states whether the caller supplied a durable command
	// lifecycle, which is where per-attempt receipts are written.
	Lifecycle bool `json:"lifecycle"`
	// ReceiptKeyFormat is the format the receipts use, when a lifecycle is
	// supplied. It is the same format ReceiptKeys builds, rendered for a
	// reader.
	ReceiptKeyFormat string `json:"receiptKeyFormat,omitempty"`
	// ReceiptAttempt is the attempt number this plan run would record under.
	ReceiptAttempt int `json:"receiptAttempt,omitempty"`
	// Notes name what is not recorded, so an empty field is read as a
	// statement rather than as an omission.
	Notes []string `json:"notes"`
}

// runEvidenceFor renders the evidence of one preflight answer.
//
// The attempt is the attempt the answer already decided; the key format is
// derived from ReceiptKeys with placeholder parts, so the format a reader sees
// is the format the writer builds.
func runEvidenceFor(out Preflight, journal, lifecycle bool) RunEvidence {
	evidence := RunEvidence{Journal: journal, Lifecycle: lifecycle, Notes: []string{}}
	if lifecycle {
		evidence.ReceiptKeyFormat = receiptKeyFormat()
		evidence.ReceiptAttempt = out.Attempt
	} else {
		evidence.Notes = append(evidence.Notes,
			"no durable lifecycle was supplied, so no per-attempt receipt is written; a step whose effect becomes unknown leaves only the run journal's unresolved entry")
	}
	if !journal {
		evidence.Notes = append(evidence.Notes,
			"no run journal was supplied, so the run leaves no record of its own attempts; a later caller cannot tell this run happened")
	}
	return evidence
}

// receiptKeyFormat is the receipt key shape, built by the same function that
// builds the keys, with the parts replaced by their names.
func receiptKeyFormat() string {
	key := ReceiptKeys("runKey", 1)("operation")
	// The built key is "<run key>|operation#1"; the format replaces the
	// attempt with its own name so a reader sees the shape, not one instance
	// of it.
	return strings.TrimSuffix(key, "#"+strconv.Itoa(1)) + "#attempt"
}
