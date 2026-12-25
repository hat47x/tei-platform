package targetgen

import (
	"strings"
	"testing"
)

// The generated operation route has three refusal states that happen before any
// Host write, plus one unknown state after the Host may already have applied
// the change. Pin all four in the generated source so a later edit cannot
// collapse them into one generic failure.
func TestGeneratedOperationKeepsItsPreWriteAndUnknownResultCodes(t *testing.T) {
	source := string(operationSource(Operation{
		ID:        "order_entry.update.sales.order_line",
		Route:     "/orders/update",
		Key:       []string{"order_line_id"},
		Mutable:   []string{"unit_price"},
		Versioned: true,
		Revision:  "sha256:test-revision",
	}))
	for _, code := range []string{"METHOD_NOT_ALLOWED", "KEY_INCOMPLETE", "OPERATION_INTERNAL_ERROR", "HOST_OUTCOME_UNKNOWN"} {
		if !strings.Contains(source, code) {
			t.Errorf("the generated operation route lost its %s result code", code)
		}
	}
}
