package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"tei/internal/core"
	"tei/tools/reference-first-web-target/messageresolve"
)

// The message-text route is where the delegated-text reader reaches a display.
//
// A message table can delegate a language column (`editable=text@ja`): the
// design states the initial text, an operator maintains the current one, and
// the runtime substitutes it. The route answers one display question — "what
// text should I show for this message, in this language?" — over the leaf
// declarations the startup input carried, so a frozen-World build that excludes
// the Workspace loader can still serve it.
//
// What the route does not do:
//
//   - It does not decide which language wins. ResolveForLanguage does, by BCP
//     47 matching; this handler passes the request through.
//   - It does not format. A text's placeholders are the caller's arguments.
//   - It does not expose texts for messages the sheet does not declare. An
//     unknown sheet or message is a refusal, not an empty answer.

// displayTextQuery is the query parameters the route reads.
type displayTextQuery struct {
	Sheet    string
	Message  string
	Locale   string
	Fallback []string
}

// displayTextResponse is the JSON answer.
//
// Delegated is true when the column that answered is one the design delegated.
// The caller can then tell "this text is the operator's current wording" apart
// from "this text is the design's wording" without a second request.
type displayTextResponse struct {
	Text      string   `json:"text"`
	Locale    string   `json:"locale"`
	Outcome   string   `json:"outcome"`
	Delegated bool     `json:"delegated"`
	Fallbacks []string `json:"fallbacks,omitempty"`
}

// handleDisplayText answers one display question for a message text.
//
// The store is optional: a Target with no store serves the design's texts, and
// the answer says so through Delegated=false.
func (s *webTargetServer) handleDisplayText(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := r.URL.Query()
	req := messageresolve.Request{
		Sheet:    core.CanonicalID(query.Get("sheet")),
		Message:  core.CanonicalID(query.Get("message")),
		Locale:   query.Get("locale"),
		Fallback: nonEmpty(strings.Split(query.Get("fallback"), ",")),
	}
	resolved, err := messageresolve.ResolveForLanguage(s.messageDeclarations, req)
	if err != nil {
		// The refusal names the reason (unknown sheet, unknown message, bad
		// language tag, no text). It never carries a value.
		status := http.StatusUnprocessableEntity
		if isDisplayTextNotFound(err) {
			status = http.StatusNotFound
		}
		http.Error(w, err.Error(), status)
		return
	}
	response := displayTextResponse{
		Text:      resolved.Text,
		Locale:    resolved.Locale,
		Outcome:   string(resolved.Outcome),
		Fallbacks: req.Fallback,
	}
	if s.delegatedTextStore != nil {
		if current, err := messageresolve.CurrentText(s.messageDeclarations, req.Sheet, req.Message, resolved.Locale, s.delegatedTextStore); err == nil {
			response.Delegated = current.IsDelegated
			if current.IsDelegated && current.Text != "" {
				// The operator's current wording replaces the design's initial
				// text for this language only.
				response.Text = current.Text
			}
		}
		// A store error does not fail the answer: the design's text is still a
		// truthful display. Reporting Delegated=false with the design text is
		// the honest degraded answer.
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(response); err != nil {
		http.Error(w, "encode display text", http.StatusInternalServerError)
	}
}

// isDisplayTextNotFound reports whether a refusal means "no such resource" —
// an unknown sheet or message — rather than "the request is malformed". The
// resolver returns *Failure for a request the design cannot answer.
func isDisplayTextNotFound(err error) bool {
	failure, ok := err.(*messageresolve.Failure)
	if !ok {
		return false
	}
	switch failure.Code {
	case messageresolve.FailureUnknownSheet, messageresolve.FailureUnknownMessage:
		return true
	}
	return false
}

// nonEmpty drops empty strings from a split query parameter.
func nonEmpty(values []string) []string {
	var out []string
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}
