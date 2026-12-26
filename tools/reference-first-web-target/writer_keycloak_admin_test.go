//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// changeKeycloakAccount changes only the editor of the disposable writer
// realm. Keep the management token here, out of the browser and its logs.
func changeKeycloakAccount(t *testing.T, action, secret string) {
	t.Helper()
	issuer, err := url.Parse(os.Getenv("TEI_OIDC_ISSUER"))

	if err != nil || issuer.Scheme != "http" || issuer.Hostname() != "127.0.0.1" ||
		issuer.Port() == "" || issuer.User != nil || issuer.Path != "/realms/writer" ||
		issuer.RawQuery != "" || issuer.Fragment != "" || secret == "" ||
		os.Getenv("TEI_OIDC_EDITOR_SUB") != "00000000-0000-4000-8000-000000000101" {
		t.Fatal("requires the disposable writer realm on loopback")
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	var grant struct {
		Token string `json:"access_token"`
	}
	call := func(method, path, body string, status int, result any) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, "http://"+issuer.Host+path, strings.NewReader(body))
		if err != nil {
			t.Fatal("invalid fixture request")
		}
		if grant.Token == "" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			req.Header.Set("Authorization", "Bearer "+grant.Token)
			if body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("Keycloak %s %s failed", method, path)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("Keycloak %s %s: HTTP %d, want %d", method, path, resp.StatusCode, status)
		}
		if result != nil && json.NewDecoder(resp.Body).Decode(result) != nil {
			t.Fatalf("invalid Keycloak response to %s %s", method, path)
		}
	}
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {"writer-fixture"},
		"client_secret": {secret},
	}
	call(http.MethodPost, "/realms/writer/protocol/openid-connect/token", form.Encode(), http.StatusOK, &grant)
	if grant.Token == "" {
		t.Fatal("Keycloak did not return a fixture grant")
	}
	const editor = "/admin/realms/writer/users/00000000-0000-4000-8000-000000000101"
	var user struct {
		ID            string `json:"id"`
		Username      string `json:"username"`
		FirstName     string `json:"firstName"`
		LastName      string `json:"lastName"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"emailVerified"`
		Enabled       *bool  `json:"enabled"`
	}
	observe := func() (bool, int) {
		t.Helper()
		user.Enabled = nil
		call(http.MethodGet, editor, "", http.StatusOK, &user)
		if user.ID != "00000000-0000-4000-8000-000000000101" || user.Username != "editor" || user.Enabled == nil {
			t.Fatal("unexpected editor representation")
		}
		var sessions []json.RawMessage
		call(http.MethodGet, editor+"/sessions", "", http.StatusOK, &sessions)
		if sessions == nil {
			t.Fatal("missing Keycloak session list")
		}
		return *user.Enabled, len(sessions)
	}
	enabled, count := observe()
	switch action {
	case "logout":
		if count == 0 {
			t.Fatal("no live editor session to log out")
		}
		call(http.MethodPost, editor+"/logout", "", http.StatusNoContent, nil)
	case "disable", "enable":
		if action == "disable" && count < 6 {
			t.Fatal("expected three active and three dormant sessions before disabling")
		}
		if enabled == (action == "enable") {
			t.Fatalf("editor already in requested state for %s", action)
		}
		// Include the existing profile in PUT so that changes to required
		// fields cannot force an unrelated profile update at the next login.
		*user.Enabled = action == "enable"
		body, err := json.Marshal(user)
		if err != nil {
			t.Fatal(err)
		}
		call(http.MethodPut, editor, string(body), http.StatusNoContent, nil)
	default:
		t.Fatalf("unknown editor action %q", action)
	}
	after, remaining := observe()
	t.Logf("Keycloak editor %s: enabled %t -> %t, sessions %d -> %d", action, enabled, after, count, remaining)
	if action == "logout" {
		if after != enabled || remaining != 0 {
			t.Fatal("logout did not clear editor sessions while preserving account state")
		}
	} else if after == enabled || remaining != 0 {
		t.Fatalf("%s did not change account state or retained old sessions", action)
	}
}
