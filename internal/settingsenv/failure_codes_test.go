package settingsenv_test

// The failure codes a resolve reports, pinned by the constant each caller
// branches on rather than by a copy of its text.
//
// A failure code is a contract: a caller decides from it whether to stop the
// deployment, ask the operator for a missing value, or refuse a secret stated
// in the wrong place. TestExportedStringConstantsHaveATestOrAnEntry asks that
// every declared word be named by a test. Naming the constant here means a
// rename in resolve.go fails at this test instead of reaching a caller as an
// unexplained code.
//
// The tests reach each code through Resolve, the package's public entry, and
// assert the word the contract states for it.

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/settingsenv"
	"tei/internal/syntax"
)

// A required setting the deployment does not state is reported with the code
// the caller branches on to ask the operator for a value.
func TestAMissingRequiredValueCarriesItsOwnCode(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", required("url", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a deployment missing its required value was accepted")
	}
	// The code is the declared word, and the report carries it.
	if got := settingsenv.FailureMissingRequired; string(got) != "missing-required" {
		t.Fatalf("FailureMissingRequired=%q", got)
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureMissingRequired)) {
		t.Fatalf("the report does not carry FailureMissingRequired: %v", err)
	}
}

// A setting declared twice in one sheet is reported with FailureDuplicate, so a
// caller can tell an authoring mistake from a missing deployment value.
func TestADuplicateSettingCarriesItsOwnCode(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("app.tuning", required("a", "std.text"), required("a", "std.integer")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"a": "x"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a duplicated setting was accepted")
	}
	if got := settingsenv.FailureDuplicate; string(got) != "duplicate" {
		t.Fatalf("FailureDuplicate=%q", got)
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureDuplicate)) {
		t.Fatalf("the report does not carry FailureDuplicate: %v", err)
	}
}

// A secret stated in a source the resolver was not told to trust is refused
// with FailureSecretStatedNonSecretly: the value arrived, but not the way the
// declaration permits a secret to arrive.
func TestASecretFromAPlainSourceCarriesItsOwnCode(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", secret("password", "std.text")),
	}
	_, err := settingsenv.Resolve(sheets, settingsenv.MapSource{"password": "hunter2"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a secret from a plain source was accepted")
	}
	if got := settingsenv.FailureSecretStatedNonSecretly; string(got) != "secret-stated-non-secretly" {
		t.Fatalf("FailureSecretStatedNonSecretly=%q", got)
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureSecretStatedNonSecretly)) {
		t.Fatalf("the report does not carry FailureSecretStatedNonSecretly: %v", err)
	}
}

// A value the deployment states for a name no sheet declares is a finding a
// caller reports, not a reason to stop: FailureUndeclared separates it from the
// failures that stop a deployment.
func TestAnUndeclaredValueCarriesItsOwnCode(t *testing.T) {
	sheets := []settingsenv.Sheet{
		sheet("order_entry.connection", required("url", "std.text")),
	}
	// An undeclared name is a finding only when the source can enumerate what
	// it holds; a source that cannot answer names has nothing to compare.
	source := enumerableSource{
		values: map[string]string{"url": "x", "unknown": "y"},
	}
	_, err := settingsenv.Resolve(sheets, source, settingsenv.Options{
		CollectUndeclared: true,
		DeclaredNames:     map[string]bool{"url": true},
	})
	if err == nil {
		t.Fatal("an undeclared value was accepted silently")
	}
	if got := settingsenv.FailureUndeclared; string(got) != "undeclared" {
		t.Fatalf("FailureUndeclared=%q", got)
	}
	if !strings.Contains(err.Error(), string(settingsenv.FailureUndeclared)) {
		t.Fatalf("the report does not carry FailureUndeclared: %v", err)
	}
}

// The four codes must stay distinct: a caller branches on them, so two codes
// that share a word would make two different answers indistinguishable.
func TestTheFailureCodesStayDistinct(t *testing.T) {
	codes := []settingsenv.FailureCode{
		settingsenv.FailureMissingRequired,
		settingsenv.FailureDuplicate,
		settingsenv.FailureSecretStatedNonSecretly,
		settingsenv.FailureUndeclared,
	}
	seen := map[string]bool{}
	for _, code := range codes {
		word := string(code)
		if seen[word] {
			t.Fatalf("two failure codes share the word %q", word)
		}
		seen[word] = true
	}
}

// The message-table column words are what a table author writes as a header.
// Pinning them keeps a rename from silently changing what an author spells.
func TestTheMessageTableColumnWordsAreTheOnesAnAuthorWrites(t *testing.T) {
	if got := string(syntax.MessageColumnKind); got != "kind" {
		t.Fatalf("kind column=%q", got)
	}
	if got := string(syntax.MessageColumnText); got != "text" {
		t.Fatalf("text column=%q", got)
	}
	// A message row carries two different parts, so the two columns must not
	// share a word.
	if syntax.MessageColumnKind == syntax.MessageColumnText {
		t.Fatal("the kind and text columns share a word")
	}
	// The kind column is not the canonical id column the table also carries.
	if core.CanonicalID(syntax.MessageColumnKind) == core.CanonicalID(syntax.MessageColumnID) {
		t.Fatal("the kind column is spelled like the id column")
	}
}
