package targetgen

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// An operator this target cannot handle is refused by its own name (#6067).
func TestAnOperatorTheTargetDoesNotLowerIsNamed(t *testing.T) {
	r := Resources{
		types:           map[core.CanonicalID]core.CanonicalID{"sales.order_line.item_code": "std.text"},
		operators:       map[core.CanonicalID]semantic.Operator{"sales.code_non_empty": {}},
		implementations: map[core.CanonicalID]string{"sales.code_non_empty": "tei.text.non-empty"},
	}
	_, err := r.lower(semantic.Validation{ID: "sales.order_line.item_code_present", Kind: semantic.ValidationOperator,
		Operator: "sales.code_non_empty", Attribute: "sales.order_line.item_code"})
	if err == nil || !strings.Contains(err.Error(), "uses Operator sales.code_non_empty (implementation tei.text.non-empty), which the Go application target does not lower") {
		t.Fatalf("error = %v", err)
	}
}
