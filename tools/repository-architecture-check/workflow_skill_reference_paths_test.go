// This file checks that the workflow which verifies the Skills' references is
// also started when one of the referenced files changes.
//
// The failure it prevents
// -----------------------
// `skills/check-skill-references.py` proves that every path a Skill names
// resolves to a tracked file. It runs in
// `.github/workflows/tei-product-skill-qualification.yml`.
//
// That proof only reaches CI when the workflow starts. The workflow's `paths:`
// decides that. Measured 2026-12-06 on main: the Skills name 12 repository
// paths, and the workflow's `paths:` covered only 6 of them. Six references —
// among them `plan/design/AI_GENERATOR_AUTHORING_STANDARD_2026-11.md` — were
// outside every `paths:` entry, so deleting or renaming one of those files
// started no job at all. The reference checker was never run, and the broken
// Skill reference reached main unnoticed.
//
// This is the same failure the repository already fixed for Go tests and their
// shared fixtures (workflow_required_fixture_paths_test.go): a check that
// reads something outside its own file needs that something in the workflow's
// `paths:`, or the check is only re-run when something else changes.
//
// What it reads, and what it does not
// ----------------------------------
// The list of referenced paths comes from `skills/check-skill-references.py
// --list-references`, so there is ONE rule for what a Skill reference is. A
// second implementation in Go could disagree with the Python checker and then
// the two would both be right about different sets.
//
// The check reads the workflow's `paths:` entries and the reference list. It
// does not decide whether a Skill's advice is correct, and it does not judge
// what the reference checker would report about the file's content.
package architecturecheck

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// skillReferenceChecker is the script that owns the rule for what a Skill
// reference is. The list this check reads comes from it.
const skillReferenceChecker = "skills/check-skill-references.py"

// skillReferenceWorkflow is the workflow that runs the checker. A change to a
// referenced file has to start this workflow, or the checker does not run.
const skillReferenceWorkflow = "tei-product-skill-qualification.yml"

// pathsCoverFile reports whether a paths entry starts the workflow when the
// named file changes.
//
// The direction matters: a paths entry names a file or a directory, and the
// changed file must be THAT file or live under THAT directory. The existing
// pathsCoverDirectory asks the opposite question (does an entry cover a
// directory), so it cannot be reused here: with paths `plan/design/kept.md`
// it reports `plan/design/kept.md` as NOT covered, because a file is not a
// directory.
func pathsCoverFile(paths []string, file string) bool {
	file = filepath.ToSlash(file)
	for _, entry := range paths {
		entry = strings.Trim(strings.TrimSpace(entry), "'\"")
		entry = strings.TrimPrefix(entry, "./")
		entry = strings.TrimSuffix(entry, "/")
		if entry == "" {
			continue
		}
		if entry == file {
			return true
		}
		// A directory entry covers every file under it.
		if strings.HasPrefix(file, entry+"/") {
			return true
		}
		// A glob (`plan/**`, `plan/*`) covers the file when one of its matches
		// is the file itself.
		if matchSegments(strings.Split(entry, "/"), strings.Split(file, "/")) {
			return true
		}
	}
	return false
}

// skillReferenceGap is one referenced path that no paths entry covers.
type skillReferenceGap struct {
	workflow  string
	reference string
}

// skillReferencedPaths runs the checker in listing mode and returns the
// repository paths the Skills name. It returns an error when the checker
// cannot be run, because a check that silently sees no references would pass
// for the wrong reason.
func skillReferencedPaths(root string) ([]string, error) {
	python, err := pythonCommand()
	if err != nil {
		return nil, err
	}
	// The root is resolved to an absolute path: the checker resolves `--root`
	// against the working directory, and the command runs with `cmd.Dir` set to
	// the repository root, so a relative root would be resolved twice.
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(python, "-B", skillReferenceChecker, "--list-references", "--root", absoluteRoot)
	cmd.Dir = absoluteRoot
	out, err := cmd.Output()
	if err != nil {
		// The checker prints the unresolved references on stderr and exits 1.
		// That is a real problem in the Skills, reported by the workflow that
		// runs the checker; this check only needs the list.
		var exitErr *exec.ExitError
		if !asExitError(err, &exitErr) {
			return nil, fmt.Errorf("running %s: %w", skillReferenceChecker, err)
		}
	}
	var paths []string
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// In listing mode stdout carries only the paths: the checker's summary
		// and its problems go to stderr. A line that is not a path is not
		// silently accepted as one.
		if line == "" {
			continue
		}
		if !strings.Contains(line, "/") {
			return nil, fmt.Errorf("%s printed a line that is not a path: %q",
				skillReferenceChecker, line)
		}
		paths = append(paths, filepath.ToSlash(line))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return paths, nil
}

// pythonCommand finds the Python interpreter the same way the workflow does.
// On Windows `python3` is a Store alias that does not run a script, so the
// launcher is preferred there.
func pythonCommand() (string, error) {
	candidates := []string{"python3", "python"}
	if os.PathSeparator == '\\' {
		candidates = []string{"python", "py", "python3"}
	}
	for _, name := range candidates {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("no python interpreter found (tried %s)", strings.Join(candidates, ", "))
}

// asExitError reports whether err is an *exec.ExitError and stores it.
func asExitError(err error, target **exec.ExitError) bool {
	if e, ok := err.(*exec.ExitError); ok {
		*target = e
		return true
	}
	return false
}

// skillReferencesNotStartedByPaths returns one gap per referenced path that no
// paths entry of the workflow covers.
func skillReferencesNotStartedByPaths(root string) ([]skillReferenceGap, error) {
	workflowPath := filepath.Join(root, ".github", "workflows", skillReferenceWorkflow)
	raw, err := os.ReadFile(workflowPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", skillReferenceWorkflow, err)
	}
	paths, parsed := workflowPathsOf(string(raw))
	if !parsed {
		return nil, fmt.Errorf("%s has an unreadable on: block", skillReferenceWorkflow)
	}
	if len(paths) == 0 {
		// A readable workflow with no paths filter starts on every change, so
		// no referenced file can be outside it.
		return nil, nil
	}
	referenced, err := skillReferencedPaths(root)
	if err != nil {
		return nil, err
	}
	if len(referenced) == 0 {
		return nil, fmt.Errorf("the Skill reference checker listed no referenced path; " +
			"the check would pass without reading anything")
	}
	var gaps []skillReferenceGap
	for _, reference := range referenced {
		if pathsCoverFile(paths, reference) {
			continue
		}
		gaps = append(gaps, skillReferenceGap{workflow: skillReferenceWorkflow, reference: reference})
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].reference < gaps[j].reference })
	return gaps, nil
}

// TestSkillReferencesStartTheWorkflowThatChecksThem reports every path a Skill
// names that no paths entry of the qualification workflow covers.
func TestSkillReferencesStartTheWorkflowThatChecksThem(t *testing.T) {
	root := filepath.Join("..", "..")
	gaps, err := skillReferencesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) > 0 {
		var lines []string
		for _, gap := range gaps {
			lines = append(lines, fmt.Sprintf("%s: %s は Skill が参照する先だが、paths に無い",
				gap.workflow, gap.reference))
		}
		t.Errorf("Skill が参照するファイルの変更で、Skill参照の検査が起動しません:\n%s\n"+
			"そのファイルを paths へ足すか、Skill 側の参照を直してください。"+
			"（paths に無いと、参照先が改名・削除されても検査が走らないまま壊れたSkillが統合されます）",
			strings.Join(lines, "\n"))
	}
}

// TestSkillReferenceCheckFailsOnAnUncoveredReference is the negative control:
// the check has to report a gap when a referenced file is outside every paths
// entry, or it cannot keep the real repository honest.
func TestSkillReferenceCheckFailsOnAnUncoveredReference(t *testing.T) {
	paths := []string{"skills/**", "plan/design/kept.md"}
	if !pathsCoverFile(paths, "plan/design/kept.md") {
		t.Fatal("a listed file was reported as uncovered")
	}
	if pathsCoverFile(paths, "plan/design/other.md") {
		t.Fatal("an unlisted file was reported as covered")
	}
	// A directory entry covers the files under it.
	if !pathsCoverFile([]string{"plan/design/**"}, "plan/design/kept.md") {
		t.Fatal("a file under a listed directory was reported as uncovered")
	}
	if !pathsCoverFile([]string{"skills/**"}, "skills/yi-tei-modeling/SKILL.md") {
		t.Fatal("a file under a listed glob was reported as uncovered")
	}
	// A directory entry does NOT cover a sibling that merely shares a prefix.
	if pathsCoverFile([]string{"plan/design"}, "plan/design-other/x.md") {
		t.Fatal("a path that only shares a prefix was reported as covered")
	}
}

// TestSkillReferenceCheckReadsTheRealRepository makes sure the check is not
// vacuously green: the real repository has referenced paths, and the checker
// script exists and runs.
func TestSkillReferenceCheckReadsTheRealRepository(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(skillReferenceChecker))); err != nil {
		t.Fatalf("%s is missing: %v", skillReferenceChecker, err)
	}
	referenced, err := skillReferencedPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(referenced) == 0 {
		t.Fatal("the checker listed no referenced path; the check would pass without reading anything")
	}
}
