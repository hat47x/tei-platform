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
		{"the permission that cannot be read", `{"status":"rejected","code":"TARGET_PERMISSION_UNAVAILABLE"}`, 503, 503, "TARGET_PERMISSION_UNAVAILABLE"},
		{"the permission beside a conflict", `{"status":"rejected","code":"TARGET_PERMISSION_UNAVAILABLE","conflict":"missing"}`, 503, 502, "HOST_OUTCOME_UNKNOWN"},
		{"no place for the receipt", `{"status":"rejected","code":"RECEIPT_UNAVAILABLE"}`, 503, 503, "RECEIPT_UNAVAILABLE"},
		{"no place for the receipt beside a conflict", `{"status":"rejected","code":"RECEIPT_UNAVAILABLE","conflict":"missing"}`, 503, 502, "HOST_OUTCOME_UNKNOWN"},
		{"another 503", `{"status":"rejected","code":"TRANSITION_GUARD_UNAVAILABLE"}`, 503, 502, "HOST_OUTCOME_UNKNOWN"},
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

// The lookup route and the save route never stand in for each other. A request
// whose route, marker or attempt does not fit is refused before the Host sees
// it, and a Host answer confirms an attempt only when it names that attempt.
func TestTheGeneratedLookupRouteRefusesWhatItCannotTieToOneAttempt(t *testing.T) {
	root := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	type hostAnswer struct {
		status        int
		body, attempt string
	}
	var reply atomic.Value
	var path, writers atomic.Value
	var posts atomic.Int64
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		path.Store(r.URL.Path)
		writers.Store(strings.Join(r.Header.Values("X-Tei-Writer"), ","))
		_, _ = io.Copy(io.Discard, r.Body)
		answer := reply.Load().(hostAnswer)
		if answer.attempt != "" {
			w.Header().Set("X-Tei-Attempt", answer.attempt)
		}
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	defer host.Close()
	const writer = "development/sales/sales_core.order_line"
	bound := startDeclaredApp(t, root, host.URL, writer)
	unbound := startDeclaredApp(t, root, host.URL)

	const save, result = "/order-lines/unit-price", "/order-lines/unit-price/result"
	const attempt, other = "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"
	const applied = `{"status":"applied"}`
	const confirmed = `{"status":"applied","code":"LOOKUP_CONFIRMED"}`
	for _, tc := range []struct {
		name, app, route  string
		markers, attempts []string
		host              hostAnswer
		wantStatus        int
		wantAnswer        string
		wantCode          string
		wantPosts         int64
	}{
		{"a lookup marker on the save route", bound, save, []string{"1"}, []string{attempt}, hostAnswer{200, applied, ""}, 400, "unknown", "INVALID_LOOKUP_ROUTE", 0},
		{"a lookup without its marker", bound, result, nil, []string{attempt}, hostAnswer{200, confirmed, attempt}, 400, "unknown", "INVALID_LOOKUP_ROUTE", 0},
		{"a lookup with another marker", bound, result, []string{"2"}, []string{attempt}, hostAnswer{200, confirmed, attempt}, 400, "unknown", "INVALID_LOOKUP_ROUTE", 0},
		{"a lookup with two markers", bound, result, []string{"1", "1"}, []string{attempt}, hostAnswer{200, confirmed, attempt}, 400, "unknown", "INVALID_LOOKUP_ROUTE", 0},
		{"a lookup without an attempt", bound, result, []string{"1"}, nil, hostAnswer{200, confirmed, attempt}, 400, "unknown", "INVALID_ATTEMPT", 0},
		{"a short attempt", bound, save, nil, []string{attempt[:31]}, hostAnswer{200, applied, ""}, 400, "unknown", "INVALID_ATTEMPT", 0},
		{"an attempt that is not lower-case hexadecimal", bound, save, nil, []string{strings.ToUpper(attempt)}, hostAnswer{200, applied, ""}, 400, "unknown", "INVALID_ATTEMPT", 0},
		{"two attempts", bound, save, nil, []string{attempt, other}, hostAnswer{200, applied, ""}, 400, "unknown", "INVALID_ATTEMPT", 0},
		{"an attempt without an explicit writer", unbound, save, nil, []string{attempt}, hostAnswer{200, applied, ""}, 400, "unknown", "INVALID_ATTEMPT", 0},
		{"a save without an explicit writer", unbound, save, nil, nil, hostAnswer{200, applied, ""}, 200, "applied", "", 1},
		{"a save with one attempt", bound, save, nil, []string{attempt}, hostAnswer{200, applied, ""}, 200, "applied", "", 1},
		{"a confirmed lookup", bound, result, []string{"1"}, []string{attempt}, hostAnswer{200, confirmed, attempt}, 200, "applied", "LOOKUP_CONFIRMED", 1},
		{"the answer of a save", bound, result, []string{"1"}, []string{attempt}, hostAnswer{200, applied, attempt}, 502, "unknown", "LOOKUP_UNAVAILABLE", 1},
		{"a confirmation of another attempt", bound, result, []string{"1"}, []string{attempt}, hostAnswer{200, confirmed, other}, 502, "unknown", "LOOKUP_UNAVAILABLE", 1},
		{"a confirmation that names no attempt", bound, result, []string{"1"}, []string{attempt}, hostAnswer{200, confirmed, ""}, 502, "unknown", "LOOKUP_UNAVAILABLE", 1},
		{"an attempt the Host did not record", bound, result, []string{"1"}, []string{attempt}, hostAnswer{409, `{"status":"unknown","code":"LOOKUP_NOT_RECORDED"}`, ""}, 502, "unknown", "LOOKUP_NOT_RECORDED", 1},
		{"not recorded beside another status", bound, result, []string{"1"}, []string{attempt}, hostAnswer{503, `{"status":"unknown","code":"LOOKUP_NOT_RECORDED"}`, ""}, 502, "unknown", "LOOKUP_UNAVAILABLE", 1},
		{"a refused lookup", bound, result, []string{"1"}, []string{attempt}, hostAnswer{403, `{"status":"rejected","code":"TARGET_PERMISSION_DENIED"}`, ""}, 502, "unknown", "LOOKUP_UNAVAILABLE", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply.Store(tc.host)
			posts.Store(0)
			path.Store("")
			request, err := http.NewRequest(http.MethodPost, "http://"+tc.app+tc.route,
				strings.NewReader(`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1"}`))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Tei-Writer", "forged")
			for _, marker := range tc.markers {
				request.Header.Add("X-Tei-Lookup", marker)
			}
			for _, id := range tc.attempts {
				request.Header.Add("X-Tei-Attempt", id)
			}
			response, err := (&http.Client{Timeout: 40 * time.Second}).Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var answer struct{ Status, Code string }
			if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != tc.wantStatus || answer.Status != tc.wantAnswer || answer.Code != tc.wantCode {
				t.Errorf("answered %d %s %s, want %d %s %s", response.StatusCode, answer.Status, answer.Code, tc.wantStatus, tc.wantAnswer, tc.wantCode)
			}
			if posts.Load() != tc.wantPosts {
				t.Errorf("the Host was asked %d times, want %d", posts.Load(), tc.wantPosts)
			}
			if tc.wantPosts == 1 && path.Load() != tc.route {
				t.Errorf("the Host was asked at %v, want %s", path.Load(), tc.route)
			}
			// The caller never names the writer: the Host gets the generated one or none.
			wantWriter := map[string]string{bound: writer}[tc.app]
			if tc.wantPosts == 1 && writers.Load() != wantWriter {
				t.Errorf("the Host was given the writer %q, want %q", writers.Load(), wantWriter)
			}
		})
	}
}
