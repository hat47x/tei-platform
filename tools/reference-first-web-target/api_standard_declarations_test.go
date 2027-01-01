//go:build tei_api_only && tei_order_only && !tei_repair_only && !tei_frozen_world

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
)

// The Workspace-backed API does not project component designs. It must still
// start with valid declarations, serve the same order through both entry
// points, and refuse a second declaration claiming the same binding.
func TestAPIOrderWithStandardDeclarations(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(referenceWorkspacePath(t))); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := os.ReadFile(filepath.Join(root, "tei.workspace.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	write("tei.workspace.yaml", strings.Replace(string(manifest), "sources:\n", "sources:\n  - standard-components\n  - standard-bindings\n", 1))
	write("standard-components/login.tei", `component tei.std.login v1.2.3 {
        plugin tei.auth.standard v4.5.6
        kind login
        item-group principal data security.authorization_grant {
            item subjectId type std.identifier required
        }
        context application
        function auth.current_subject { intent query output principal context application }
    }`)
	const binding = `bind standard-component tei.std.login v1.2.3 {
        application order_entry
        item principal.subjectId -> security.authorization_grant.subject_id
    }`
	write("standard-bindings/login.tei", binding)
	world, _, err := loadSingleApplicationWorkspace(root, testBaselineID, testBaselineRevision, testTargetRevision)
	if err != nil {
		t.Fatal(err)
	}
	projection, err := buildWebTargetProjection(world, projectionConfig{
		HandoverBaselineID:         testBaselineID,
		BaselineRepositoryRevision: testBaselineRevision,
		TargetBuildRevision:        testTargetRevision,
		ApplicationID:              core.MustCanonicalID("order_entry"),
	})
	if err != nil {
		t.Fatal(err)
	}
	command, err := newReferenceCommandScenarioRunner(world, legacyFixturePath(t, "users.json"), legacyFixturePath(t, "authorization.json"))
	if err != nil {
		t.Fatal(err)
	}
	server, err := newWebTargetServer(projection, newReferenceReadScenarioRunner(world), command)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/scenario/submit", apiBoundCommandPath} {
		const request = `{"loginId":"legacy-order-editor","credential":"editor-secret","from":"2026-09-18T08:30:00Z","row":0}`
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(request))
		req.Header.Set("Content-Type", "application/json")
		if path == apiBoundCommandPath {
			req.Header.Set(apiBoundApplicationHeader, "order_entry")
			req.Header.Set(apiBoundBaselineHeader, testBaselineID)
			req.Header.Set(apiBoundRevisionHeader, testBaselineRevision)
			req.Header.Set(apiBoundTargetHeader, testTargetRevision)
		}
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, req)
		var out webCommandScenarioResponse
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if response.Code != http.StatusOK || out.Result.ApplicationID != "order_entry" || out.Result.Stage != "completed" {
			t.Fatalf("%s: status %d, application %q, stage %q", path, response.Code, out.Result.ApplicationID, out.Result.Stage)
		}
	}
	write("standard-bindings/second.tei", binding)
	_, _, err = loadSingleApplicationWorkspace(root, testBaselineID, testBaselineRevision, testTargetRevision)
	if err == nil || !strings.Contains(err.Error(), "duplicate standard declaration standard-binding:order_entry@tei.std.login@1.2.3") {
		t.Fatalf("duplicate design identity not rejected at startup: %v", err)
	}
}
