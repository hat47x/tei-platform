package settingsenv_test

import (
	"strings"
	"testing"

	"tei/core/identity"
	"tei/internal/settingsenv"
)

func sheet(name string, settings ...settingsenv.Setting) settingsenv.Sheet {
	return settingsenv.Sheet{Sheet: identity.CanonicalID(name), Settings: settings}
}

// required and optional build one setting declaration.
func required(name, typ string) settingsenv.Setting {
	return settingsenv.Setting{Name: name, Type: identity.CanonicalID(typ), Required: true}
}

func optional(name, typ string) settingsenv.Setting {
	return settingsenv.Setting{Name: name, Type: identity.CanonicalID(typ)}
}

func secret(name, typ string) settingsenv.Setting {
	return settingsenv.Setting{Name: name, Type: identity.CanonicalID(typ), Secret: true}
}

// A deployment that states every required value resolves, and each value comes
// back with its declared type.
func TestResolveReturnsTheDeploymentValues(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection",
			required("url", "std.text"),
			optional("page_size", "std.integer"),
		),
	}
	source := settingsenv.MapSource{"url": "postgres://localhost/sales", "page_size": "50"}
	result, err := settingsenv.Resolve(sheets, source, settingsenv.Options{})
	if err != nil {
		t.Fatalf("a complete deployment was refused: %v", err)
	}
	url, ok := result.Lookup("url")
	if !ok || url.Value != "postgres://localhost/sales" {
		t.Fatalf("url=%+v ok=%v", url, ok)
	}
	if url.Secret {
		t.Error("url is reported as a secret")
	}
	if string(url.Type) != "std.text" {
		t.Errorf("url type=%q", url.Type)
	}
	pageSize, ok := result.Lookup("page_size")
	if !ok || pageSize.Value != "50" {
		t.Fatalf("page_size=%+v ok=%v", pageSize, ok)
	}
}

// A required setting the deployment does not state refuses the deployment. It
// is one refusal, not a partial result a caller could mistake for a start.
func TestResolveRefusesMissingRequired(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", required("url", "std.text"), required("user", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"url": "postgres://x"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a deployment missing a required value was accepted")
	}
	var missing *settingsenv.MissingRequiredError
	if !asMissingRequired(err, &missing) {
		t.Fatalf("error=%T %v, want MissingRequiredError", err, err)
	}
	if len(missing.Failures) != 1 || missing.Failures[0].Setting != "user" {
		t.Fatalf("failures=%+v, want exactly the user setting", missing.Failures)
	}
	if !strings.Contains(err.Error(), "cannot start") {
		t.Fatalf("error=%q, want it to say the deployment cannot start", err)
	}
}

// asMissingRequired is a small helper so the test does not need errors.As for
// one concrete type.
func asMissingRequired(err error, target **settingsenv.MissingRequiredError) bool {
	value, ok := err.(*settingsenv.MissingRequiredError)
	if !ok {
		return false
	}
	*target = value
	return true
}

// An optional setting the deployment does not state is not a refusal: the
// application may have a design default, and this package does not invent one.
func TestResolveAllowsMissingOptional(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.tuning", required("url", "std.text"), optional("page_size", "std.integer")),
	}
	result, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"url": "x"}, settingsenv.Options{})
	if err != nil {
		t.Fatalf("a missing optional setting was refused: %v", err)
	}
	if _, ok := result.Lookup("page_size"); ok {
		t.Fatal("an absent optional setting was resolved to a value")
	}
}

// A secret must not be collected through a channel that may not carry one. The
// diagnostic names the channel so a deployment can tell "no channel was
// declared" from "the declared channel may not carry a secret".
func TestResolveRefusesSecretFromAPlainSource(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.connection", secret("password", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "hunter2"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a secret from a plain source was accepted")
	}
	if !strings.Contains(err.Error(), "declared no channel for delivering secrets") {
		t.Fatalf("error=%q", err)
	}
	// The value must not appear in the error.
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains the secret value")
	}
}

// The process environment may not carry a secret: a value there is visible in a
// process listing, which is what the declaration forbade.
func TestResolveRefusesSecretFromTheProcessEnvironment(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.connection", secret("password", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "hunter2"},
		settingsenv.Options{SecretDelivery: settingsenv.SecretDeliveryEnvironment})
	if err == nil {
		t.Fatal("a secret from the process environment was accepted")
	}
	if !strings.Contains(err.Error(), "visible in a process listing") {
		t.Fatalf("error=%q, want it to name the process listing", err)
	}
}

// Every declared channel that may not carry a secret is refused, and the
// diagnostic says which one was declared.
func TestResolveRefusesEveryChannelThatMayNotCarryASecret(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.connection", secret("password", "std.text")),
	}
	for _, delivery := range []settingsenv.SecretDelivery{
		settingsenv.SecretDelivery(""),
		settingsenv.SecretDeliveryEnvironment,
		settingsenv.SecretDelivery("unknown-channel"),
	} {
		_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "hunter2"},
			settingsenv.Options{SecretDelivery: delivery})
		if err == nil {
			t.Fatalf("delivery %q was accepted", delivery)
		}
	}
}

// The two channels a host controls may carry a secret.
func TestResolveAcceptsTheChannelsAHostControls(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.connection", secret("password", "std.text")),
	}
	for _, delivery := range []settingsenv.SecretDelivery{
		settingsenv.SecretDeliveryHandle,
		settingsenv.SecretDeliveryFile,
	} {
		result, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "hunter2"},
			settingsenv.Options{SecretDelivery: delivery})
		if err != nil {
			t.Fatalf("delivery %q was refused: %v", delivery, err)
		}
		password, ok := result.Lookup("password")
		if !ok || password.Value != "hunter2" {
			t.Fatalf("password=%+v ok=%v", password, ok)
		}
	}
}

// A secret from a source the caller vouches for resolves, and the value is
// carried only in the result.
func TestResolveAcceptsSecretFromAVouchedSource(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.connection", secret("password", "std.text")),
	}
	result, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "hunter2"},
		settingsenv.Options{SecretDelivery: settingsenv.SecretDeliveryHandle})
	if err != nil {
		t.Fatalf("a secret from a vouchd source was refused: %v", err)
	}
	password, ok := result.Lookup("password")
	if !ok || password.Value != "hunter2" || !password.Secret {
		t.Fatalf("password=%+v ok=%v", password, ok)
	}
}

// The empty string is a stated value, not an absence. A required setting stated
// as empty is present, so it resolves; a setting nobody stated is missing.
func TestResolveKeepsStatedEmptyApartFromAbsent(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.tuning", required("note", "std.text")),
	}
	// Stated as empty: resolves, with an empty value.
	result, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"note": ""}, settingsenv.Options{})
	if err != nil {
		t.Fatalf("a stated empty value was treated as absent: %v", err)
	}
	note, ok := result.Lookup("note")
	if !ok || note.Value != "" {
		t.Fatalf("note=%+v ok=%v", note, ok)
	}
	// Absent: refused, because the setting is required.
	_, err = settingsenv.Resolve(sheets, settingsenv.MapSource{}, settingsenv.Options{})
	if err == nil {
		t.Fatal("an absent required setting was accepted")
	}
}

// A source that reports Stated=false for a name is absent even when it also
// returns a text: Stated is the authority, not the text.
func TestResolveHonoursStatedOverText(t *testing.T) {
	sheets := []settingsenv.Sheet{sheet("app.tuning", required("note", "std.text"))}
	source := settingsenv.SourceFunc(func(string) (settingsenv.Value, bool) {
		return settingsenv.Value{Text: "ignored", Stated: false}, true
	})
	_, err := settingsenv.Resolve(sheets, source, settingsenv.Options{})
	if err == nil {
		t.Fatal("a value reported as unstated was read as present")
	}
}

// One sheet declared twice is a refusal: two declarations of one sheet would
// each claim to be the deployment's structure.
func TestResolveRefusesDuplicateSheet(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.tuning", required("a", "std.text")),
		sheet("app.tuning", required("b", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"a": "x", "b": "y"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a duplicated sheet was accepted")
	}
	if !strings.Contains(err.Error(), "declared twice") {
		t.Fatalf("error=%q", err)
	}
}

// One setting declared twice within a sheet is a refusal too.
func TestResolveRefusesDuplicateSetting(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.tuning", required("a", "std.text"), required("a", "std.integer")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"a": "x"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a duplicated setting was accepted")
	}
	if !strings.Contains(err.Error(), "declared twice") {
		t.Fatalf("error=%q", err)
	}
}

// A nil source is refused rather than read as a deployment that states nothing.
func TestResolveRefusesNilSource(t *testing.T) {
	_, err := settingsenv.Resolve(nil, nil, settingsenv.Options{})
	if err == nil {
		t.Fatal("a nil source was accepted")
	}
	if !strings.Contains(err.Error(), "no source") {
		t.Fatalf("error=%q", err)
	}
}

// An empty sheet list resolves to an empty result: a Workspace with no
// environment-owned settings has nothing to check, and that is not a failure.
func TestResolveWithNoSheetsIsEmpty(t *testing.T) {
	result, err := settingsenv.Resolve(nil, settingsenv.MapSource{}, settingsenv.Options{})
	if err != nil {
		t.Fatalf("an empty sheet list was refused: %v", err)
	}
	if len(result.Sheets) != 0 {
		t.Fatalf("sheets=%+v", result.Sheets)
	}
}

// A source that can enumerate its names lets the caller learn about values no
// sheet declares. The finding names the setting and never its value.
func TestResolveReportsUndeclaredValues(t *testing.T) {
	sheets := []settingsenv.Sheet{sheet("app.tuning", required("page_size", "std.integer"))}
	source := enumerableSource{
		values: map[string]string{"page_size": "50", "unrelated_token": "shhh"},
	}
	_, err := settingsenv.Resolve(sheets, source, settingsenv.Options{
		CollectUndeclared: true,
		DeclaredNames:     map[string]bool{"page_size": true},
	})
	if err == nil {
		t.Fatal("an undeclared value was accepted")
	}
	if !strings.Contains(err.Error(), "unrelated_token") {
		t.Fatalf("error=%q, want it to name the undeclared setting", err)
	}
	if strings.Contains(err.Error(), "shhh") {
		t.Fatal("the error contains a value")
	}
	// A declared name in the caller's map is not reported twice.
	if strings.Contains(err.Error(), "page_size") {
		t.Fatalf("a declared setting was reported as undeclared: %q", err)
	}
}

// enumerableSource is a Source that also exposes its names, which is what an
// undeclared-value check needs.
type enumerableSource struct {
	values map[string]string
}

func (s enumerableSource) Lookup(name string) (settingsenv.Value, bool) {
	text, ok := s.values[name]
	return settingsenv.Value{Text: text, Stated: ok}, ok
}

func (s enumerableSource) Names() []string {
	names := make([]string, 0, len(s.values))
	for name := range s.values {
		names = append(names, name)
	}
	return names
}

// Lookup on a Resolved value returns nothing for a name no sheet declared.
func TestLookupReturnsFalseForAnUnknownName(t *testing.T) {
	result, err := settingsenv.Resolve(
		[]settingsenv.Sheet{sheet("app.tuning", required("a", "std.text"))},
		settingsenv.MapSource{"a": "x"}, settingsenv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := result.Lookup("nosuch"); ok {
		t.Fatal("an unknown name resolved")
	}
}
