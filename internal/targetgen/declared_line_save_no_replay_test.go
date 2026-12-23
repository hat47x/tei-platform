package targetgen_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Go's HTTP transport replays a POST that carries an idempotency header when a
// reused connection fails before the answer arrives. The generated route copies
// the caller's headers, so without a guard such a save reaches the Host twice:
// the first may commit and the second then answers "conflict, nothing written".
// The Host here is synthetic and no database is used.
func TestTheGeneratedSaveRouteDoesNotReplayAnIdempotentPostAfterALostAnswer(t *testing.T) {
	root := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	var drop atomic.Bool
	var posts, reused atomic.Int64
	var warm atomic.Value // remote address of the last answered request
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		if !drop.Load() {
			warm.Store(r.RemoteAddr)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"status":"rejected","code":"SAVE_EXPECTED_STATE_CONFLICT","conflict":"row-version"}`))
			return
		}
		if warm.Load() == r.RemoteAddr {
			reused.Add(1)
		}
		connection, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = connection.Close() // the request was read; its answer is lost
		}
	}))
	defer host.Close()
	app := startDeclaredApp(t, root, host.URL)

	save := func(t *testing.T, header string) (int, string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, "http://"+app+"/order-lines/unit-price",
			strings.NewReader(`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1"}`))
		if err != nil {
			t.Fatal(err)
		}
		if header != "" {
			request.Header.Set(header, "synthetic-key")
		}
		response, err := (&http.Client{Timeout: 40 * time.Second}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var answer struct{ Status string }
		if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, answer.Status
	}

	for _, header := range []string{"", "Idempotency-Key", "X-Idempotency-Key"} {
		t.Run("header="+header, func(t *testing.T) {
			drop.Store(false)
			if status, answer := save(t, ""); status != http.StatusConflict || answer != "rejected" {
				t.Fatalf("warm-up answered %d %q, want 409 rejected", status, answer)
			}
			drop.Store(true)
			posts.Store(0)
			reused.Store(0)
			status, answer := save(t, header)
			if reused.Load() == 0 {
				t.Fatal("precondition not met: the app did not reuse its Host connection")
			}
			if posts.Load() != 1 {
				t.Errorf("one save reached the Host %d times, want once", posts.Load())
			}
			if status != http.StatusBadGateway || answer != "unknown" {
				t.Errorf("a lost answer became %d %q, want 502 unknown", status, answer)
			}
		})
	}
}

// A redirect does not say whether the Host wrote. Following a 301, 302 or 303
// turns the POST into a GET, and that page's 4xx was then reported as "rejected,
// nothing written". The Host here is synthetic and no database is used.
func TestTheGeneratedSaveRouteReportsARedirectedAnswerAsUnknown(t *testing.T) {
	root := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	var redirect, posts, followed atomic.Int64
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed.Add(1)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		posts.Add(1)
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(int(redirect.Load()))
	}))
	defer host.Close()
	app := startDeclaredApp(t, root, host.URL)

	for _, code := range []int{301, 302, 303, 307, 308} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			redirect.Store(int64(code))
			posts.Store(0)
			followed.Store(0)
			response, err := (&http.Client{Timeout: 40 * time.Second}).Post("http://"+app+"/order-lines/unit-price", "application/json",
				strings.NewReader(`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1"}`))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var answer struct{ Status string }
			if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadGateway || answer.Status != "unknown" {
				t.Errorf("a redirected save became %d %q, want 502 unknown", response.StatusCode, answer.Status)
			}
			if posts.Load() != 1 || followed.Load() != 0 {
				t.Errorf("the save reached the Host %d times and the redirect target %d times, want 1 and 0", posts.Load(), followed.Load())
			}
		})
	}
}
