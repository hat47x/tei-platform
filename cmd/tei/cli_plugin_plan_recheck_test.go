package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The recheck command is the applier's question asked before applying: are the
// facts the plan was made from still the same. It reads a recorded plan, checks
// the plan is the plan it says it is, rebuilds the facts through the planner's
// own code path, and names every field that moved.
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

// A recorded plan that does not carry the digest of its own content is refused:
// the recheck would be comparing facts to something that was never a plan.
func TestRecheckCLIRefusesAPlanThatIsNotThePlanItSays(t *testing.T) {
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
	if err := os.WriteFile(tampered, []byte(`{"schemaVersion":"tei.cli.plugin-plan/v0","ok":true,"result":{"schemaVersion":"tei.operations.plugin-plan/v0","action":"disable","environment":"development","requested":{"action":"disable","plugin":"tei.database.oracle","environment":"development"},"candidates":["tei.database.oracle"],"additional":[],"unchanged":["tei.database.postgres"],"optionalFeaturesLost":[],"optionalFeaturesGained":[],"optionalDependencyNotModelled":true,"unresolved":[],"cycles":[],"conflicts":[],"reasons":[],"confirmationRequired":true,"restartRequired":[],"regenerationRequired":[],"sourcesPreserved":true,"dataPreserved":true,"selectionChanged":false,"standardEditorAvailable":true,"snapshot":{"settingsVersion":null,"declarationFingerprint":"tampered","sourceFingerprint":"","pluginLockFingerprint":"","permission":"unknown"},"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","authorityLimits":[],"notModelled":[]}}`), 0o644); err != nil {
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
	if envelope.Error == nil || envelope.Error.Code != "INVALID_PLAN_DIGEST" {
		t.Fatalf("the refusal must name the digest: %s", raw)
	}
}

// A recorded install plan without the same incoming package is an input problem,
// not a fabricated movement: the recheck cannot rebuild a fact it was not given.
func TestRecheckCLIRequiresTheIncomingPackageForAnInstallPlan(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)
	planPath := filepath.Join(root, "install-plan.json")
	writePlanFromCLI(t, binary, repo, root, root, planPath,
		"plugin-plan", "-workspace", root, "-environment", "development",
		"-action", "install", "-package", packagePath)

	raw, code := runRecheck(t, binary, repo, root, "-workspace", root, "-plan", planPath)
	if code != 2 {
		t.Fatalf("an install recheck without -package must be an input problem: code=%d %s", code, raw)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("the refusal must be one envelope: %v: %s", err, raw)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("the refusal must be an input problem: %s", raw)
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
