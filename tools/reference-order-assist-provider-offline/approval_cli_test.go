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
