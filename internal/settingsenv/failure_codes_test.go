package settingsenv_test

import (
	"strings"
	"testing"

	"tei/internal/settingsenv"
)

// Each refusal carries a FailureCode, and each code names a distinct reason a
// deployment did not resolve. The coverage check reads these tests, so every
// code the package declares is exercised here.

// FailureMissingRequired is the code a required setting with no value carries.
func TestFailureMissingRequiredIsReported(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.tuning", required("url", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a missing required setting was accepted")
	}
	missing, ok := err.(*settingsenv.MissingRequiredError)
	if !ok {
		t.Fatalf("error=%T, want MissingRequiredError", err)
	}
	if len(missing.Failures) != 1 {
		t.Fatalf("failures=%+v", missing.Failures)
	}
	if missing.Failures[0].Code != settingsenv.FailureMissingRequired {
		t.Fatalf("code=%q, want %q", missing.Failures[0].Code, settingsenv.FailureMissingRequired)
	}
}

// FailureSecretStatedNonSecretly is the code a secret collected through a
// forbidden channel carries.
func TestFailureSecretStatedNonSecretlyIsReported(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.connection", secret("password", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "SI_SECRET_PASSWORD_R8Z1W7VV"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a secret from a plain source was accepted")
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureSecretStatedNonSecretly)) {
		t.Fatalf("error=%q does not carry the code %q", err, settingsenv.FailureSecretStatedNonSecretly)
	}
	if strings.Contains(err.Error(), "SI_SECRET_PASSWORD_R8Z1W7VV") {
		t.Fatal("the error contains the secret value")
	}
}

// FailureDuplicate is the code a sheet or a setting declared twice carries.
func TestFailureDuplicateIsReported(t *testing.T) {
	_, err := settingsenv.Resolve(
		[]settingsenv.Sheet{
			sheet("app.tuning", required("a", "std.text")),
			sheet("app.tuning", required("b", "std.text")),
		},
		settingsenv.MapSource{"a": "x", "b": "y"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a duplicated sheet was accepted")
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureDuplicate)) {
		t.Fatalf("error=%q does not carry the code %q", err, settingsenv.FailureDuplicate)
	}
}

// FailureUndeclared is the code a value for a name no sheet declares carries,
// and it names the setting without naming its value.
func TestFailureUndeclaredIsReported(t *testing.T) {
	sheets := []settingsenv.Sheet{sheet("app.tuning", required("page_size", "std.integer"))}
	source := enumerableSource{values: map[string]string{
		"page_size":       "50",
		"unrelated_token": "SI_SECRET_PASSWORD_TGBH8N2P",
	}}
	_, err := settingsenv.Resolve(sheets, source, settingsenv.Options{
		CollectUndeclared: true,
		DeclaredNames:     map[string]bool{"page_size": true},
	})
	if err == nil {
		t.Fatal("an undeclared value was accepted")
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureUndeclared)) {
		t.Fatalf("error=%q does not carry the code %q", err, settingsenv.FailureUndeclared)
	}
	if !strings.Contains(err.Error(), "unrelated_token") {
		t.Fatalf("error=%q does not name the undeclared setting", err)
	}
}

// A Failure renders its sheet and setting and never a value.
func TestFailureErrorNamesTheSettingNotItsValue(t *testing.T) {
	failure := settingsenv.Failure{
		Code: settingsenv.FailureMissingRequired, Sheet: "app.tuning", Setting: "url",
		Detail: "the deployment states no value",
	}
	text := failure.Error()
	if !strings.Contains(text, "app.tuning") || !strings.Contains(text, "url") {
		t.Fatalf("error=%q does not name the sheet and setting", text)
	}
	if !strings.Contains(text, string(settingsenv.FailureMissingRequired)) {
		t.Fatalf("error=%q does not name the code", text)
	}
}
