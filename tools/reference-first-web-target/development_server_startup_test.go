//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/workspace"
)

// The development server starts from workspace.Load plus validation only. A
// workspace with a validation error is refused with its diagnostics, before the
// listen address is bound.
func TestCombinedWebTargetRefusesAnInvalidWorkspaceBeforeBinding(t *testing.T) {
	scratch := filepath.Join(t.TempDir(), "workspace")
	copyWorkspaceForRuleChange(t, referenceWorkspacePath(t), scratch)
	application := filepath.Join(scratch, "applications", "order-entry", "application.tei")
	data, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const declared = "uses validation sales.order_line.quantity_positive"
	if !strings.Contains(string(data), declared) {
		t.Fatalf("test setup: %s no longer declares %q", application, declared)
	}
	broken := strings.Replace(string(data), declared, "uses validation sales.order_line.no_such_rule", 1)
	if err := os.WriteFile(application, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	// Hold the address: a start that reached the bind would fail with
	// WEB_TARGET_LISTEN_FAILED instead of the validation refusal.
	held, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	err = runCombinedWebTarget(t.Context(), []string{
		"-workspace", scratch, "-application", "order_entry",
		"-baseline-id", "B", "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", held.Addr().String(),
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", legacyFixturePath(t, "authorization.json"),
	})
	if err == nil || !strings.HasPrefix(err.Error(), "WORKSPACE_INVALID:") || !strings.Contains(err.Error(), "error\t") {
		t.Fatalf("an invalid workspace was not refused with its diagnostics: %v", err)
	}
}

// The standard hostEffect re-reads the legacy authorization file right before
// each state change, so a revocation written between two submits is honoured
// without a restart.
func TestStandardHostEffectHonoursARevocationWithoutRestart(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspacePath(t))
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(legacyFixturePath(t, "authorization.json"))
	if err != nil {
		t.Fatal(err)
	}
	authorizationPath := filepath.Join(t.TempDir(), "authorization.json")
	if err := os.WriteFile(authorizationPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	runner, err := newReferenceCommandScenarioRunner(loaded.World, legacyFixturePath(t, "users.json"), authorizationPath)
	if err != nil {
		t.Fatal(err)
	}
	submit := func() commandScenarioResult {
		t.Helper()
		result, _ := runner.RunCommand(context.Background(), commandScenarioInput{
			LoginID: "legacy-order-editor", Credential: "editor-secret",
			From: "2026-09-18T08:30:00Z", RowIndex: 0,
		})
		return result
	}
	if result := submit(); result.Stage != "completed" {
		t.Fatalf("an authorized submit did not complete: stage=%s", result.Stage)
	}

	// Revoke the submit permission in the file the server was started with.
	var rule map[string]any
	if err := json.Unmarshal(original, &rule); err != nil {
		t.Fatal(err)
	}
	var kept []any
	for _, entry := range rule["rules"].([]any) {
		if entry.(map[string]any)["action"] != "execute" {
			kept = append(kept, entry)
		}
	}
	rule["rules"] = kept
	revoked, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authorizationPath, revoked, 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := runner.RunCommand(context.Background(), commandScenarioInput{
		LoginID: "legacy-order-editor", Credential: "editor-secret",
		From: "2026-09-18T08:30:00Z", RowIndex: 0,
	})
	if err == nil || !strings.Contains(err.Error(), "HOST_EFFECT_GRANT_UNAVAILABLE") || result.Stage != "host-effect-grant-denied" {
		t.Fatalf("a revoked submit was not refused at the effect: stage=%s err=%v", result.Stage, err)
	}
}

// A Host-supplied hostEffect replaces the standard one behind the HTTP submit.
func TestCombinedWebTargetUsesTheHostSuppliedEffectCheck(t *testing.T) {
	reservation, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := reservation.Addr().String()
	reservation.Close()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(context.Context, string, string) error { return errors.New("denied by host") },
		}, []string{
			"-workspace", referenceWorkspacePath(t), "-application", "order_entry",
			"-baseline-id", "B", "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", addr,
			"-legacy-users", legacyFixturePath(t, "users.json"),
			"-legacy-authorization", legacyFixturePath(t, "authorization.json"),
		})
	}()
	client := &http.Client{Timeout: 2 * time.Second}
	var body string
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(30 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the Web target did not begin serving")
		}
		select {
		case err := <-done:
			t.Fatalf("the Web target exited before serving: %v", err)
		default:
		}
		res, err := client.Post("http://"+addr+"/scenario/submit", "application/json", strings.NewReader(
			`{"loginId":"legacy-order-editor","credential":"editor-secret","from":"2026-09-18T08:30:00Z","row":0}`))
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(res.Body)
		res.Body.Close()
		body = string(data)
		break
	}
	if !strings.Contains(body, "host-effect-grant-denied") || strings.Contains(body, "denied by host") {
		t.Fatalf("the Host-supplied hostEffect was not applied: %s", body)
	}
}

// An effect is refused once the Host context has ended, before or during the check.
func TestHostBoundEffectRefusesAfterTheHostEnds(t *testing.T) {
	passing := func(context.Context, string, string) error { return nil }
	if err := hostBoundEffect(context.Background(), passing)(context.Background(), "s", "r"); err != nil {
		t.Fatalf("a live Host refused a passing check: %v", err)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if err := hostBoundEffect(ended, passing)(context.Background(), "s", "r"); !errors.Is(err, context.Canceled) {
		t.Fatalf("an ended Host allowed the effect: %v", err)
	}
	live, cancelDuring := context.WithCancel(context.Background())
	endsDuringCheck := func(context.Context, string, string) error { cancelDuring(); return nil }
	if err := hostBoundEffect(live, endsDuringCheck)(context.Background(), "s", "r"); !errors.Is(err, context.Canceled) {
		t.Fatalf("a Host that ended during the check allowed the effect: %v", err)
	}
}
