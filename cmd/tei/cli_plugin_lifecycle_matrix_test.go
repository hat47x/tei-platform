package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPluginLifecycleMatrixAtTheCLI pins what the six plugin lifecycle
// operations actually answer on the reference Workspace (P0-3, #951/#1251/#1016).
//
// The point is not that every operation succeeds. The two dependency commands
// have DIFFERENT required inputs, and the discovery record says so:
// `plugin-dependency-closure` requires -package AND exactly one of
// -workspace/-world, while `plugin-version-compatibility` requires only -package.
// A reader who sees one refusal and generalizes it to both has misread it — the
// first draft of the lifecycle record did exactly that. Each command's own
// requirement is pinned here, separately.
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

	// 5b. The exchange compares TWO locks: the current one and the target one.
	// Supplying only -plugin-lock still refuses, and the reason moves to the
	// missing target rather than repeating the first one. Then the same pair of
	// identical locks must report no change, and a target whose fingerprint
	// diverges from the declaration must be named rather than adopted. This
	// differential is what shows the comparison is real: a command that always
	// answered "unchanged" would pass the identical case and fail this one.
	currentLockPath := filepath.Join(t.TempDir(), "current-lock.json")
	currentRaw := runRawEnvelope(t, binary, "plugin-lock", "-workspace", reference)
	if err := os.WriteFile(currentLockPath, lockJSONBytes(t, currentRaw), 0o644); err != nil {
		t.Fatal(err)
	}

	updatePlan := func(targetLock string) planUpdateShape {
		t.Helper()
		args := []string{"plugin-plan", "-workspace", reference, "-environment", "development",
			"-action", "update", "-plugin", "tei.database.postgres", "-plugin-lock", currentLockPath}
		if targetLock != "" {
			args = append(args, "-target-lock", targetLock)
		}
		envelope := run(0, args...)
		if !envelope.OK || envelope.Result == nil {
			t.Fatalf("update plan must complete as an observation: %+v", envelope)
		}
		var shape planUpdateShape
		if err := reMarshal(envelope.Result, &shape); err != nil {
			t.Fatal(err)
		}
		return shape
	}

	// Current lock alone: the refusal names the target, not the current lock.
	currentOnly := updatePlan("")
	if len(currentOnly.Reasons) == 0 || currentOnly.Reasons[0].Code != "lock-not-provided" {
		t.Fatalf("update with only the current lock must still refuse: %+v", currentOnly)
	}
	if !strings.Contains(currentOnly.Reasons[0].Message, "-target-lock") {
		t.Errorf("the refusal must name the missing -target-lock: %+v", currentOnly.Reasons[0])
	}
	if len(currentOnly.Candidates) != 0 {
		t.Errorf("a refused update must propose nothing: %+v", currentOnly)
	}

	// Identical locks: everything is unchanged and nothing needs confirming.
	identical := updatePlan(currentLockPath)
	if len(identical.Reasons) != 0 {
		t.Errorf("identical locks must produce no reason: %+v", identical.Reasons)
	}
	if len(identical.Candidates) != 0 || len(identical.Unchanged) == 0 {
		t.Errorf("identical locks must report unchanged plugins and no candidate: %+v", identical)
	}
	if identical.ConfirmationRequired {
		t.Errorf("an unchanged update must not ask for confirmation: %+v", identical)
	}

	// A target lock whose fingerprint diverges from the declared plugin: the
	// plan names the plugin and refuses the contract, rather than adopting it.
	diverged := divergedLockBytes(t, currentRaw, "tei.database.postgres")
	divergedPath := filepath.Join(t.TempDir(), "target-lock.json")
	// divergedLockBytes already returns the bare lock document, so it is written
	// as-is; passing it through lockJSONBytes would look for a second .result.
	if err := os.WriteFile(divergedPath, diverged, 0o644); err != nil {
		t.Fatal(err)
	}
	changed := updatePlan(divergedPath)
	if len(changed.Candidates) != 1 {
		t.Fatalf("a diverged target must name exactly the changed plugin: %+v", changed)
	}
	if len(changed.Unchanged) != len(identical.Unchanged)-1 {
		t.Errorf("only the changed plugin may leave the unchanged set: %+v", changed)
	}
	var named string
	if err := json.Unmarshal(changed.Candidates[0], &named); err != nil {
		t.Fatalf("candidate is not a plugin id: %v", err)
	}
	if named != "tei.database.postgres" {
		t.Errorf("the candidate must be the plugin whose fingerprint moved, got %q", named)
	}
	if len(changed.Reasons) == 0 || changed.Reasons[0].Code != "contract-mismatch" {
		t.Errorf("a diverged target lock must be refused as contract-mismatch: %+v", changed.Reasons)
	}

	// 6. Neither dependency command answers from a workspace alone: both need
	// the package bytes. This is the refusal the first draft over-generalized.
	for _, command := range []string{"plugin-dependency-closure", "plugin-version-compatibility"} {
		workspaceOnly := run(2, command, "-workspace", reference, "-environment", "development")
		if workspaceOnly.OK {
			t.Fatalf("%s must refuse without -package: %+v", command, workspaceOnly)
		}
		if workspaceOnly.Error == nil || workspaceOnly.Error.Code != "INVALID_ARGUMENT" {
			t.Fatalf("%s workspace-only refusal code: %+v", command, workspaceOnly.Error)
		}
	}

	// The package door, with real SB-1 bytes materialized from the example's
	// declarations. This builds nothing and invokes nothing: it derives the
	// canonical package bytes and reads them back.
	example := filepath.Join("..", "..", "examples", "first-plugin")
	packagePath := filepath.Join(t.TempDir(), "tei-memo-store-package.json")
	materialize := run(0, "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", packagePath)
	if !materialize.OK {
		t.Fatalf("materialize must succeed: %+v", materialize)
	}
	if _, err := os.Stat(packagePath); err != nil {
		t.Fatalf("materialize must write the package: %v", err)
	}

	// The closure judges the package AGAINST a workspace, so a package alone is
	// not enough either. Version compatibility below differs: it needs only the
	// package. Keeping the two apart is the point of this section.
	packageOnly := run(2, "plugin-dependency-closure", "-package", packagePath)
	if packageOnly.OK {
		t.Fatalf("closure must refuse a package without a workspace: %+v", packageOnly)
	}

	closure := run(0, "plugin-dependency-closure", "-package", packagePath,
		"-workspace", example, "-environment", "development")
	if !closure.OK || closure.Result == nil {
		t.Fatalf("closure with both inputs must succeed: %+v", closure)
	}
	var closureShape struct {
		Closure struct {
			Complete   bool     `json:"complete"`
			Direct     int      `json:"direct"`
			Transitive int      `json:"transitive"`
			Missing    []string `json:"missing"`
		} `json:"closure"`
	}
	if err := reMarshal(closure.Result, &closureShape); err != nil {
		t.Fatal(err)
	}
	if !closureShape.Closure.Complete || len(closureShape.Closure.Missing) != 0 {
		t.Errorf("the example plugin has no dependencies, so its closure must be complete: %+v", closureShape.Closure)
	}

	// Adoption separates "already declared" from "dependency unresolved". The
	// example plugin is already in this workspace's catalogue, so it is not
	// adoptable — and the blocker must say which of the two reasons it is.
	adoption := run(0, "plugin-package-adoption", "-package", packagePath,
		"-workspace", example, "-environment", "development")
	if !adoption.OK || adoption.Result == nil {
		t.Fatalf("adoption must complete as an observation: %+v", adoption)
	}
	var adoptionShape struct {
		Adoption struct {
			Adoptable bool `json:"adoptable"`
			Blockers  []struct {
				Code string `json:"code"`
			} `json:"blockers"`
		} `json:"adoption"`
	}
	if err := reMarshal(adoption.Result, &adoptionShape); err != nil {
		t.Fatal(err)
	}
	if adoptionShape.Adoption.Adoptable {
		t.Errorf("an already-declared package must not be adoptable: %+v", adoptionShape.Adoption)
	}
	if len(adoptionShape.Adoption.Blockers) == 0 ||
		adoptionShape.Adoption.Blockers[0].Code != "ADOPTION_PACKAGE_ALREADY_DECLARED" {
		t.Errorf("adoption must name already-declared, not a dependency failure: %+v", adoptionShape.Adoption)
	}

	// Version compatibility answers from the PACKAGE ALONE — unlike the closure.
	// Its discovery record lists only -package as required, and that is accurate.
	compatPackageOnly := run(0, "plugin-version-compatibility", "-package", packagePath)
	if !compatPackageOnly.OK || compatPackageOnly.Result == nil {
		t.Fatalf("version compatibility must answer from the package alone: %+v", compatPackageOnly)
	}

	// Adding a workspace does not buy an environment check. The environment-major
	// axis is a SELECTION fact that this command deliberately never evaluates
	// (internal/plugin.CheckVersionCompatibility), so it stays in notChecked in
	// both calls. `compatible: true` therefore does not mean "the environment
	// accepts this major", and a consumer must not read it that way.
	compatWithWorkspace := run(0, "plugin-version-compatibility", "-package", packagePath,
		"-workspace", example, "-environment", "development")
	if !compatWithWorkspace.OK || compatWithWorkspace.Result == nil {
		t.Fatalf("version compatibility with a workspace must succeed: %+v", compatWithWorkspace)
	}
	for label, envelope := range map[string]cliResultEnvelope{
		"package-only":   compatPackageOnly,
		"with-workspace": compatWithWorkspace,
	} {
		var shape struct {
			Compatible bool     `json:"compatible"`
			NotChecked []string `json:"notChecked"`
		}
		if err := reMarshal(envelope.Result, &shape); err != nil {
			t.Fatal(err)
		}
		if !containsString(shape.NotChecked, "environment-major") {
			t.Errorf("%s: environment-major must stay unchecked; compatible:true is not an environment acceptance: %+v",
				label, shape.NotChecked)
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

// planUpdateShape is the part of a plugin-plan update response this test judges.
type planUpdateShape struct {
	Candidates           []json.RawMessage `json:"candidates"`
	Unchanged            []string          `json:"unchanged"`
	ConfirmationRequired bool              `json:"confirmationRequired"`
	Reasons              []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"reasons"`
}

// runRawEnvelope runs the binary and returns its stdout, requiring exit 0 and
// an empty stderr. It is the raw-bytes counterpart of the envelope helper.
func runRawEnvelope(t *testing.T, binary string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(binary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("argv=%q: %v (stderr=%q)", args, err, stderr.String())
	}
	if stderr.Len() > 0 {
		t.Fatalf("argv=%q wrote stderr: %q", args, stderr.String())
	}
	return stdout.Bytes()
}

// divergedLockBytes rewrites one plugin's fingerprint in a lock envelope so the
// target lock disagrees with the declaration. It changes nothing else, so the
// plan's answer isolates the fingerprint as the cause.
func divergedLockBytes(t *testing.T, lockEnvelope []byte, pluginID string) []byte {
	t.Helper()
	var envelope struct {
		Result struct {
			FormatVersion int `json:"formatVersion"`
			Environments  []struct {
				Environment string `json:"environment"`
				Plugins     []struct {
					ID          string `json:"id"`
					Version     string `json:"version"`
					Fingerprint string `json:"fingerprint"`
				} `json:"plugins"`
			} `json:"environments"`
		} `json:"result"`
	}
	if err := json.Unmarshal(lockEnvelope, &envelope); err != nil {
		t.Fatalf("decode lock envelope: %v", err)
	}
	found := false
	for e := range envelope.Result.Environments {
		for p := range envelope.Result.Environments[e].Plugins {
			if envelope.Result.Environments[e].Plugins[p].ID == pluginID {
				envelope.Result.Environments[e].Plugins[p].Fingerprint = strings.Repeat("0", 64)
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("plugin %q is not in the lock, so the divergence would be vacuous", pluginID)
	}
	raw, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatalf("re-encode diverged lock: %v", err)
	}
	return raw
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
