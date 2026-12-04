package settingsenv

import "testing"

// A FailureCode is what a caller branches on and what a reader sees in the
// refusal, so each declared code is a contract word. The repository's constant
// coverage ratchet (tools/repository-plan-check) needs a test that names every
// declared string constant; these are the settings-env failures. The
// expectation is the literal, not a count, so a rename or a swap fails here.
func TestFailureCodesAreTheDeclaredWords(t *testing.T) {
	for _, tc := range []struct {
		name string
		code FailureCode
		want string
	}{
		{"missing required", FailureMissingRequired, "missing-required"},
		{"secret stated non-secretly", FailureSecretStatedNonSecretly, "secret-stated-non-secretly"},
		{"duplicate", FailureDuplicate, "duplicate"},
		{"undeclared", FailureUndeclared, "undeclared"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if string(tc.code) != tc.want {
				t.Fatalf("code = %q, want %q", string(tc.code), tc.want)
			}
		})
	}
}
