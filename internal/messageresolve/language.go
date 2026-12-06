package messageresolve

import (
	"fmt"
	"strings"

	"golang.org/x/text/language"
	"tei/internal/core"
	"tei/internal/workspace"
)

// This file adds language-tag matching: which declared column answers a
// requested language.
//
// resolve.go compares tags as the design wrote them, which is right for the
// *delegation* decision: the design named the column, so the column is what is
// delegated. A display request is a different question. A user asking for
// `en-GB` reads English, and the design's `en` column states English; refusing
// because the tags differ would show the user nothing they can read. At the
// same time, guessing across scripts would be wrong: a `zh-Hans` request must
// not be answered from a `zh-Hant` column, because the two are different
// written forms, not different spellings of the same one.
//
// This file matches a requested language against the declared columns using
// the BCP 47 rules x/text implements, and reports how close the match was:
//
//   - Exact: the tags are identical.
//   - Sublanguage: the requested tag extends the column's (en-GB → en), or the
//     column's extends the request (en → en-GB). The language is the same; the
//     region or variant may differ.
//   - None: the tags do not denote the same language. No column is offered.
//
// The same rule is applied to a fallback list, so a caller that permits `en` as
// a substitute for `en-GB` gets one consistent answer, not two vocabularies.

// MatchQuality says how closely a declared column matched a requested language.
type MatchQuality string

const (
	// MatchExact is the identical tag.
	MatchExact MatchQuality = "exact"
	// MatchSublanguage is a tag in the same language with a different region or
	// variant. The written language is the same.
	MatchSublanguage MatchQuality = "sublanguage"
)

// matchLocale reports the quality of the match between a requested language and
// one declared column tag, and whether they denote the same language at all.
//
// A malformed tag matches nothing: a design that writes a tag the parser cannot
// read has not stated a language, and serving a text from it would be a guess.
func matchLocale(requested, declared string) (MatchQuality, bool) {
	requestedTag, err := language.Parse(requested)
	if err != nil {
		return "", false
	}
	declaredTag, err := language.Parse(declared)
	if err != nil {
		return "", false
	}
	// x/text's matcher reports the index of the declared tag it chose and how
	// confident it is. Index 0 means the declared tag was chosen; confidence
	// No means the two do not denote the same language.
	matcher := language.NewMatcher([]language.Tag{declaredTag})
	_, index, confidence := matcher.Match(requestedTag)
	if index != 0 || confidence == language.No {
		return "", false
	}
	// The matcher's confidence for a regional variant is Exact, because the
	// language is the same. What separates an exact match from a sublanguage
	// one is the canonical form: identical tags are exact, tags that differ in
	// region or variant are not. Canonicalizing both here means en and en-GB
	// stay distinguishable while en-GB and en-GB stay one match.
	if requestedTag.String() == declaredTag.String() {
		return MatchExact, true
	}
	// Script differences are not sublanguages: zh-Hans and zh-Hant are
	// different written forms, and x/text reports them as a match because the
	// primary language is the same, so the script must be compared here.
	requestedScript, _ := requestedTag.Script()
	declaredScript, _ := declaredTag.Script()
	if requestedScript.String() != declaredScript.String() {
		return "", false
	}
	return MatchSublanguage, true
}

// MatchedColumn is one declared language column that answers a requested
// language, with how closely it matched.
type MatchedColumn struct {
	Tag     string
	Quality MatchQuality
	// Editable is true when the design delegated this column's text.
	Editable bool
}

// MatchLanguage returns the declared columns of one sheet that denote the same
// language as the request, best match first.
//
// An exact match sorts before a sublanguage one. Columns of the same quality
// keep the table's order, so the design's choice stays the tie-breaker.
func MatchLanguage(table *workspace.MessageTable, requested string) []MatchedColumn {
	if table == nil {
		return nil
	}
	var exact, sublanguage []MatchedColumn
	for _, column := range table.Languages {
		quality, matched := matchLocale(requested, column.Tag)
		if !matched {
			continue
		}
		entry := MatchedColumn{Tag: column.Tag, Quality: quality, Editable: column.Editable}
		if quality == MatchExact {
			exact = append(exact, entry)
		} else {
			sublanguage = append(sublanguage, entry)
		}
	}
	return append(exact, sublanguage...)
}

// BestMatch returns the one column that best answers a requested language, and
// whether any column does.
//
// An exact match wins over a sublanguage one. Two exact matches are refused:
// the design has two columns for the same language, and picking one would
// discard the other's text without a rule.
func BestMatch(table *workspace.MessageTable, requested string) (MatchedColumn, bool, error) {
	matches := MatchLanguage(table, requested)
	if len(matches) == 0 {
		return MatchedColumn{}, false, nil
	}
	if matches[0].Quality == MatchExact {
		for _, other := range matches[1:] {
			if other.Quality == MatchExact {
				return MatchedColumn{}, false, fmt.Errorf(
					"the design declares %d columns for language %q (%s and %s); one display request cannot choose between them",
					len(matches), requested, matches[0].Tag, other.Tag)
			}
		}
	}
	return matches[0], true, nil
}

// ResolveForLanguage resolves one display request, matching the requested
// language against the sheet's declared columns by BCP 47 rules.
//
// It is Resolve with language matching instead of tag comparison. The
// delegation, criticality and fallback rules are the same; only the question
// "does this column answer this request" changes.
func ResolveForLanguage(tables []workspace.MessageTable, req Request) (Resolved, error) {
	table, err := sheetTable(tables, req.Sheet)
	if err != nil {
		return Resolved{}, err
	}
	message, err := messageIn(table, req.Message)
	if err != nil {
		return Resolved{}, err
	}
	if !validRequestLanguage(req.Locale) {
		return Resolved{}, &Failure{
			Code: FailureBadLanguage, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
			Detail: fmt.Sprintf("the requested language %q is not a readable BCP 47 tag", req.Locale),
		}
	}
	// A malformed fallback is refused before any language is tried, so a typo in
	// the fallback list is visible rather than skipped when an earlier entry
	// happens to match.
	for _, fallback := range req.Fallback {
		if !validRequestLanguage(fallback) {
			return Resolved{}, &Failure{
				Code: FailureBadLanguage, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
				Detail: fmt.Sprintf("fallback language %q is not a readable BCP 47 tag", fallback),
			}
		}
	}
	// The requested language first, by tag match rather than by comparison.
	if best, found, err := bestColumnFor(table, req.Locale); err != nil {
		return Resolved{}, err
	} else if found {
		quality := best.Quality
		if text, ok := message.Texts[best.Tag]; ok && text != "" {
			outcome := OutcomeExact
			if quality == MatchSublanguage {
				outcome = OutcomeSublanguage
			}
			return Resolved{Text: text, Locale: best.Tag, Outcome: outcome}, nil
		}
	}
	// Then the explicit fallbacks, in order, each tried once.
	seen := map[string]bool{req.Locale: true}
	for _, fallback := range req.Fallback {
		if seen[fallback] {
			return Resolved{}, &Failure{
				Code: FailureNoFallback, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
				Detail: fmt.Sprintf("fallback language %q appears more than once", fallback),
			}
		}
		seen[fallback] = true
		if !validRequestLanguage(fallback) {
			return Resolved{}, &Failure{
				Code: FailureBadLanguage, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
				Detail: fmt.Sprintf("fallback language %q is not a readable BCP 47 tag", fallback),
			}
		}
		if best, found, err := bestColumnFor(table, fallback); err != nil {
			return Resolved{}, err
		} else if found {
			if text, ok := message.Texts[best.Tag]; ok && text != "" {
				outcome := OutcomeFallback
				if best.Quality == MatchSublanguage {
					outcome = OutcomeSublanguage
				}
				return Resolved{Text: text, Locale: best.Tag, Outcome: outcome}, nil
			}
		}
	}
	// A critical message must not fall back to a source the user did not ask
	// for, even when the request would otherwise allow it.
	if req.AllowSourceFallback && !isCritical(message.Kind) {
		for _, column := range table.Languages {
			if text, ok := message.Texts[column.Tag]; ok && text != "" {
				return Resolved{Text: text, Locale: column.Tag, Outcome: OutcomeSourceFallback}, nil
			}
		}
	}
	detail := "the message states no text for the requested language or any permitted fallback"
	if isCritical(message.Kind) {
		detail = "the message is critical, so the source language is not substituted for the requested one"
	}
	return Resolved{}, &Failure{
		Code: FailureMissingResource, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
		Detail: detail,
	}
}

// FailureBadLanguage is a requested or fallback language that is not a readable
// BCP 47 tag. Refusing it keeps a typo from silently resolving to nothing.
const FailureBadLanguage FailureCode = "bad-language"

// OutcomeSublanguage is a text whose language is the same as the requested one
// but whose region or variant differs (en-GB answered from an en column). The
// caller can tell the user the text is not the exact regional variant.
const OutcomeSublanguage Outcome = "sublanguage"

// validRequestLanguage reports whether a tag is readable BCP 47. The
// undetermined language is refused: it states no language at all.
func validRequestLanguage(tag string) bool {
	if strings.TrimSpace(tag) == "" {
		return false
	}
	parsed, err := language.Parse(tag)
	if err != nil {
		return false
	}
	return parsed.String() != "und"
}

// bestColumnFor finds the one declared column that best answers a requested
// language, refusing two exact matches for the same language.
func bestColumnFor(table *workspace.MessageTable, requested string) (MatchedColumn, bool, error) {
	best, found, err := BestMatch(table, requested)
	if err != nil {
		return MatchedColumn{}, false, err
	}
	return best, found, nil
}

// sheetTable returns the one table that declares a sheet, refusing an ambiguous
// or missing sheet. It is resolve.go's lookup, kept here so this file does not
// reach into resolve's internals.
func sheetTable(tables []workspace.MessageTable, sheet core.CanonicalID) (*workspace.MessageTable, error) {
	var table *workspace.MessageTable
	for i := range tables {
		if tables[i].Sheet != sheet {
			continue
		}
		if table != nil {
			return nil, &Failure{
				Code: FailureAmbiguousSheet, Sheet: sheet,
				Detail: "more than one message table declares this sheet",
			}
		}
		table = &tables[i]
	}
	if table == nil {
		return nil, &Failure{
			Code: FailureUnknownSheet, Sheet: sheet,
			Detail: "no message table declares this sheet",
		}
	}
	return table, nil
}

// messageIn returns the one message of a table that has an ID, refusing an
// unknown one.
func messageIn(table *workspace.MessageTable, message core.CanonicalID) (*workspace.MessageDefinition, error) {
	for i := range table.Messages {
		if table.Messages[i].ID == message {
			return &table.Messages[i], nil
		}
	}
	return nil, &Failure{
		Code: FailureUnknownMessage, Sheet: table.Sheet, Message: message,
		Detail: "the message table declares no message with this ID",
	}
}
