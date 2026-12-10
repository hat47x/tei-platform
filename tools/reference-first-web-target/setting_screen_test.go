//go:build !tei_api_only

package main

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/settingmaint"
	"tei/internal/settingsop"
)

// screenSheet is one operation-owned sheet with a required, an optional and a
// secret setting, so the tests can name real rows and rules.
func screenSheet() settingsop.Sheet {
	return settingsop.Sheet{
		Sheet: "sales.stock_message",
		Mode:  settingsop.ReadModeInterval,
		Settings: []settingsop.Setting{
			{Name: "short", Type: "std.text", Initial: "在庫が足りません", HasInitial: true},
			{Name: "threshold", Type: "std.decimal", Required: true, Initial: "5", HasInitial: true},
			{Name: "api_key", Type: "std.text", Required: true, Secret: true},
		},
	}
}

// screenMemoryStore records what the screen saved, so the tests can prove the
// judgment stood between the form and the store.
type screenMemoryStore struct {
	values map[string]string
	saves  int
}

func (m *screenMemoryStore) Save(sheet core.CanonicalID, name string, value string) error {
	m.saves++
	m.values[name] = value
	return nil
}

func (m *screenMemoryStore) Current(sheet core.CanonicalID, name string) (string, bool, error) {
	value, ok := m.values[name]
	return value, ok, nil
}

// screenServer builds a server with the screen attached. A nil store means the
// read-only screen.
func screenServer(t *testing.T, store settingmaint.Store) *webTargetServer {
	t.Helper()
	sheet := screenSheet()
	server := &webTargetServer{}
	withSettingMaintenance(&sheet, store)(server)
	return server
}

// The screen renders the declared rows with the current and the initial values
// side by side, and marks the secret so no input is rendered for it.
func TestSettingScreenRendersTheDeclaredRows(t *testing.T) {
	store := &screenMemoryStore{values: map[string]string{"short": "在庫がわずかしかありません"}}
	server := screenServer(t, store)
	recorder := httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, httptest.NewRequest(http.MethodGet, "/settings/maintenance", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, fragment := range []string{"short", "threshold", "api_key", "在庫がわずかしかありません", "在庫が足りません", "この値は画面から書けません"} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("body lacks %q", fragment)
		}
	}
}

// A POST through the judgment stores an accepted value and re-renders with the
// outcome.
func TestSettingScreenStoresAnAcceptedSave(t *testing.T) {
	store := &screenMemoryStore{values: map[string]string{}}
	server := screenServer(t, store)
	form := url.Values{"name": {"short"}, "value": {"在庫がわずかしかありません"}}
	request := httptest.NewRequest(http.MethodPost, "/settings/maintenance", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if store.saves != 1 || store.values["short"] != "在庫がわずかしかありません" {
		t.Fatalf("saves=%d values=%v", store.saves, store.values)
	}
	if !strings.Contains(recorder.Body.String(), "保存しました") {
		t.Fatalf("body=%q does not state the acceptance", recorder.Body.String())
	}
}

// An absent or ambiguous POST field must not be treated as an explicit
// request to store empty text. Query parameters cannot supply write inputs.
func TestSettingScreenRequiresExplicitPostFields(t *testing.T) {
	for _, tc := range []struct {
		name, query, body string
	}{
		{name: "missing-value", body: "name=short"},
		{name: "missing-name", body: "value=new"},
		{name: "empty-name", body: "name=&value=new"},
		{name: "duplicate-name", body: "name=short&name=short&value=new"},
		{name: "duplicate-value", body: "name=short&value=&value=new"},
		{name: "query-only", query: "?name=short&value=new"},
		{name: "query-supplies-value", query: "?value=new", body: "name=short"},
		{name: "query-supplies-name", query: "?name=short", body: "value=new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &screenMemoryStore{values: map[string]string{"short": "old"}}
			server := screenServer(t, store)
			request := httptest.NewRequest(http.MethodPost, "/settings/maintenance"+tc.query, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			recorder := httptest.NewRecorder()
			server.handleSettingMaintenance(recorder, request)
			if recorder.Code != http.StatusBadRequest || store.saves != 0 || store.values["short"] != "old" {
				t.Fatalf("invalid form changed store or returned wrong status: status=%d saves=%d", recorder.Code, store.saves)
			}
		})
	}
	// The actual form may explicitly submit an empty optional value. A
	// conflicting query parameter must not override that submitted value.
	store := &screenMemoryStore{values: map[string]string{"short": "old"}}
	server := screenServer(t, store)
	request := httptest.NewRequest(http.MethodPost, "/settings/maintenance?value=ignored", strings.NewReader("name=short&value="))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, request)
	value, found := store.values["short"]
	if recorder.Code != http.StatusOK || store.saves != 1 || !found || value != "" ||
		!strings.Contains(recorder.Body.String(), "保存しました") {
		t.Fatalf("explicit empty value was not saved: status=%d saves=%d found=%v", recorder.Code, store.saves, found)
	}
}

// A save that breaks a rule never reaches the store, and the page states the
// rule without echoing the value.
func TestSettingScreenRefusesWithoutEchoingTheValue(t *testing.T) {
	store := &screenMemoryStore{values: map[string]string{}}
	server := screenServer(t, store)
	form := url.Values{"name": {"threshold"}, "value": {"   "}}
	request := httptest.NewRequest(http.MethodPost, "/settings/maintenance", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	if store.saves != 0 {
		t.Fatalf("saves=%d after a refusal, want 0", store.saves)
	}
	if !strings.Contains(recorder.Body.String(), "保存できませんでした") {
		t.Fatalf("body=%q does not state the refusal", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "cannot be emptied") {
		t.Fatalf("body=%q does not name the rule", recorder.Body.String())
	}
	// The value must not be echoed into the page.
	if strings.Contains(recorder.Body.String(), "   ") {
		// The whitespace value is the refused one; the body renders the store's
		// current values, not the refused proposal.
		t.Fatal("the refused value was echoed into the page")
	}
}

// A secret save is refused, and the secret never reaches the store or the page.
func TestSettingScreenNeverStoresASecret(t *testing.T) {
	store := &screenMemoryStore{values: map[string]string{}}
	server := screenServer(t, store)
	form := url.Values{"name": {"api_key"}, "value": {"hunter2"}}
	request := httptest.NewRequest(http.MethodPost, "/settings/maintenance", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	if store.saves != 0 {
		t.Fatalf("saves=%d after a secret save, want 0", store.saves)
	}
	if strings.Contains(recorder.Body.String(), "hunter2") {
		t.Fatal("the secret was echoed into the page")
	}
}

// A previously supplied secret must not be rendered in a GET or a POST response.
func TestSettingScreenNeverDisclosesAStoredSecret(t *testing.T) {
	const secret = "synthetic-stored-secret"
	store := &screenMemoryStore{values: map[string]string{"api_key": secret}}
	server := screenServer(t, store)
	form := url.Values{"name": {"short"}, "value": {"updated"}}
	post := httptest.NewRequest(http.MethodPost, "/settings/maintenance", strings.NewReader(form.Encode()))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/settings/maintenance", nil),
		post,
	} {
		recorder := httptest.NewRecorder()
		server.handleSettingMaintenance(recorder, request)
		body := recorder.Body.String()
		if recorder.Code != http.StatusOK || strings.Contains(body, secret) || !strings.Contains(body, "設定済み・非開示") {
			t.Fatalf("%s: secret presence or non-disclosure contract failed (status=%d)", request.Method, recorder.Code)
		}
	}
	if store.values["api_key"] != secret {
		t.Fatal("the unrelated save changed the stored secret")
	}
}

// A failed read is neither a missing row nor a successful read of empty text.
func TestSettingScreenReportsReadFailuresWithoutStoreDetails(t *testing.T) {
	const marker = "synthetic-private-store-detail"
	var logs bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(oldWriter) })
	store := settingmaint.StoreFunc{
		CurrentFunc: func(_ core.CanonicalID, name string) (string, bool, error) {
			if name == "threshold" || name == "api_key" {
				return marker, true, errors.New(marker)
			}
			return "", true, nil
		},
	}
	server := screenServer(t, store)
	recorder := httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, httptest.NewRequest(http.MethodGet, "/settings/maintenance", nil))
	body := recorder.Body.String()
	if recorder.Code != http.StatusServiceUnavailable || strings.Count(body, "（読取り失敗）") != 2 || strings.Contains(body, "（未設定）") {
		t.Fatalf("failed read response: status=%d", recorder.Code)
	}
	if strings.Contains(body, marker) || strings.Contains(logs.String(), marker) || !strings.Contains(logs.String(), "2 current value read(s) failed") {
		t.Fatal("read failure details were disclosed or the failure was not logged")
	}
	if !strings.Contains(body, `name="name" value="short"`) || strings.Contains(body, `name="name" value="threshold"`) {
		t.Fatal("the unreadable row was not distinguished from the editable row")
	}
}

// An error from Save does not establish whether the store applied the write.
func TestSettingScreenReportsUnconfirmedSaveOutcome(t *testing.T) {
	const marker = "synthetic-private-save-detail"
	var logs bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(oldWriter) })
	for _, applied := range []bool{false, true} {
		name := "before-write"
		if applied {
			name = "after-write"
		}
		t.Run(name, func(t *testing.T) {
			current := "old"
			writes := 0
			store := settingmaint.StoreFunc{
				SaveFunc: func(_ core.CanonicalID, _ string, value string) error {
					writes++
					if applied {
						current = value
					}
					return errors.New(marker)
				},
				CurrentFunc: func(_ core.CanonicalID, name string) (string, bool, error) {
					if name == "short" {
						return current, true, nil
					}
					return "", false, nil
				},
			}
			server := screenServer(t, store)
			form := url.Values{"name": {"short"}, "value": {"new"}}
			request := httptest.NewRequest(http.MethodPost, "/settings/maintenance", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			recorder := httptest.NewRecorder()
			server.handleSettingMaintenance(recorder, request)
			body := recorder.Body.String()
			if recorder.Code != http.StatusInternalServerError || !strings.Contains(body, "保存結果を確認できませんでした") || strings.Contains(body, "保存されていません") || strings.Contains(body, "保存しました") {
				t.Fatalf("unconfirmed save response: status=%d", recorder.Code)
			}
			want := "old"
			if applied {
				want = "new"
			}
			if writes != 1 || current != want || !strings.Contains(body, `value="`+want+`"`) {
				t.Fatal("current value or write count differs from independent expectation")
			}
			if strings.Contains(body, marker) || strings.Contains(logs.String(), marker) {
				t.Fatal("save failure details were disclosed")
			}
		})
	}
}

// A failure to refresh the page after a known save outcome must not turn
// that outcome into an HTTP failure that might trigger another save.
func TestSettingScreenKeepsKnownSaveOutcomeOnReadFailure(t *testing.T) {
	for _, tc := range []struct {
		name, field, value, message string
		writes                      int
	}{
		{name: "accepted", field: "short", value: "new", message: "保存しました", writes: 1},
		{name: "refused", field: "threshold", value: "", message: "保存できませんでした", writes: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := "old"
			writes := 0
			store := settingmaint.StoreFunc{
				SaveFunc: func(_ core.CanonicalID, _ string, value string) error {
					writes++
					current = value
					return nil
				},
				CurrentFunc: func(_ core.CanonicalID, _ string) (string, bool, error) {
					return "", false, errors.New("synthetic-refresh-failure")
				},
			}
			server := screenServer(t, store)
			form := url.Values{"name": {tc.field}, "value": {tc.value}}
			request := httptest.NewRequest(http.MethodPost, "/settings/maintenance", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			recorder := httptest.NewRecorder()
			server.handleSettingMaintenance(recorder, request)
			body := recorder.Body.String()
			if recorder.Code != http.StatusOK || !strings.Contains(body, tc.message) || strings.Count(body, "（読取り失敗）") != 3 {
				t.Fatalf("known save outcome lost: status=%d", recorder.Code)
			}
			want := "old"
			if tc.writes != 0 {
				want = tc.value
			}
			if writes != tc.writes || current != want || strings.Contains(body, "<form") || !strings.Contains(body, "現在値を再取得") {
				t.Fatal("write count, independent value, or refresh affordance differs from expectation")
			}
			// Following the existing GET link must not issue another save.
			recorder = httptest.NewRecorder()
			server.handleSettingMaintenance(recorder, httptest.NewRequest(http.MethodGet, "/settings/maintenance", nil))
			if recorder.Code != http.StatusServiceUnavailable || writes != tc.writes {
				t.Fatal("refresh concealed the read failure or issued another save")
			}
		})
	}
}

// A store-less deployment renders the screen read-only: the rows are visible,
// the forms are gone, and a POST states that nothing was saved.
func TestSettingScreenWithoutAStoreIsReadOnly(t *testing.T) {
	server := screenServer(t, nil)
	recorder := httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, httptest.NewRequest(http.MethodGet, "/settings/maintenance", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "閲覧のみ") {
		t.Fatalf("body=%q does not state the read-only mode", body)
	}
	for _, fragment := range []string{"short", "threshold", "api_key", "在庫が足りません", "（未取得）"} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("read-only screen lacks %q", fragment)
		}
	}
	if strings.Contains(body, "（未設定）") {
		t.Fatal("the screen treated an unobserved store as a missing row")
	}
	// No form is rendered, because saving would be a lie.
	if strings.Contains(body, "<form") {
		t.Fatal("the read-only screen rendered a form")
	}
	form := url.Values{"name": {"short"}, "value": {"任意"}}
	request := httptest.NewRequest(http.MethodPost, "/settings/maintenance", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder = httptest.NewRecorder()
	server.handleSettingMaintenance(recorder, request)
	if !strings.Contains(recorder.Body.String(), "保存しませんでした") {
		t.Fatalf("body=%q does not state the no-store outcome", recorder.Body.String())
	}
}

// The route is registered when a sheet is declared and answers through the
// handler.
func TestSettingScreenRouteIsRegistered(t *testing.T) {
	server := screenServer(t, &screenMemoryStore{values: map[string]string{}})
	handler := server.Handler()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/settings/maintenance", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
}

// The route is not registered when no sheet is declared: a screen for nothing
// would invent a maintenance surface.
func TestSettingScreenRouteIsNotRegisteredWithoutASheet(t *testing.T) {
	server := &webTargetServer{}
	handler := server.Handler()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/settings/maintenance", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", recorder.Code)
	}
}
