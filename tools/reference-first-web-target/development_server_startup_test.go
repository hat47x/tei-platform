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

// The development server starts from workspace.Load, validation and the settings check. A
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

// The normal Host reads the environment-owned settings before it binds. A value
// the design cannot use stops the start; a usable one reaches the bind.
func TestCombinedWebTargetChecksTheEnvironmentSettingsBeforeBinding(t *testing.T) {
	held, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	const header = "# 設定\n\n" +
		"<!-- tei: settings app.startup_check owner=environment refresh=restart -->\n" +
		"| setting | type | required | initial | secret |\n| --- | --- | --- | --- | --- |\n"
	for _, tc := range []struct {
		name, rows string
		env        map[string]string
		want       string // empty means the start reaches the bind
	}{
		{"missing required", "| startup.limit | std.integer | yes | | no |\n", nil, "startup.limit"},
		{"unreadable value", "| startup.limit | std.integer | yes | | no |\n", map[string]string{"STARTUP_LIMIT": "old-value"}, "std.integer"},
		{"secret in the environment", "| startup.limit | std.text | no | | yes |\n", map[string]string{"STARTUP_LIMIT": "old-value"}, "startup.limit"},
		{"two settings, one variable", "| startup.limit | std.text | yes | | no |\n| startup-limit | std.text | yes | | no |\n", map[string]string{"STARTUP_LIMIT": "old-value"}, "STARTUP_LIMIT"},
		{"one name in two sheets", "| startup.limit | std.text | yes | | no |\n\n<!-- tei: settings app.other owner=environment refresh=restart -->\n" +
			"| setting | type | required | initial |\n| --- | --- | --- | --- |\n| startup.limit | std.text | yes | |\n", map[string]string{"STARTUP_LIMIT": "old-value"}, "app.other"},
		{"value outside the declared list", "| startup.limit | startup_check.startup_mode | yes | | no |\n", map[string]string{"STARTUP_LIMIT": "old-value"}, "startup.limit"},
		{"value in the declared list", "| startup.limit | startup_check.startup_mode | yes | | no |\n", map[string]string{"STARTUP_LIMIT": "readonly"}, ""},
		{"absent optional", "| startup.limit | std.integer | no | | no |\n", nil, ""},
		{"readable value", "| startup.limit | std.integer | yes | | no |\n", map[string]string{"STARTUP_LIMIT": "20"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scratch := filepath.Join(t.TempDir(), "workspace")
			copyWorkspaceForRuleChange(t, referenceWorkspacePath(t), scratch)
			if err := os.WriteFile(filepath.Join(scratch, "semantic", "startup_check.tei.md"), []byte(header+tc.rows), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(scratch, "semantic", "startup_mode.tei"),
				[]byte("namespace startup_check\ntype startup_mode from std.text values { \"normal\" \"readonly\" }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			err := runCombinedWebTarget(t.Context(), []string{
				"-workspace", scratch, "-application", "order_entry",
				"-baseline-id", "B", "-baseline-revision", testBaselineRevision,
				"-target-revision", testTargetRevision, "-listen", held.Addr().String(),
				"-legacy-users", legacyFixturePath(t, "users.json"),
				"-legacy-authorization", legacyFixturePath(t, "authorization.json"),
			})
			if err == nil {
				t.Fatal("the Web target served on a held address")
			}
			if tc.want == "" {
				if !strings.HasPrefix(err.Error(), "WEB_TARGET_LISTEN_FAILED:") {
					t.Fatalf("a usable configuration was refused: %v", err)
				}
				return
			}
			if !strings.HasPrefix(err.Error(), "WEB_SETTINGS_UNRESOLVED:") || !strings.Contains(err.Error(), tc.want) ||
				strings.Contains(err.Error(), "old-value") {
				t.Fatalf("error=%v, want a settings refusal naming %s and no value", err, tc.want)
			}
		})
	}
}

// A startup file key this Host does not know may be a renamed or misspelled
// setting, and a field stated twice is ambiguous. Both are refused rather than
// ignored, without quoting a value.
func TestDeclaredUpdateStartupConfigRefusesWhatItDoesNotKnow(t *testing.T) {
	const known = `{"operationId":"o","actionId":"a","csrfKey":"k","links":{"x":"y"},` +
		`"session":{"headerName":"h","providerId":"p","issuer":"i","clientId":"c","keyId":"k","publicKey":"pk"}`
	path := filepath.Join(t.TempDir(), "update.json")
	for _, tc := range []struct{ name, text, want string }{
		{"known keys", known + "}", ""},
		{"unknown key", known + `,"scopeOrder":"1"}`, "scopeOrder"},
		{"second document", known + "} {}", "one JSON document"},
		{"the same value twice", known + `,"operationId":"o"}`, "operationId"},
		{"another value later", known + `,"operationId":"secret-value"}`, "operationId"},
		{"another letter case", known + `,"OperationId":"secret-value"}`, "perationId"},
		{"a folded letter", known + `,"\u017fession":{"issuer":"secret-value"}}`, "more than once"},
		{"inside session", strings.Replace(known, `"issuer":"i"`, `"issuer":"i","issuer":"secret-value"`, 1) + "}", "issuer"},
		{"inside session, another letter case", strings.Replace(known, `"issuer":"i"`, `"issuer":"i","Issuer":"secret-value"`, 1) + "}", "ssuer"},
		{"links that differ in letter case", strings.Replace(known, `"x":"y"`, `"x":"y","X":"z"`, 1) + "}", ""},
		{"a link stated twice", strings.Replace(known, `"x":"y"`, `"x":"y","x":"secret-value"`, 1) + "}", `"x"`},
	} {
		if err := os.WriteFile(path, []byte(tc.text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := readDeclaredUpdateStartupConfig(path)
		if (tc.want == "") != (err == nil) || (err != nil && (!strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret-value"))) {
			t.Errorf("%s: error=%v, want %q", tc.name, err, tc.want)
		}
	}
}

// Every authorization decision re-reads the legacy authorization file, so a
// grant or a revocation written after start applies on the next submit without
// a restart. At the effect, a denial stays a business outcome and only an
// unreadable file is HOST_EFFECT_GRANT_UNAVAILABLE.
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
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(authorizationPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// withRules writes the original file with its rules passed through edit.
	withRules := func(edit func([]any) []any) []byte {
		t.Helper()
		var rule map[string]any
		if err := json.Unmarshal(original, &rule); err != nil {
			t.Fatal(err)
		}
		rule["rules"] = edit(rule["rules"].([]any))
		data, err := json.Marshal(rule)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	withoutSubmit := withRules(func(rules []any) []any {
		var kept []any
		for _, entry := range rules {
			if entry.(map[string]any)["action"] != "execute" {
				kept = append(kept, entry)
			}
		}
		return kept
	})
	write(original)
	runner, err := newReferenceCommandScenarioRunner(loaded.World, legacyFixturePath(t, "users.json"), authorizationPath)
	if err != nil {
		t.Fatal(err)
	}
	standard := runner.hostEffect
	submit := func(login, credential string) (commandScenarioResult, error) {
		t.Helper()
		return runner.RunCommand(context.Background(), commandScenarioInput{
			LoginID: login, Credential: credential, From: "2026-09-18T08:30:00Z", RowIndex: 0,
		})
	}
	denied := func(name string, result commandScenarioResult, err error) {
		t.Helper()
		if err != nil || result.Stage != "authorization-denied" || result.Command != nil || result.Observation != nil {
			t.Fatalf("%s: not a business denial without effect: stage=%s err=%v", name, result.Stage, err)
		}
	}
	if result, err := submit("legacy-order-editor", "editor-secret"); err != nil || result.Stage != "completed" {
		t.Fatalf("an authorized submit did not complete: stage=%s err=%v", result.Stage, err)
	}

	// Revoked in the file the server was started with, between two submits.
	write(withoutSubmit)
	result, err := submit("legacy-order-editor", "editor-secret")
	denied("revoked between submits", result, err)

	// Revoked between the first check and the effect: the standard hostEffect denies.
	runner.hostEffect = func(ctx context.Context, subjectID, resourceID string) error {
		write(withoutSubmit)
		return standard(ctx, subjectID, resourceID)
	}
	write(original)
	result, err = submit("legacy-order-editor", "editor-secret")
	denied("revoked before the effect", result, err)

	// Unreadable right before the effect: the grant is unavailable, not denied.
	runner.hostEffect = func(ctx context.Context, subjectID, resourceID string) error {
		write([]byte("{not json"))
		return standard(ctx, subjectID, resourceID)
	}
	write(original)
	result, err = submit("legacy-order-editor", "editor-secret")
	if err == nil || !strings.Contains(err.Error(), "HOST_EFFECT_GRANT_UNAVAILABLE") ||
		result.Stage != "host-effect-grant-denied" || result.Command != nil {
		t.Fatalf("an unreadable file was not HOST_EFFECT_GRANT_UNAVAILABLE: stage=%s err=%v", result.Stage, err)
	}

	// A grant added after start applies on the next submit.
	runner.hostEffect = standard
	write(original)
	result, err = submit("legacy-order-viewer", "viewer-secret")
	denied("viewer without the grant", result, err)
	write(withRules(func(rules []any) []any {
		return append(rules, map[string]any{
			"organization_code": "SALES", "role_code": "ORDER_VIEWER",
			"action": "execute", "resource": "order_entry.submit_order", "effect": "allow",
		})
	}))
	if result, err := submit("legacy-order-viewer", "viewer-secret"); err != nil || result.Stage != "completed" {
		t.Fatalf("a grant added after start did not apply: stage=%s err=%v", result.Stage, err)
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
