//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// The Host already has one effect-time authorization entry that takes the
// authenticated subject and the concrete target resource ("order/<id>"). This
// example composes the declared update through that same entry and confirms
// that the server-confirmed order target arrives there. It does not add a
// second permission evaluator.
func TestTheDeclaredUpdatePassesTheConfirmedTargetToTheHostEffectEntry(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	var seenSubject, seenResource string
	hostEffect := func(_ context.Context, subjectID, resourceID string) error {
		seenSubject, seenResource = subjectID, resourceID
		return nil
	}
	wiring, err := buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, hostEffect, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(wiring.Handler)
	t.Cleanup(server.Close)
	body, err := json.Marshal(map[string]any{
		"order_line_id": "3", "unit_price": "25",
		"expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1",
		"workspaceRevision": revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+wiring.Route, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
	issued, err := csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(response.Body)
	response.Body.Close()
	var answer webcomposition.DeclaredUpdateAnswer
	_ = json.Unmarshal(raw, &answer)
	if response.StatusCode != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("declared update through the Host effect entry: %d %s", response.StatusCode, raw)
	}
	if seenSubject != "subject-order-editor" || seenResource != "order/1001" {
		t.Fatalf("existing hostEffect entry received subject=%q resource=%q, want subject-order-editor / order/1001", seenSubject, seenResource)
	}
}
