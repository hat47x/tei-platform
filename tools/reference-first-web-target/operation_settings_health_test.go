package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tei/internal/settingsop"
)

// healthServerWithOperationSettings builds a server whose health answer
// accounts for an operation-owned value.
func healthServerWithOperationSettings(t *testing.T, operation *operationSettings) *webTargetServer {
	t.Helper()
	server := &webTargetServer{operationSettings: operation}
	return server
}

// A Target with no operation-owned settings answers healthy, as before.
func TestHealthIsOKWithoutOperationSettings(t *testing.T) {
	server := healthServerWithOperationSettings(t, nil)
	recorder := httptest.NewRecorder()
	server.handleHealth(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "ok\n" {
		t.Fatalf("health response=%d %q", recorder.Code, recorder.Body.String())
	}
}

// A Target whose operation-owned value can be read answers healthy.
func TestHealthIsOKWhenOperationSettingsAreReadable(t *testing.T) {
	sheets := []settingsop.Sheet{
		operationSheet("sales.return_reason", settingsop.ReadModeInterval, time.Hour,
			settingsop.Setting{Name: "damaged", Type: "std.text", Required: true}),
	}
	operation, err := newOperationSettings(sheets, settingsop.MapStore{
		"sales.return_reason": {"damaged": "破損"},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := healthServerWithOperationSettings(t, operation)
	recorder := httptest.NewRecorder()
	server.handleHealth(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "ok\n" {
		t.Fatalf("health response=%d %q", recorder.Code, recorder.Body.String())
	}
}

// A Target whose operation-owned value the store can no longer supply does not
// answer healthy. Telling the caller it is healthy when its business answers
// would be computed from a value the design said must be current is the failure
// this check exists to prevent.
func TestHealthIsUnavailableWhenOperationSettingsCannotBeRead(t *testing.T) {
	sheets := []settingsop.Sheet{
		operationSheet("sales.return_reason", settingsop.ReadModeInterval, time.Hour,
			settingsop.Setting{Name: "damaged", Type: "std.text", Required: true}),
	}
	// The store holds no row for the required setting.
	operation, err := newOperationSettings(sheets, settingsop.MapStore{})
	if err != nil {
		t.Fatal(err)
	}
	server := healthServerWithOperationSettings(t, operation)
	recorder := httptest.NewRecorder()
	server.handleHealth(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("health response=%d %q, want %d", recorder.Code, recorder.Body.String(), http.StatusServiceUnavailable)
	}
	// The failure names the situation, not the value.
	if body := recorder.Body.String(); !strings.Contains(body, "operation settings unavailable") {
		t.Fatalf("health body=%q", body)
	}
}

// Immediate settings are read again even when two requests arrive within
// one clock tick. The health route must not report a previous success after
// a required setting has disappeared.
func TestHealthRereadsImmediateSettingsOnEveryRequest(t *testing.T) {
	sheets := []settingsop.Sheet{
		operationSheet("sales.return_reason", settingsop.ReadModeImmediate, 0,
			settingsop.Setting{Name: "damaged", Type: "std.text", Required: true}),
	}
	store := settingsop.MapStore{"sales.return_reason": {"damaged": "破損"}}
	operation, err := newOperationSettings(sheets, store)
	if err != nil {
		t.Fatal(err)
	}
	server := healthServerWithOperationSettings(t, operation)
	readHealth := func(want int) {
		t.Helper()
		recorder := httptest.NewRecorder()
		server.handleHealth(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if recorder.Code != want {
			t.Fatalf("health status=%d, want %d", recorder.Code, want)
		}
		if strings.Contains(recorder.Body.String(), "破損") {
			t.Fatal("health response included a setting value")
		}
	}
	readHealth(http.StatusOK)
	delete(store["sales.return_reason"], "damaged")
	readHealth(http.StatusServiceUnavailable)
	store["sales.return_reason"]["damaged"] = "破損"
	readHealth(http.StatusOK)
}

// The reader is attached through an option, so a Target that declares no
// operation-owned settings keeps the field nil and answers healthy.
func TestWithOperationSettingsAttachesTheReader(t *testing.T) {
	sheets := []settingsop.Sheet{
		operationSheet("sales.return_reason", settingsop.ReadModeInterval, time.Hour,
			settingsop.Setting{Name: "damaged", Type: "std.text", Required: true}),
	}
	operation, err := newOperationSettings(sheets, settingsop.MapStore{
		"sales.return_reason": {"damaged": "破損"},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := &webTargetServer{}
	withOperationSettings(operation)(server)
	if server.operationSettings == nil {
		t.Fatal("the reader was not attached")
	}
	value, ok := server.operationSettings.value("sales.return_reason", "damaged")
	if !ok || value != "破損" {
		t.Fatalf("value=%q ok=%v", value, ok)
	}
}
