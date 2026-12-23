//go:build !tei_repair_only && !tei_api_only

package main

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"time"
)

// A custom-submit POST computes a result page once. The POST answer is a 303
// to a GET display receipt so that refreshing or going back to the shown page
// cannot run the command again. The receipt is not an operation identifier,
// not a business lookup, and not a grant: it cannot be addressed by a
// business key or an operation ID, it does not read a database, and it lives
// only in this process for a short time.
const (
	customSubmitResultPrefix    = "/custom-submit/result/"
	customSubmitReceiptTTL      = 30 * time.Minute
	customSubmitReceiptCapacity = 128
)

type customSubmitReceipt struct {
	status int
	data   customSubmitPageData
	stored time.Time
}

type customSubmitReceiptStore struct {
	mu      sync.Mutex
	entries map[string]customSubmitReceipt
	order   []string
	now     func() time.Time
	token   func() (string, error)
}

func newCustomSubmitReceiptStore() *customSubmitReceiptStore {
	return &customSubmitReceiptStore{
		entries: make(map[string]customSubmitReceipt),
		now:     time.Now,
		token:   newCustomSubmitReceiptToken,
	}
}

func newCustomSubmitReceiptToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// customSubmitReceipts is the in-memory display-only receipt registry for this
// reference process. It is deliberately not persisted: after a restart there
// is no result to show, and the missing-receipt page never invites a resend.
var customSubmitReceipts = newCustomSubmitReceiptStore()

func (s *customSubmitReceiptStore) prune(now time.Time) {
	for i := len(s.order) - 1; i >= 0; i-- {
		token := s.order[i]
		receipt, ok := s.entries[token]
		if ok && now.Sub(receipt.stored) < customSubmitReceiptTTL {
			continue
		}
		delete(s.entries, token)
		s.order = append(s.order[:i], s.order[i+1:]...)
	}
}

func (s *customSubmitReceiptStore) put(status int, data customSubmitPageData) (string, error) {
	token, err := s.token()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.prune(now)
	for len(s.entries) >= customSubmitReceiptCapacity && len(s.order) > 0 {
		oldest := s.order[0]
		s.order = s.order[1:]
		delete(s.entries, oldest)
	}
	s.entries[token] = customSubmitReceipt{status: status, data: data, stored: now}
	s.order = append(s.order, token)
	return token, nil
}

func (s *customSubmitReceiptStore) get(token string) (customSubmitReceipt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	receipt, ok := s.entries[token]
	if !ok {
		s.prune(now)
		return customSubmitReceipt{}, false
	}
	if now.Sub(receipt.stored) >= customSubmitReceiptTTL {
		delete(s.entries, token)
		s.prune(now)
		return customSubmitReceipt{}, false
	}
	return receipt, true
}

func (s *webTargetServer) handleCustomSubmitResult(w http.ResponseWriter, r *http.Request) {
	// This GET only displays a short-lived receipt. Even a malformed-token 404
	// or wrong-method response belongs to that result path and must not be kept.
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, customSubmitResultPrefix)
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	receipt, ok := customSubmitReceipts.get(token)
	if !ok {
		// A GET that cannot show the POST's result must not turn into an empty
		// form that invites the same operation to be sent again. The display
		// receipt is gone; the outcome is not thereby known to be a failure.
		s.renderCustomSubmit(w, http.StatusNotFound, customSubmitPageData{
			Projection:        s.projection,
			SubmitUnavailable: "この結果表示の記録はありません（保持期限切れ、またはサーバー再起動）。このGETは操作を送信していません。同じ操作を再送せず、現在の状態を確認してください。",
		})
		return
	}
	s.renderCustomSubmit(w, receipt.status, receipt.data)
}
