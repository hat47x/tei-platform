package mdpverify

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/saveunit"
)

// This is the round trip the objective names: 多階層データのロード・セーブ.
//
// The save half writes a header and its detail rows through the declaration-driven
// store (see case14). This test then reads the same rows back through the product
// CLI's own `view -environment` path 窶・the same entry point a user runs 窶・and
// compares the row-level rule answers with an expectation written by hand from
// the seed and the rule meanings.
//
// Why the CLI rather than a direct SQL read: the point is that the rows the save
// wrote are readable by the product, not merely present in the table. A test that
// read them with its own SELECT would prove the store's INSERT and nothing about
// whether the load path sees them.
//
// The rule answers come from the authored workspace: school.enrollment.grade_positive
// (grade must be positive) and school.enrollment.grades.unique (student ids are
// unique inside a course's enrollment set). The expectation below is decided from
// the values the save writes, not from what the CLI prints.
func TestSavedHeaderAndDetailRowsAreReadBackByTheProductCLI(t *testing.T) {
	dsn := disposableDSN(t)
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })

	world, _ := loadWorld(t)
	ensureTables(t, writer, world)
	seedCoursesAndEnrollments(t, writer)

	// 1. Save one header change and two detail rows through the generic store.
	store, err := saveunit.NewPostgresStore(writer, semanticWorldOf(world), mappingsFromWorld(t, world))
	if err != nil {
		t.Fatalf("build store: %v", err)
	}
	saver := saveunit.NewSaver(saveunit.WithStore(store), saveunit.WithUnitOfWork(store.UnitOfWork()))
	_, err = saver.Save(context.Background(), &saveunit.SaveUnit{
		Application: "roster",
		Pattern:     "roster.course_roster",
		World:       semanticWorldOf(world),
		Changes: []saveunit.EntityChange{{
			Data: "school.course", Kind: saveunit.ChangeKindUpdate, Key: courseKey("1"),
			Fields: saveunit.PatchSet{"school.course.course_name": {Value: stringPtr("Algebra I")}},
			Relations: []saveunit.RelationChange{{
				Relation: "school.course.enrollments", Target: "school.enrollment",
				Kind: saveunit.ChangeKindUpdate,
				Children: []saveunit.EntityChange{
					{
						Data: "school.enrollment", Kind: saveunit.ChangeKindCreate, Key: enrollmentKey("801"),
						Fields: saveunit.PatchSet{
							"school.enrollment.student_id": {Value: stringPtr("301")},
							"school.enrollment.grade":      {Value: stringPtr("91.5")},
							"school.enrollment.status":     {Value: stringPtr("graded")},
						},
					},
					{
						// A zero grade: the rule says "positive", so this row must
						// come back not-satisfied while the row above is satisfied.
						Data: "school.enrollment", Kind: saveunit.ChangeKindCreate, Key: enrollmentKey("802"),
						Fields: saveunit.PatchSet{
							"school.enrollment.student_id": {Value: stringPtr("302")},
							"school.enrollment.grade":      {Value: stringPtr("0")},
							"school.enrollment.status":     {Value: stringPtr("graded")},
						},
					},
				},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	// 2. Read the course roster back through the product CLI.
	//
	// The `enrollments` application is the one that uses the enrollment rules
	// (grade_positive, grades.unique); `roster` uses a different student-score rule
	// and would refuse to decide a rule about an enrollment attribute. The
	// application is part of the workspace, not of this test.
	binary := buildProductCLI(t)
	view := runCLI(t, binary,
		"view", "-workspace", fixtureWorkspace(t),
		"-application", "enrollments",
		"-pattern", "enrollments.course_enrollments",
		"-environment", "development",
		"-input", "course_id=1",
		"-format", "json",
	)
	if view.code != 0 {
		t.Fatalf("the product view failed: code=%d stdout=%s stderr=%s", view.code, view.stdout, view.stderr)
	}

	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Relation    string                       `json:"relation"`
			Coverage    string                       `json:"coverage"`
			KeyAttrs    []string                     `json:"keyAttributes"`
			Rows        []json.RawMessage            `json:"rows"`
			PerRow      map[string]map[string]string `json:"perRow"`
			PerRelation map[string]string            `json:"perRelation"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(view.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, view.stdout)
	}
	if !report.OK {
		t.Fatalf("the CLI reported not ok: %s", view.stdout)
	}
	if report.Result.Relation != "school.course.enrollments" {
		t.Fatalf("relation=%q", report.Result.Relation)
	}

	// 3. The saved rows are among the rows the product read.
	//
	// The seed already put 601 and 602 in course 1, so the read must carry five
	// rows: the two seeded, the two saved, and none from course 2.
	var keys []string
	for _, raw := range report.Result.Rows {
		var row struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatalf("row identity: %v", err)
		}
		keys = append(keys, row.Key)
	}
	for _, saved := range []string{"801", "802"} {
		if !contains(keys, saved) {
			t.Fatalf("the row the save wrote (%s) is not in the product read: %v", saved, keys)
		}
	}
	if contains(keys, "603") {
		t.Fatalf("course 2's enrollment leaked into course 1's read: %v", keys)
	}

	// 4. The rule answers are the independently decided expectation.
	//
	// grade_positive: 91.5 is positive, 0 is not.
	wantGrade := map[string]string{"801": "satisfied", "802": "not-satisfied"}
	for key, want := range wantGrade {
		got, present := report.Result.PerRow[key]["school.enrollment.grade_positive"]
		if !present {
			t.Fatalf("no grade_positive answer for enrollment %s (perRow=%v)", key, report.Result.PerRow[key])
		}
		if got != want {
			t.Fatalf("enrollment %s grade_positive=%q, expected independently %q", key, got, want)
		}
	}
	// grades.unique: the save used students 301 and 302, so no duplicate exists
	// in this course. The seeded 101/102 are distinct too. The answer is
	// "undecided" rather than "satisfied" because the persistence mapping does not
	// declare how the relation's rows are stored (the CLI reports coverage
	// partial), and reading "undecided" as satisfied would hide that.
	if answer := report.Result.PerRelation["school.enrollment.grades.unique"]; answer != "undecided" {
		t.Fatalf("grades.unique=%q, expected undecided while the relation coverage is partial", answer)
	}
	if report.Result.Coverage == "complete" {
		t.Fatal("the read claimed complete coverage the mapping does not declare")
	}

	t.Log("the save and the load met: rows written through the declaration-driven store " +
		"were read back by the product CLI, and the rule answers matched the seed-derived expectation")
}

type cliResult struct {
	code   int
	stdout string
	stderr string
}

// buildProductCLI builds the product CLI once per test binary. It is built from
// the same checkout the test runs in, so the CLI under test is this revision.
func buildProductCLI(t *testing.T) string {
	t.Helper()
	if cached := os.Getenv("TEI_MDP_CLI_BINARY"); cached != "" {
		return cached
	}
	root := workspaceRoot(t)
	binary := filepath.Join(t.TempDir(), "tei-mdp")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	command := exec.Command("go", "build", "-o", binary, "./cmd/tei")
	command.Dir = root
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build the product CLI: %v\n%s", err, out)
	}
	return binary
}

func runCLI(t *testing.T, binary string, args ...string) cliResult {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Dir = workspaceRoot(t)
	command.Env = append(os.Environ(), "TEI_VIEW_PG_DSN="+os.Getenv("TEI_MDP_PG_DSN"))
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("run the product CLI: %v", err)
	}
	return cliResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// unusedIRWorld keeps the ir import meaningful if the helpers above change shape.
var _ ir.World

// unusedCoreID is the same guard for core.
var _ core.CanonicalID
