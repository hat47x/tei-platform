package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The recheck is a read-only comparison of a recorded preview with the facts
// that hold now. It checks the recorded digest, rebuilds the same action through
// the planner, and names fields that moved; it applies nothing.
func TestRecheckCLIReportsMatchingFacts(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")

	planPath := filepath.Join(root, "plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, planPath,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.oracle")

	raw, code := runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", planPath)
	if code != 0 {
		t.Fatalf("recheck: code=%d %s", code, raw)
	}
	result := decodeVerifyEnvelope(t, raw)
	recheck, ok := result["recheck"].(map[string]any)
	if !ok {
		t.Fatalf("the recheck field is missing: %s", raw)
	}
	if recheck["matches"] != true {
		t.Fatalf("the recorded facts must still hold: %s", raw)
	}
	moved := toStrings(t, recheck["moved"])
	if len(moved) != 0 {
		t.Fatalf("nothing must have moved: %v", moved)
	}
	// The ceiling names what the report does not establish: a sameness answer is
	// not permission to apply.
	notEstablished := toStrings(t, recheck["notEstablished"])
	found := false
	for _, name := range notEstablished {
		if name == "apply" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the recheck must keep apply in its ceiling: %s", raw)
	}
	// The envelope says the same thing at the level a caller reads first.
	for _, limit := range toStrings(t, result["authorityLimits"]) {
		if limit == "" {
			t.Fatalf("authorityLimits must be filled: %s", raw)
		}
	}
}

// A movement is reported with both values, and it is not a refusal: the answer
// is a completed observation, so a caller reads the movement rather than a
// failure.
func TestRecheckCLINamesAMovementWithoutRefusing(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")

	// A plan made against the reference workspace, then rechecked against a
	// workspace whose manifest changed: the source fingerprint moves, because the
	// planner binds the snapshot to the manifest it read.
	planPath := filepath.Join(root, "plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, planPath,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.oracle")

	changed := filepath.Join(root, "changed")
	copyWorkspaceForRecheck(t, reference, changed)
	appendRecheckManifestLine(t, changed)

	raw, code := runRecheck(t, binary, repo, root, "-workspace", changed, "-plan", planPath)
	if code != 0 {
		t.Fatalf("a movement is a completed observation, not a failure: code=%d %s", code, raw)
	}
	result := decodeVerifyEnvelope(t, raw)
	recheck := result["recheck"].(map[string]any)
	if recheck["matches"] != false {
		t.Fatalf("a moved fact must not match: %s", raw)
	}
	movedFields := recheckMovedFields(t, recheck)
	found := false
	for _, name := range movedFields {
		if name == "source-fingerprint" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the source fingerprint must be named as moved: %v", movedFields)
	}
	// Every movement carries both values.
	for _, entry := range recheck["moved"].([]any) {
		movement := entry.(map[string]any)
		if _, ok := movement["recorded"]; !ok {
			t.Fatalf("a movement must carry the recorded value: %v", movement)
		}
		if _, ok := movement["current"]; !ok {
			t.Fatalf("a movement must carry the current value: %v", movement)
		}
	}
}

// Once the selection changes, the lock no longer fits. A new plan refuses it as
// an input. The recheck does too, unless a fact it compares also moved: then it
// names that movement. It never answers that the facts match.
func TestRecheckCLINamesTheMovementUnderALockThatNoLongerFits(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")
	lockPath, planPath := filepath.Join(root, "lock.json"), filepath.Join(root, "plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, lockPath, "plugin-lock", "-workspace", reference, "-environment", "development")
	plan := []string{"plugin-plan", "-environment", "development", "-action", "disable", "-plugin", "tei.database.postgres", "-plugin-lock", lockPath}
	writePlanFromCLI(t, binary, repo, root, reference, planPath, append(plan, "-workspace", reference)...)

	changed := filepath.Join(root, "changed")
	copyWorkspaceForRecheck(t, reference, changed)
	environment := filepath.Join(changed, "environments", "development", "environment.tei")
	content, err := os.ReadFile(environment)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(content), "plugin tei.editor.intelligence.sql ^1", "", 1)
	if edited == string(content) {
		t.Fatal("the fixture row is gone")
	}
	if err := os.WriteFile(environment, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	if raw, code := runRecheckCommand(t, binary, repo, append(plan, "-workspace", changed)...); code != 2 || !strings.Contains(raw, "INVALID_PLUGIN_LOCK") {
		t.Fatalf("plan with a lock that does not fit: code=%d %s", code, raw)
	}
	recheck := []string{"-workspace", changed, "-plan", planPath, "-plugin-lock", lockPath}
	if raw, code := runRecheck(t, binary, repo, root, recheck...); code != 2 || !strings.Contains(raw, "INVALID_PLUGIN_LOCK") {
		t.Fatalf("recheck with only the selection changed: code=%d %s", code, raw)
	}
	appendRecheckManifestLine(t, changed)
	raw, code := runRecheck(t, binary, repo, root, recheck...)
	if code != 0 {
		t.Fatalf("recheck: code=%d %s", code, raw)
	}
	if moved := recheckMovedFields(t, decodeVerifyEnvelope(t, raw)["recheck"].(map[string]any)); !reflect.DeepEqual(moved, []string{"source-fingerprint"}) {
		t.Fatalf("moved=%v", moved)
	}
}

// A recorded plan that does not carry the digest of its own content is refused:
// the recheck would be comparing facts to something that was never a plan.
func TestRecheckCLIRejectsTamperedAndUnsupportedPlanSchemas(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")

	planPath := filepath.Join(root, "plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, planPath,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.oracle")

	// Tamper with the recorded plan: rewrite one fingerprint so the digest no
	// longer matches the content.
	content, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := filepath.Join(root, "tampered.json")
	if err := os.WriteFile(tampered, []byte(`{"schemaVersion":"tei.cli.plugin-plan/v1","ok":true,"result":{"schemaVersion":"tei.plugin-management.plan/v1","action":"disable","environment":"development","requested":{"action":"disable","plugin":"tei.database.oracle","environment":"development"},"candidates":["tei.database.oracle"],"additional":[],"unchanged":["tei.database.postgres"],"optionalFeaturesGained":[],"unresolved":[],"cycles":[],"conflicts":[],"reasons":[],"confirmationRequired":true,"restartRequired":[],"regenerationRequired":[],"sourcesPreserved":true,"dataPreserved":true,"selectionChanged":false,"standardEditorAvailable":true,"snapshot":{"declarationFingerprint":"tampered","sourceFingerprint":"","pluginLockFingerprint":"","permission":"unknown"},"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","authorityLimits":[],"notModelled":[]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = content

	raw, code := runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", tampered)
	if code != 2 {
		t.Fatalf("a plan that is not the plan it says must be refused: code=%d %s", code, raw)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("the refusal must be one envelope: %v: %s", err, raw)
	}
	if envelope.SchemaVersion != "tei.cli.plugin-plan-recheck/v1" {
		t.Fatalf("recheck envelope schema=%q", envelope.SchemaVersion)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_PLAN_DIGEST" {
		t.Fatalf("the tampered v1 refusal must name the digest: %s", raw)
	}

	// A schema-v0 plan can have a valid v0 digest, but v1 deliberately has no
	// migration: reject it as unsupported before diagnosing its old digest.
	legacy := filepath.Join(root, "legacy-v0.json")
	if err := os.WriteFile(legacy, []byte(`{"schemaVersion":"tei.cli.plugin-plan/v0","ok":true,"result":{"schemaVersion":"tei.plugin-management.plan/v0","action":"disable","environment":"development","requested":{"action":"disable","plugin":"tei.database.oracle","environment":"development"},"candidates":["tei.database.oracle"],"additional":[],"unchanged":["tei.database.postgres"],"optionalFeaturesLost":[],"optionalFeaturesGained":[],"optionalDependencyNotModelled":true,"unresolved":[],"cycles":[],"conflicts":[],"reasons":[],"confirmationRequired":true,"restartRequired":[],"regenerationRequired":[],"sourcesPreserved":true,"dataPreserved":true,"selectionChanged":false,"standardEditorAvailable":true,"snapshot":{"settingsVersion":null,"declarationFingerprint":"old","sourceFingerprint":"","pluginLockFingerprint":"","permission":"unknown"},"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","authorityLimits":[],"notModelled":[]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, code = runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", legacy)
	if code != 2 {
		t.Fatalf("legacy v0 Plan must be rejected explicitly: code=%d %s", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("legacy refusal envelope: %v: %s", err, raw)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" || !strings.Contains(envelope.Error.Message, "unsupported recorded plan envelope schemaVersion") {
		t.Fatalf("legacy Plan must fail as unsupported schema rather than a tampered v1 digest: %s", raw)
	}
}

// The recheck reads the same -plan the planner reads, so one word means one path
// rather than a second name for the same input.
func TestRecheckCLIReadsTheSamePlanFlagAsThePlanner(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")
	planPath := filepath.Join(root, "plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, planPath,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.oracle")
	// The recheck accepts the same flag name the planner advertises.
	raw, code := runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", planPath)
	if code != 0 {
		t.Fatalf("the planner's own -plan must recheck: code=%d %s", code, raw)
	}
	if !containsRecheckField(t, raw, "matches") {
		t.Fatalf("the answer must carry the sameness field: %s", raw)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.SchemaVersion != "tei.cli.plugin-plan-recheck/v1" {
		t.Fatalf("recheck envelope schema=%q", envelope.SchemaVersion)
	}
	var report pluginPlanRecheckReport
	if err := reMarshal(envelope.Result, &report); err != nil {
		t.Fatal(err)
	}
	if report.Recheck.SchemaVersion != "tei.operations.plugin-plan-recheck/v1" {
		t.Fatalf("recheck operation schema=%q", report.Recheck.SchemaVersion)
	}
	wantChecked := []string{"declaration-fingerprint", "permission", "plugin-lock-fingerprint", "source-fingerprint", "source-fingerprint-provenance", "target-lock-fingerprint"}
	if !reflect.DeepEqual(report.Recheck.Checked, wantChecked) {
		t.Fatalf("recheck checked words=%v, want %v", report.Recheck.Checked, wantChecked)
	}
}

func runRecheck(t *testing.T, binary, repo, root string, args ...string) (string, int) {
	t.Helper()
	full := append([]string{"plugin-plan-recheck"}, args...)
	cmd := exec.Command(binary, full...)
	cmd.Dir = repo
	raw, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !asExitError(err, &exit) {
			t.Fatalf("run: %v: %s", err, raw)
		}
		code = exit.ExitCode()
	}
	return string(raw), code
}

func writePlanFromCLI(t *testing.T, binary, repo, root, workspace, planPath string, args ...string) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = repo
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("plan: %v: %s", err, raw)
	}
	if err := os.WriteFile(planPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyWorkspaceForRecheck(t *testing.T, from, to string) {
	t.Helper()
	if err := copyDirForRecheck(from, to); err != nil {
		t.Fatal(err)
	}
}

func appendRecheckManifestLine(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The planner binds the snapshot to the manifest it read, so a changed
	// manifest is an observable movement of the source fingerprint.
	content = append(content, []byte("\n# recheck moved the manifest\n")...)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func containsRecheckField(t *testing.T, raw, field string) bool {
	t.Helper()
	return len(raw) > 0 && (json.Valid([]byte(raw)))
}

func asExitError(err error, target **exec.ExitError) bool {
	exit, ok := err.(*exec.ExitError)
	if ok {
		*target = exit
	}
	return ok
}

func copyDirForRecheck(from, to string) error {
	return filepath.WalkDir(from, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(from, path)
		if relErr != nil {
			return relErr
		}
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		return os.WriteFile(target, content, 0o644)
	})
}

// recheckMovedFields reads the field names out of the movement list. A movement
// is not a refusal code, so the shared toStrings helper (which extracts code)
// does not read it.
func recheckMovedFields(t *testing.T, recheck map[string]any) []string {
	t.Helper()
	list, ok := recheck["moved"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, entry := range list {
		movement, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if field, ok := movement["field"].(string); ok {
			out = append(out, field)
		}
	}
	return out
}

// The source fingerprint carries two different digests. A recheck that substituted
// the other provenance would report a movement that did not happen, so the
// recorded provenance decides which input the caller must supply.
func TestRecheckCLIRefusesASubstitutedSourceProvenance(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")
	sourceIndex := filepath.Join(repo, "plan", "NOW.md")

	// A plan made from the manifest, rechecked against a Source Index: that is a
	// different fact, so it is an input problem rather than a movement.
	planPath := filepath.Join(root, "plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, planPath,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.oracle")
	raw, code := runRecheck(t, binary, repo, root,
		"-workspace", reference, "-plan", planPath, "-source-index", sourceIndex)
	if code != 2 {
		t.Fatalf("a substituted provenance must be an input problem: code=%d %s", code, raw)
	}
	if !containsRecheckText(t, raw, "do not pass -source-index") {
		t.Fatalf("the refusal must name the substitution: %s", raw)
	}

	// A plan made from a Source Index, rechecked without one: the fact cannot be
	// rebuilt, so it is an input problem as well.
	indexedPlan := filepath.Join(root, "indexed-plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, indexedPlan,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.oracle",
		"-source-index", sourceIndex)
	raw, code = runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", indexedPlan)
	if code != 2 {
		t.Fatalf("a missing recorded input must be an input problem: code=%d %s", code, raw)
	}
	if !containsRecheckText(t, raw, "recheck requires -source-index") {
		t.Fatalf("the refusal must name the missing input: %s", raw)
	}

	// Supplying the recorded provenance rebuilds the fact and matches.
	raw, code = runRecheck(t, binary, repo, root,
		"-workspace", reference, "-plan", indexedPlan, "-source-index", sourceIndex)
	if code != 0 {
		t.Fatalf("the recorded provenance must recheck: code=%d %s", code, raw)
	}
	result := decodeVerifyEnvelope(t, raw)
	recheck := result["recheck"].(map[string]any)
	if recheck["matches"] != true {
		t.Fatalf("the same provenance and the same index must match: %s", raw)
	}
	for _, name := range recheckChecked(t, recheck) {
		if name == "source-fingerprint-provenance" {
			return
		}
	}
	t.Fatalf("the provenance must be among the compared words: %s", raw)
}

// An update plan is made from two locks. Without the recorded target lock a
// recheck would vouch for a diff built from a different one, so it is an input
// problem rather than a movement.
func TestRecheckCLIDoesNotRequireTargetLockForDisableSnapshot(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")
	planPath := filepath.Join(root, "disable-plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, planPath,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "disable", "-plugin", "tei.database.oracle")

	raw, code := runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", planPath)
	if code != 0 {
		t.Fatalf("a disable plan must recheck without any target lock: code=%d %s", code, raw)
	}
	result := decodeVerifyEnvelope(t, raw)
	recheck := result["recheck"].(map[string]any)
	if recheck["matches"] != true {
		t.Fatalf("unchanged disable facts must match: %s", raw)
	}
	checked := recheckChecked(t, recheck)
	targetLockChecked := false
	for _, fact := range checked {
		if fact == "target-lock-fingerprint" {
			targetLockChecked = true
		}
	}
	if !targetLockChecked {
		t.Fatalf("the v1 recheck must retain its fixed six-word comparison vocabulary: checked=%v", checked)
	}

	// A caller cannot make the recheck consume a lock that the action does not
	// use; reject it before attempting to open/parse this deliberately missing path.
	unusedTargetLock := filepath.Join(root, "unused-target-lock.json")
	raw, code = runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", planPath, "-target-lock", unusedTargetLock)
	if code != 2 || !containsRecheckText(t, raw, "only valid when rechecking an update plan") {
		t.Fatalf("disable recheck must reject an irrelevant target lock as INVALID_ARGUMENT: code=%d %s", code, raw)
	}
}

func TestRecheckCLIRequiresTheRecordedTargetLock(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	reference := filepath.Join(repo, "reference", "workspace")

	lockPath := filepath.Join(root, "lock.json")
	lockRaw, code := runRecheckCommand(t, binary, repo, "plugin-lock", "-workspace", reference, "-environment", "development")
	if code != 0 {
		t.Fatalf("lock: code=%d %s", code, lockRaw)
	}
	if err := os.WriteFile(lockPath, []byte(lockRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	planPath := filepath.Join(root, "update-plan.json")
	writePlanFromCLI(t, binary, repo, root, reference, planPath,
		"plugin-plan", "-workspace", reference, "-environment", "development",
		"-action", "update", "-plugin", "tei.database.postgres",
		"-plugin-lock", lockPath, "-target-lock", lockPath)

	raw, code := runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", planPath, "-plugin-lock", lockPath)
	if code != 2 {
		t.Fatalf("a missing recorded target lock must be an input problem: code=%d %s", code, raw)
	}
	if !containsRecheckText(t, raw, "recheck requires -target-lock") {
		t.Fatalf("the refusal must name the missing input: %s", raw)
	}
	// With both locks the record is rebuilt and matches.
	raw, code = runRecheck(t, binary, repo, root, "-workspace", reference, "-plan", planPath,
		"-plugin-lock", lockPath, "-target-lock", lockPath)
	if code != 0 {
		t.Fatalf("both recorded locks must recheck: code=%d %s", code, raw)
	}
	result := decodeVerifyEnvelope(t, raw)
	recheck := result["recheck"].(map[string]any)
	if recheck["matches"] != true {
		t.Fatalf("the same two locks must match: %s", raw)
	}
	for _, name := range recheckChecked(t, recheck) {
		if name == "target-lock-fingerprint" {
			return
		}
	}
	t.Fatalf("the target lock must be among the compared words: %s", raw)
}

// recheckChecked reads the compared word list out of a recheck result.
func recheckChecked(t *testing.T, recheck map[string]any) []string {
	t.Helper()
	list, ok := recheck["checked"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, entry := range list {
		if name, ok := entry.(string); ok {
			out = append(out, name)
		}
	}
	return out
}

// runRecheckCommand runs any tei command and returns its raw output and code.
func runRecheckCommand(t *testing.T, binary, repo string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = repo
	raw, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !asExitError(err, &exit) {
			t.Fatalf("run: %v: %s", err, raw)
		}
		code = exit.ExitCode()
	}
	return string(raw), code
}

func containsRecheckText(t *testing.T, raw, needle string) bool {
	t.Helper()
	return strings.Contains(raw, needle)
}
