package main

// This test pins the two warnings the declaration-correspondence example exists
// to show, on the example's own files — not on the synthetic workspaces the
// validators' unit tests build. The example is what a reader runs; if the
// warnings stop firing on it, the example no longer teaches what its README
// says, and the validators or the declarations drifted.
//
// The third assertion is the quiet half: the Ticket foreign key declares the
// same on-delete policy the relation states, so nothing warns about it. A
// validator that starts warning about carried declarations breaks the example's
// README claim ("運搬された宣言は警告しない").

import (
	"path/filepath"
	"strings"
	"testing"
)

func correspondenceExampleRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "examples", "declaration-correspondence")
}

func TestValidateOfTheCorrespondenceExampleReportsBothDisagreements(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	out, code := runCLIProcess(t, binary, "validate", "-workspace", correspondenceExampleRoot(t))
	if code != 0 {
		t.Fatalf("validate exited %d:\n%s", code, out)
	}
	output := string(out)
	for _, want := range []string{
		"REQUIRED_NOT_CARRIED_BY_STORAGE",
		"ON_DELETE_NOT_CARRIED_BY_STORAGE",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("validate output does not name %s; the example exists to show this warning:\n%s", want, output)
		}
	}
}

// TestValidateOfTheCorrespondenceExampleCountsTheOnDeleteWarning pins which
// relation warns: the Invoice relation carries a DIFFERENT policy, so exactly
// one on-delete warning; the Ticket relation's policy is carried by its foreign
// key and must stay silent.
func TestValidateOfTheCorrespondenceExampleCountsTheOnDeleteWarning(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	out, code := runCLIProcess(t, binary, "validate", "-workspace", correspondenceExampleRoot(t))
	if code != 0 {
		t.Fatalf("validate exited %d:\n%s", code, out)
	}
	got := strings.Count(string(out), "ON_DELETE_NOT_CARRIED_BY_STORAGE")
	if got != 1 {
		t.Fatalf("on-delete warnings=%d, want exactly 1 (Invoice's restrict vs cascade):\n%s", got, out)
	}
	if !strings.Contains(string(out), "invoices_customer_fk") {
		t.Errorf("the warning does not name the foreign key that carries the different policy:\n%s", out)
	}
}
