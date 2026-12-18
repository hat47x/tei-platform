package architecturecheck

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the actual supplemental guard, not a second implementation of its
// matching rules. The required-PASS and receipt checks are separate contracts.
func TestWorkflowDSNSkipDiagnostic(t *testing.T) {
	bash := "bash"
	if runtime.GOOS == "windows" {
		// System32/bash.exe may be a WSL launcher without a distro. Prefer Git Bash.
		bash = filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
		if _, err := os.Stat(bash); err != nil {
			t.Skip("Git Bash is not installed at the default Windows location")
		}
	}
	path := filepath.Join("..", "..", ".github", "workflows", "tei-postgres-unrun-suites-ci.yml")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, step, found := strings.Cut(strings.ReplaceAll(string(body), "\r\n", "\n"), "      - name: SKIPとFAILの検証\n")
	if !found {
		t.Fatal("missing PostgreSQL log verification step")
	}
	_, script, found := strings.Cut(step, "        run: |\n")
	if !found {
		t.Fatal("missing log verification script")
	}
	guard, _, found := strings.Cut(script, "          if grep -Eq -- '^[[:space:]]*--- FAIL:'")
	if !found {
		t.Fatal("missing separate FAIL check after supplemental skip guard")
	}
	const diagnostic = "a DSN-gated test skipped although the DSNs are set:"
	for _, tc := range []struct {
		name, log, evidence string
	}{
		{"missing DSN", "=== RUN   TestRead\n    read_test.go:9: TEI_VIEW_PG_DSN is unset\n--- SKIP: TestRead (0.00s)\nPASS\n", "TEI_VIEW_PG_DSN is unset"},
		{"indented subtest", "=== RUN   TestRead/child\n    read_test.go:9: TEI_TEST_POSTGRES_DSN is unset\n    --- SKIP: TestRead/child (0.00s)\n", "TEI_TEST_POSTGRES_DSN is unset"},
		{"unrelated skip named PostgreSQL", "=== RUN   TestReadOnPostgreSQL\n    read_test.go:9: short mode\n--- SKIP: TestReadOnPostgreSQL (0.00s)\n", ""},
		{"successful refusal then unrelated skip", "    read_test.go:9: TEI_VIEW_PG_DSN is unset\n--- PASS: TestRefusal (0.00s)\n=== RUN   TestReadOnPostgreSQL\n    read_test.go:10: short mode\n--- SKIP: TestReadOnPostgreSQL (0.00s)\n", ""},
		{"clean run", "--- PASS: TestRead (0.00s)\nPASS\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go-test.log"), []byte(tc.log), 0o600); err != nil {
				t.Fatal(err)
			}
			// Use a relative path inside the subprocess on both Windows and Linux.
			cmd := exec.Command(bash, "-c", guard)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "RUNNER_TEMP=.")
			out, err := cmd.CombinedOutput()
			if tc.evidence == "" {
				if err != nil || len(out) != 0 {
					t.Fatalf("unexpected rejection: %v\n%s", err, out)
				}
				return
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 ||
				!strings.Contains(string(out), diagnostic) || !strings.Contains(string(out), tc.evidence) {
				t.Fatalf("expected skip rejection with evidence, got %v\n%s", err, out)
			}
		})
	}
}
