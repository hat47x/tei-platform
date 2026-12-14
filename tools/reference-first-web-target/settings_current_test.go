//go:build !tei_api_only

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/settingmaint"
	"tei/internal/settingsop"
)

// currentSheetPointer builds one operation-owned sheet with a required, an
// optional and a secret setting, so the tests can name real rows and rules.
func currentSheetPointer() *settingsop.Sheet {
	sheet := settingsop.Sheet{
		Sheet: "sales.stock_message",
		Mode:  settingsop.ReadModeInterval,
		Settings: []settingsop.Setting{
			{Name: "short", Type: "std.text", Initial: "在庫が足りません", HasInitial: true},
			{Name: "threshold", Type: "std.decimal", Required: true, Initial: "5", HasInitial: true},
			{Name: "api_key", Type: "std.text", Required: true, Secret: true},
		},
	}
	return &sheet
}

// currentMemoryStore records what the store holds, so the tests can name real
// current values.
type currentMemoryStore struct {
	values map[string]string
}

func (m *currentMemoryStore) Save(sheet core.CanonicalID, name string, value string) error {
	m.values[name] = value
	return nil
}

func (m *currentMemoryStore) Current(sheet core.CanonicalID, name string) (string, bool, error) {
	value, ok := m.values[name]
	return value, ok, nil
}

// currentServer builds a server with the sheet and the store attached.
func currentServer(t *testing.T, sheet *settingsop.Sheet, store settingmaint.Store) *webTargetServer {
	t.Helper()
	server := &webTargetServer{}
	if sheet != nil {
		withSettingMaintenance(sheet, store)(server)
	}
	return server
}

// A found row answers the store's current value; a missing row answers
// not-found, which means the design's initial value still applies.
func TestSettingsCurrentAnswersTheStoreState(t *testing.T) {
	store := &currentMemoryStore{values: map[string]string{"short": "在庫がわずかしかありません"}}
	server := currentServer(t, currentSheetPointer(), store)
	recorder := httptest.NewRecorder()
	server.handleSettingsCurrent(recorder, httptest.NewRequest(http.MethodGet, "/settings/current", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response settingsCurrentResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Sheet != "sales.stock_message" {
		t.Fatalf("sheet=%q", response.Sheet)
	}
	if len(response.Rows) != 3 {
		t.Fatalf("rows=%d, want 3", len(response.Rows))
	}
	if !response.Rows[0].Found || response.Rows[0].Value != "在庫がわずかしかありません" {
		t.Fatalf("row[0]=%+v", response.Rows[0])
	}
	if response.Rows[1].Found {
		t.Fatalf("row[1]=%+v, want not-found", response.Rows[1])
	}
}

// A secret row is reported as present without its value: the value would sit
// in a response body, which is the channel the design's secret rules forbade.
func TestSettingsCurrentNeverRevealsASecret(t *testing.T) {
	store := &currentMemoryStore{values: map[string]string{"api_key": "hunter2"}}
	server := currentServer(t, currentSheetPointer(), store)
	recorder := httptest.NewRecorder()
	server.handleSettingsCurrent(recorder, httptest.NewRequest(http.MethodGet, "/settings/current", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	var response settingsCurrentResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	secret := response.Rows[2]
	if !secret.Secret || !secret.Found {
		t.Fatalf("secret row=%+v, want found+secret", secret)
	}
	if secret.Value != "" {
		t.Fatalf("secret row carried a value=%q", secret.Value)
	}
	if strings.Contains(recorder.Body.String(), "hunter2") {
		t.Fatal("the secret leaked into the response body")
	}
}

// A store read failure fails the whole read: a partial answer would let a
// comparison proceed on half the sheet.
func TestSettingsCurrentFailsWholeOnAStoreError(t *testing.T) {
	server := currentServer(t, currentSheetPointer(), &failingCurrentStore{})
	recorder := httptest.NewRecorder()
	server.handleSettingsCurrent(recorder, httptest.NewRequest(http.MethodGet, "/settings/current", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "hunter2") || strings.Contains(recorder.Body.String(), "locked") {
		t.Fatal("the failure detail leaked into the response")
	}
}

// The route is registered when the sheet and the store both exist.
func TestSettingsCurrentRouteIsRegistered(t *testing.T) {
	server := currentServer(t, currentSheetPointer(), &currentMemoryStore{values: map[string]string{}})
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/settings/current", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// Without a store the route is not registered: a read with no store would
// answer nothing and call it current.
func TestSettingsCurrentRouteNeedsAStore(t *testing.T) {
	server := currentServer(t, currentSheetPointer(), nil)
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/settings/current", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", recorder.Code)
	}
}

// A non-GET request is refused.
func TestSettingsCurrentRefusesANonGetRequest(t *testing.T) {
	server := currentServer(t, currentSheetPointer(), &currentMemoryStore{values: map[string]string{}})
	recorder := httptest.NewRecorder()
	server.handleSettingsCurrent(recorder, httptest.NewRequest(http.MethodPost, "/settings/current", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d", recorder.Code)
	}
}

// The authority limits state the comparison read's own boundary: the design's
// initial values are served by the design view, and this read carries no
// freshness guarantee.
func TestSettingsCurrentStatesItsLimits(t *testing.T) {
	store := &currentMemoryStore{values: map[string]string{}}
	server := currentServer(t, currentSheetPointer(), store)
	recorder := httptest.NewRecorder()
	server.handleSettingsCurrent(recorder, httptest.NewRequest(http.MethodGet, "/settings/current", nil))
	var response settingsCurrentResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	joined := strings.Join(response.AuthorityLimits, "\n")
	for _, phrase := range []string{
		"the design's initial values are served by the design view",
		"no freshness guarantee",
		"without its value",
		"deployment-given",
	} {
		if !strings.Contains(joined, phrase) {
			t.Fatalf("limits=%q lack %q", joined, phrase)
		}
	}
}

// failingCurrentStore fails every read, so the whole-read failure can be named.
type failingCurrentStore struct{}

func (failingCurrentStore) Save(core.CanonicalID, string, string) error { return nil }

func (failingCurrentStore) Current(core.CanonicalID, string) (string, bool, error) {
	return "", false, &currentStoreError{message: "locked"}
}

type currentStoreError struct{ message string }

func (e *currentStoreError) Error() string { return e.message }
