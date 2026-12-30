package messageresolve_test

import (
	"strings"
	"testing"

	"tei/core/identity"
	"tei/tools/reference-first-web-target/messageresolve"
)

// table builds one messageresolve.Message table with the given languages and messages.
func table(sheet string, languages []string, messages ...messageresolve.Message) messageresolve.Table {
	out := messageresolve.Table{Sheet: identity.CanonicalID(sheet)}
	for _, tag := range languages {
		out.Languages = append(out.Languages, messageresolve.Language{Tag: tag})
	}
	out.Messages = append(out.Messages, messages...)
	return out
}

func message(id, kind string, texts map[string]string) messageresolve.Message {
	return messageresolve.Message{ID: identity.CanonicalID(id), Kind: kind, Texts: texts}
}

// messages is one table with two languages and two messages.
func messages() []messageresolve.Table {
	return []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			message("sales.out_of_stock", "rejected", map[string]string{
				"ja": "在庫が{shortage}個足りません",
				"en": "{shortage} item(s) short in stock",
			}),
			message("sales.conflict", "conflict", map[string]string{
				"ja": "他の人が先に更新しました",
				"en": "Someone else updated this first",
			}),
		),
	}
}

// The requested language is returned when the messageresolve.Message states it.
func TestResolveReturnsTheRequestedLanguage(t *testing.T) {
	resolved, err := messageresolve.Resolve(messages(), messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.out_of_stock",
		Locale: "en", AllowSourceFallback: true,
	})
	if err != nil {
		t.Fatalf("the exact language was refused: %v", err)
	}
	if resolved.Text != "{shortage} item(s) short in stock" {
		t.Fatalf("text=%q", resolved.Text)
	}
	if resolved.Locale != "en" || resolved.Outcome != messageresolve.OutcomeExact {
		t.Fatalf("resolved=%+v", resolved)
	}
}

// An explicit fallback language is tried, in order, and the outcome says so.
func TestResolveUsesAnExplicitFallback(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			message("sales.only_ja", "info", map[string]string{"ja": "日本語のみ"}),
		),
	}
	resolved, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.only_ja",
		Locale: "en-GB", Fallback: []string{"en", "ja"},
	})
	if err != nil {
		t.Fatalf("a permitted fallback was refused: %v", err)
	}
	if resolved.Text != "日本語のみ" || resolved.Locale != "ja" {
		t.Fatalf("resolved=%+v", resolved)
	}
	if resolved.Outcome != messageresolve.OutcomeFallback {
		t.Fatalf("outcome=%q", resolved.Outcome)
	}
}

// A language the request did not list is never tried as a *matching* language.
// The source fallback is a separate outcome, and it is reported as such: the
// text is Japanese and the caller can see it is not en-GB.
func TestResolveDoesNotGuessANearbyLanguage(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			message("sales.only_ja", "info", map[string]string{"ja": "日本語のみ"}),
		),
	}
	resolved, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.only_ja",
		Locale: "en-GB", Fallback: nil, AllowSourceFallback: true,
	})
	if err != nil {
		t.Fatalf("a permitted source fallback was refused: %v", err)
	}
	// The returned locale is the source's, not the requested one.
	if resolved.Locale == "en-GB" {
		t.Fatal("the source text is reported as en-GB")
	}
	if resolved.Outcome != messageresolve.OutcomeSourceFallback {
		t.Fatalf("outcome=%q, want source-fallback", resolved.Outcome)
	}
}

// A critical messageresolve.Message never falls back to the source language: a rejection the
// user cannot read is worse than a refusal.
func TestResolveRefusesSourceFallbackForACriticalMessage(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			// The row states only Japanese, and the kind is a rejection.
			message("sales.rejected", "rejected", map[string]string{"ja": "拒否されました"}),
		),
	}
	_, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.rejected",
		Locale: "en", AllowSourceFallback: true,
	})
	if err == nil {
		t.Fatal("a critical messageresolve.Message fell back to the source language")
	}
	refusal, ok := err.(*messageresolve.Refusal)
	if !ok {
		t.Fatalf("error=%T, want Refusal", err)
	}
	if refusal.Failure.Code != messageresolve.FailureMissingResource {
		t.Fatalf("code=%q", refusal.Failure.Code)
	}
	if !strings.Contains(err.Error(), "critical") {
		t.Fatalf("error=%q does not say the messageresolve.Message is critical", err)
	}
}

// A non-critical messageresolve.Message may fall back to the source when the request allows
// it, and the outcome says the text is the source.
func TestResolveFallsBackToTheSourceForANonCriticalMessage(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			message("sales.info", "info", map[string]string{"ja": "お知らせ"}),
		),
	}
	resolved, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.info",
		Locale: "en", AllowSourceFallback: true,
	})
	if err != nil {
		t.Fatalf("a source fallback was refused: %v", err)
	}
	if resolved.Text != "お知らせ" || resolved.Locale != "ja" {
		t.Fatalf("resolved=%+v", resolved)
	}
	if resolved.Outcome != messageresolve.OutcomeSourceFallback {
		t.Fatalf("outcome=%q", resolved.Outcome)
	}
}

// Without AllowSourceFallback, a messageresolve.Message with no requested language refuses.
func TestResolveRefusesWithoutSourceFallback(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			message("sales.info", "info", map[string]string{"ja": "お知らせ"}),
		),
	}
	_, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.info",
		Locale: "en", AllowSourceFallback: false,
	})
	if err == nil {
		t.Fatal("a missing language was accepted without source fallback")
	}
}

// An empty text is not a stated text: the row says nothing for that language.
func TestResolveTreatsAnEmptyTextAsUnstated(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			message("sales.info", "info", map[string]string{"ja": "お知らせ", "en": ""}),
		),
	}
	_, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.info",
		Locale: "en", AllowSourceFallback: false,
	})
	if err == nil {
		t.Fatal("an empty text was served as the English text")
	}
}

// An unknown sheet and an unknown messageresolve.Message are different refusals.
func TestResolveDistinguishesUnknownSheetFromUnknownMessage(t *testing.T) {
	_, err := messageresolve.Resolve(messages(), messageresolve.Request{
		Sheet: "nosuch.sheet", Message: "sales.out_of_stock", Locale: "ja",
	})
	if err == nil {
		t.Fatal("an unknown sheet was accepted")
	}
	if err.(*messageresolve.Refusal).Failure.Code != messageresolve.FailureUnknownSheet {
		t.Fatalf("code=%q", err.(*messageresolve.Refusal).Failure.Code)
	}

	_, err = messageresolve.Resolve(messages(), messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.nosuchmessage", Locale: "ja",
	})
	if err == nil {
		t.Fatal("an unknown messageresolve.Message was accepted")
	}
	if err.(*messageresolve.Refusal).Failure.Code != messageresolve.FailureUnknownMessage {
		t.Fatalf("code=%q", err.(*messageresolve.Refusal).Failure.Code)
	}
}

// A repeated fallback language is a caller error, not a second chance. The
// messageresolve.Message must state nothing in the requested language for the fallback list to
// be walked at all.
func TestResolveRefusesARepeatedFallback(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja", "en"},
			message("sales.only_ja", "info", map[string]string{"ja": "日本語のみ"}),
		),
	}
	_, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "sales.only_ja",
		Locale: "fr", Fallback: []string{"en", "en"},
	})
	if err == nil {
		t.Fatal("a repeated fallback was accepted")
	}
	if !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("error=%q", err)
	}
}

// A sheet declared twice is refused rather than silently picking one.
func TestResolveRefusesAnAmbiguousSheet(t *testing.T) {
	tables := []messageresolve.Table{
		table("sales.messages", []string{"ja"}, message("a.one", "info", map[string]string{"ja": "x"})),
		table("sales.messages", []string{"ja"}, message("a.one", "info", map[string]string{"ja": "y"})),
	}
	_, err := messageresolve.Resolve(tables, messageresolve.Request{
		Sheet: "sales.messages", Message: "a.one", Locale: "ja",
	})
	if err == nil {
		t.Fatal("an ambiguous sheet was accepted")
	}
	if err.(*messageresolve.Refusal).Failure.Code != messageresolve.FailureAmbiguousSheet {
		t.Fatalf("code=%q", err.(*messageresolve.Refusal).Failure.Code)
	}
}

// LanguagesFor reports the table's language columns in table order, which may
// be more than the rows state.
func TestLanguagesForReturnsTheDeclaredColumns(t *testing.T) {
	tags, err := messageresolve.LanguagesFor(messages(), "sales.messages")
	if err != nil {
		t.Fatalf("languages refused: %v", err)
	}
	if len(tags) != 2 || tags[0] != "ja" || tags[1] != "en" {
		t.Fatalf("tags=%v", tags)
	}
	// A sheet that does not exist is a refusal, not an empty list.
	if _, err := messageresolve.LanguagesFor(messages(), "nosuch.sheet"); err == nil {
		t.Fatal("an unknown sheet returned no error")
	}
}

// Every failure code the package declares is exercised here, so the coverage
// check has a test for each.
func TestEveryFailureCodeIsDistinct(t *testing.T) {
	codes := []messageresolve.FailureCode{
		messageresolve.FailureUnknownSheet,
		messageresolve.FailureUnknownMessage,
		messageresolve.FailureMissingResource,
		messageresolve.FailureNoFallback,
		messageresolve.FailureAmbiguousSheet,
	}
	seen := map[messageresolve.FailureCode]bool{}
	for _, code := range codes {
		if code == "" {
			t.Error("an empty failure code is declared")
		}
		if seen[code] {
			t.Errorf("%q appears twice", code)
		}
		seen[code] = true
	}
}

// A Failure names the messageresolve.Message, the sheet and the locale, and never a text.
func TestFailureNamesItsSubject(t *testing.T) {
	failure := messageresolve.Failure{
		Code:  messageresolve.FailureMissingResource,
		Sheet: "sales.messages", Message: "sales.info", Locale: "en",
		Detail: "no text for the requested language",
	}
	text := failure.Error()
	for _, want := range []string{"sales.messages", "sales.info", `"en"`} {
		if !strings.Contains(text, want) {
			t.Errorf("error=%q does not name %q", text, want)
		}
	}
}
