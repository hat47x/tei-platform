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
// guards around it, including unchanged tracked files on a staging refusal.
//
// The block stages every change to `.second-next` before replacing files.
// A staging failure leaves the Workspace unchanged. A replacement failure
// must stop further replacements and report possible partial changes.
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

	t.Run("workspace root symlink leaves its target unchanged", func(t *testing.T) {
		root := firstChangeState(t)
		before := readThree(t, root)
		link := filepath.Join(t.TempDir(), "workspace")
		if err := os.Symlink(root, link); err != nil {
			t.Fatal(err)
		}
		output, err := run(t, root, "TEI_FIRST_WORKSPACE="+link)
		if err == nil || !strings.Contains(output, "作業領域の入口がシンボリックリンク") {
			t.Fatalf("the workspace root link was not refused: %v\n%s", err, output)
		}
		after := readThree(t, root)
		for relative, content := range before {
			if after[relative] != content {
				t.Fatalf("the refusal changed the link target: %s", relative)
			}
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

	t.Run("replacement failure stops and reports partial changes without errexit", func(t *testing.T) {
		root := firstChangeState(t)
		before := readThree(t, root)
		realMV, err := exec.LookPath("mv")
		if err != nil {
			t.Fatal(err)
		}
		bin := t.TempDir()
		wrapper := "#!/bin/sh\ncase \"$1\" in\n  */tei.workspace.yaml.second-next) exit 73 ;;\nesac\nexec \"$TEI_TEST_REAL_MV\" \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, "mv"), []byte(wrapper), 0o755); err != nil {
			t.Fatal(err)
		}
		// A user pasting the block into a normal shell need not have set -e.
		command := exec.Command("sh", "-c", block)
		command.Dir = repoRootForGuide(t)
		command.Env = append(os.Environ(),
			"TEI_FIRST_WORKSPACE="+root,
			"TEI_TEST_REAL_MV="+realMV,
			"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		output, err := command.CombinedOutput()
		if err == nil {
			t.Fatalf("the replacement failure was reported as success: %s", output)
		}
		if !strings.Contains(string(output), "一部が書き換わっている可能性") {
			t.Fatalf("the failure does not explain possible partial changes: %s", output)
		}
		after := readThree(t, root)
		application := filepath.Join("applications", "order-entry", "application.tei")
		wantApplication := strings.Replace(before[application], "uses validation sales.order_line.unit_price_positive", "uses validation sales.order_line.unit_price_non_negative", 1)
		if wantApplication == before[application] || after[application] != wantApplication {
			t.Fatal("the first replacement did not take effect as expected")
		}
		for _, relative := range []string{"tei.workspace.yaml", filepath.Join("semantic", "sales", "unit-price.tei.md")} {
			if after[relative] != before[relative] {
				t.Fatalf("the failed or subsequent replacement changed %s", relative)
			}
		}
		for relative := range before {
			if _, err := os.Lstat(filepath.Join(root, relative+".second-next")); !os.IsNotExist(err) {
				t.Fatalf("staged file not cleaned up: %s: %v", relative, err)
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
