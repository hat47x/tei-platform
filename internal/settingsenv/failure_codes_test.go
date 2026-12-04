package settingsenv_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/settingsenv"
)

// failureCodes reads the codes out of a resolver error. Both refusals carry the
// same shape, so the test does not need to know which one was returned.
func failureCodes(err error) map[settingsenv.FailureCode]bool {
	out := map[settingsenv.FailureCode]bool{}
	var missing *settingsenv.MissingRequiredError
	if errors.As(err, &missing) {
		for _, failure := range missing.Failures {
			out[failure.Code] = true
		}
	}
	var refusal interface{ Error() string }
	_ = refusal
	// The refusal type is unexported; read the codes from the rendered error,
	// which quotes each code once.
	for _, code := range []settingsenv.FailureCode{
		settingsenv.FailureMissingRequired,
		settingsenv.FailureSecretStatedNonSecretly,
		settingsenv.FailureDuplicate,
		settingsenv.FailureUndeclared,
	} {
		if strings.Contains(err.Error(), string(code)) {
			out[code] = true
		}
	}
	return out
}

// TestFailureCodesNameTheRefusalReason fixes the refusal vocabulary. Each code is a
// JSON value a caller matches on, so each one must be shown to be produced by the
// resolver rather than merely declared.
func TestFailureCodesNameTheRefusalReason(t *testing.T) {
	seen := map[settingsenv.FailureCode]bool{}

	// missing-required: a required setting the deployment does not state.
	_, err := settingsenv.Resolve(
		[]settingsenv.Sheet{sheet("a", required("url", "std.text"))},
		settingsenv.MapSource{},
		settingsenv.Options{},
	)
	if err == nil {
		t.Fatalf("a missing required setting was accepted")
	}
	for code := range failureCodes(err) {
		seen[code] = true
	}

	// secret-stated-non-secretly: the declaration says the value is secret, but
	// the resolver was not told the source may deliver secrets.
	nonSecret := settingsenv.Sheet{Sheet: core.CanonicalID("a"), Settings: []settingsenv.Setting{
		{Name: "token", Type: core.CanonicalID("std.text"), Secret: true},
	}}
	_, err = settingsenv.Resolve(
		[]settingsenv.Sheet{nonSecret},
		settingsenv.MapSource{"token": "value"},
		settingsenv.Options{},
	)
	if err == nil {
		t.Fatalf("a secret stated non-secretly was accepted")
	}
	for code := range failureCodes(err) {
		seen[code] = true
	}

	// duplicate: the same setting name declared twice in one sheet.
	_, err = settingsenv.Resolve(
		[]settingsenv.Sheet{sheet("a",
			required("url", "std.text"),
			required("url", "std.text"),
		)},
		settingsenv.MapSource{"url": "x"},
		settingsenv.Options{},
	)
	if err == nil {
		t.Fatalf("a duplicate setting was accepted")
	}
	for code := range failureCodes(err) {
		seen[code] = true
	}

	// undeclared: a deployment value for a name no sheet declares.
	_, err = settingsenv.Resolve(
		[]settingsenv.Sheet{sheet("a", optional("url", "std.text"))},
		enumerableSource{values: map[string]string{"url": "x", "extra": "y"}},
		// CollectUndeclared is off by default because one deployment commonly
		// carries values for several applications; the code is only produced when
		// the caller asks for it.
		settingsenv.Options{
			CollectUndeclared: true,
			// DeclaredNames is the application's declared set; without it there is
			// nothing to judge an undeclared value against.
			DeclaredNames: map[string]bool{"url": true},
		},
	)
	if err == nil {
		t.Fatalf("an undeclared value was accepted")
	}
	for code := range failureCodes(err) {
		seen[code] = true
	}

	for _, code := range []settingsenv.FailureCode{
		settingsenv.FailureMissingRequired,
		settingsenv.FailureSecretStatedNonSecretly,
		settingsenv.FailureDuplicate,
		settingsenv.FailureUndeclared,
	} {
		if !seen[code] {
			t.Errorf("failure code %q was never produced by the resolver", code)
		}
	}
}
