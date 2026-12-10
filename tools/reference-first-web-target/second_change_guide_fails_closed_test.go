//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSecondChangeGuideFailsClosed runs the second handbook's rewrite block in
// the states it must refuse, without a database. The database-backed end-to-end
// test proves the rewrite reaches PostgreSQL and Chrome; this one proves the
// guards around it, and that a refusal leaves the three tracked files exactly as
// they were.
//
// The block stages every change to `.second-next` and moves them in only after
// all three succeeded. A failure therefore must not leave a half-rewritten
// Workspace, which is what the "登録行が0件・2件" cases check.
func TestSecondChangeGuideFailsClosed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the handbook requires a POSIX shell; the guard runs in Linux CI and under WSL")
	}
	guide, err := os.ReadFile(filepath.Join(repoRootForGuide(t), "docs", "second-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	block := documentedGuideShellStep(t, string(guide),
		"## 1. 規則と例を書き換える", "## 2. 検査する")

	fixtures := destinationFixtureRoot(t)
	firstRule := mustRead(t, filepath.Join(fixtures, "edit", "unit-price.tei.md"))

	// firstChangeState copies the reference Workspace and applies the first
	// handbook's edit, which is the state the second handbook starts from.
	firstChangeState := func(t *testing.T) string {
		t.Helper()
		root := t.TempDir()
		copyWorkspaceForRuleChange(t, filepath.Join(repoRootForGuide(t), "reference", "workspace"), root)
		applyUnitPriceRule(t, root, string(firstRule))
		return root
	}

	run := func(t *testing.T, root string, env ...string) (string, error) {
		t.Helper()
		command := exec.Command("sh", "-eu", "-c", block)
		command.Dir = repoRootForGuide(t)
		command.Env = append(os.Environ(), env...)
		output, err := command.CombinedOutput()
		return string(output), err
	}

	readThree := func(t *testing.T, root string) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, relative := range []string{
			filepath.Join("semantic", "sales", "unit-price.tei.md"),
			filepath.Join("applications", "order-entry", "application.tei"),
			"tei.workspace.yaml",
		} {
			content, err := os.ReadFile(filepath.Join(root, relative))
			if err != nil {
				t.Fatalf("read %s: %v", relative, err)
			}
			out[relative] = string(content)
		}
		return out
	}

	t.Run("unset workspace variable", func(t *testing.T) {
		output, err := run(t, "")
		if err == nil {
			t.Fatalf("the rewrite ran without TEI_FIRST_WORKSPACE:\n%s", output)
		}
		if !strings.Contains(output, "TEI_FIRST_WORKSPACE") {
			t.Fatalf("the refusal does not name the variable it needs: %s", output)
		}
	})

	t.Run("workspace without the first change", func(t *testing.T) {
		root := t.TempDir()
		copyWorkspaceForRuleChange(t, filepath.Join(repoRootForGuide(t), "reference", "workspace"), root)
		output, err := run(t, root, "TEI_FIRST_WORKSPACE="+root)
		if err == nil {
			t.Fatalf("the rewrite ran on a Workspace without the rule it rewrites:\n%s", output)
		}
		if !strings.Contains(output, "初回手順") {
			t.Fatalf("the refusal does not say which step is missing: %s", output)
		}
	})

	t.Run("success leaves no staged file and one registration", func(t *testing.T) {
		root := firstChangeState(t)
		if output, err := run(t, root, "TEI_FIRST_WORKSPACE="+root); err != nil {
			t.Fatalf("the rewrite failed in the state it documents: %v\n%s", err, output)
		}
		application, err := os.ReadFile(filepath.Join(root, "applications", "order-entry", "application.tei"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(string(application), "uses validation sales.order_line.unit_price_non_negative"); got != 1 {
			t.Fatalf("non-negative registrations=%d, want exactly 1", got)
		}
		if strings.Contains(string(application), "unit_price_positive") {
			t.Fatal("the rewrite left the first change's registration behind")
		}
		manifest, err := os.ReadFile(filepath.Join(root, "tei.workspace.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(manifest), "  - operator: sales.non_negative\n    use: tei.number.non-negative\n") {
			t.Fatal("the rewrite did not select the implementation the rule names")
		}
		for _, staged := range []string{
			filepath.Join(root, "semantic", "sales", "unit-price.tei.md.second-next"),
			filepath.Join(root, "applications", "order-entry", "application.tei.second-next"),
			filepath.Join(root, "tei.workspace.yaml.second-next"),
		} {
			if _, err := os.Stat(staged); err == nil {
				t.Fatalf("a staged file was left behind: %s", staged)
			}
		}

		// The same Workspace is refused the second time instead of being
		// rewritten twice.
		if output, err := run(t, root, "TEI_FIRST_WORKSPACE="+root); err == nil {
			t.Fatalf("the rewrite ran twice on the same Workspace:\n%s", output)
		} else if !strings.Contains(output, "すでに書き換えられています") {
			t.Fatalf("the second run failed for another reason: %s", output)
		}
	})

	t.Run("a staged file left by an interrupted run is refused", func(t *testing.T) {
		root := firstChangeState(t)
		staged := filepath.Join(root, "semantic", "sales", "unit-price.tei.md.second-next")
		if err := os.WriteFile(staged, []byte("stale\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := readThree(t, root)
		output, err := run(t, root, "TEI_FIRST_WORKSPACE="+root)
		if err == nil {
			t.Fatalf("the rewrite ran over a staged file:\n%s", output)
		}
		if !strings.Contains(output, "作業途中のファイル") {
			t.Fatalf("the refusal does not name the staged file: %s", output)
		}
		after := readThree(t, root)
		for relative, content := range before {
			if after[relative] != content {
				t.Fatalf("a refused run changed %s", relative)
			}
		}
	})

	t.Run("zero registrations changes nothing", func(t *testing.T) {
		root := firstChangeState(t)
		applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
		application, err := os.ReadFile(applicationPath)
		if err != nil {
			t.Fatal(err)
		}
		removed := strings.Replace(string(application),
			"    uses validation sales.order_line.unit_price_positive\n", "", 1)
		if removed == string(application) {
			t.Fatal("the fixture does not hold the line this case removes")
		}
		if err := os.WriteFile(applicationPath, []byte(removed), 0o644); err != nil {
			t.Fatal(err)
		}
		before := readThree(t, root)
		output, err := run(t, root, "TEI_FIRST_WORKSPACE="+root)
		if err == nil {
			t.Fatalf("the rewrite ran with no registration line:\n%s", output)
		}
		if !strings.Contains(output, "書き換える登録行が0件") {
			t.Fatalf("the refusal does not report the count: %s", output)
		}
		after := readThree(t, root)
		for relative, content := range before {
			if after[relative] != content {
				t.Fatalf("a refused run changed %s; the rewrite must stage all three before moving any", relative)
			}
		}
	})

	t.Run("two registrations change nothing", func(t *testing.T) {
		root := firstChangeState(t)
		applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
		application, err := os.ReadFile(applicationPath)
		if err != nil {
			t.Fatal(err)
		}
		const line = "    uses validation sales.order_line.unit_price_positive\n"
		if strings.Count(string(application), line) != 1 {
			t.Fatal("the fixture does not hold the line exactly once")
		}
		doubled := strings.Replace(string(application), line, line+line, 1)
		if err := os.WriteFile(applicationPath, []byte(doubled), 0o644); err != nil {
			t.Fatal(err)
		}
		before := readThree(t, root)
		output, err := run(t, root, "TEI_FIRST_WORKSPACE="+root)
		if err == nil {
			t.Fatalf("the rewrite ran with two registration lines:\n%s", output)
		}
		if !strings.Contains(output, "書き換える登録行が2件") {
			t.Fatalf("the refusal does not report the count: %s", output)
		}
		after := readThree(t, root)
		for relative, content := range before {
			if after[relative] != content {
				t.Fatalf("a refused run changed %s", relative)
			}
		}
	})
}
