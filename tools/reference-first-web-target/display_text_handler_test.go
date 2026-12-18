package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/messagedecl"
	"tei/tools/reference-first-web-target/messageresolve"
)

// displayTable is one leaf message table whose Japanese column the design
// delegated, so the tests can name a real delegated and a real fixed column.
func displayTable() []messagedecl.Table {
	return []messagedecl.Table{
		{
			Sheet: "sales.messages",
			Languages: []messagedecl.Language{
				{Tag: "ja", Editable: true},
				{Tag: "en", Editable: false},
			},
			Messages: []messagedecl.Message{
				{
					ID:   "sales.conflict",
					Kind: "conflict",
					Texts: map[string]string{
						"ja": "他の人が先に更新しました",
						"en": "Someone else updated this first",
					},
				},
			},
		},
	}
}

// emptyDisplayStore answers nothing: the operator has changed no text.
type emptyDisplayStore struct{}

func (emptyDisplayStore) LookupText(core.CanonicalID, core.CanonicalID, string) (string, bool, error) {
	return "", false, nil
}

// operatorDisplayStore answers the operator's current wording for one cell.
type operatorDisplayStore struct {
	sheet    string
	message  string
	language string
	text     string
}

func (s *operatorDisplayStore) LookupText(sheet, message core.CanonicalID, language string) (string, bool, error) {
	if string(sheet) == s.sheet && string(message) == s.message && language == s.language {
		return s.text, true, nil
	}
	return "", false, nil
}

// displayServer builds a server that serves the display-text route. A nil
// store interface means the handler runs without a store at all.
func displayServer(t *testing.T, tables []messagedecl.Table, store messageresolve.Store) *webTargetServer {
	t.Helper()
	server := &webTargetServer{messageDeclarations: tables}
	if store != nil {
		withDelegatedTextStore(store)(server)
	}
	return server
}

// A request for a declared message answers with the design's text, and the
// answer says the column is not the operator's.
func TestDisplayTextAnswersTheDesignText(t *testing.T) {
	server := displayServer(t, displayTable(), nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/text?sheet=sales.messages&message=sales.conflict&locale=en", nil)
	server.handleDisplayText(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response displayTextResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Text != "Someone else updated this first" || response.Locale != "en" {
		t.Fatalf("response=%+v", response)
	}
	if response.Delegated {
		t.Fatal("a fixed column was reported as delegated")
	}
}

// A regional variant resolves by language matching, and the outcome says it is
// not the exact regional variant.
func TestDisplayTextAnswersARegionalVariant(t *testing.T) {
	server := displayServer(t, displayTable(), nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/text?sheet=sales.messages&message=sales.conflict&locale=en-GB", nil)
	server.handleDisplayText(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response displayTextResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Text != "Someone else updated this first" || response.Outcome != "sublanguage" {
		t.Fatalf("response=%+v", response)
	}
}

// An unknown message is a 404 that names the message, not an empty answer.
func TestDisplayTextRefusesAnUnknownMessage(t *testing.T) {
	server := displayServer(t, displayTable(), nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/text?sheet=sales.messages&message=nosuch.message&locale=en", nil)
	server.handleDisplayText(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "nosuch.message") {
		t.Fatalf("body=%q does not name the message", recorder.Body.String())
	}
}

// A malformed language tag is refused, not silently unmatched.
func TestDisplayTextRefusesAMalformedLocale(t *testing.T) {
	server := displayServer(t, displayTable(), nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/text?sheet=sales.messages&message=sales.conflict&locale=not-a-tag", nil)
	server.handleDisplayText(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// A non-GET request is refused.
func TestDisplayTextRefusesANonGetRequest(t *testing.T) {
	server := displayServer(t, displayTable(), nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost,
		"/messages/text?sheet=sales.messages&message=sales.conflict&locale=en", nil)
	server.handleDisplayText(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d", recorder.Code)
	}
}

// The route is registered, so a deployment that serves the handler reaches it.
func TestDisplayTextRouteIsRegistered(t *testing.T) {
	server := displayServer(t, displayTable(), nil)
	handler := server.Handler()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/text?sheet=sales.messages&message=sales.conflict&locale=ja", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response displayTextResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Text != "他の人が先に更新しました" {
		t.Fatalf("text=%q", response.Text)
	}
	// The Japanese column is the delegated one, and no store is attached, so
	// the answer is the design's initial text and the delegation flag stays
	// false (no store means nothing is the operator's).
	if response.Delegated {
		t.Fatal("a no-store answer was reported as the operator's")
	}
}

// A store that holds the operator's current wording replaces the design's
// initial text for the delegated language only.
func TestDisplayTextSubstitutesTheOperatorTextForTheDelegatedLanguage(t *testing.T) {
	store := &operatorDisplayStore{
		sheet: "sales.messages", message: "sales.conflict", language: "ja",
		text: "先に更新した人がいます",
	}
	server := displayServer(t, displayTable(), store)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/text?sheet=sales.messages&message=sales.conflict&locale=ja", nil)
	server.handleDisplayText(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response displayTextResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Text != "先に更新した人がいます" {
		t.Fatalf("text=%q, want the operator's wording", response.Text)
	}
	if !response.Delegated {
		t.Fatal("the delegated column was not reported as delegated")
	}
	// The design-fixed English column is not substituted, even though the store
	// only answers for the Japanese cell: the fixed language's text is the
	// design's.
	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet,
		"/messages/text?sheet=sales.messages&message=sales.conflict&locale=en", nil)
	server.handleDisplayText(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Text != "Someone else updated this first" || response.Delegated {
		t.Fatalf("response=%+v, want the design's fixed English text", response)
	}
}
