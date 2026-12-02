package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repository-health-check.sh is the gate CI runs on every push. A step silently
// disappearing from it makes every job that relies on it weaker without any
// job failing, so the steps that must be there are pinned by name here.
//
// go build is the step this pins most deliberately: it is the only step that
// catches a non-test file naming a symbol defined only in a _test.go file.
// Measured in a scratch module: `go build ./...` exits 1 while `go vet ./...`
// and `go test ./...` both exit 0. main went red this way once and only
// govulncheck noticed, which is why the step now exists and is pinned.
func TestRepositoryHealthCheckRunsTheBuild(t *testing.T) {
	root := filepath.Join("..", "..")
	script := filepath.Join(root, "tools", "repository-health-check.sh")
	raw, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)

	required := []string{
		`run_step "gofmt -l . is empty" gofmt_clean`,
		`run_step "go build ./..." go build ./...`,
		`run_step "go vet ./..." go vet ./...`,
		`run_step "tei validate -workspace reference/workspace" workspace_valid`,
	}
	for _, step := range required {
		if !strings.Contains(body, step) {
			t.Errorf("tools/repository-health-check.sh に必須の段がありません: %s", step)
		}
	}
}

// The usage comment is what a reader uses to decide whether to run the script,
// so it has to name the build step too. Without this, the comment drifts back to
// listing only gofmt/vet/test.
func TestRepositoryHealthCheckUsageNamesTheBuild(t *testing.T) {
	root := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "tools", "repository-health-check.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "gofmt, go build, go vet, go test") {
		t.Fatal("usage のコメントが go build を挙げていません")
	}
}
