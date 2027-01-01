package orderassistoffline

import (
	"bytes"
	"strings"
	"testing"
)

func TestApprovalCLIDemandsExactCaseConfirmationBeforeConnecting(t *testing.T) {
	t.Setenv("TEI_ORGACCESS_PG_DSN", "postgres://user:secret@invalid.invalid:5432/oapo")
	var stdout, stderr bytes.Buffer
	code := Main([]string{
		"approve",
		"-org-schema", "org_data",
		"-mapping-schema", "org_binding",
		"-case", "CASE-1001",
		"-actor", "principal-17",
		"-if-match", "sha256:fixed",
		"-as-of", "2026-12-15T00:00:00Z",
		"-confirm-case", "CASE-OTHER",
	}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("mismatched confirmation unexpectedly succeeded: stdout=%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "-confirm-case must exactly match -case") {
		t.Fatalf("unexpected error: %s", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("mismatched confirmation reached the operation: %s", stdout.String())
	}
}

func TestApprovalCLIRejectsUnconsumedArgumentsBeforeConnecting(t *testing.T) {
	// An invalid DSN makes the test fail promptly if the argument check is
	// removed. It must not reach even the database configuration parser.
	t.Setenv("TEI_ORGACCESS_PG_DSN", "invalid-dsn")
	const extra = "unexpected-sensitive-value"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"trailing operand", []string{extra}},
		{"operand before flags", []string{extra, "-case", "CASE-OTHER", "-confirm-case", "CASE-OTHER"}},
		{"operand after delimiter", []string{"--", "-case", "CASE-OTHER"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{
				"approve",
				"-org-schema", "org_data",
				"-mapping-schema", "org_binding",
				"-case", "CASE-1001",
				"-actor", "principal-17",
				"-if-match", "sha256:fixed",
				"-as-of", "2026-12-15T00:00:00Z",
				"-confirm-case", "CASE-1001",
			}
			var stdout, stderr bytes.Buffer
			code := Main(append(args, tc.args...), &stdout, &stderr)
			if code == 0 || stdout.Len() != 0 ||
				!strings.Contains(stderr.String(), "approve does not accept positional arguments") ||
				strings.Contains(stderr.String(), extra) {
				t.Fatalf("unexpected argument refusal: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
}
