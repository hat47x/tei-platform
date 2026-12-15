package remotesupply

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Exercise the actual externalcall lookup through the reference adapter, not
// just the JSON decoder. A rejected observation must never cause another send
// or another lookup to manufacture a successful answer.
func TestRemoteRealizationConsumesOneBoundedLookup(t *testing.T) {
	const valid = `{"item_code":"A-100","available_quantity":5,"ship_on":"2026-12-18"}`
	const changed = `{"item_code":"A-100","available_quantity":9,"ship_on":"2026-12-19"}`
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"changing answer", http.StatusOK, valid, false},
		{"missing answer", http.StatusOK, `{}`, true},
		{"null answer", http.StatusOK, `null`, true},
		{"wrong item", http.StatusOK, `{"item_code":"B-200","available_quantity":5,"ship_on":"2026-12-18"}`, true},
		{"trailing object", http.StatusOK, valid + `{}`, true},
		{"truncated HTTP body", http.StatusOK, valid, true},
		{"cancelled body read", http.StatusOK, valid, true},
		{"no content", http.StatusNoContent, "", true},
		{"not found", http.StatusNotFound, `{}`, true},
		{"redirect", http.StatusFound, "", true},
		{"oversize", http.StatusOK, valid + strings.Repeat(" ", 4<<20), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			supplier := NewServer(testToken, Inventory{"A-100": {Available: 5, ShipOn: "2026-12-18"}})
			post := supplier.Handler()
			var sends, lookups, unexpected atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/supply/answers":
					sends.Add(1)
					post.ServeHTTP(w, r)
				case r.Method == http.MethodGet && r.URL.Path == "/supply/answers/COMP-1":
					n := lookups.Add(1)
					if r.Header.Get("Authorization") != "Bearer "+testToken {
						t.Error("lookup did not carry the configured credential")
					}
					if n != 1 {
						w.Header().Set("Content-Type", "application/json")
						fmt.Fprint(w, changed)
						return
					}
					if tc.status == http.StatusFound {
						w.Header().Set("Location", "/unexpected")
					}
					w.Header().Set("Content-Type", "application/json")
					if tc.name == "truncated HTTP body" || tc.name == "cancelled body read" {
						// A complete JSON prefix is still not a complete HTTP body.
						w.Header().Set("Content-Length", fmt.Sprint(len(tc.body)+1))
					}
					w.WriteHeader(tc.status)
					if tc.body != "" {
						fmt.Fprint(w, tc.body)
					}
					if tc.name == "cancelled body read" {
						w.(http.Flusher).Flush()
						cancel()
					}
				default:
					unexpected.Add(1)
					http.Error(w, "unexpected request", http.StatusBadRequest)
				}
			}))
			defer server.Close()
			invoke := remoteRealization(t, server.URL, testToken)
			got, err := invoke(ctx, supplyInquiry{
				InquiryID: "Q-1", ItemCode: "A-100", RequestedQuantity: 3,
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("answer = %+v, err = %v, want error %v", got, err, tc.wantErr)
			}
			if !tc.wantErr {
				want := supplyAnswer{ItemCode: "A-100", AvailableQuantity: 5, ShipOn: "2026-12-18"}
				if got != want {
					t.Fatalf("answer = %+v, want first observation %+v", got, want)
				}
			} else if got != (supplyAnswer{}) {
				t.Fatalf("rejected observation returned an answer: %+v", got)
			}
			if sends.Load() != 1 || lookups.Load() != 1 || unexpected.Load() != 0 {
				t.Fatalf("send/lookup/unexpected = %d/%d/%d, want 1/1/0",
					sends.Load(), lookups.Load(), unexpected.Load())
			}
		})
	}
}
