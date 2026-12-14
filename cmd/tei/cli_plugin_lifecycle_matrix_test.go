package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestPluginLifecycleMatrixAtTheCLI pins what the six plugin lifecycle
// operations actually answer on the reference Workspace (P0-3, #951/#1251/#1016).
//
// The point is not that every operation succeeds. Two of them refuse, and the
// refusals are part of the contract: dependency closure and version
// compatibility read SB-1 package bytes, so they cannot answer a question about
// a plugin the Workspace merely declares. A reader who mistakes "the CLI has a
// dependency-closure command" for "the CLI resolves the dependencies of my
// declared plugins" is exactly the confusion this test prevents.
//
// The Expected here is independent of the implementation: each outcome was
// measured with a real binary built from main and recorded in
// plan/evidence/PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14/. When a change makes one
// of these answers move, this test fails and the record must be revisited
// deliberately rather than drifting.
func TestPluginLifecycleMatrixAtTheCLI(t *testing.T) {
	binary := sharedCLIBinary(t)
	reference := filepath.Join("..", "..", "reference", "workspace")

	run := func(wantExit int, args ...string) cliResultEnvelope {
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
		if got != wantExit {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q",
				args, got, wantExit, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q wrote stderr on the envelope path: %q", args, stderr.String())
		}
		var envelope cliResultEnvelope
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Fatalf("argv=%q is not envelope JSON: %v", args, err)
		}
		return envelope
	}

	// 1. Discovery finds a declared plugin by term, and says what it did not establish.
	search := run(0, "plugin-catalog-search", "-workspace", reference, "-term", "postgres")
	if !search.OK || search.Result == nil {
		t.Fatalf("discovery must succeed: %+v", search)
	}
	var searchShape struct {
		CatalogSize    int      `json:"catalogSize"`
		TotalMatched   int      `json:"totalMatched"`
		NotEstablished []string `json:"notEstablished"`
	}
	if err := reMarshal(search.Result, &searchShape); err != nil {
		t.Fatal(err)
	}
	if searchShape.CatalogSize == 0 || searchShape.TotalMatched == 0 {
		t.Fatalf("discovery found nothing in the reference catalog: %+v", searchShape)
	}
	// Discovery is not selection: it must keep saying so.
	if !containsString(searchShape.NotEstablished, "environment-selection") {
		t.Errorf("discovery must not claim environment selection: %+v", searchShape.NotEstablished)
	}

	// 2. Selection reports the resolver's own outcome, never a second resolution.
	inventory := run(0, "plugin-inventory", "-workspace", reference, "-environment", "development")
	if !inventory.OK || inventory.Result == nil {
		t.Fatalf("selection must succeed: %+v", inventory)
	}
	var inventoryShape struct {
		ScanState string `json:"scanState"`
		Resolver  struct {
			Resolved bool `json:"resolved"`
		} `json:"resolver"`
		Roles []struct {
			Target          string   `json:"target"`
			Status          string   `json:"status"`
			CapabilityKinds []string `json:"capabilityKinds"`
		} `json:"roles"`
	}
	if err := reMarshal(inventory.Result, &inventoryShape); err != nil {
		t.Fatal(err)
	}
	if !inventoryShape.Resolver.Resolved {
		t.Fatalf("the reference environment must resolve: %+v", inventoryShape)
	}

	// 3. Configuration pins exact versions and fingerprints.
	lock := run(0, "plugin-lock", "-workspace", reference, "-environment", "development")
	if !lock.OK || lock.Result == nil {
		t.Fatalf("configuration must succeed: %+v", lock)
	}
	lockPath := filepath.Join(t.TempDir(), "plugin-lock.json")
	if err := os.WriteFile(lockPath, lockJSONBytes(t, lockRawOf(t, lock)), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Execution stops at the plan. It names a boundary and a trust level and
	// grants nothing; there is no invocation result in this response.
	plan := run(0, "plugin-runtime-plan", "-workspace", reference,
		"-environment", "development", "-plugin-lock", lockPath)
	if !plan.OK || plan.Result == nil {
		t.Fatalf("runtime plan must succeed: %+v", plan)
	}
	var planShape struct {
		PluginLockFingerprint    string `json:"pluginLockFingerprint"`
		RuntimePolicyFingerprint string `json:"runtimePolicyFingerprint"`
		Plugins                  []struct {
			Boundary string `json:"boundary"`
			Trust    string `json:"trust"`
		} `json:"plugins"`
	}
	if err := reMarshal(plan.Result, &planShape); err != nil {
		t.Fatal(err)
	}
	if planShape.PluginLockFingerprint == "" || planShape.RuntimePolicyFingerprint == "" {
		t.Fatalf("the plan must carry both fingerprints: %+v", planShape)
	}
	if len(planShape.Plugins) == 0 {
		t.Fatalf("the plan must name the locked plugins: %+v", planShape)
	}
	for _, p := range planShape.Plugins {
		if p.Boundary == "" || p.Trust == "" {
			t.Errorf("a planned plugin must name its boundary and trust: %+v", p)
		}
	}

	// 5. Exchange plans an update only against a supplied lock. Without one it
	// says so instead of inventing a target.
	exchange := run(0, "plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "update", "-plugin", "tei.database.postgres")
	if !exchange.OK || exchange.Result == nil {
		t.Fatalf("the exchange plan must complete as an observation: %+v", exchange)
	}
	var exchangeShape struct {
		Reasons []struct {
			Code string `json:"code"`
		} `json:"reasons"`
		Candidates []json.RawMessage `json:"candidates"`
	}
	if err := reMarshal(exchange.Result, &exchangeShape); err != nil {
		t.Fatal(err)
	}
	if len(exchangeShape.Candidates) != 0 {
		t.Errorf("update without a lock must not propose candidates: %+v", exchangeShape)
	}
	if len(exchangeShape.Reasons) == 0 || exchangeShape.Reasons[0].Code != "lock-not-provided" {
		t.Errorf("update without a lock must name lock-not-provided: %+v", exchangeShape)
	}

	// 6. Dependency resolution has two doors. The package door refuses a
	// workspace-only question, and the refusal is an input problem (exit 2).
	for _, command := range []string{"plugin-dependency-closure", "plugin-version-compatibility"} {
		refusal := run(2, command, "-workspace", reference, "-environment", "development")
		if refusal.OK {
			t.Fatalf("%s must refuse a workspace-only question: %+v", command, refusal)
		}
		if refusal.Error == nil || refusal.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("%s refusal code: %+v", command, refusal.Error)
		}
	}

	// The common foundation is not complete, and the report must keep saying so.
	// Language, Operator and test/diagnostic tooling have no adopted plugin
	// contract; the target generator is a build-input axis, not a plugin row.
	// Adopting one of them is a #951 contract decision: when it happens, this
	// expectation must be changed deliberately, together with the record.
	roleStatus := map[string]string{}
	roleKinds := map[string]int{}
	for _, role := range inventoryShape.Roles {
		roleStatus[role.Target] = role.Status
		roleKinds[role.Target] = len(role.CapabilityKinds)
	}
	for _, target := range []string{"language-plugin", "operator", "test-diagnostic"} {
		if roleStatus[target] != "role-contract-not-adopted" {
			t.Errorf("%s status=%q; adopting a contract is a #951 decision and must update the lifecycle record",
				target, roleStatus[target])
		}
		if roleKinds[target] != 0 {
			t.Errorf("%s must not name a capability kind while unadopted", target)
		}
	}
	if roleStatus["target-generator"] != "build-input-axis" {
		t.Errorf("target-generator status=%q want build-input-axis", roleStatus["target-generator"])
	}
	if roleStatus["data-provider"] != "represented" || roleKinds["data-provider"] == 0 {
		t.Errorf("data-provider must be represented by real kinds: %q kinds=%d",
			roleStatus["data-provider"], roleKinds["data-provider"])
	}
}

// lockRawOf re-encodes an envelope the way the lock writer expects it.
func lockRawOf(t *testing.T, envelope cliResultEnvelope) []byte {
	t.Helper()
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatalf("re-encode lock envelope: %v", err)
	}
	return raw
}
