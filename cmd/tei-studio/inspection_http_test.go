package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/studiohost"
)

const testInspectionToken = "test-only-0123456789abcdef0123456789abcdef"

func TestInspectionHTTPRequiresExplicitLocalCredential(t *testing.T) {
	if _, err := newInspectionHTTPService(nil, testInspectionToken); err == nil {
		t.Fatal("nil Studio Host must be rejected")
	}
	host, err := studiohost.NewReadOnly([]string{filepath.Join("..", "..", "internal", "workspace", "testdata", "tei-md-rule")})
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"", "short", " " + testInspectionToken} {
		if _, err := newInspectionHTTPService(host, token); err == nil {
			t.Fatalf("invalid bearer token %q was accepted", token)
		}
	}
}

func TestInspectionHTTPDecisions(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "decision-table")
	empty := t.TempDir()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == filepath.FromSlash("semantic/sales/shipping-band.tei.md") {
			return nil
		}
		dest := filepath.Join(empty, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	host, err := studiohost.NewReadOnly([]string{root, empty})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := newInspectionHTTPService(host, testInspectionToken)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, auth, origin string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", auth)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		svc.ServeHTTP(w, req)
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Vary") != "Authorization" {
			t.Fatalf("headers: %v", w.Header())
		}
		return w
	}
	auth := "Bearer " + testInspectionToken
	path := inspectionHTTPRoute + "?workspace=workspace-1&projection=decisions"
	t.Run("example", func(t *testing.T) {
		w := request("GET", path, auth, "")
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("response: %d %s", w.Code, w.Body)
		}
		var got studiohost.DecisionProjectionResponse
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !got.OK || got.Value == nil || got.Failure != nil || len(got.Value.Decisions) != 1 {
			t.Fatalf("response: %+v", got)
		}
		d := got.Value.Decisions[0]
		if d.Operator != "sales.shipping_band" || d.File != "semantic/sales/shipping-band.tei.md" || d.HitPolicy != "unique" || !reflect.DeepEqual(d.Inputs, []studiohost.DecisionProjectionInput{{Name: "purchase_amount", Type: "number"}}) || !reflect.DeepEqual(d.Rows, []studiohost.DecisionProjectionRow{{Row: 1, Conditions: []string{"0 ..< 10000"}, Answer: "500"}, {Row: 2, Conditions: []string{"10000 ..< 50000"}, Answer: "300"}, {Row: 3, Conditions: []string{"50000 .."}, Answer: "0"}}) {
			t.Fatalf("unexpected table: %+v", d)
		}
		if !strings.Contains(d.Page, "# sales.shipping_band") || !strings.Contains(got.Value.Graph, "d0 --> i0") {
			t.Fatalf("page or graph missing: %+v", got.Value)
		}
		if direct := host.InspectDecisions("workspace-1"); !reflect.DeepEqual(got, direct) {
			t.Fatalf("HTTP=%+v direct=%+v", got, direct)
		}
	})
	t.Run("empty", func(t *testing.T) {
		w := request("GET", inspectionHTTPRoute+"?workspace=workspace-2&projection=decisions", auth, "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"decisions":[]`) || !strings.Contains(w.Body.String(), "flowchart LR") {
			t.Fatalf("empty: %d %s", w.Code, w.Body)
		}
	})
	t.Run("unlisted", func(t *testing.T) {
		oneHost, err := studiohost.NewReadOnly([]string{root})
		if err != nil {
			t.Fatal(err)
		}
		oneService, err := newInspectionHTTPService(oneHost, testInspectionToken)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"workspace-2", "no_such_workspace"} {
			req := httptest.NewRequest("GET", inspectionHTTPRoute+"?workspace="+id+"&projection=decisions", nil)
			req.Header.Set("Authorization", auth)
			w := httptest.NewRecorder()
			oneService.ServeHTTP(w, req)
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Vary") != "Authorization" {
				t.Fatalf("headers: %v", w.Header())
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			var got studiohost.DecisionProjectionResponse
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if _, exists := raw["value"]; w.Code != 403 || exists || got.OK || got.Failure == nil || got.Failure.Code != "WORKSPACE_NOT_ALLOWED" || got.Failure.Message != "inspection rejected" {
				t.Fatalf("denial: %d %s", w.Code, w.Body)
			}
		}
	})
	for _, tc := range []struct {
		name, method, path, auth, origin string
		status                           int
	}{
		{"missing token", "GET", path, "", "", 401}, {"bad token", "GET", path, "Bearer bad", "", 401},
		{"origin", "GET", path, "", "null", 403}, {"post precedence", "POST", path, "", "null", 405},
		{"unknown path", "GET", "/other", auth, "", 404},
		{"missing", "GET", inspectionHTTPRoute + "?workspace=workspace-1", auth, "", 400},
		{"empty", "GET", inspectionHTTPRoute + "?workspace=&projection=decisions", auth, "", 400},
		{"duplicate", "GET", path + "&projection=decisions", auth, "", 400},
		{"extra", "GET", path + "&extra=x", auth, "", 400},
		{"mixed", "GET", path + "&kind=x&subject=y", auth, "", 400},
		{"unknown selector", "GET", inspectionHTTPRoute + "?workspace=workspace-1&projection=other", auth, "", 400},
		{"malformed", "GET", path + "&bad=%zz", auth, "", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := request(tc.method, tc.path, tc.auth, tc.origin)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
			if tc.status == 405 && w.Header().Get("Allow") != "GET" {
				t.Fatal("missing Allow")
			}
		})
	}
	t.Run("stripped", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/?workspace=workspace-1&projection=decisions", nil)
		req.URL.Path = ""
		req.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		svc.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("stripped: %d %s", w.Code, w.Body)
		}
	})
}

func TestInspectionHTTPProjectsOnlyAuthorizedReadOnlyInspection(t *testing.T) {
	root := filepath.Join("..", "..", "internal", "workspace", "testdata", "tei-md-rule")
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := newInspectionHTTPService(host, testInspectionToken)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(svc)
	defer server.Close()
	const id = "sales.order_line.quantity_positive"
	query := func(workspace, kind, subject string) string {
		return inspectionHTTPRoute + "?" + url.Values{"workspace": {workspace}, "kind": {kind}, "subject": {subject}}.Encode()
	}
	request := func(method, path, authorization, origin string) (int, http.Header, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, res.Header, body
	}
	validPath := query("workspace-1", "semantic-validation", id)
	for _, tc := range []struct {
		name, method, path, auth, origin string
		want                             int
	}{
		{"unknown-route", http.MethodGet, "/tei/read-only/v0/other", "Bearer " + testInspectionToken, "", http.StatusNotFound},
		{"no-token", http.MethodGet, validPath, "", "", http.StatusUnauthorized},
		{"bad-token", http.MethodGet, validPath, "Bearer wrong", "", http.StatusUnauthorized},
		{"cross-origin", http.MethodGet, validPath, "Bearer " + testInspectionToken, "https://attacker.example", http.StatusForbidden},
		{"no-mutation", http.MethodPost, validPath, "Bearer " + testInspectionToken, "", http.StatusMethodNotAllowed},
		{"unknown-query", http.MethodGet, validPath + "&extra=1", "Bearer " + testInspectionToken, "", http.StatusBadRequest},
		{"repeated-subject", http.MethodGet, validPath + "&subject=other", "Bearer " + testInspectionToken, "", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, headers, body := request(tc.method, tc.path, tc.auth, tc.origin)
			if status != tc.want {
				t.Fatalf("HTTP status=%d want=%d body=%s", status, tc.want, body)
			}
			if headers.Get("Cache-Control") != "no-store" || headers.Get("X-Content-Type-Options") != "nosniff" {
				t.Fatalf("HTTP response caching or type sniffing not prohibited: %+v", headers)
			}
		})
	}

	status, headers, raw := request(http.MethodGet, validPath, "Bearer "+testInspectionToken, "")
	if status != http.StatusOK || !strings.HasPrefix(headers.Get("Content-Type"), "application/json") {
		t.Fatalf("authorized inspection status=%d Content-Type=%q body=%s", status, headers.Get("Content-Type"), raw)
	}
	var result studiohost.InspectionResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	direct := host.InspectSubject("workspace-1", "semantic-validation", id)
	if !result.OK || result.Failure != nil || result.Value == nil || !reflect.DeepEqual(result.Value, direct.Value) {
		t.Fatalf("HTTP projection differs from the typed Studio Operation: HTTP=%+v direct=%+v", result, direct)
	}

	// Wails v3 beta.29 strips the Route prefix from req.URL.Path.
	// The exact registered path therefore arrives as an empty string, not "/".
	stripped := httptest.NewRequest(http.MethodGet, "/?"+url.Values{
		"workspace": {"workspace-1"},
		"kind":      {"semantic-validation"},
		"subject":   {id},
	}.Encode(), nil)
	stripped.URL.Path = ""
	stripped.Header.Set("Authorization", "Bearer "+testInspectionToken)
	strippedResult := httptest.NewRecorder()
	svc.ServeHTTP(strippedResult, stripped)
	if strippedResult.Code != http.StatusOK {
		t.Fatalf("Wails stripped-route HTTP status=%d body=%s", strippedResult.Code, strippedResult.Body.String())
	}
	var strippedValue studiohost.InspectionResponse
	if err := json.Unmarshal(strippedResult.Body.Bytes(), &strippedValue); err != nil {
		t.Fatal(err)
	}
	if !strippedValue.OK || strippedValue.Failure != nil || !reflect.DeepEqual(strippedValue.Value, direct.Value) {
		t.Fatalf("Wails stripped-route projection diverged: %+v", strippedValue)
	}

	for _, tc := range []struct {
		name, workspace, kind, id, code string
		status                          int
	}{
		{"unlisted-workspace", "workspace-2", "semantic-validation", id, "WORKSPACE_NOT_ALLOWED", http.StatusForbidden},
		{"unpublished-capability", "workspace-1", "semantic-capability", id, "SUBJECT_NOT_FOUND", http.StatusNotFound},
		{"not-a-rule", "workspace-1", "semantic-validation", "sales.order_line.unit_price_positive", "SUBJECT_NOT_FOUND", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, _, raw := request(http.MethodGet, query(tc.workspace, tc.kind, tc.id), "Bearer "+testInspectionToken, "")
			if status != tc.status {
				t.Fatalf("status=%d want=%d body=%s", status, tc.status, raw)
			}
			var result studiohost.InspectionResponse
			if err := json.Unmarshal(raw, &result); err != nil {
				t.Fatal(err)
			}
			if result.OK || result.Value != nil || result.Failure == nil || result.Failure.Code != tc.code ||
				result.Failure.Kind != "business_rejection" || result.Failure.Retryable != "not_retryable" || result.Failure.EffectUnknown ||
				result.Failure.Message != "inspection rejected" {
				t.Fatalf("HTTP failure classification or redaction was lost: %+v", result)
			}
		})
	}
}
