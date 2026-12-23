//go:build !tei_repair_only && !tei_api_only

package main

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/workspace"
	operationresultdisplay "tei/tools/reference-operation-result-display"
)

// The consumer must not receive a partial page or an HTTP success when a
// template writes some markup and then fails to evaluate a field.
func TestCustomSubmitTemplateFailureDoesNotCommitPartialSuccess(t *testing.T) {
	broken := template.Must(template.New("partial").Parse("partial-success-marker{{.UnknownField}}"))
	server := &webTargetServer{customSubmit: broken}
	for _, requestedStatus := range []int{http.StatusOK, http.StatusUnprocessableEntity} {
		t.Run(http.StatusText(requestedStatus), func(t *testing.T) {
			response := httptest.NewRecorder()
			server.renderCustomSubmit(response, requestedStatus, customSubmitPageData{})
			if response.Code != http.StatusInternalServerError {
				t.Fatalf("template execution failed but HTTP status=%d, want 500", response.Code)
			}
			body := response.Body.String()
			if strings.Contains(body, "partial-success-marker") {
				t.Fatalf("partial HTML escaped into the response: %q", body)
			}
			if !strings.Contains(body, "render custom submit UI") {
				t.Fatalf("the consumer did not receive a rendering failure: %q", body)
			}
		})
	}
}

func TestCustomSubmitUIUsesSameCommandScenarioRunnerAsJSONEndpoint(t *testing.T) {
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
	recording := &recordingCommandScenarioRunner{
		result: commandScenarioResult{
			ScenarioID:    "order-entry.submit-order-web-slice",
			ApplicationID: "order_entry",
			Stage:         "completed",
			Command: &businessResultProjection{
				Capability: "sales.order.submit",
				Mode:       "output",
				Payload: map[string]any{
					"accepted": true,
					"orderId":  int64(1001),
				},
			},
			Observation: &observationProjection{
				ReadIdentity: "synthetic.order_state.read",
				Nature:       "synthetic",
				Result:       "submitted",
			},
		},
	}
	server, err := newWebTargetServer(
		projection,
		newReferenceReadScenarioRunner(loaded.World),
		recording,
	)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()

	jsonRecorder := httptest.NewRecorder()
	handler.ServeHTTP(
		jsonRecorder,
		httptest.NewRequest(
			http.MethodPost,
			"/scenario/submit",
			strings.NewReader("{\"loginId\":\"legacy-order-editor\",\"credential\":\"editor-secret\",\"from\":\"2026-09-18T08:30:00Z\",\"row\":0}"),
		),
	)
	if jsonRecorder.Code != http.StatusOK {
		t.Fatalf("JSON endpoint status=%d body=%s", jsonRecorder.Code, jsonRecorder.Body.String())
	}

	form := url.Values{}
	form.Set("loginId", "legacy-order-editor")
	form.Set("credential", "editor-secret")
	form.Set("from", "2026-09-18T08:30:00Z")
	form.Set("row", "0")
	customRequest := httptest.NewRequest(
		http.MethodPost,
		"/custom-submit",
		strings.NewReader(form.Encode()),
	)
	customRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	customRecorder := postCustomSubmitRequest(t, handler, customRequest)
	if customRecorder.Code != http.StatusOK {
		t.Fatalf("Custom UI status=%d body=%s", customRecorder.Code, customRecorder.Body.String())
	}

	if len(recording.calls) != 2 {
		t.Fatalf("shared command runner calls=%d want=2", len(recording.calls))
	}
	if !reflect.DeepEqual(recording.calls[0], recording.calls[1]) {
		t.Fatalf("JSON and Custom UI passed different semantic input: json=%+v custom=%+v", recording.calls[0], recording.calls[1])
	}
	if recording.calls[0].LoginID != "legacy-order-editor" ||
		recording.calls[0].Credential != "editor-secret" ||
		recording.calls[0].From != "2026-09-18T08:30:00Z" ||
		recording.calls[0].RowIndex != 0 {
		t.Fatalf("shared semantic input=%+v", recording.calls[0])
	}

	body := customRecorder.Body.String()
	for _, want := range []string{
		"Custom Submit UI",
		"order-entry.submit-order-web-slice",
		"sales.order.submit",
		"synthetic.order_state.read",
		testBaselineRevision,
		testTargetRevision,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("Custom UI result does not contain %q", want)
		}
	}
	if strings.Contains(body, "editor-secret") {
		t.Fatal("Custom UI echoed credential")
	}

	// An externally observed result must not inherit the synthetic warning.
	recording.result.Observation.Nature = "external-observed"
	externalRecorder := postCustomSubmit(t, handler, form)
	if externalRecorder.Code != http.StatusOK {
		t.Fatalf("externally observed Custom UI status=%d", externalRecorder.Code)
	}
	externalBody := externalRecorder.Body.String()
	if !strings.Contains(externalBody, "処理の実行結果と、その後に読み取った状態は別の証拠です。") ||
		strings.Contains(externalBody, "これは参照用の合成状態を読み取った結果です。") {
		t.Fatal("external observation was confused with a synthetic observation")
	}
}

// A large read must not be repeated in the page as a pretty-printed diagnostic
// copy. Measured at 290a2a7 on the real-PostgreSQL read: 20,000 detail rows made
// a 40,276,199-byte page of which 26,132,949 bytes (65%) were that block. The
// page keeps its rows and answers; only the duplicated bytes are bounded, and a
// bound that was hit has to say so rather than leave a partial view looking
// complete.
func TestCustomSubmitDiagnosticJSONIsBoundedAndStatesOmission(t *testing.T) {
	if customSubmitDiagnosticJSONLimit <= 0 {
		t.Fatal("the diagnostic JSON bound must be a positive size")
	}

	small := commandScenarioResult{
		ScenarioID:    "order-entry.submit-order-web-slice",
		ApplicationID: "order_entry",
		Stage:         "completed",
	}
	body, omission, err := customSubmitDiagnosticJSON(small)
	if err != nil {
		t.Fatal(err)
	}
	if omission != "" {
		t.Fatalf("a small result was omitted as if large: %q", omission)
	}
	var decoded commandScenarioResult
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("the diagnostic copy is not the result's own JSON: %v", err)
	}
	if decoded.ScenarioID != small.ScenarioID || decoded.Stage != small.Stage {
		t.Fatalf("the diagnostic copy changed the result: %+v", decoded)
	}
	// The indented copy exists so a person can read it; keep it indented.
	if !strings.Contains(body, "\n  \"") {
		t.Fatalf("the diagnostic copy lost its indentation: %q", body)
	}

	// One large payload stands in for the tens of thousands of order lines a
	// real read returns. It must be measured, not repeated.
	large := commandScenarioResult{
		ScenarioID:    "order-entry.submit-order-web-slice",
		ApplicationID: "order_entry",
		Stage:         "completed",
		Observation: &observationProjection{
			ReadIdentity: "synthetic.order_state.read",
			Nature:       "synthetic",
			Result:       strings.Repeat("x", 2*customSubmitDiagnosticJSONLimit),
		},
	}
	body, omission, err = customSubmitDiagnosticJSON(large)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		t.Fatalf("an oversized result was still repeated in the page")
	}
	if !strings.Contains(omission, "were not repeated in this page") ||
		!strings.Contains(omission, strconv.Itoa(customSubmitDiagnosticJSONLimit)) {
		t.Fatalf("an omitted diagnostic block did not state its size and bound: %q", omission)
	}

	// The page, not just the helper, has to show that omission.
	custom, _, err := referenceScenarioTemplates()
	if err != nil {
		t.Fatal(err)
	}
	server := &webTargetServer{customSubmit: custom}
	response := httptest.NewRecorder()
	server.renderCustomSubmit(response, http.StatusOK, customSubmitPageData{
		ResultJSONOmitted: omission,
	})
	page := response.Body.String()
	if !strings.Contains(page, `id="diagnostic-result-omitted"`) ||
		!strings.Contains(page, "were not repeated in this page") {
		t.Fatalf("the page hid a diagnostic block that was not shown: %q", page)
	}
	if strings.Contains(page, "<summary>Diagnostic raw Scenario result</summary>") {
		t.Fatal("the page rendered an empty diagnostic block as if it were complete")
	}
}

func TestCustomSubmitUIGetIsPresentationOnlyAndContainsNoPresetCredential(t *testing.T) {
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
		&recordingCommandScenarioRunner{},
	)
	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(
		recorder,
		httptest.NewRequest(http.MethodGet, "/custom-submit", nil),
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET Custom UI status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"<form method=\"post\" action=\"/custom-submit\"",
		"name=\"loginId\"",
		"name=\"credential\" type=\"password\"",
		`name="from" value="2026-09-01T00:00:00Z" required`,
		"commandScenarioRunner",
		`name="row" type="number" min="0" required`,
		testBaselineRevision,
		testTargetRevision,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("GET Custom UI does not contain %q", want)
		}
	}
	for _, forbidden := range []string{"editor-secret", "viewer-secret", "credential-ref://"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("GET Custom UI contains preset credential material %q", forbidden)
		}
	}
}

func TestCustomSubmitUIKeepsBusinessDenialAsRenderedResult(t *testing.T) {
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
	recording := &recordingCommandScenarioRunner{
		result: commandScenarioResult{
			ScenarioID:    "order-entry.submit-order-web-slice",
			ApplicationID: "order_entry",
			Stage:         "authorization-denied",
			Authorization: &businessResultProjection{
				Capability: "security.authorize",
				Mode:       "outcome",
				Outcome:    "denied",
				Payload:    map[string]any{"reason": "not_authorized"},
			},
		},
	}
	server, err := newWebTargetServer(
		projection,
		newReferenceReadScenarioRunner(loaded.World),
		recording,
	)
	if err != nil {
		t.Fatal(err)
	}

	form := url.Values{}
	form.Set("loginId", "legacy-order-viewer")
	form.Set("credential", "viewer-secret")
	form.Set("from", "2026-09-18T08:30:00Z")
	form.Set("row", "0")
	request := httptest.NewRequest(http.MethodPost, "/custom-submit", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := postCustomSubmitRequest(t, server.Handler(), request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("Business denial Custom UI status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "authorization-denied") ||
		!strings.Contains(recorder.Body.String(), "not_authorized") {
		t.Fatalf("Business denial was not rendered as result: %s", recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "Execution error") {
		t.Fatal("Business denial was rendered as Execution Error")
	}
}

func TestCustomSubmitUIStructuresSuccessfulScenarioForVisualReview(t *testing.T) {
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
	commandRunner, err := newReferenceCommandScenarioRunner(
		loaded.World,
		legacyFixturePath(t, "users.json"),
		legacyFixturePath(t, "authorization.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	server, err := newWebTargetServer(
		projection,
		newReferenceReadScenarioRunner(loaded.World),
		commandRunner,
	)
	if err != nil {
		t.Fatal(err)
	}

	recorder := postCustomSubmit(t, server.Handler(), url.Values{
		"loginId":    {"legacy-order-editor"},
		"credential": {"editor-secret"},
		"from":       {"2026-09-18T08:30:00Z"},
		"row":        {"0"},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("successful Custom UI status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"Scenario state",
		"completed",
		`id="operation-evidence-note"`,
		"これは参照用の合成状態を読み取った結果です。",
		"PostgreSQLの受注更新やCommit・Receipt",
		"Authentication",
		"Selected order and relations",
		"Customer reference",
		"Order lines",
		"Canonical Validation",
		"sales.order_line.quantity_positive",
		"sales.order.lines.line_number_unique",
		"Authorization",
		"Command Business Result",
		"sales.order.submit",
		"Separate Observation",
		"synthetic.order_state.read",
		"submitted",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("successful Custom UI does not contain %q", want)
		}
	}
	if strings.Contains(body, "editor-secret") {
		t.Fatal("successful Custom UI echoed credential")
	}
	if strings.Contains(body, "Submit selected order") || !strings.Contains(body, "操作は完了しました。同じ操作を再送しないでください。") {
		t.Fatal("successful Custom UI still offers the submit form or does not say not to resend")
	}
}

func TestCustomSubmitUISeparatesValidationAuthorizationAndExecutionErrorStates(t *testing.T) {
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
	commandRunner, err := newReferenceCommandScenarioRunner(
		loaded.World,
		legacyFixturePath(t, "users.json"),
		legacyFixturePath(t, "authorization.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	server, err := newWebTargetServer(
		projection,
		newReferenceReadScenarioRunner(loaded.World),
		commandRunner,
	)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()

	validation := postCustomSubmit(t, handler, url.Values{
		"loginId":    {"legacy-order-editor"},
		"credential": {"editor-secret"},
		"from":       {"2026-09-18T08:00:00Z"},
		"row":        {"1"},
	})
	if validation.Code != http.StatusOK {
		t.Fatalf("Validation not-satisfied status=%d body=%s", validation.Code, validation.Body.String())
	}
	validationBody := validation.Body.String()
	for _, want := range []string{
		"validation-not-satisfied",
		"Canonical Validation",
		"sales.order_line.quantity_positive",
		"not-satisfied",
	} {
		if !strings.Contains(validationBody, want) {
			t.Fatalf("Validation state does not contain %q", want)
		}
	}
	if !strings.Contains(validationBody, "この応答には、処理後の状態を確認した結果がありません") {
		t.Fatal("Validation-only response lost its observation boundary")
	}
	if !strings.Contains(validationBody, "Submit selected order") {
		t.Fatal("Validation-not-satisfied hid the form needed to correct the condition")
	}
	for _, forbidden := range []string{"Command Business Result", "Separate Observation", "Execution error"} {
		if strings.Contains(validationBody, forbidden) {
			t.Fatalf("Validation state incorrectly contains %q", forbidden)
		}
	}

	authorization := postCustomSubmit(t, handler, url.Values{
		"loginId":    {"legacy-order-viewer"},
		"credential": {"viewer-secret"},
		"from":       {"2026-09-18T08:30:00Z"},
		"row":        {"0"},
	})
	if authorization.Code != http.StatusOK {
		t.Fatalf("Authorization denied status=%d body=%s", authorization.Code, authorization.Body.String())
	}
	authorizationBody := authorization.Body.String()
	for _, want := range []string{
		"authorization-denied",
		"Authorization",
		"security.authorize",
		"denied",
		"not_authorized",
	} {
		if !strings.Contains(authorizationBody, want) {
			t.Fatalf("Authorization state does not contain %q", want)
		}
	}
	if !strings.Contains(authorizationBody, "この応答には、処理後の状態を確認した結果がありません") {
		t.Fatal("Authorization-only response lost its observation boundary")
	}
	if !strings.Contains(authorizationBody, "Submit selected order") {
		t.Fatal("Authorization denial hid the form needed to correct the condition")
	}
	if strings.Contains(authorizationBody, "Execution error") {
		t.Fatal("Authorization denial was rendered as Execution Error")
	}

	execution := postCustomSubmit(t, handler, url.Values{
		"loginId":    {"legacy-order-editor"},
		"credential": {"editor-secret"},
		"from":       {"2026-09-18T07:00:00Z"},
		"row":        {"2"},
	})
	if execution.Code != http.StatusUnprocessableEntity {
		t.Fatalf("Execution Error status=%d body=%s", execution.Code, execution.Body.String())
	}
	executionBody := execution.Body.String()
	for _, want := range []string{
		"Scenario state",
		"command",
		"Authorization",
		"allowed",
		"Execution error",
		"synthetic submit adapter unavailable for order 1003",
	} {
		if !strings.Contains(executionBody, want) {
			t.Fatalf("Execution Error state does not contain %q", want)
		}
	}
	if !strings.Contains(executionBody, "この応答には、処理後の状態を確認した結果がありません") {
		t.Fatal("Execution-error response must not imply an observed commit")
	}
	for _, forbidden := range []string{"Command Business Result", "Separate Observation", "editor-secret"} {
		if strings.Contains(executionBody, forbidden) {
			t.Fatalf("Execution Error state incorrectly contains %q", forbidden)
		}
	}
}

func TestCustomSubmitUIRejectsMissingOrInvalidRowBeforeCommand(t *testing.T) {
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
	recording := &recordingCommandScenarioRunner{}
	server, err := newWebTargetServer(
		projection,
		newReferenceReadScenarioRunner(loaded.World),
		recording,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		includeRow bool
		row        string
		want       string
	}{
		{"missing", false, "", "selected row is required"},
		{"empty", true, "", "selected row is required"},
		{"not-integer", true, "abc", "row must be a non-negative integer"},
		{"negative", true, "-1", "row must be a non-negative integer"},
		{"overflow", true, "9999999999999999999999999999", "row must be a non-negative integer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{
				"loginId":    {"test-user"},
				"credential": {"test-credential"},
				"from":       {"2026-09-18T08:30:00Z"},
			}
			if tc.includeRow {
				form.Set("row", tc.row)
			}
			response := postCustomSubmit(t, server.Handler(), form)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status=%d want 400", response.Code)
			}
			body := response.Body.String()
			if !strings.Contains(body, `id="input-error"`) ||
				!strings.Contains(body, tc.want) {
				t.Fatalf("input diagnostic missing: %s", body)
			}
			for _, forbidden := range []string{
				`id="execution-error"`,
				"Command Business Result",
				"test-credential",
			} {
				if strings.Contains(body, forbidden) {
					t.Fatalf("unexpected content %q", forbidden)
				}
			}
			if len(recording.calls) != 0 {
				t.Fatalf("invalid input invoked command runner: %d calls", len(recording.calls))
			}
		})
	}
	t.Run("repeated-post-operation-fields", func(t *testing.T) {
		// A browser form supplies a single value for each of these inputs.
		// Never let url.Values.Get choose a value for a malformed POST.
		for _, field := range []string{"row", "loginId", "credential", "from"} {
			for _, duplicate := range []string{"same", "different"} {
				t.Run(field+"-"+duplicate, func(t *testing.T) {
					recording.calls = nil
					form := url.Values{
						"row":        {"0"},
						"loginId":    {"test-user"},
						"credential": {"test-credential"},
						"from":       {"2026-09-01T00:00:00Z"},
					}
					second := form.Get(field)
					if duplicate == "different" {
						second = "other-" + field
					}
					form.Add(field, second)
					response := postCustomSubmit(t, server.Handler(), form)
					if response.Code != http.StatusBadRequest ||
						!strings.Contains(response.Body.String(), "form field must appear once: "+field) ||
						!strings.Contains(response.Body.String(), `id="input-error"`) {
						t.Fatalf("ambiguous POST was not rejected: status=%d body=%q",
							response.Code, response.Body.String())
					}
					if len(recording.calls) != 0 {
						t.Fatalf("ambiguous %s reached command runner: %d", field, len(recording.calls))
					}
					for _, secret := range []string{"test-credential", "other-credential"} {
						if strings.Contains(response.Body.String(), secret) {
							t.Fatal("credential was included in a form error")
						}
					}
				})
			}
		}
	})
	t.Run("query-cannot-supply-post-row", func(t *testing.T) {
		// A submitted form with no row must stay invalid even if a caller
		// appends a row to the URL. The command must not be invoked.
		body := url.Values{
			"loginId":    {"test-user"},
			"credential": {"test-credential"},
			"from":       {"2026-09-18T08:30:00Z"},
		}.Encode()
		request := httptest.NewRequest(http.MethodPost, "/custom-submit?row=0", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := postCustomSubmitRequest(t, server.Handler(), request)
		if response.Code != http.StatusBadRequest ||
			!strings.Contains(response.Body.String(), "selected row is required") {
			t.Fatalf("URL query supplied a missing POST row: status=%d body=%q", response.Code, response.Body.String())
		}
		if len(recording.calls) != 0 {
			t.Fatalf("a query-only row invoked the command: %d calls", len(recording.calls))
		}
	})
	t.Run("query-cannot-supply-post-credentials-or-from", func(t *testing.T) {
		// A missing required login or credential is rejected before any
		// business runner, even when the URL query supplies the missing value.
		query := url.Values{
			"loginId":    {"query-user"},
			"credential": {"query-credential"},
			"from":       {"2026-09-18T08:30:00Z"},
			"row":        {"1"},
		}
		for _, tc := range []struct {
			name string
			form url.Values
			want string
		}{
			{"missing-login", url.Values{
				"row":        {"0"},
				"credential": {"body-credential"},
			}, "login ID is required"},
			{"missing-credential", url.Values{
				"row":     {"0"},
				"loginId": {"body-user"},
			}, "credential is required"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				recording.calls = nil
				request := httptest.NewRequest(http.MethodPost,
					"/custom-submit?"+query.Encode(), strings.NewReader(tc.form.Encode()))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				response := postCustomSubmitRequest(t, server.Handler(), request)
				if response.Code != http.StatusBadRequest ||
					!strings.Contains(response.Body.String(), tc.want) ||
					!strings.Contains(response.Body.String(), `id="input-error"`) {
					t.Fatalf("missing POST input accepted: status=%d body=%q", response.Code, response.Body.String())
				}
				if len(recording.calls) != 0 {
					t.Fatalf("missing POST input invoked command: %d calls", len(recording.calls))
				}
				for _, secret := range []string{"query-credential", "body-credential"} {
					if strings.Contains(response.Body.String(), secret) {
						t.Fatal("credential exposed in input error")
					}
				}
			})
		}
		// The read-time field remains optional at the server boundary; only
		// its documented default, never a URL query value, may be used.
		recording.calls = nil
		body := url.Values{
			"row":        {"0"},
			"loginId":    {"body-user"},
			"credential": {"body-credential"},
		}.Encode()
		request := httptest.NewRequest(http.MethodPost,
			"/custom-submit?"+query.Encode(), strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := postCustomSubmitRequest(t, server.Handler(), request)
		if response.Code != http.StatusOK || len(recording.calls) != 1 {
			t.Fatalf("valid POST without read time rejected: status=%d calls=%d", response.Code, len(recording.calls))
		}
		got := recording.calls[0]
		if got.LoginID != "body-user" || got.Credential != "body-credential" ||
			got.From != "2026-09-01T00:00:00Z" || got.RowIndex != 0 {
			t.Fatal("URL query supplied the omitted read time or overrode POST fields")
		}
	})
	t.Run("post-body-wins-over-conflicting-query", func(t *testing.T) {
		recording.calls = nil
		query := url.Values{
			"loginId":    {"query-user"},
			"credential": {"query-credential"},
			"from":       {"2026-09-01T00:00:00Z"},
			"row":        {"0"},
		}
		form := url.Values{
			"loginId":    {"body-user"},
			"credential": {"body-credential"},
			"from":       {"2026-09-18T08:30:00Z"},
			"row":        {"1"},
		}
		request := httptest.NewRequest(http.MethodPost,
			"/custom-submit?"+query.Encode(), strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := postCustomSubmitRequest(t, server.Handler(), request)
		if response.Code != http.StatusOK {
			t.Fatalf("submitted body failed: status=%d", response.Code)
		}
		if len(recording.calls) != 1 {
			t.Fatalf("submitted body invoked runner %d times, want 1", len(recording.calls))
		}
		got := recording.calls[0]
		if got.LoginID != "body-user" || got.Credential != "body-credential" ||
			got.From != "2026-09-18T08:30:00Z" || got.RowIndex != 1 {
			t.Fatal("URL query overrode the submitted POST body")
		}
	})
}

func TestCustomSubmitAndJSONSeparateCommitUncertaintyFromObservationFailure(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspacePath(t))
	if err != nil {
		t.Fatal(err)
	}
	projection, err := buildWebTargetProjection(loaded.World, projectionConfig{
		HandoverBaselineID: testBaselineID, BaselineRepositoryRevision: testBaselineRevision,
		TargetBuildRevision: testTargetRevision, ApplicationID: core.MustCanonicalID("order_entry"),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name        string
		stage       string
		status      int
		wantCommand bool
		store       func() orderSubmitStore
	}{
		{"commit-uncertain", "command-commit-unconfirmed", http.StatusInternalServerError, false,
			func() orderSubmitStore { return &uncertainCommitOrderStore{} }},
		{"observation-failed", "observation", http.StatusUnprocessableEntity, true,
			func() orderSubmitStore { return &observationReadFailureStore{} }},
	} {
		for _, endpoint := range []string{"json", "custom"} {
			t.Run(test.name+"/"+endpoint, func(t *testing.T) {
				store := test.store()
				server, err := newWebTargetServer(projection, newReferenceReadScenarioRunner(loaded.World), newOrderSubmitRunner(t, store))
				if err != nil {
					t.Fatal(err)
				}
				var response *httptest.ResponseRecorder
				if endpoint == "custom" {
					response = postCustomSubmit(t, server.Handler(), url.Values{
						"loginId": {"legacy-order-editor"}, "credential": {"editor-secret"},
						"from": {"2026-09-18T08:30:00Z"}, "row": {"0"},
					})
					body := response.Body.String()
					if !strings.Contains(body, test.stage) ||
						strings.Contains(body, `id="command-result"`) != test.wantCommand || strings.Contains(body, "Separate Observation") {
						t.Fatal("Custom UI lost the execution stage or misrepresented Command/Observation")
					}
				} else {
					response = httptest.NewRecorder()
					server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/scenario/submit",
						strings.NewReader(`{"loginId":"legacy-order-editor","credential":"editor-secret","from":"2026-09-18T08:30:00Z","row":0}`)))
					var got webCommandScenarioErrorResponse
					if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
						t.Fatal(err)
					}
					if got.Result.Stage != test.stage || (got.Result.Command != nil) != test.wantCommand || got.Result.Observation != nil {
						t.Fatal("JSON lost the execution stage or misrepresented Command/Observation")
					}
				}
				if response.Code != test.status {
					t.Fatalf("HTTP status=%d want=%d", response.Code, test.status)
				}
				for _, private := range []string{"fixture-secret", "internal-db", "postgres://", "editor-secret"} {
					if strings.Contains(response.Body.String(), private) {
						t.Fatalf("response disclosed private detail %q", private)
					}
				}
				switch store := store.(type) {
				case *uncertainCommitOrderStore:
					if store.submissions != 1 || store.reads != 0 {
						t.Fatal("uncertain Commit retried or read state implicitly")
					}
				case *observationReadFailureStore:
					if store.submissions != 1 {
						t.Fatal("Observation failure retried the Command")
					}
				}
			})
		}
	}
}

func TestCustomSubmitDisplaysConfirmedReadFailureAndUnknownAsTheirOwnClasses(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspacePath(t))
	if err != nil {
		t.Fatal(err)
	}
	projection, err := buildWebTargetProjection(loaded.World, projectionConfig{
		HandoverBaselineID: testBaselineID, BaselineRepositoryRevision: testBaselineRevision,
		TargetBuildRevision: testTargetRevision, ApplicationID: core.MustCanonicalID("order_entry"),
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name        string
		stage       string
		status      int
		wantAction  string
		wantText    []string
		wantCommand bool
		store       func() orderSubmitStore
	}{
		{
			name: "confirmed write, failed read", stage: "observation", status: http.StatusUnprocessableEntity,
			wantAction: "reread-list", wantCommand: true,
			wantText: []string{
				`id="result-notice"`,
				`data-action="reread-list"`,
				"確定済み（再読失敗）",
				"一覧を読み直す",
				"操作を再送しない",
				"この画面はGETで表示しています", "同じ送信が再実行されることはありません", "認可済みの照会入口は用意していません",
			},
			store: func() orderSubmitStore { return &observationReadFailureStore{} },
		},
		{
			name: "commit answer lost", stage: "command-commit-unconfirmed", status: http.StatusInternalServerError,
			wantAction: "lookup-unavailable", wantCommand: false,
			wantText: []string{
				`id="result-notice"`,
				"結果不明",
				"照会不可",
				"照会入口が使えないため結果を確認できません",
				"再送しない",
				"この操作が書いた証拠にはなりません",
				"この画面はGETで表示しています", "同じ送信が再実行されることはありません", "認可済みの照会入口は用意していません",
			},
			store: func() orderSubmitStore { return &uncertainCommitOrderStore{} },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, err := newWebTargetServer(projection,
				newReferenceReadScenarioRunner(loaded.World),
				newOrderSubmitRunner(t, test.store()))
			if err != nil {
				t.Fatal(err)
			}
			response := postCustomSubmit(t, server.Handler(), url.Values{
				"loginId": {"legacy-order-editor"}, "credential": {"editor-secret"},
				"from": {"2026-09-18T08:30:00Z"}, "row": {"0"},
			})
			if response.Code != test.status {
				t.Fatalf("status=%d want=%d body=%s", response.Code, test.status, response.Body.String())
			}
			body := response.Body.String()
			for _, want := range append(append([]string{}, test.wantText...), `data-action="`+test.wantAction+`"`) {
				if !strings.Contains(body, want) {
					t.Fatalf("Custom UI result notice is missing %q", want)
				}
			}
			if strings.Contains(body, `id="command-result"`) != test.wantCommand {
				t.Fatalf("Command result presence=%t want=%t", strings.Contains(body, `id="command-result"`), test.wantCommand)
			}
			if strings.Contains(body, "Execution error") || strings.Contains(body, `id="execution-error"`) {
				t.Fatal("confirmed/unknown result was rendered as a generic Execution error")
			}
			if test.wantAction == "lookup-unavailable" &&
				(strings.Contains(body, `data-action="lookup-operation"`) ||
					strings.Contains(body, "同じ操作IDの実行結果を照会してください")) {
				t.Fatal("the reference UI pointed at a lookup entry it does not have")
			}
			if strings.Contains(body, "Submit selected order") {
				t.Fatal("page after a Command still offers the submit form")
			}
			if strings.Contains(body, "Separate Observation") {
				t.Fatal("an Observation that did not run was rendered as present")
			}
			for _, private := range []string{"fixture-secret", "internal-db", "postgres://", "editor-secret"} {
				if strings.Contains(body, private) {
					t.Fatalf("Custom UI disclosed private detail %q", private)
				}
			}
		})
	}
}

type fixedSubmitErrorStore struct{ err error }

func (s *fixedSubmitErrorStore) Submit(context.Context, int64) error { return s.err }
func (*fixedSubmitErrorStore) ReadStatus(context.Context, int64) (string, error) {
	return "", nil
}

func TestCustomSubmitDisplaysKnownConflictDenialAndReplayAsDistinctResults(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspacePath(t))
	if err != nil {
		t.Fatal(err)
	}
	projection, err := buildWebTargetProjection(loaded.World, projectionConfig{
		HandoverBaselineID: testBaselineID, BaselineRepositoryRevision: testBaselineRevision,
		TargetBuildRevision: testTargetRevision, ApplicationID: core.MustCanonicalID("order_entry"),
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name       string
		err        error
		wantAction string
		wantText   []string
	}{
		{
			name: "version conflict", err: errOrderVersionConflict,
			wantAction: "reread-target-then-new-operation",
			wantText:   []string{"既知の競合", "書込みは行われていません", "対象キーを権限に従って再読", "改めて明示的に操作"},
		},
		{
			name: "denied", err: errOrderDenied,
			wantAction: "review-reason",
			wantText:   []string{"拒否:", "条件を満たさない", "書込みは行われていません", "理由を確認"},
		},
		{
			name: "replayed", err: errOrderAlreadySubmitted,
			wantAction: "reread-target",
			wantText:   []string{"確定済み（記録再確認）", "既に確定しています", "今回の送信では書き込んでいません", "再読"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, err := newWebTargetServer(projection,
				newReferenceReadScenarioRunner(loaded.World),
				newOrderSubmitRunner(t, &fixedSubmitErrorStore{err: test.err}))
			if err != nil {
				t.Fatal(err)
			}
			response := postCustomSubmit(t, server.Handler(), url.Values{
				"loginId": {"legacy-order-editor"}, "credential": {"editor-secret"},
				"from": {"2026-09-18T08:30:00Z"}, "row": {"0"},
			})
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d want=%d body=%s", response.Code, http.StatusUnprocessableEntity, response.Body.String())
			}
			body := response.Body.String()
			for _, want := range test.wantText {
				if !strings.Contains(body, want) {
					t.Fatalf("Custom UI result notice is missing %q", want)
				}
			}
			if !strings.Contains(body, `data-action="`+test.wantAction+`"`) {
				t.Fatalf("Custom UI result notice is missing data-action=%q", test.wantAction)
			}
			if !strings.Contains(body, "この画面はGETで表示しています") ||
				!strings.Contains(body, "同じ送信が再実行されることはありません") {
				t.Fatal("result page does not state that reload is a GET without resending")
			}
			if strings.Contains(body, "Execution error") || strings.Contains(body, `id="execution-error"`) {
				t.Fatal("known non-commit result was rendered as a generic Execution error")
			}
			if strings.Contains(body, "Submit selected order") {
				t.Fatal("page after a Command still offers the submit form")
			}
			for _, private := range []string{"fixture-secret", "internal-db", "postgres://", "editor-secret"} {
				if strings.Contains(body, private) {
					t.Fatalf("Custom UI disclosed private detail %q", private)
				}
			}
		})
	}
}

func TestCustomSubmitResultDisplayDoesNotConfirmWithoutCommand(t *testing.T) {
	readErr := errors.New("observation read failed")
	command := &businessResultProjection{Capability: "order_entry.submit"}
	observation := &observationProjection{}
	for _, test := range []struct {
		name         string
		result       commandScenarioResult
		err          error
		wantNotice   bool
		wantCategory operationresultdisplay.Category
	}{
		{
			name:         "observation error after a completed command",
			result:       commandScenarioResult{Stage: "observation", Command: command},
			err:          readErr,
			wantNotice:   true,
			wantCategory: operationresultdisplay.CategoryConfirmedRereadFailed,
		},
		{
			name:       "observation stage without a command",
			result:     commandScenarioResult{Stage: "observation"},
			err:        readErr,
			wantNotice: false,
		},
		{
			name:       "observation error with an observation already present",
			result:     commandScenarioResult{Stage: "observation", Command: command, Observation: observation},
			err:        readErr,
			wantNotice: false,
		},
		{
			name:         "commit answer lost",
			result:       commandScenarioResult{Stage: "command-commit-unconfirmed"},
			err:          readErr,
			wantNotice:   true,
			wantCategory: operationresultdisplay.CategoryOutcomeUnknown,
		},
		{
			name:       "successful completion without error",
			result:     commandScenarioResult{Stage: "completed", Command: command, Observation: observation},
			err:        nil,
			wantNotice: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			view, notice, err := customSubmitResultDisplay(test.result, test.err)
			if err != nil {
				t.Fatal(err)
			}
			if notice != test.wantNotice {
				t.Fatalf("notice=%t want=%t view=%+v", notice, test.wantNotice, view)
			}
			if notice && view.Category != test.wantCategory {
				t.Fatalf("category=%s want=%s", view.Category, test.wantCategory)
			}
			if !notice && view != (operationresultdisplay.View{}) {
				t.Fatalf("a non-notice result returned a view: %+v", view)
			}
		})
	}
}

func TestCustomSubmitCommandWasAttemptedKeepsPreCommandDenialsEditable(t *testing.T) {
	for _, test := range []struct {
		name    string
		result  commandScenarioResult
		attempt bool
	}{
		{"completed", commandScenarioResult{Stage: "completed"}, true},
		{"observation", commandScenarioResult{Stage: "observation"}, true},
		{"command effect failed", commandScenarioResult{Stage: "command-effect-failed"}, true},
		{"command commit unconfirmed", commandScenarioResult{Stage: "command-commit-unconfirmed"}, true},
		{"command result present", commandScenarioResult{Stage: "validation-not-satisfied", Command: &businessResultProjection{}}, true},
		{"validation denial", commandScenarioResult{Stage: "validation-not-satisfied"}, false},
		{"authorization denial", commandScenarioResult{Stage: "authorization-denied"}, false},
		{"command stage without a command result", commandScenarioResult{Stage: "command"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := customSubmitCommandWasAttempted(test.result); got != test.attempt {
				t.Fatalf("attempted=%t want=%t", got, test.attempt)
			}
		})
	}
}

func postCustomSubmit(t *testing.T, handler http.Handler, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/custom-submit", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return postCustomSubmitRequest(t, handler, request)
}

// postCustomSubmitRequest sends the POST and follows its 303 to the GET
// display receipt, the same navigation a browser performs. The returned
// recorder is the result page's response.
func postCustomSubmitRequest(t *testing.T, handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("custom-submit POST status=%d want 303: %s", recorder.Code, recorder.Body.String())
	}
	location := recorder.Header().Get("Location")
	if !strings.HasPrefix(location, customSubmitResultPrefix) {
		t.Fatalf("custom-submit POST redirected to %q, want a GET display receipt", location)
	}
	get := httptest.NewRequest(http.MethodGet, location, nil)
	result := httptest.NewRecorder()
	handler.ServeHTTP(result, get)
	return result
}

type recordingCommandScenarioRunner struct {
	calls  []commandScenarioInput
	result commandScenarioResult
	err    error
}

func (*recordingCommandScenarioRunner) ApplicationID() string { return "order_entry" }

func (r *recordingCommandScenarioRunner) RunCommand(
	_ context.Context,
	input commandScenarioInput,
) (commandScenarioResult, error) {
	r.calls = append(r.calls, input)
	return r.result, r.err
}

// The custom page uses a positional join. A missing, shifted, or swapped
// answer must fail before any row is rendered, rather than showing the wrong
// rule result next to a business row (or returning a partial HTTP 200).
func TestCustomSubmitUIRejectsMisalignedRowAnswersBeforeRendering(t *testing.T) {
	custom, _, err := referenceScenarioTemplates()
	if err != nil {
		t.Fatal(err)
	}
	server := &webTargetServer{customSubmit: custom}
	aligned := []rowAnswerProjection{
		{RowIndex: 0, Answers: []ruleAnswerProjection{{Rule: "quantity_positive", Result: "satisfied"}}},
		{RowIndex: 1, Answers: []ruleAnswerProjection{{Rule: "quantity_positive", Result: "not-satisfied"}}},
	}
	for _, test := range []struct {
		name    string
		answers []rowAnswerProjection
		status  int
	}{
		{name: "aligned", answers: aligned, status: http.StatusOK},
		{name: "missing answer", answers: aligned[:1], status: http.StatusInternalServerError},
		{name: "extra answer", answers: append(append([]rowAnswerProjection{}, aligned...), rowAnswerProjection{RowIndex: 2}), status: http.StatusInternalServerError},
		{name: "swapped positions", answers: []rowAnswerProjection{aligned[1], aligned[0]}, status: http.StatusInternalServerError},
		{name: "shifted position", answers: []rowAnswerProjection{aligned[0], {RowIndex: 2}}, status: http.StatusInternalServerError},
	} {
		t.Run(test.name, func(t *testing.T) {
			read := &readScenarioResult{
				OrderLineRows: make([]semanticRowProjection, 2),
				RowAnswers:    test.answers,
				// A page must name the read its answers belong to. The aligned
				// case therefore carries a complete identity; the others are
				// refused for their answer lists, which is what this test pins.
				ReadIdentity: readIdentityProjection{
					SelectedOrderKey: "1001",
					Environment:      "development",
					Pattern:          "order_entry.order_lines",
					Database:         "sales_core",
					Contract:         "sales_core.order_line",
					Query:            "find_by_order",
					InputOrderID:     "1001",
					RowCount:         2,
				},
			}
			response := httptest.NewRecorder()
			server.renderCustomSubmit(response, http.StatusOK, customSubmitPageData{
				Result: &commandScenarioResult{Stage: "completed", Read: read},
			})
			if response.Code != test.status {
				t.Fatalf("status=%d want=%d body=%q", response.Code, test.status, response.Body.String())
			}
			body := response.Body.String()
			if test.status == http.StatusOK {
				if !strings.Contains(body, "quantity_positive") || !strings.Contains(body, "not-satisfied") {
					t.Fatalf("aligned row answers were not rendered: %q", body)
				}
				// A Read without relation-level rules must still identify its
				// scope. Hiding the identity behind RelationAnswers loses the
				// provenance of otherwise valid row-only rule answers.
				if !strings.Contains(body, `id="read-identity"`) ||
					!strings.Contains(body, "<td>1001</td>") ||
					strings.Contains(body, `id="relation-answers"`) {
					t.Fatalf("row-only Read did not show its identity independently: %q", body)
				}
			} else {
				if !strings.Contains(body, "cannot render row answers") || strings.Contains(body, "Line 0") || strings.Contains(body, "quantity_positive") {
					t.Fatalf("misaligned rows leaked into a page: %q", body)
				}
			}
		})
	}
}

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
