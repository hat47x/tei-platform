// This file pins the failure codes `internal/settingsenv` declares. The codes are
// a contract a caller branches on: `missing-required` tells an operator to supply
// a value, `duplicate` tells the author to fix the sheet, and `undeclared` tells
// the deployment it states something the design does not have. The existing tests
// exercised the refusals but never named the codes, so nothing showed the words
// were reachable — the repository's own coverage check flagged exactly that.
//
// The codes are read from the rendered error rather than from a field, because
// the refusal type that carries them is unexported: a caller receives the text,
// so the text is what this test holds to the contract. Each case is written from
// the code's doc comment, not from the resolver's implementation.
package settingsenv_test

import (
	"strings"
	"testing"

	"tei/internal/settingsenv"
)

// TestFailureMissingRequiredIsNamed pins the code a deployment that lacks a
// required value receives.
func TestFailureMissingRequiredIsNamed(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", required("url", "std.text"), required("user", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"url": "postgres://x"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a deployment missing a required value was accepted")
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureMissingRequired)) {
		t.Fatalf("error=%q does not name its code %q", err, settingsenv.FailureMissingRequired)
	}
}

// TestFailureSecretStatedNonSecretlyIsNamed pins the code for a secret collected
// through a source the caller did not vouch for. The finding names the setting
// and never the value, so the code is the only part a caller can log safely.
func TestFailureSecretStatedNonSecretlyIsNamed(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.connection", secret("password", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "hunter2"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a secret from a plain source was accepted")
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureSecretStatedNonSecretly)) {
		t.Fatalf("error=%q does not name its code %q", err, settingsenv.FailureSecretStatedNonSecretly)
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains the secret value")
	}
}

// TestFailureDuplicateIsNamed pins the code for a sheet or a setting declared
// twice.
func TestFailureDuplicateIsNamed(t *testing.T) {
	cases := map[string][]settingsenv.Sheet{
		"duplicate sheet": {
			sheet("app.tuning", required("a", "std.text")),
			sheet("app.tuning", required("b", "std.text")),
		},
		"duplicate setting": {
			sheet("app.tuning", required("a", "std.text"), required("a", "std.integer")),
		},
	}
	for name, sheets := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"a": "x", "b": "y"}, settingsenv.Options{})
			if err == nil {
				t.Fatal("a duplicate was accepted")
			}
			if !strings.Contains(err.Error(), string(settingsenv.FailureDuplicate)) {
				t.Fatalf("error=%q does not name its code %q", err, settingsenv.FailureDuplicate)
			}
		})
	}
}

// TestFailureUndeclaredIsNamed pins the code for a value a deployment states for
// a name the sheet does not declare.
func TestFailureUndeclaredIsNamed(t *testing.T) {
	sheets := []settingsenv.Sheet{sheet("app.tuning", required("page_size", "std.integer"))}
	source := enumerableSource{
		values: map[string]string{"page_size": "50", "unrelated_token": "hunter2"},
	}
	_, err := settingsenv.Resolve(sheets, source, settingsenv.Options{
		CollectUndeclared: true,
		DeclaredNames:     map[string]bool{"page_size": true},
	})
	if err == nil {
		t.Fatal("an undeclared value was accepted")
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureUndeclared)) {
		t.Fatalf("error=%q does not name its code %q", err, settingsenv.FailureUndeclared)
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains a value")
	}
}
