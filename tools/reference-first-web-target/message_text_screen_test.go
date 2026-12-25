//go:build !tei_api_only

package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/messagedecl"
)

// messageScreenTables is one leaf message table whose Japanese column the
// design delegated, with a placeholder contract both languages state.
func messageScreenTables() []messagedecl.Table {
	return []messagedecl.Table{
		{
			Sheet: "sales.messages",
			Languages: []messagedecl.Language{
				{Tag: "ja", Editable: true},
				{Tag: "en", Editable: false},
			},
			Messages: []messagedecl.Message{
				{
					ID:   "sales.out_of_stock",
					Kind: "rejected",
					Texts: map[string]string{
						"ja": "在庫が{shortage}個足りません",
						"en": "{shortage} item(s) short in stock",
					},
				},
			},
		},
	}
}

// messageMemoryStore records what the surface saved and approved.
type messageScreenStore struct {
	texts    map[string]string
	approved map[string]bool
	saves    int
}

func (m *messageScreenStore) SaveText(sheet, message core.CanonicalID, language string, text string) error {
	m.saves++
	m.texts[string(message)+"@"+language] = text
	m.approved[string(message)+"@"+language] = false
	return nil
}

func (m *messageScreenStore) Approve(sheet, message core.CanonicalID, language string) error {
	m.approved[string(message)+"@"+language] = true
	return nil
}

func (m *messageScreenStore) LookupText(sheet, message core.CanonicalID, language string) (string, bool, error) {
	value, ok := m.texts[string(message)+"@"+language]
	return value, ok, nil
}

// Approved implements the review-state read, so the surface's own read half
// matches what the artifact's own resolver (messageresolve) consults.
func (m *messageScreenStore) Approved(sheet, message core.CanonicalID, language string) (bool, bool, error) {
	approved, ok := m.approved[string(message)+"@"+language]
	return approved, ok, nil
}

// messageScreenServer builds a server with the surface attached. The store
// implements both halves: the read half (messageresolve.Store's LookupText and
// the review-state read) and the write half (SaveText/Approve).
func messageScreenServer(t *testing.T, store *messageScreenStore) *webTargetServer {
	t.Helper()
	server := &webTargetServer{}
	withMessageDeclarations(messageScreenTables())(server)
	if store != nil {
		withDelegatedTextStore(store)(server)
		withMessageTextStore(store)(server)
	}
	return server
}

// The surface renders the design text and the operator's current text per
// language column, marking the fixed column as the design's.
func TestMessageTextScreenRendersTheColumns(t *testing.T) {
	store := &messageScreenStore{texts: map[string]string{}, approved: map[string]bool{}}
	server := messageScreenServer(t, store)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/maintenance?sheet=sales.messages&message=sales.out_of_stock", nil)
	server.handleMessageTextMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, fragment := range []string{"在庫が{shortage}個足りません", "{shortage} item(s) short in stock", "この列の本文は設計のものです"} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("body lacks %q", fragment)
		}
	}
}

// A POST through the judgment stores an accepted save unapproved, and the page
// states that the display waits for the approval.
func TestMessageTextScreenStoresAnAcceptedSaveUnapproved(t *testing.T) {
	store := &messageScreenStore{texts: map[string]string{}, approved: map[string]bool{}}
	server := messageScreenServer(t, store)
	form := url.Values{
		"sheet":    {"sales.messages"},
		"message":  {"sales.out_of_stock"},
		"language": {"ja"},
		"text":     {"在庫が{shortage}個しか足りませんでした"},
		"action":   {"save"},
	}
	request := httptest.NewRequest(http.MethodPost, "/messages/maintenance", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.handleMessageTextMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if store.saves != 1 {
		t.Fatalf("saves=%d", store.saves)
	}
	if store.approved["sales.out_of_stock@ja"] {
		t.Fatal("the save landed approved")
	}
	if !strings.Contains(recorder.Body.String(), "未承認") {
		t.Fatalf("body=%q does not state the unapproved state", recorder.Body.String())
	}
}

// A save that breaks the placeholder contract never reaches the store, and the
// page names the dropped name without echoing the proposed text.
func TestMessageTextScreenRefusesAContractBreak(t *testing.T) {
	store := &messageScreenStore{texts: map[string]string{}, approved: map[string]bool{}}
	server := messageScreenServer(t, store)
	form := url.Values{
		"sheet":    {"sales.messages"},
		"message":  {"sales.out_of_stock"},
		"language": {"ja"},
		"text":     {"在庫が足りません"},
		"action":   {"save"},
	}
	request := httptest.NewRequest(http.MethodPost, "/messages/maintenance", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.handleMessageTextMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	if store.saves != 0 {
		t.Fatalf("saves=%d after a refusal, want 0", store.saves)
	}
	if !strings.Contains(recorder.Body.String(), "dropped: shortage") {
		t.Fatalf("body=%q does not name the dropped name", recorder.Body.String())
	}
}

// The approval action flips the review state through the store.
func TestMessageTextScreenApprovesASavedText(t *testing.T) {
	store := &messageScreenStore{
		texts:    map[string]string{"sales.out_of_stock@ja": "在庫が{shortage}個しか足りませんでした"},
		approved: map[string]bool{},
	}
	server := messageScreenServer(t, store)
	form := url.Values{
		"sheet":    {"sales.messages"},
		"message":  {"sales.out_of_stock"},
		"language": {"ja"},
		"action":   {"approve"},
	}
	request := httptest.NewRequest(http.MethodPost, "/messages/maintenance", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.handleMessageTextMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	if !store.approved["sales.out_of_stock@ja"] {
		t.Fatal("the approval did not flip the state")
	}
	if !strings.Contains(recorder.Body.String(), "承認しました") {
		t.Fatalf("body=%q does not state the approval", recorder.Body.String())
	}
}

// A store-less deployment renders the surface read-only.
func TestMessageTextScreenWithoutAStoreIsReadOnly(t *testing.T) {
	server := messageScreenServer(t, nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet,
		"/messages/maintenance?sheet=sales.messages&message=sales.out_of_stock", nil)
	server.handleMessageTextMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "<form") {
		t.Fatal("the read-only surface rendered a form")
	}
}
