//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/saveunit"
)

func TestADetailDigestIsRequiredExactlyWhenDeclared(t *testing.T) {
	good := `"sha256:` + strings.Repeat("a", 64) + `"`
	for _, c := range []struct {
		name, field string
		guarded     bool
		status      int
		code        string
	}{
		{"stated", good, true, 0, ""},
		{"missing", "", true, 422, "PRECONDITION_REQUIRED"},
		{"null", "null", true, 422, "PRECONDITION_REQUIRED"},
		{"empty", `""`, true, 422, "PRECONDITION_REQUIRED"},
		{"number", "7", true, 422, "PRECONDITION_REQUIRED"},
		{"upper case", strings.ToUpper(good), true, 422, "PRECONDITION_REQUIRED"},
		{"trailing newline", `"sha256:` + strings.Repeat("a", 64) + `\n"`, true, 422, "PRECONDITION_REQUIRED"},
		{"not declared", good, false, 400, "INVALID_REQUEST"},
		{"not declared, not stated", "", false, 0, ""},
	} {
		update := operations.DeclaredUpdate{Key: []string{"no"}, Mutable: map[string]string{"note": "desk.request.note"}}
		if c.guarded {
			update.DetailRelation = "desk.request.lines"
		}
		text := `{"no":"R1","note":"b","expected":{"note":"a"},"workspaceRevision":"r"}`
		if c.field != "" {
			text = strings.TrimSuffix(text, "}") + `,"detail_digest":` + c.field + "}"
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal([]byte(text), &body); err != nil {
			t.Fatal(err)
		}
		input, status, refusal := ValidateDeclaredUpdateRequest(update, "r", body)
		code := ""
		if refusal != nil {
			code = refusal.Code
		}
		if status != c.status || code != c.code {
			t.Errorf("%s: %d %q, want %d %q", c.name, status, code, c.status, c.code)
		}
		if stated := input.DetailDigest != ""; stated != (c.guarded && c.status == 0) {
			t.Errorf("%s: carried digest %q", c.name, input.DetailDigest)
		}
	}
}

// Save errors nest: the header's absence is reported inside a read failure.
func TestASaveRefusalIsFoundThroughNestedSaveErrors(t *testing.T) {
	nested := fmt.Errorf("invoke: %w", &saveunit.SaveError{Code: "SAVE_PG_READ_FAILED", Cause: &saveunit.SaveError{Code: "SAVE_PG_PARENT_MISSING"}})
	for code, want := range map[string]bool{"SAVE_PG_READ_FAILED": true, "SAVE_PG_PARENT_MISSING": true, "SAVE_DETAIL_DIGEST_CONFLICT": false} {
		if got := saveRefusedWith(nested, code); got != want {
			t.Errorf("%s: %v, want %v", code, got, want)
		}
	}
	if saveRefusedWith(nil, "SAVE_PG_READ_FAILED") || saveRefusedWith(errors.New("x"), "SAVE_PG_READ_FAILED") {
		t.Error("an error without a save code matched")
	}
}
