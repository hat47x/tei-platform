package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/plugin"
	"tei/internal/plugin/management"
)

// TestPluginInventoryEnvelopeAndModes covers the CLI boundary of
// `plugin-inventory` (#4376): the envelope, the two alternate shapes, the
// failure codes, and the guarantee that the report never carries an "enabled"
// claim or a settings version it cannot derive.
func TestPluginInventoryEnvelopeAndModes(t *testing.T) {
	binary := sharedCLIBinary(t)

	reference := filepath.Join("..", "..", "reference", "workspace")

	runRaw := func(expectedCode int, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != expectedCode {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q", args, got, expectedCode, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q emitted stderr in the envelope path: %q", args, stderr.String())
		}
		return stdout.Bytes()
	}

	run := func(expectedCode int, args ...string) cliResultEnvelope {
		raw := runRaw(expectedCode, args...)
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("argv=%q did not return envelope JSON: %v", args, err)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-inventory/v0" {
			t.Fatalf("argv=%q schemaVersion=%q", args, envelope.SchemaVersion)
		}
		return envelope
	}

	lockPath := filepath.Join(t.TempDir(), "plugin-lock.json")
	lockRaw := runRaw(0, "plugin-lock", "-workspace", reference)
	if err := os.WriteFile(lockPath, lockJSONBytes(t, lockRaw), 0o644); err != nil {
		t.Fatal(err)
	}

	list := run(0, "plugin-inventory", "-workspace", reference, "-environment", "development")
	if !list.OK || list.Result == nil {
		t.Fatalf("unexpected list envelope: %+v", list)
	}
	if list.Mode != pluginInventoryModeList {
		t.Fatalf("list mode=%q want %q", list.Mode, pluginInventoryModeList)
	}
	var listShape map[string]json.RawMessage
	if err := reMarshal(list.Result, &listShape); err != nil {
		t.Fatalf("list result shape: %v", err)
	}
	for _, key := range []string{"schemaVersion", "environment", "scanState", "settingsVersion", "confirmed", "resolver", "rows", "totals", "notModelled", "messages", "authorityLimits"} {
		if _, ok := listShape[key]; !ok {
			t.Errorf("list result is missing %q", key)
		}
	}
	// TEI has no settings store yet: the field must be present and null.
	if string(listShape["settingsVersion"]) != "null" {
		t.Errorf("settingsVersion must be null, got %s", listShape["settingsVersion"])
	}
	if strings.Contains(string(mustJson(t, list.Result)), `"enabled"`) {
		t.Errorf("the inventory must not claim an enabled setting")
	}

	detail := run(0, "plugin-inventory", "-workspace", reference, "-environment", "development",
		"-plugin", "tei.database.postgres", "-plugin-lock", lockPath)
	if !detail.OK || detail.Mode != pluginInventoryModeDetail {
		t.Fatalf("unexpected detail envelope: %+v", detail)
	}
	var detailShape map[string]json.RawMessage
	if err := reMarshal(detail.Result, &detailShape); err != nil {
		t.Fatalf("detail result shape: %v", err)
	}
	for _, key := range []string{"row", "message", "resolver", "authorityLimits"} {
		if _, ok := detailShape[key]; !ok {
			t.Errorf("detail result is missing %q", key)
		}
	}
	var row struct {
		PluginID        string   `json:"pluginId"`
		Declared        bool     `json:"declared"`
		EnvSelected     bool     `json:"envSelected"`
		Resolved        bool     `json:"resolved"`
		LockPinned      *bool    `json:"lockPinned"`
		RuntimeBoundary string   `json:"runtimeBoundary"`
		ReasonCodes     []string `json:"reasonCodes"`
		NotModelled     []string `json:"notModelled"`
	}
	if err := reMarshal(detailShape["row"], &row); err != nil {
		t.Fatalf("detail row: %v", err)
	}
	if row.PluginID != "tei.database.postgres" {
		t.Fatalf("detail row is for %q", row.PluginID)
	}
	if !row.Declared || !row.EnvSelected || !row.Resolved {
		t.Fatalf("the reference plugin must be declared, selected and resolved: %+v", row)
	}
	if row.LockPinned == nil || !*row.LockPinned {
		t.Fatalf("the supplied lock pins this plugin: %+v", row)
	}
	var docPreflight struct {
		PluginID        string `json:"pluginId"`
		Environment     string `json:"environment"`
		SelectionStatus string `json:"selectionStatus"`
		ResolvedVersion string `json:"resolvedVersion"`
		LockPinned      *bool  `json:"lockPinned"`
		SourceBinding   string `json:"sourceBinding"`
		Disclosure      string `json:"disclosure"`
		ReadEligibility string `json:"readEligibility"`
	}
	if err := reMarshal(detailShape["documentReadPreflight"], &docPreflight); err != nil {
		t.Fatalf("document preflight: %v", err)
	}
	if docPreflight.PluginID != row.PluginID ||
		docPreflight.SelectionStatus != "exact-version-pinned" ||
		docPreflight.ResolvedVersion != "1.0.0" ||
		docPreflight.LockPinned == nil || !*docPreflight.LockPinned ||
		docPreflight.SourceBinding != "unbound" ||
		docPreflight.Disclosure != "not-checked" || docPreflight.ReadEligibility != "not-assessed" {
		t.Fatalf("selected plugin is not a qualified Document read: %+v", docPreflight)
	}
	// Exact resolver selection and a matching lock do not provide a Doc
	// binding or an Audience grant. With no lock the selection is unknown.
	unlocked := run(0, "plugin-inventory", "-workspace", reference, "-environment", "development",
		"-plugin", "tei.database.postgres")
	var unlockedDoc struct {
		SelectionStatus string `json:"selectionStatus"`
		LockPinned      *bool  `json:"lockPinned"`
		ReadEligibility string `json:"readEligibility"`
	}
	var unlockedShape map[string]json.RawMessage
	if err := reMarshal(unlocked.Result, &unlockedShape); err != nil {
		t.Fatal(err)
	}
	if err := reMarshal(unlockedShape["documentReadPreflight"], &unlockedDoc); err != nil {
		t.Fatal(err)
	}
	if unlockedDoc.SelectionStatus != "lock-unknown" || unlockedDoc.LockPinned != nil || unlockedDoc.ReadEligibility != "not-assessed" {
		t.Fatalf("a missing lock is not a false lock or a public Doc grant: %+v", unlockedDoc)
	}

	// A declaration visible in the catalogue is not a Plugin selected by
	// this environment, and must not be treated as a public Document owner.
	inactive := run(0, "plugin-inventory", "-workspace", reference, "-environment", "production",
		"-plugin", "tei.editor.intelligence.sql")
	var inactiveShape map[string]json.RawMessage
	if err := reMarshal(inactive.Result, &inactiveShape); err != nil {
		t.Fatal(err)
	}
	var inactiveDoc struct {
		SelectionStatus string `json:"selectionStatus"`
		ReadEligibility string `json:"readEligibility"`
	}
	if err := reMarshal(inactiveShape["documentReadPreflight"], &inactiveDoc); err != nil {
		t.Fatal(err)
	}
	if inactiveDoc.SelectionStatus != "not-selected" || inactiveDoc.ReadEligibility != "not-assessed" {
		t.Fatalf("declared but unselected Plugin is not a Document owner: %+v", inactiveDoc)
	}

	if row.RuntimeBoundary != "in-process" {
		t.Fatalf("a builtin plugin runs in-process, got %q", row.RuntimeBoundary)
	}
	if !hasReason(row.NotModelled, "install") || !hasReason(row.NotModelled, "enable") {
		t.Fatalf("the row must name the install and enable gaps: %+v", row.NotModelled)
	}

	diagnose := run(0, "plugin-inventory", "-workspace", reference, "-environment", "production", "-diagnose")
	if !diagnose.OK || diagnose.Mode != pluginInventoryModeDiagnose {
		t.Fatalf("unexpected diagnose envelope: %+v", diagnose)
	}
	var diagnoseShape struct {
		Rows []struct {
			PluginID    string   `json:"pluginId"`
			ReasonCodes []string `json:"reasonCodes"`
		} `json:"rows"`
		Messages map[string]string `json:"messages"`
	}
	if err := reMarshal(diagnose.Result, &diagnoseShape); err != nil {
		t.Fatalf("diagnose result: %v", err)
	}
	for _, r := range diagnoseShape.Rows {
		if len(r.ReasonCodes) == 0 {
			t.Errorf("diagnose mode must only list rows with a reason code: %+v", r)
		}
	}
	for _, r := range diagnoseShape.Rows {
		for _, code := range r.ReasonCodes {
			if _, ok := diagnoseShape.Messages[code]; !ok {
				t.Errorf("reason code %q has no message", code)
			}
		}
	}

	// Argument failures keep the existing codes: no second failure vocabulary.
	if got := run(2, "plugin-inventory", "-workspace", reference); !got.OK && got.Error != nil && got.Error.Code == resultCodeInvalidArgument {
	} else {
		t.Fatalf("missing -environment must be INVALID_ARGUMENT: %+v", got)
	}
	if got := run(2, "plugin-inventory", "-workspace", reference, "-environment", "no_such_environment"); got.Error == nil || got.Error.Code != resultCodeUnknownEnvironment {
		t.Fatalf("unknown environment code: %+v", got)
	}
	if got := run(2, "plugin-inventory", "-workspace", reference, "-environment", "development", "-plugin-lock", filepath.Join(t.TempDir(), "absent.json")); got.Error == nil || got.Error.Code != resultCodeInvalidPluginLock {
		t.Fatalf("unreadable lock code: %+v", got)
	}
	if got := run(2, "plugin-inventory", "-workspace", reference, "-environment", "development", "-plugin", "tei.no.such.plugin"); got.Error == nil || got.Error.Code != resultCodeInvalidArgument {
		t.Fatalf("unknown plugin detail code: %+v", got)
	}
	// A flag recognized by the shared parser but not consumed by inventory
	// must be refused, not silently ignored as a successful inventory lookup.
	if got := run(2, "plugin-inventory", "-workspace", reference, "-environment", "development", "-scope", "unused"); got.Error == nil || got.Error.Code != resultCodeInvalidArgument ||
		!strings.Contains(got.Error.Message, "plugin-inventory does not accept -scope") {
		t.Fatalf("recognized but unrelated flag was silently accepted: %+v", got)
	}
	if got := run(2, "plugin-inventory", "-workspace", reference, "-environment", "development", "-no-such-option", "x"); got.Error == nil || got.Error.Code != resultCodeInvalidArgument {
		t.Fatalf("unrelated flag code: %+v", got)
	}
}

func mustJson(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func hasReason(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func TestPluginInventoryUsesResolvedVersionFacts(t *testing.T) {
	binary := sharedCLIBinary(t)
	const id = "tei.inventory.probe"
	type revision struct {
		version, cap, role, dependency, digest, external string
	}
	old := revision{"1.0.0", "database.old", "database-provider", "tei.dep.old", strings.Repeat("a", 64), "old"}
	minor := revision{"1.1.0", "editor.new", "editor-intelligence", "tei.dep.new", strings.Repeat("b", 64), "new"}
	major := revision{"2.0.0", "database.other", "database-provider", "tei.dep.other", strings.Repeat("c", 64), "other"}
	write := func(root string, revs []revision, majorVersion int) {
		t.Helper()
		writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: inventory_probe\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n")
		writeWorkspaceFile(t, root, "environments/test/environment.tei", fmt.Sprintf("environment test { plugin %s ^%d }\n", id, majorVersion))
		for i, r := range revs {
			body := "provider postgres"
			if r.role == "editor-intelligence" {
				body = "feature editor.sql_analysis"
			}
			writeWorkspaceFile(t, root, fmt.Sprintf("plugins/p%d/%s/plugin.tei", i, r.version), fmt.Sprintf("plugin %s v%s { runtime builtin artifact { digest %q } requires plugin %s ^1 provides %s %s { %s } external editor runtime %s }\n", id, r.version, "sha256:"+r.digest, r.dependency, r.role, r.cap, body, r.external))
		}
		for i, r := range []revision{old, minor, major} {
			writeWorkspaceFile(t, root, fmt.Sprintf("plugins/d%d/1.0.0/plugin.tei", i), fmt.Sprintf("plugin %s v1.0.0 { runtime builtin }\n", r.dependency))
		}
	}
	run := func(root string, args ...string) ([]byte, error) {
		t.Helper()
		return exec.Command(binary, append(args, "-workspace", root)...).CombinedOutput()
	}
	ok := func(root string, args ...string) []byte {
		t.Helper()
		raw, err := run(root, args...)
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, raw)
		}
		return raw
	}
	result := func(raw []byte, dst any) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK {
			t.Fatalf("result envelope: %v: %s", err, raw)
		}
		if err := reMarshal(envelope.Result, dst); err != nil {
			t.Fatal(err)
		}
	}
	lock := func(root string) []byte {
		t.Helper()
		return lockJSONBytes(t, ok(root, "plugin-lock"))
	}
	single := t.TempDir()
	write(single, []revision{old}, 1)
	ok(single, "validate")
	oldLock := lock(single)
	for _, tc := range []struct {
		name                 string
		revs                 []revision
		want                 revision
		useOldLock, unlocked bool
	}{
		{"single", []revision{old}, old, false, false},
		{"other-major", []revision{old, major}, old, false, false},
		{"other-major-reversed", []revision{major, old}, old, false, false},
		{"minor", []revision{old, minor}, minor, false, false},
		{"minor-reversed", []revision{minor, old}, minor, false, false},
		{"old-lock", []revision{old, minor}, old, true, false},
		{"old-lock-reversed", []revision{minor, old}, old, true, false},
		{"unlocked", []revision{old, minor}, minor, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write(root, tc.revs, 1)
			ok(root, "validate")
			rawLock := lock(root)
			if tc.useOldLock {
				rawLock = oldLock
			}
			var pins plugin.Lock
			if err := json.Unmarshal(rawLock, &pins); err != nil {
				t.Fatal(err)
			}
			var pin plugin.LockedPlugin
			for _, p := range pins.Environments[0].Plugins {
				if string(p.ID) == id {
					pin = p
				}
			}
			if pin.Version != tc.want.version || pin.ArtifactDigest != "sha256:"+tc.want.digest {
				t.Fatalf("lock pin = %+v", pin)
			}
			selection := []string{"-environment", "test"}
			if !tc.unlocked {
				path := filepath.Join(root, "lock.json")
				if err := os.WriteFile(path, rawLock, 0o644); err != nil {
					t.Fatal(err)
				}
				selection = append(selection, "-plugin-lock", path)
			}
			var resolved plugin.ResolvedSet
			result(ok(root, append([]string{"plugin-resolve"}, selection...)...), &resolved)
			if !slices.ContainsFunc(resolved.Plugins, func(p plugin.Identity) bool {
				return string(p.ID) == id && p.Version == tc.want.version
			}) {
				t.Fatalf("resolution = %+v", resolved)
			}
			var detail pluginInventoryDetail
			result(ok(root, append([]string{"plugin-inventory", "-plugin", id}, selection...)...), &detail)
			row := detail.Row
			if !row.Declared || !row.Resolved || !row.EnvSelected || row.Version != tc.want.version ||
				row.ArtifactDigest != pin.ArtifactDigest || !slices.Equal(row.Roles, []string{tc.want.role}) ||
				len(row.Capabilities) != 1 || row.Capabilities[0].ID != tc.want.cap ||
				len(row.Requires) != 1 || row.Requires[0].Plugin != tc.want.dependency ||
				len(row.External) != 1 || row.External[0].Name != tc.want.external ||
				!slices.ContainsFunc(row.Evidence, func(e management.Evidence) bool {
					return e.Kind == "declaration" && e.Fingerprint == pin.Fingerprint
				}) {
				t.Fatalf("mixed or missing version facts: %+v", row)
			}
			doc := detail.DocumentReadPreflight
			expectedStatus := "exact-version-pinned"
			if tc.unlocked {
				expectedStatus = "lock-unknown"
				if row.LockPinned != nil || doc.LockPinned != nil {
					t.Fatalf("unlocked row and preflight claim a pin: %+v %+v", row, doc)
				}
			} else if row.LockPinned == nil || !*row.LockPinned || doc.LockPinned == nil || !*doc.LockPinned {
				t.Fatalf("the selected version is not pinned: %+v %+v", row, doc)
			}
			if doc.SelectionStatus != expectedStatus || doc.ResolvedVersion != tc.want.version ||
				len(doc.Upstream) != 1 || doc.Upstream[0].PluginID != tc.want.dependency ||
				doc.SourceBinding != "unbound" || doc.Disclosure != "not-checked" || doc.ReadEligibility != "not-assessed" {
				t.Fatalf("preflight = %+v", doc)
			}
		})
	}

	t.Run("incompatible-old-lock", func(t *testing.T) {
		root := t.TempDir()
		write(root, []revision{old, major}, 2)
		ok(root, "validate")
		path := filepath.Join(root, "lock.json")
		if err := os.WriteFile(path, oldLock, 0o644); err != nil {
			t.Fatal(err)
		}
		flags := []string{"-environment", "test", "-plugin-lock", path}
		if raw, err := run(root, append([]string{"plugin-resolve"}, flags...)...); err == nil {
			t.Fatalf("old major resolved: %s", raw)
		}
		var detail pluginInventoryDetail
		result(ok(root, append([]string{"plugin-inventory", "-plugin", id}, flags...)...), &detail)
		if detail.Resolver.Resolved || detail.Row.Resolved || detail.Row.LockPinned != nil ||
			detail.DocumentReadPreflight.SelectionStatus == "exact-version-pinned" {
			t.Fatalf("incompatible selection claimed a pin: %+v", detail)
		}
	})

	t.Run("duplicate-exact-identity", func(t *testing.T) {
		root := t.TempDir()
		write(root, []revision{old, old}, 1)
		if raw, err := run(root, "validate"); err == nil {
			t.Fatalf("duplicate accepted: %s", raw)
		}
		if raw, err := run(root, "plugin-resolve", "-environment", "test"); err == nil {
			t.Fatalf("duplicate resolved: %s", raw)
		}
		if raw, err := run(root, "plugin-inventory", "-environment", "test", "-plugin", id); err == nil {
			var detail pluginInventoryDetail
			result(raw, &detail)
			if detail.Resolver.Resolved || detail.Row.Resolved || detail.Row.Declared || detail.Row.LockPinned != nil {
				t.Fatalf("duplicate claimed a declaration or selection: %+v", detail)
			}
		}
	})
}
