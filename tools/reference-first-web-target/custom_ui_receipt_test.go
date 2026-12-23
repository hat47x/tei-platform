//go:build !tei_repair_only && !tei_api_only

package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/workspace"
)

func receiptTestServer(t *testing.T, recording *recordingCommandScenarioRunner) (*webTargetServer, func()) {
	t.Helper()
	loaded, err := workspace.Load(referenceWorkspacePath(t))
	if err != nil {
		t.Fatal(err)
	}
	projection, err := buildWebTargetProjection(loaded.World, projectionConfig{
		HandoverBaselineID:         testBaselineID,
		BaselineRepositoryRevision: testBaselineRevision,
		TargetBuildRevision:        testTargetRevision,
		ApplicationID:              core.MustCanonicalID("order_entry"),
	})
	if err != nil {
		t.Fatal(err)
	}
	server, err := newWebTargetServer(
		projection,
		newReferenceReadScenarioRunner(loaded.World),
		recording,
	)
	if err != nil {
		t.Fatal(err)
	}
	return server, func() {}
}

func completedReceiptResult() commandScenarioResult {
	return commandScenarioResult{
		ScenarioID:    "order-entry.submit-order-web-slice",
		ApplicationID: "order_entry",
		Stage:         "completed",
		Command: &businessResultProjection{
			Capability: "sales.order.submit",
			Mode:       "output",
			Payload:    map[string]any{"accepted": true},
		},
		Observation: &observationProjection{
			ReadIdentity: "synthetic.order_state.read",
			Nature:       "synthetic",
			Result:       "submitted",
		},
	}
}

func customSubmitForm() url.Values {
	return url.Values{
		"loginId":    {"legacy-order-editor"},
		"credential": {"editor-secret"},
		"from":       {"2026-09-18T08:30:00Z"},
		"row":        {"0"},
	}
}

// The POST computes the result once and answers 303 to a GET receipt. Reloading
// the shown page repeats only that GET: the command runner is not called again.
func TestCustomSubmitPostRedirectsToGetReceiptWithoutReplayingCommand(t *testing.T) {
	recording := &recordingCommandScenarioRunner{result: completedReceiptResult()}
	server, cleanup := receiptTestServer(t, recording)
	defer cleanup()
	handler := server.Handler()

	request := httptest.NewRequest(http.MethodPost, "/custom-submit",
		strings.NewReader(customSubmitForm().Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	posted := httptest.NewRecorder()
	handler.ServeHTTP(posted, request)

	if posted.Code != http.StatusSeeOther {
		t.Fatalf("POST status=%d want 303; body=%s", posted.Code, posted.Body.String())
	}
	if len(recording.calls) != 1 {
		t.Fatalf("POST called command runner %d times, want 1", len(recording.calls))
	}
	location := posted.Header().Get("Location")
	if !strings.HasPrefix(location, customSubmitResultPrefix) {
		t.Fatalf("POST Location=%q, want a GET display receipt", location)
	}
	if posted.Body.Len() != 0 {
		t.Fatalf("POST response carried a result page that a reload would REPOST: %q", posted.Body.String())
	}
	if got := posted.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("POST redirect Cache-Control=%q want no-store", got)
	}
	for _, private := range []string{"editor-secret", "legacy-order-editor", "row=0", "from="} {
		if strings.Contains(location, private) {
			t.Fatalf("display receipt URL leaked input %q: %q", private, location)
		}
	}

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, location, nil))
	if first.Code != http.StatusOK {
		t.Fatalf("GET receipt status=%d want 200: %s", first.Code, first.Body.String())
	}
	if got := first.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("GET receipt Cache-Control=%q want no-store", got)
	}
	body := first.Body.String()
	for _, want := range []string{"Custom Submit UI", "completed", "synthetic.order_state.read", "submitted"} {
		if !strings.Contains(body, want) {
			t.Fatalf("GET receipt does not show the POST result %q: %s", want, body)
		}
	}
	if strings.Contains(body, "editor-secret") {
		t.Fatal("GET receipt repeated the runtime credential")
	}

	// A browser reload after a 303 is a GET of the same location. It must
	// return the same page without invoking the command a second time.
	for reload := 1; reload <= 3; reload++ {
		again := httptest.NewRecorder()
		handler.ServeHTTP(again, httptest.NewRequest(http.MethodGet, location, nil))
		if again.Code != first.Code || again.Body.String() != body {
			t.Fatalf("reload %d rendered a different page (status %d)", reload, again.Code)
		}
		if got := again.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("GET receipt reload %d Cache-Control=%q want no-store", reload, got)
		}
		if got := len(recording.calls); got != 1 {
			t.Fatalf("GET reload %d called command runner: calls=%d", reload, got)
		}
	}

	// Back to the original form is also only a GET and never runs a command.
	formPage := httptest.NewRecorder()
	handler.ServeHTTP(formPage, httptest.NewRequest(http.MethodGet, "/custom-submit", nil))
	if formPage.Code != http.StatusOK || !strings.Contains(formPage.Body.String(), `<form method="post" action="/custom-submit"`) {
		t.Fatalf("GET form page status=%d", formPage.Code)
	}
	if got := len(recording.calls); got != 1 {
		t.Fatalf("GET form page called command runner: calls=%d", got)
	}
}

// A receipt is only a display of this browser's POST in this process. It is
// not a lookup by operation ID or business key: an unknown token cannot show a
// result, never shows the form again, and never states success or invites a
// resend. Each POST gets its own unguessable token, and the snapshot is frozen.
func TestCustomSubmitReceiptIsOpaqueAndUnknownTokenDoesNotOfferResend(t *testing.T) {
	recording := &recordingCommandScenarioRunner{result: completedReceiptResult()}
	server, cleanup := receiptTestServer(t, recording)
	defer cleanup()
	handler := server.Handler()

	rawPost := func() string {
		request := httptest.NewRequest(http.MethodPost, "/custom-submit",
			strings.NewReader(customSubmitForm().Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("POST status=%d want 303: %s", rec.Code, rec.Body.String())
		}
		return rec.Header().Get("Location")
	}
	firstLocation := rawPost()
	secondLocation := rawPost()
	if firstLocation == secondLocation {
		t.Fatal("two POSTs reused one display receipt token")
	}
	token := strings.TrimPrefix(firstLocation, customSubmitResultPrefix)
	if len(token) < 32 || strings.ContainsAny(token, "/?#") {
		t.Fatalf("display receipt token is not an unguessable opaque token: %q", token)
	}

	// The first receipt remains an immutable snapshot even after a later POST.
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, firstLocation, nil))
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), "completed") {
		t.Fatalf("first receipt disappeared or changed after a second POST: status=%d", first.Code)
	}

	unknown := httptest.NewRecorder()
	handler.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, customSubmitResultPrefix+"not-a-receipt", nil))
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown receipt status=%d want 404", unknown.Code)
	}
	if got := unknown.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("unknown receipt Cache-Control=%q want no-store", got)
	}
	goBody := html.UnescapeString(unknown.Body.String())
	for _, want := range []string{"結果表示の記録はありません", "このGETは操作を送信していません", "同じ操作を再送せず"} {
		if !strings.Contains(goBody, want) {
			t.Fatalf("missing receipt page lacks %q: %s", want, goBody)
		}
	}
	for _, forbidden := range []string{"Submit selected order", "Scenario state", "completed", `id="result-notice"`} {
		if strings.Contains(goBody, forbidden) {
			t.Fatalf("missing receipt page claims/shows %q: %s", forbidden, goBody)
		}
	}

	// A receipt URL answers GET only.
	postAgain := httptest.NewRecorder()
	handler.ServeHTTP(postAgain, httptest.NewRequest(http.MethodPost, firstLocation, nil))
	if postAgain.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST to a receipt location status=%d want 405", postAgain.Code)
	}
	if got := postAgain.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("POST to receipt location Cache-Control=%q want no-store", got)
	}
	if got := len(recording.calls); got != 2 {
		t.Fatalf("GET/receipt probes called the command runner: calls=%d want 2", got)
	}
}

// The re-read link points at the existing GET-only diagnostic read slice. It
// reads the selected row again and never calls the command runner.
func TestCustomSubmitReceiptLinksOnlyToExistingGetReadAndNeverCommand(t *testing.T) {
	recording := &recordingCommandScenarioRunner{result: completedReceiptResult()}
	server, cleanup := receiptTestServer(t, recording)
	defer cleanup()
	handler := server.Handler()

	response := postCustomSubmit(t, handler, customSubmitForm())
	if response.Code != http.StatusOK {
		t.Fatalf("result page status=%d want 200: %s", response.Code, response.Body.String())
	}
	body := html.UnescapeString(response.Body.String())
	if !strings.Contains(body, `id="reread-link"`) {
		t.Fatal("result page has no link to the existing GET-only read slice")
	}
	wantHref := customSubmitRereadHref(0, "2026-09-18T08:30:00Z")
	if !strings.Contains(body, `href="`+wantHref+`"`) {
		t.Fatalf("re-read link is not the existing GET read path %q", wantHref)
	}
	read := httptest.NewRecorder()
	handler.ServeHTTP(read, httptest.NewRequest(http.MethodGet, wantHref, nil))
	if read.Code != http.StatusOK {
		t.Fatalf("existing GET read route status=%d: %s", read.Code, read.Body.String())
	}
	if got := len(recording.calls); got != 1 {
		t.Fatalf("re-reading the row invoked the command runner: calls=%d want 1", got)
	}
}

func TestCustomSubmitReceiptStoreExpiresAndIsBounded(t *testing.T) {
	store := newCustomSubmitReceiptStore()
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	next := 0
	store.token = func() (string, error) {
		next++
		return "token-" + strconv.Itoa(next), nil
	}
	page := customSubmitPageData{SubmitUnavailable: "done"}

	first, err := store.put(http.StatusOK, page)
	if err != nil {
		t.Fatal(err)
	}
	if receipt, ok := store.get(first); !ok || receipt.status != http.StatusOK {
		t.Fatal("fresh display receipt was not found")
	}
	now = now.Add(customSubmitReceiptTTL)
	if _, ok := store.get(first); ok {
		t.Fatal("expired display receipt was still served")
	}

	now = now.Add(time.Second)
	var last string
	for i := 0; i < customSubmitReceiptCapacity+1; i++ {
		token, err := store.put(http.StatusOK, page)
		if err != nil {
			t.Fatal(err)
		}
		last = token
	}
	if _, ok := store.get("token-2"); ok {
		t.Fatal("store did not evict the oldest receipt at capacity")
	}
	if _, ok := store.get(last); !ok {
		t.Fatal("store lost the newest receipt at capacity")
	}
}

// The receipt's 30 minute lifetime is enforced by the server, but a cached GET
// page could survive that lifetime and a restart in the browser. Both the
// fresh result and the expired/unknown receipt page must therefore say
// no-store. Expiry is driven through the same server handler and receipt store
// a POST uses; the GET must not invoke the command again.
func TestCustomSubmitResultGetIsNoStoreWhenReceiptExpires(t *testing.T) {
	oldReceipts := customSubmitReceipts
	t.Cleanup(func() { customSubmitReceipts = oldReceipts })
	store := newCustomSubmitReceiptStore()
	now := time.Date(2026, 12, 23, 5, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	store.token = func() (string, error) { return "expiry-test-receipt", nil }
	customSubmitReceipts = store

	recording := &recordingCommandScenarioRunner{result: completedReceiptResult()}
	server, cleanup := receiptTestServer(t, recording)
	defer cleanup()
	handler := server.Handler()

	request := httptest.NewRequest(http.MethodPost, "/custom-submit",
		strings.NewReader(customSubmitForm().Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	posted := httptest.NewRecorder()
	handler.ServeHTTP(posted, request)
	if posted.Code != http.StatusSeeOther {
		t.Fatalf("POST status=%d want 303: %s", posted.Code, posted.Body.String())
	}
	if got := posted.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("POST redirect Cache-Control=%q want no-store", got)
	}
	location := posted.Header().Get("Location")
	if location != customSubmitResultPrefix+"expiry-test-receipt" {
		t.Fatalf("unexpected display receipt location %q", location)
	}

	beforeExpiry := httptest.NewRecorder()
	handler.ServeHTTP(beforeExpiry, httptest.NewRequest(http.MethodGet, location, nil))
	if beforeExpiry.Code != http.StatusOK {
		t.Fatalf("fresh receipt GET status=%d want 200", beforeExpiry.Code)
	}
	if got := beforeExpiry.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("fresh receipt GET Cache-Control=%q want no-store", got)
	}

	now = now.Add(customSubmitReceiptTTL)
	expired := httptest.NewRecorder()
	handler.ServeHTTP(expired, httptest.NewRequest(http.MethodGet, location, nil))
	if expired.Code != http.StatusNotFound {
		t.Fatalf("expired receipt GET status=%d want 404: %s", expired.Code, expired.Body.String())
	}
	if got := expired.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expired receipt GET Cache-Control=%q want no-store", got)
	}
	body := html.UnescapeString(expired.Body.String())
	if !strings.Contains(body, "結果表示の記録はありません") || strings.Contains(body, `id="result-notice"`) {
		t.Fatalf("expired receipt page did not show only the missing-receipt notice: %s", body)
	}
	if got := len(recording.calls); got != 1 {
		t.Fatalf("expired receipt GET called the command runner: calls=%d want 1 (POST only)", got)
	}
}
