package settingsenv_test

import (
	"strings"
	"testing"

	"tei/internal/settingsenv"
)

// The refusal codes are the declared vocabulary a caller branches on. Each one
// has a real failure path, and these tests pin the code a caller receives, not
// only the fact that a deployment was refused: a refusal that names the wrong
// code sends an operator to fix the wrong thing.

// A required setting the deployment does not state produces
// FailureMissingRequired.
func TestRefusalCodeForAMissingRequiredSetting(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", required("url", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a deployment missing a required value was accepted")
	}
	if !refusalNamesCode(t, err, settingsenv.FailureMissingRequired) {
		t.Fatalf("error=%v does not name code %q", err, settingsenv.FailureMissingRequired)
	}
}

// A secret stated through a source the caller did not vouch for produces
// FailureSecretStatedNonSecretly. The test also checks the value's text does not
// appear in the refusal text, because a refusal is a diagnostic.
func TestRefusalCodeForASecretStatedNonSecretly(t *testing.T) {
	const secretText = "hunter2-not-for-logs"
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", secret("password", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": secretText},
		settingsenv.Options{AllowSecretValues: false})
	if err == nil {
		t.Fatal("a secret from a plain source was accepted")
	}
	if !refusalNamesCode(t, err, settingsenv.FailureSecretStatedNonSecretly) {
		t.Fatalf("error=%v does not name code %q", err, settingsenv.FailureSecretStatedNonSecretly)
	}
	if strings.Contains(err.Error(), secretText) {
		t.Fatalf("the refusal leaked the secret value: %v", err)
	}
	// The same deployment with a vouch-for source resolves: the refusal is about
	// how the value is stated, not about the value.
	if _, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": secretText},
		settingsenv.Options{AllowSecretValues: true}); err != nil {
		t.Fatalf("a secret stated through an allowed channel was refused: %v", err)
	}
}

// A sheet declared twice produces FailureDuplicate.
func TestRefusalCodeForADuplicatedSheet(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", optional("url", "std.text")),
		sheet("order_entry.connection", optional("page_size", "std.integer")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a duplicated sheet was accepted")
	}
	if !refusalNamesCode(t, err, settingsenv.FailureDuplicate) {
		t.Fatalf("error=%v does not name code %q", err, settingsenv.FailureDuplicate)
	}
}

// A setting declared twice in one sheet produces FailureDuplicate too: the sheet
// is the same, the setting is not.
func TestRefusalCodeForADuplicatedSetting(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", optional("url", "std.text"), optional("url", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a duplicated setting was accepted")
	}
	if !refusalNamesCode(t, err, settingsenv.FailureDuplicate) {
		t.Fatalf("error=%v does not name code %q", err, settingsenv.FailureDuplicate)
	}
	if !strings.Contains(err.Error(), "url") {
		t.Fatalf("error=%v does not name the duplicated setting", err)
	}
}

// A value stated for a name the application does not declare produces
// FailureUndeclared only when the caller asked for that check: by default one
// deployment may carry values for several applications.
func TestRefusalCodeForAnUndeclaredValue(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", optional("url", "std.text")),
	}
	source := namedMapSource{
		MapSource: settingsenv.MapSource{"url": "x", "stray": "y"},
	}
	// Without CollectUndeclared the stray value is not a refusal.
	if _, err := settingsenv.Resolve(sheets, source, settingsenv.Options{}); err != nil {
		t.Fatalf("an undeclared value was refused without being asked: %v", err)
	}
	_, err := settingsenv.Resolve(sheets, source, settingsenv.Options{
		CollectUndeclared: true,
		DeclaredNames:     map[string]bool{"url": true},
	})
	if err == nil {
		t.Fatal("an undeclared value was accepted with CollectUndeclared set")
	}
	if !refusalNamesCode(t, err, settingsenv.FailureUndeclared) {
		t.Fatalf("error=%v does not name code %q", err, settingsenv.FailureUndeclared)
	}
	if !strings.Contains(err.Error(), "stray") {
		t.Fatalf("error=%v does not name the undeclared setting", err)
	}
}

// namedMapSource is a MapSource that can enumerate its names, which is what
// undeclared collection requires.
type namedMapSource struct {
	settingsenv.MapSource
}

func (m namedMapSource) Names() []string {
	names := make([]string, 0, len(m.MapSource))
	for name := range m.MapSource {
		names = append(names, name)
	}
	return names
}

// refusalNamesCode reports whether the refusal text names one code. The refusal
// type keeps its failures unexported, so the rendered text is the contract a
// caller sees; asserting on it keeps the declared code honest without adding an
// accessor that exists only for the test.
func refusalNamesCode(t *testing.T, err error, code settingsenv.FailureCode) bool {
	t.Helper()
	return strings.Contains(err.Error(), string(code)+":")
}
