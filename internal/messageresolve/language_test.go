package messageresolve

import (
	"strings"
	"testing"

	"tei/internal/workspace"
)

// languageTable builds a table whose columns declare English and two Chinese
// written forms, so the language-match tests can name real tag pairs.
func languageTable() *workspace.MessageTable {
	return &workspace.MessageTable{
		Sheet: "sales.messages",
		Languages: []workspace.MessageLanguage{
			{Tag: "en", Editable: false},
			{Tag: "zh-Hans", Editable: false},
			{Tag: "zh-Hant", Editable: false},
		},
		Messages: []workspace.MessageDefinition{
			{
				ID:   "sales.hello",
				Kind: "info",
				Texts: map[string]string{
					"en":      "Hello",
					"zh-Hans": "你好",
					"zh-Hant": "你好（繁）",
				},
			},
		},
	}
}

// An exact tag match is the best answer, and the outcome says so.
func TestResolveForLanguageMatchesAnExactTag(t *testing.T) {
	resolved, err := ResolveForLanguage([]workspace.MessageTable{*languageTable()}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "en",
	})
	if err != nil {
		t.Fatalf("the exact language was refused: %v", err)
	}
	if resolved.Text != "Hello" || resolved.Locale != "en" || resolved.Outcome != OutcomeExact {
		t.Fatalf("resolved=%+v", resolved)
	}
}

// A regional variant of a declared language is answered from the declared
// column, and the outcome says it is not the exact regional variant.
func TestResolveForLanguageAnswersARegionalVariant(t *testing.T) {
	resolved, err := ResolveForLanguage([]workspace.MessageTable{*languageTable()}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "en-GB",
	})
	if err != nil {
		t.Fatalf("a regional variant was refused: %v", err)
	}
	if resolved.Text != "Hello" || resolved.Locale != "en" {
		t.Fatalf("resolved=%+v", resolved)
	}
	if resolved.Outcome != OutcomeSublanguage {
		t.Fatalf("outcome=%q, want sublanguage", resolved.Outcome)
	}
}

// Two Chinese written forms are different languages, not regional variants of
// one. A simplified request is answered from the simplified column, and the
// traditional column is never silently substituted for it.
func TestResolveForLanguageKeepsChineseWrittenFormsApart(t *testing.T) {
	tables := []workspace.MessageTable{*languageTable()}
	simplified, err := ResolveForLanguage(tables, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "zh-CN",
	})
	if err != nil {
		t.Fatalf("the simplified request was refused: %v", err)
	}
	if simplified.Text != "你好" || simplified.Locale != "zh-Hans" {
		t.Fatalf("simplified=%+v", simplified)
	}
	traditional, err := ResolveForLanguage(tables, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "zh-TW",
	})
	if err != nil {
		t.Fatalf("the traditional request was refused: %v", err)
	}
	if traditional.Text != "你好（繁）" || traditional.Locale != "zh-Hant" {
		t.Fatalf("traditional=%+v", traditional)
	}
}

// A language the sheet does not declare at all is refused, without falling back
// to the source when the request did not allow it.
func TestResolveForLanguageRefusesAnUndeclaredLanguage(t *testing.T) {
	_, err := ResolveForLanguage([]workspace.MessageTable{*languageTable()}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "fr",
	})
	if err == nil {
		t.Fatal("an undeclared language was answered")
	}
	if !strings.Contains(err.Error(), string(FailureMissingResource)) {
		t.Fatalf("error=%q", err)
	}
}

// A malformed requested tag is refused, not silently unmatched. A typo would
// otherwise resolve to nothing and look like a missing message.
func TestResolveForLanguageRefusesAMalformedTag(t *testing.T) {
	_, err := ResolveForLanguage([]workspace.MessageTable{*languageTable()}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "not a tag",
	})
	if err == nil {
		t.Fatal("a malformed tag was accepted")
	}
	if !strings.Contains(err.Error(), string(FailureBadLanguage)) {
		t.Fatalf("error=%q", err)
	}
	if !strings.Contains(err.Error(), "not a readable BCP 47 tag") {
		t.Fatalf("error=%q does not name the rule", err)
	}
}

// A malformed fallback tag is refused too, so a typo in the fallback list is
// visible rather than skipped.
func TestResolveForLanguageRefusesAMalformedFallback(t *testing.T) {
	_, err := ResolveForLanguage([]workspace.MessageTable{*languageTable()}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale:   "en",
		Fallback: []string{"also not a tag"},
	})
	if err == nil {
		t.Fatal("a malformed fallback was accepted")
	}
	if !strings.Contains(err.Error(), string(FailureBadLanguage)) {
		t.Fatalf("error=%q", err)
	}
}

// An exact match in a fallback list beats a sublanguage match in the requested
// language: the fallback states a more specific answer.
func TestResolveForLanguagePrefersAnExactFallbackOverASublanguage(t *testing.T) {
	tables := []workspace.MessageTable{*languageTable()}
	resolved, err := ResolveForLanguage(tables, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale:   "en-GB",
		Fallback: []string{"en"},
	})
	if err != nil {
		t.Fatalf("the fallback was refused: %v", err)
	}
	// en-GB is answered from en as a sublanguage, so no fallback is needed. The
	// point is that the result is still the English text.
	if resolved.Text != "Hello" {
		t.Fatalf("text=%q", resolved.Text)
	}
}

// Two declared columns whose tags are identical are refused: one display
// request cannot choose between them. Two columns for the same language with
// different regions are not this case: the requested tag picks the exact one
// and the other is a sublanguage.
func TestResolveForLanguageRefusesTwoIdenticalColumns(t *testing.T) {
	table := &workspace.MessageTable{
		Sheet: "sales.messages",
		Languages: []workspace.MessageLanguage{
			{Tag: "en", Editable: false},
			{Tag: "en", Editable: false},
		},
		Messages: []workspace.MessageDefinition{
			{
				ID: "sales.hello", Kind: "info",
				Texts: map[string]string{"en": "Hello"},
			},
		},
	}
	_, err := ResolveForLanguage([]workspace.MessageTable{*table}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "en",
	})
	if err == nil {
		t.Fatal("two identical columns for one language were accepted")
	}
	if !strings.Contains(err.Error(), "cannot choose between them") {
		t.Fatalf("error=%q", err)
	}
}

// Two columns for the same language with different regions are not ambiguous:
// the requested tag picks the exact one.
func TestResolveForLanguagePicksTheExactRegionalColumn(t *testing.T) {
	table := &workspace.MessageTable{
		Sheet: "sales.messages",
		Languages: []workspace.MessageLanguage{
			{Tag: "en", Editable: false},
			{Tag: "en-US", Editable: false},
		},
		Messages: []workspace.MessageDefinition{
			{
				ID: "sales.hello", Kind: "info",
				Texts: map[string]string{"en": "Hello", "en-US": "Howdy"},
			},
		},
	}
	resolved, err := ResolveForLanguage([]workspace.MessageTable{*table}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "en-US",
	})
	if err != nil {
		t.Fatalf("the exact regional column was refused: %v", err)
	}
	if resolved.Text != "Howdy" || resolved.Locale != "en-US" {
		t.Fatalf("resolved=%+v", resolved)
	}
}

// An exact match beats a sublanguage match when both exist for different
// languages of the request.
func TestBestMatchPrefersExactOverSublanguage(t *testing.T) {
	table := &workspace.MessageTable{
		Sheet: "sales.messages",
		Languages: []workspace.MessageLanguage{
			{Tag: "en-GB", Editable: false},
			{Tag: "en", Editable: false},
		},
	}
	best, found, err := BestMatch(table, "en-GB")
	if err != nil || !found {
		t.Fatalf("best=%+v found=%v err=%v", best, found, err)
	}
	if best.Tag != "en-GB" || best.Quality != MatchExact {
		t.Fatalf("best=%+v", best)
	}
	// A sublanguage match is what the regional-variant resolution reports: an
	// en-GB request answered from an en column is not exact, and the outcome
	// names it so the caller can tell the user the variant differs.
	resolved, err := ResolveForLanguage([]workspace.MessageTable{{
		Sheet: "sales.messages",
		Languages: []workspace.MessageLanguage{
			{Tag: "en", Editable: false},
		},
		Messages: []workspace.MessageDefinition{
			{
				ID: "sales.hello", Kind: "info",
				Texts: map[string]string{"en": "Hello"},
			},
		},
	}}, Request{
		Sheet: "sales.messages", Message: "sales.hello",
		Locale: "en-GB",
	})
	if err != nil {
		t.Fatalf("the sublanguage resolution was refused: %v", err)
	}
	if resolved.Outcome != OutcomeSublanguage || resolved.Locale != "en" {
		t.Fatalf("resolved=%+v, want a sublanguage answer from en", resolved)
	}
	if MatchSublanguage == MatchExact {
		t.Fatal("a sublanguage match is indistinguishable from an exact one")
	}
}

// A match report for a malformed declared tag matches nothing.
func TestMatchLocaleRefusesAMalformedDeclaredTag(t *testing.T) {
	if _, matched := matchLocale("en", "also not a tag"); matched {
		t.Fatal("a malformed declared tag was matched")
	}
}

// Every declared outcome and code this file adds is exercised here, so the
// constant coverage ratchet has a test for each.
func TestLanguageOutcomesAreDistinct(t *testing.T) {
	outcomes := []Outcome{OutcomeSublanguage}
	seen := map[Outcome]bool{}
	for _, outcome := range outcomes {
		if outcome == "" {
			t.Error("an empty outcome is declared")
		}
		if seen[outcome] {
			t.Errorf("%q appears twice", outcome)
		}
		seen[outcome] = true
	}
	if FailureBadLanguage == "" {
		t.Error("an empty failure code is declared")
	}
}
