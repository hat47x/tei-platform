package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// adoption-plan has its own handler and its own flags (-observed). The shared
// result-envelope branch runs earlier in main() and serves only the commands
// built on the shared -workspace/-world/-environment/-plugin-lock set; for
// anything else it answers "unsupported command <name>". adoption-plan was
// dispatched after that branch, so the dedicated handler was unreachable and the
// command could not run at all, even though `tei commands` advertises it (#6814).
//
// The first attempt fixed this by removing adoption-plan from
// isResultEnvelopeCommand. That was wrong: the list is also what makes -json and
// the selected-flag allowlist answer through the envelope, so removing it made
// the command reject -json on stderr (which the advertised-schemaVersion check
// caught). The fix that holds is the one run-plan already uses: keep the list
// entry and dispatch the command before the branch.
//
// So this test asserts the behaviour a caller sees, not the list membership.

// runAdoptionPlanProbe runs the real binary the way a caller would.
func runAdoptionPlanProbe(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	binary := buildCLIForHelpProbe(t)
	run := exec.Command(binary, append([]string{"adoption-plan"}, args...)...)
	var out, errOut bytes.Buffer
	run.Stdout, run.Stderr = &out, &errOut
	err := run.Run()
	if err != nil {
		var exit *exec.ExitError
		if !asExitError(err, &exit) {
			t.Fatalf("run adoption-plan %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return out.String(), errOut.String(), code
}

func asExitError(err error, target **exec.ExitError) bool {
	for err != nil {
		if value, ok := err.(*exec.ExitError); ok {
			*target = value
			return true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapper.Unwrap()
	}
	return false
}

func adoptionPlanEnvelope(t *testing.T, stdout string) (ok bool, code, message, schemaVersion string) {
	t.Helper()
	var response struct {
		SchemaVersion string `json:"schemaVersion"`
		OK            bool   `json:"ok"`
		Error         struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &response); err != nil {
		t.Fatalf("the answer is not a JSON envelope: %v\n%s", err, stdout)
	}
	return response.OK, response.Error.Code, response.Error.Message, response.SchemaVersion
}

// The command must answer its own argument problem. "unsupported command" is the
// signature of the unreachable-handler defect.
func TestAdoptionPlanAnswersItsOwnRefusalNotUnsupportedCommand(t *testing.T) {
	stdout, stderr, code := runAdoptionPlanProbe(t, "-workspace", filepath.Join(t.TempDir(), "absent"))
	if stderr != "" {
		t.Fatalf("the refusal went to stderr instead of the envelope: %s", stderr)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2 (a missing flag is an input error)", code)
	}
	ok, errorCode, message, version := adoptionPlanEnvelope(t, stdout)
	if ok {
		t.Fatal("a missing -observed was accepted")
	}
	if strings.Contains(message, "unsupported command") {
		t.Fatalf("the command still claims it does not exist: %s", message)
	}
	if errorCode != "INVALID_ARGUMENT" {
		t.Fatalf("code=%s", errorCode)
	}
	if !strings.Contains(message, "-observed") {
		t.Fatalf("the refusal does not name the missing flag: %s", message)
	}
	if version != "tei.cli.adoption-plan/v0" {
		t.Fatalf("schemaVersion=%s", version)
	}
}

// A valid snapshot must produce a plan: the success path is exactly what the
// unreachable handler never reached.
func TestAdoptionPlanReachesTheSuccessPath(t *testing.T) {
	dir := t.TempDir()
	snapshot := filepath.Join(dir, "observed.json")
	if err := os.WriteFile(snapshot, []byte(`{"database":"sales_core","tables":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runAdoptionPlanProbe(t,
		"-workspace", referenceWorkspacePath(), "-observed", snapshot)
	if stderr != "" {
		t.Fatalf("stderr was used: %s", stderr)
	}
	if code != 0 {
		t.Fatalf("exit=%d, want 0; output=%s", code, stdout)
	}
	ok, _, _, version := adoptionPlanEnvelope(t, stdout)
	if !ok {
		t.Fatalf("a valid snapshot was refused: %s", stdout)
	}
	if version != "tei.cli.adoption-plan/v0" {
		t.Fatalf("schemaVersion=%s", version)
	}
	if !strings.Contains(stdout, `"tei.adoption.plan/v0"`) {
		t.Fatalf("the plan does not carry its own projection revision: %s", stdout)
	}
}

// The neighbours that genuinely belong to the shared branch must stay there, so a
// future edit cannot fix one command by quietly breaking the others.
func TestSharedEnvelopeBranchStillServesItsOwnCommands(t *testing.T) {
	for _, command := range []string{"requirements", "plugin-lock", "recipes"} {
		if !isResultEnvelopeCommand(command) {
			t.Errorf("%s is no longer served by the shared envelope branch", command)
		}
	}
}
