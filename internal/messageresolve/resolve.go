// Package messageresolve reads one message's displayed text for a requested
// language, applying the design's fallback rules.
//
// internal/workspace keeps the message tables a Workspace declares: for each
// message, its display kind and one source text per language column. That is
// the *declaration*. It deliberately does not answer "what text does this user
// see", because the answer depends on the requested language and the fallback
// policy, which are runtime concerns.
//
// This package answers that question. It is the product-side counterpart of the
// read-only reference in reference/multilingual-resources, with the same
// decision rules but no modelref graph: a Workspace's message table already has
// its identities resolved.
//
// The rules it applies, in order:
//
//  1. If the requested language's text is stated, return it.
//  2. Otherwise try the explicit fallback languages, in order. A language the
//     request did not list is never tried: a tag that looks close (`en-GB` for
//     `en`, or `zh-Hant` for `zh-Hans`) is not the same language, and guessing
//     would put a wrong-language text on screen.
//  3. If the message is not critical and source fallback is allowed, return the
//     source text the design states for one of the declared columns.
//  4. Otherwise refuse, naming the message, the requested language and the
//     reason.
//
// What this package does not do:
//
//   - It does not parse or normalize language tags. Whether `en-GB` is a
//     well-formed tag, and whether it matches `en`, is the caller's language
//     contract. This package compares tags as the design wrote them.
//   - It does not read a current operational text or a translation store. It
//     resolves against the design's stated texts; a delegated column's current
//     value comes from the operation store (see internal/settingsop) or the
//     localization plugin.
//   - It does not format. Placeholder substitution belongs to the caller that
//     knows the argument values and their types.
package messageresolve

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/workspace"
)

// Request is one display request.
type Request struct {
	// Sheet names the message table. A Workspace may declare several.
	Sheet core.CanonicalID
	// Message is the message ID within the sheet.
	Message core.CanonicalID
	// Locale is the language the user asked for, as the design writes it.
	Locale string
	// Fallback is the ordered list of languages the design permits as
	// substitutes. An empty list means no substitution.
	Fallback []string
	// AllowSourceFallback permits returning the source text when no requested
	// or fallback language has a text. It must stay false for a critical
	// message: showing the source language instead of the requested one is a
	// different statement than showing the requested one.
	AllowSourceFallback bool
}

// Outcome is why a text was returned, or why none was.
type Outcome string

const (
	// OutcomeExact is the requested language.
	OutcomeExact Outcome = "exact"
	// OutcomeFallback is one of the explicit fallback languages.
	OutcomeFallback Outcome = "fallback"
	// OutcomeSourceFallback is the source text when no requested language was
	// available and the request allowed it.
	OutcomeSourceFallback Outcome = "source-fallback"
)

// FailureCode classifies why a text could not be resolved.
type FailureCode string

const (
	// FailureUnknownSheet is a sheet the Workspace does not declare.
	FailureUnknownSheet FailureCode = "unknown-sheet"
	// FailureUnknownMessage is a message the sheet does not declare.
	FailureUnknownMessage FailureCode = "unknown-message"
	// FailureMissingResource is a message whose row states no text for the
	// requested or any fallback language.
	FailureMissingResource FailureCode = "missing-resource"
	// FailureNoFallback is a critical message with no text in the requested
	// language and no permitted fallback. The caller must not substitute.
	FailureNoFallback FailureCode = "no-fallback"
	// FailureAmbiguousSheet is more than one table with the requested sheet
	// name, which the Load refuses; this code exists so a caller that built
	// tables by hand cannot silently pick one.
	FailureAmbiguousSheet FailureCode = "ambiguous-sheet"
	// FailureNotDelegated is a request for a delegated text of a column the
	// design did not delegate. The design's text is the only one there is;
	// asking the store for it would let an operator change a text the design
	// fixed.
	FailureNotDelegated FailureCode = "not-delegated"
	// FailureReadFailed is a store error on a delegated text. The caller must
	// not fall back to the design's initial text silently: the operator's
	// correction would be invisible, and the message shown would be the one the
	// operator replaced.
	FailureReadFailed FailureCode = "read-failed"
)

// Failure names why a text could not be resolved. It never carries a text.
type Failure struct {
	Code    FailureCode
	Sheet   core.CanonicalID
	Message core.CanonicalID
	Locale  string
	Detail  string
}

// Error renders one failure.
func (f Failure) Error() string {
	return fmt.Sprintf("%s: message %s in sheet %s, locale %q: %s", f.Code, f.Message, f.Sheet, f.Locale, f.Detail)
}

// Refusal is the error a caller receives when no text could be resolved.
type Refusal struct {
	Failure Failure
}

// Error renders the refusal.
func (r *Refusal) Error() string { return r.Failure.Error() }

// Resolved is one displayed text and how it was chosen.
type Resolved struct {
	Text string
	// Locale is the language the returned text is written in. It is not
	// necessarily the requested one.
	Locale string
	// Outcome says whether this is the requested language, an explicit
	// fallback, or the source.
	Outcome Outcome
}

// Resolve returns the text one display request should show.
//
// It reads only the declared texts. A delegated column's current value is not
// in the declaration, so a caller that wants the operator's current text must
// read it from the operation store and substitute it for the design's initial
// text before calling this function, keeping the same language key.
func Resolve(tables []workspace.MessageTable, req Request) (Resolved, error) {
	var table *workspace.MessageTable
	for i := range tables {
		if tables[i].Sheet != req.Sheet {
			continue
		}
		if table != nil {
			return Resolved{}, &Refusal{Failure: Failure{
				Code: FailureAmbiguousSheet, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
				Detail: "more than one message table declares this sheet",
			}}
		}
		table = &tables[i]
	}
	if table == nil {
		return Resolved{}, &Refusal{Failure: Failure{
			Code: FailureUnknownSheet, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
			Detail: "no message table declares this sheet",
		}}
	}
	var message *workspace.MessageDefinition
	for i := range table.Messages {
		if table.Messages[i].ID == req.Message {
			message = &table.Messages[i]
			break
		}
	}
	if message == nil {
		return Resolved{}, &Refusal{Failure: Failure{
			Code: FailureUnknownMessage, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
			Detail: "the message table declares no message with this ID",
		}}
	}

	// The requested language first.
	if text, ok := message.Texts[req.Locale]; ok && text != "" {
		return Resolved{Text: text, Locale: req.Locale, Outcome: OutcomeExact}, nil
	}
	// Then the explicit fallbacks, in order, each tried once.
	seen := map[string]bool{req.Locale: true}
	for _, locale := range req.Fallback {
		if seen[locale] {
			// A repeated fallback is a caller error; refuse rather than pick
			// one of the two positions.
			return Resolved{}, &Refusal{Failure: Failure{
				Code: FailureNoFallback, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
				Detail: fmt.Sprintf("fallback language %q appears more than once", locale),
			}}
		}
		seen[locale] = true
		if text, ok := message.Texts[locale]; ok && text != "" {
			return Resolved{Text: text, Locale: locale, Outcome: OutcomeFallback}, nil
		}
	}
	// A critical message must not fall back to a source the user did not ask
	// for, even when the request would otherwise allow it.
	if req.AllowSourceFallback && !isCritical(message.Kind) {
		// The source language is whatever the table declares first. That is a
		// design decision: the column order in the table states which language
		// the design treats as the source.
		for _, language := range table.Languages {
			text, ok := message.Texts[language.Tag]
			if !ok || text == "" {
				continue
			}
			return Resolved{Text: text, Locale: language.Tag, Outcome: OutcomeSourceFallback}, nil
		}
	}
	detail := "the message states no text for the requested language or any permitted fallback"
	if isCritical(message.Kind) {
		detail = "the message is critical, so the source language is not substituted for the requested one"
	}
	return Resolved{}, &Refusal{Failure: Failure{
		Code: FailureMissingResource, Sheet: req.Sheet, Message: req.Message, Locale: req.Locale,
		Detail: detail,
	}}
}

// isCritical reports whether a message kind must not be substituted across
// languages. A rejection, a conflict and a warning are statements the user acts
// on; showing one in a language they did not ask for would let them act on a
// sentence they may not read.
func isCritical(kind string) bool {
	switch strings.ToLower(kind) {
	case "rejected", "conflict", "warning", "error":
		return true
	}
	return false
}

// LanguagesFor returns the language tags one sheet declares, in table order. A
// caller that wants to offer a language switch reads this rather than guessing
// from the message rows, which may state fewer languages than the table has
// columns.
func LanguagesFor(tables []workspace.MessageTable, sheet core.CanonicalID) ([]string, error) {
	for i := range tables {
		if tables[i].Sheet != sheet {
			continue
		}
		tags := make([]string, 0, len(tables[i].Languages))
		for _, language := range tables[i].Languages {
			tags = append(tags, language.Tag)
		}
		return tags, nil
	}
	return nil, &Refusal{Failure: Failure{
		Code: FailureUnknownSheet, Sheet: sheet,
		Detail: "no message table declares this sheet",
	}}
}
