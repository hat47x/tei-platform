package targetgen_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A Host 4xx that attempts an operation answer but cannot be read as one does
// not establish that nothing was written. A plain text, empty or status-less
// object 4xx is a refusal before the change, as before. The Host here is
// synthetic and no database is used.
func TestTheGeneratedSaveRouteDoesNotTurnAnUnreadableHostAnswerIntoARefusal(t *testing.T) {
	root := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	var reply atomic.Value // the body the Host answers with
	var replyStatus, posts atomic.Int64
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(int(replyStatus.Load()))
		_, _ = io.WriteString(w, reply.Load().(string))
	}))
	defer host.Close()
	app := startDeclaredApp(t, root, host.URL)

	const failed = `{"status":"rejected","code":"COMMAND_EXECUTION_FAILED"}`
	const conflict = `{"status":"rejected","code":"SAVE_EXPECTED_STATE_CONFLICT","conflict":"row-version"}`
	for _, tc := range []struct {
		name, body string
		hostStatus int
		wantStatus int
		wantCode   string
	}{
		{"code of another type", `{"status":"rejected","code":42}`, 409, 502, "HOST_OUTCOME_UNKNOWN"},
		{"conflict of another type", `{"status":"rejected","code":"SAVE_EXPECTED_STATE_CONFLICT","conflict":[]}`, 409, 502, "HOST_OUTCOME_UNKNOWN"},
		{"unrecognized status", `{"status":"partial"}`, 409, 502, "HOST_OUTCOME_UNKNOWN"},
		{"status of another type", `{"status":409}`, 409, 502, "HOST_OUTCOME_UNKNOWN"},
		{"null status", `{"status":null}`, 409, 502, "HOST_OUTCOME_UNKNOWN"},
		{"truncated", failed[:len(failed)-5], 409, 502, "HOST_OUTCOME_UNKNOWN"},
		{"truncated after leading space", " \r\n\t{\"status\":\"rej", 409, 502, "HOST_OUTCOME_UNKNOWN"},
		{"trailing garbage", failed + "x", 400, 502, "HOST_OUTCOME_UNKNOWN"},
		{"two objects", failed + failed, 400, 502, "HOST_OUTCOME_UNKNOWN"},
		{"over the read limit", failed + strings.Repeat(" ", 1<<20), 400, 502, "HOST_OUTCOME_UNKNOWN"},
		{"plain text", "forbidden\n", 403, 403, "HOST_REFUSED"},
		{"empty", "", 401, 401, "HOST_REFUSED"},
		{"object without a status", `{"error":"csrf"}`, 403, 403, "HOST_REFUSED"},
		{"a readable rejection", conflict, 409, 409, "SAVE_EXPECTED_STATE_CONFLICT"},
		{"the isolation refusal", `{"status":"rejected","code":"ENVIRONMENT_PREREQUISITE_MISMATCH"}`, 503, 503, "ENVIRONMENT_PREREQUISITE_MISMATCH"},
		{"the isolation refusal beside a conflict", `{"status":"rejected","code":"ENVIRONMENT_PREREQUISITE_MISMATCH","conflict":"missing"}`, 503, 502, "HOST_OUTCOME_UNKNOWN"},
		{"another 503", `{"status":"rejected","code":"TARGET_PERMISSION_UNAVAILABLE"}`, 503, 502, "HOST_OUTCOME_UNKNOWN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply.Store(tc.body)
			replyStatus.Store(int64(tc.hostStatus))
			posts.Store(0)
			response, err := (&http.Client{Timeout: 40 * time.Second}).Post("http://"+app+"/order-lines/unit-price", "application/json",
				strings.NewReader(`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1"}`))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var answer struct{ Status, Code string }
			if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
				t.Fatal(err)
			}
			wantAnswer := "rejected"
			if tc.wantStatus == http.StatusBadGateway {
				wantAnswer = "unknown"
			}
			if response.StatusCode != tc.wantStatus || answer.Status != wantAnswer || answer.Code != tc.wantCode {
				t.Errorf("Host %d became %d %s %s, want %d %s %s", tc.hostStatus, response.StatusCode, answer.Status, answer.Code, tc.wantStatus, wantAnswer, tc.wantCode)
			}
			if posts.Load() != 1 {
				t.Errorf("one save reached the Host %d times, want once", posts.Load())
			}
		})
	}
}
