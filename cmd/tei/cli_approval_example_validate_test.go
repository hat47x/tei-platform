package main

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The shipped approval example must not gain a validation error silently.
//
// #8954 added `positive semantic validation org.approval.actor_not_applicant`
// over a `subject_ref` applicant, which both made `tei validate` fail and did
// not express "the actor is not the applicant": `positive` requires a numeric
// attribute. The rule that was meant is enforced where it belongs, in
// orgaccess.DecideApproval, which refuses self-approval (ReasonSelfApproval).
//
// The two remaining errors are pre-existing in this example (recorded in #8961
// as belonging to #8875): the organization component's org.assign names a
// pattern whose capability `org.assign` is not declared, and
// auth.session.started_at_required is a `positive` validation over a
// `std.datetime`. They are pinned here as named facts rather than ignored, so a
// new error cannot be added to the same file without this test saying so.
func TestTheApprovalExampleAddsNoNewValidationError(t *testing.T) {
	binary := sharedCLIBinary(t)
	root := filepath.Join("..", "..", "examples", "standard-component-composition")
	cmd := exec.Command(binary, "validate", "-workspace", root)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("CLI execution: %v", err)
		}
		code = exit.ExitCode()
	}
	if code == 0 {
		t.Fatalf("this example is expected to report the two pre-existing errors; exit=0 says the check is not reading them: stdout=%q", stdout.String())
	}

	want := []string{
		"UNKNOWN_APPLICATION_PATTERN_CAPABILITY",
		"SEMANTIC_VALIDATION_POSITIVE_REQUIRES_NUMERIC_ATTRIBUTE",
	}
	if got := strings.Count(stdout.String(), "\terror\t"); got != len(want) {
		t.Fatalf("error lines=%d, want the two pre-existing ones named below: stdout=%q stderr=%q", got, stdout.String(), stderr.String())
	}
	for _, name := range want {
		if !strings.Contains(stdout.String(), name) {
			t.Fatalf("the pre-existing error %s is not reported, so the expected error set moved: stdout=%q", name, stdout.String())
		}
	}
	// The error this fix removes must not come back. Its words are specific
	// enough that a generic substring cannot match a pre-existing line. The
	// exact count above is the guard against any other new error: a third error
	// line makes Count unequal to len(want) and fails this test.
	for _, forbidden := range []string{
		"org.approval.actor_not_applicant",
	} {
		if strings.Contains(stdout.String(), forbidden) {
			t.Fatalf("the approval example reintroduced %s: stdout=%q", forbidden, stdout.String())
		}
	}
}
