package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

var b64 = base64.RawURLEncoding.EncodeToString
var key = ed25519.NewKeyFromSeed(bytes.Repeat([]byte("s"), 32))
var csrf = webcomposition.CSRFConfig{Key: bytes.Repeat([]byte("n"), 32)}

func main() {
	if os.Args[1] == "cfg" { // probe cfg out.json
		out, _ := json.Marshal(map[string]any{
			"operationId": "order_entry.update.sales.order_line", "actionId": "order_entry.line_update_http",
			"session": map[string]any{"headerName": "X-TEI-Identity-Token", "providerId": "corp-idp", "issuer": "https://idp.example.test/tenant-a",
				"clientId": "tei-order-entry", "keyId": "k1", "publicKey": b64(key.Public().(ed25519.PublicKey))},
			"csrfKey": b64(csrf.Key), "links": map[string]string{"editor": "subject-order-editor"}, "scopeOrderId": "1001",
		})
		os.WriteFile(os.Args[2], out, 0o600)
		return
	}
	// probe post URL BODY
	h, _ := json.Marshal(map[string]any{"alg": "EdDSA", "kid": "k1"})
	c, _ := json.Marshal(map[string]any{"iss": "https://idp.example.test/tenant-a", "sub": "editor", "aud": "tei-order-entry",
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Add(-time.Minute).Unix()})
	s := b64(h) + "." + b64(c)
	issuer, err := webcomposition.NewCSRFIssuer(csrf)
	if err != nil {
		panic(err)
	}
	issued, err := issuer.Issue(webcomposition.Principal{ProviderID: "corp-idp", Issuer: "https://idp.example.test/tenant-a", Subject: "editor", PrincipalID: "principal-editor"})
	if err != nil {
		panic(err)
	}
	// the revision the caller was generated from is supplied by the probe
	req, _ := http.NewRequest("POST", os.Args[2], bytes.NewReader([]byte(os.Args[3])))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TEI-Identity-Token", s+"."+b64(ed25519.Sign(key, []byte(s))))
	req.AddCookie(issued.Cookie)
	req.Header.Set("X-CSRF-Token", issued.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	fmt.Println(resp.StatusCode, string(bytes.TrimSpace(raw)))
}
