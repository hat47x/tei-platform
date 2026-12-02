package validationread

import (
	"strings"
	"testing"
	"time"
)

// A moment in time is refused by the `any` reader rather than guessed into one
// of the types it does read. Section 8.4 says an `any` value keeps the type the
// driver handed back, and section 8.8 records that a moment is not one of those
// types: it carries a time zone, so whether two moments are equal or ordered is
// not settled until the zone is chosen, and no zone is chosen here.
//
// The expectation comes from that decision, not from the reader's message.
func TestAnyReaderRefusesAMomentInTime(t *testing.T) {
	moment := time.Date(2026, 4, 1, 23, 30, 0, 0, time.UTC)
	value, err := anyValue(moment)
	if err == nil {
		t.Fatalf("a moment was read as %+v", value)
	}
	// The refusal must say what the value was, so an author or reader learns
	// that the value's type is the reason rather than the column's contents.
	if !strings.Contains(err.Error(), "time.Time") {
		t.Fatalf("the refusal does not name the value's type: %v", err)
	}
}
