package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fixture tests for the per-workflow reachability rule. The expectations are
// written from the rule itself (one workflow sets the DSN and one of its
// commands runs the test's package and selects the name), not from the current
// repository's state.
//
// The embedded fixture sources build their `func` declarations by concatenation
// so this file itself never contains a line the repository scanner would read as
// a test declaration.

const pairingWorkflowHeader = "name: fixture\non:\n  pull_request:\n\njobs:\n  j:\n    env:\n      TEI_X_PG_DSN: postgres://x/y\n    steps:\n"

func writePairingRepo(t *testing.T, workflow string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	wfDir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wfDir, "fixture.yml"), []byte(pairingWorkflowHeader+workflow), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		dir := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func gatedTestSource() string {
	return "package pkg\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
		"func Test" + "Target(t *testing.T) {\n" +
		"\tif os.Getenv(\"TEI_X_PG_DSN\") == \"\" {\n" +
		"\t\tt.Skip(\"TEI_X_PG_DSN unset\")\n\t}\n}\n"
}

func TestReachabilityPairsPatternWithItsOwnPackage(t *testing.T) {
	root := writePairingRepo(t,
		"      - run: |\n          go test ./pkgA -run '^TestTarget$'\n",
		map[string]string{"pkgA/target_test.go": gatedTestSource()})
	gaps, err := perWorkflowReachability(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("pattern and package in the same command must reach the test; gaps=%+v", gaps)
	}
}

func TestReachabilityRejectsAPatternFromAnotherStepsPackage(t *testing.T) {
	// The workflow sets the DSN, and some command carries the pattern, but that
	// command runs another package: the test is not reached.
	root := writePairingRepo(t,
		"      - run: |\n          go test ./pkgB -run '^TestTarget$'\n",
		map[string]string{
			"pkgA/target_test.go": gatedTestSource(),
			"pkgB/other_test.go":  "package pkg\n\nimport \"testing\"\n\n" + "func Test" + "Other(t *testing.T) {}\n",
		})
	gaps, err := perWorkflowReachability(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 || gaps[0].Test != "TestTarget" || gaps[0].Package != "pkgA" {
		t.Fatalf("a pattern carried by another package's command must not reach TestTarget; gaps=%+v", gaps)
	}
}

func TestReachabilityAcceptsAWholePackageRun(t *testing.T) {
	root := writePairingRepo(t,
		"      - run: |\n          go test ./pkgA\n",
		map[string]string{"pkgA/target_test.go": gatedTestSource()})
	gaps, err := perWorkflowReachability(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a whole-package run reaches the package's tests; gaps=%+v", gaps)
	}
}

func TestHelperSkipIsNotADSNGate(t *testing.T) {
	// A child-process helper reads the DSN but skips for its own reason; it is
	// not a test any workflow is expected to select.
	source := "package pkg\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
		"func Test" + "Helper(t *testing.T) {\n" +
		"\tif os.Getenv(\"TEI_X_PG_DSN\") == \"\" || os.Getenv(\"TEI_HELPER\") != \"1\" {\n" +
		"\t\tt.Skip(\"helper process only\")\n\t}\n}\n"
	root := writePairingRepo(t, "      - run: |\n          go test ./pkgA\n",
		map[string]string{"pkgA/helper_test.go": source})
	gates, err := gatedTestsWithDSN(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gates) != 0 {
		t.Fatalf("a helper that skips for another reason is not a DSN gate; gates=%+v", gates)
	}
}

// A command named only in a comment is prose, not an invocation: the comment
// must not make the package look reachable.
func TestCommentedCommandDoesNotMakeAPackageRun(t *testing.T) {
	root := writePairingRepo(t, "      - run: |\n          # historically this step ran go test ./pkgA\n          true\n",
		map[string]string{"pkgA/target_test.go": gatedTestSource()})
	gaps, err := perWorkflowReachability(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 || gaps[0].Test != "TestTarget" || gaps[0].Package != "pkgA" {
		t.Fatalf("a commented command hid an unreached test; gaps=%+v", gaps)
	}
}

// dsnHelperSource is a test file whose Test function only calls openFixtureDB;
// the helpers that follow are given by the caller.
func dsnHelperSource(helpers string) string {
	return "package pkg\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
		"func Test" + "Target(t *testing.T) {\n\topenFixtureDB(t)\n}\n\n" + helpers
}

func skippingHelper(name string) string {
	return "func " + name + "(t *testing.T) {\n" +
		"\tif os.Getenv(\"TEI_X_PG_DSN\") == \"\" {\n" +
		"\t\tt.Skip(\"TEI_X_PG_DSN unset\")\n\t}\n}\n"
}

func TestASkipInAHelperGatesItsCaller(t *testing.T) {
	for label, helpers := range map[string]string{
		"one level":  skippingHelper("openFixtureDB"),
		"two levels": "func openFixtureDB(t *testing.T) {\n\trequireFixtureDSN(t)\n}\n\n" + skippingHelper("requireFixtureDSN"),
	} {
		root := writePairingRepo(t, "      - run: |\n          true\n",
			map[string]string{"pkgA/target_test.go": dsnHelperSource(helpers)})
		gates, err := gatedTestsWithDSN(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(gates) != 1 || gates[0].Test != "TestTarget" || len(gates[0].DSN) != 1 || gates[0].DSN[0] != "TEI_X_PG_DSN" {
			t.Fatalf("%s: a skip in a helper gates the test that calls it; gates=%+v", label, gates)
		}
	}
}

// The reason's wording does not decide when the skip depends on the DSN's value;
// a skip that depends on another variable still gates nobody.
func TestASkipOnTheDSNValueGatesWhateverItsReasonSays(t *testing.T) {
	const read = "os.Getenv(\"TEI_X_PG_DSN\")"
	for label, c := range map[string]struct {
		body  string
		gates int
	}{
		"direct read":    {"\tif " + read + " == \"\" {\n\t\tt.Skip(\"no database\")\n\t}\n", 1},
		"bound name":     {"\tdsn := strings.TrimSpace(" + read + ")\n\tif dsn == \"\" {\n\t\tt.SkipNow()\n\t}\n", 1},
		"if initializer": {"\tif dsn := " + read + "; dsn == \"\" {\n\t\tt.Skipf(\"skip %d\", 1)\n\t}\n", 1},
		"lookup":         {"\t_, ok := os.LookupEnv(\"TEI_X_PG_DSN\")\n\tif !ok {\n\t\tt.Skip(\"no database\")\n\t}\n", 1},
		"other variable": {"\tdsn := " + read + "\n\tmode := os.Getenv(\"TEI_X_HELPER\")\n\tif mode == \"\" {\n\t\tt.Skip(\"child process only\")\n\t}\n\t_ = dsn\n", 0},
	} {
		root := writePairingRepo(t, "      - run: |\n          true\n",
			map[string]string{"pkgA/target_test.go": dsnHelperSource("func openFixtureDB(t *testing.T) {\n" + c.body + "}\n")})
		gates, err := gatedTestsWithDSN(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(gates) != c.gates {
			t.Errorf("%s: want %d gates, got %+v", label, c.gates, gates)
		}
	}
}

func TestAHelperThatReadsTheDSNWithoutSkippingGatesNobody(t *testing.T) {
	helper := "func openFixtureDB(t *testing.T) {\n" +
		"\tif os.Getenv(\"TEI_X_PG_DSN\") == \"\" {\n" +
		"\t\tt.Fatal(\"TEI_X_PG_DSN unset\")\n\t}\n}\n"
	root := writePairingRepo(t, "      - run: |\n          true\n",
		map[string]string{"pkgA/target_test.go": dsnHelperSource(helper)})
	gates, err := gatedTestsWithDSN(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gates) != 0 {
		t.Fatalf("a helper that fails instead of skipping is not a DSN gate; gates=%+v", gates)
	}
}

// The DSN is spelled TEI_..._POSTGRES_DSN, held in a constant, and read by a
// helper in another file of the package.
func TestAPostgresDSNNameIsSetOnlyByAWorkflowThatNamesIt(t *testing.T) {
	files := map[string]string{
		"pkgA/target_test.go": "package pkg\n\nimport \"testing\"\n\n" +
			"func Test" + "Target(t *testing.T) {\n\topenFixtureDB(t)\n}\n",
		"pkgA/helper_test.go": "package pkg\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
			"const fixtureDSNEnv = \"TEI_TEST_POSTGRES_DSN\"\n\n" +
			"func openFixtureDB(t *testing.T) {\n" +
			"\tif os.Getenv(fixtureDSNEnv) == \"\" {\n" +
			"\t\tt.Skip(fixtureDSNEnv + \" unset\")\n\t}\n}\n",
	}
	const run = "go test ./pkgA -run '^TestTarget$'\n"
	for label, c := range map[string]struct {
		workflow string
		gaps     int
	}{
		"selected but not set": {"      - run: |\n          " + run, 1},
		"step env":             {"      - env:\n          TEI_TEST_POSTGRES_DSN: postgres://x/y\n        run: |\n          " + run, 0},
		"export":               {"      - run: |\n          export TEI_TEST_POSTGRES_DSN='postgres://x/y'\n          " + run, 0},
		"job env":              {"      - run: |\n          true\n  k:\n    env:\n      TEI_TEST_POSTGRES_DSN: postgres://x/y\n    steps:\n      - run: |\n          " + run, 0},
	} {
		root := writePairingRepo(t, c.workflow, files)
		gaps, err := perWorkflowReachability(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(gaps) != c.gaps {
			t.Fatalf("%s: want %d gaps, got %+v", label, c.gaps, gaps)
		}
	}
}

// A DSN name needs no registration to be seen, whatever comes before _DSN. The
// exception for a script covers only the package that script runs.
func TestADSNNameOfAnyShapeIsJudgedUnlessAScriptRunsItsPackage(t *testing.T) {
	for _, c := range []struct {
		pkg, dsn string
		gaps     int
	}{
		{"pkgA", "TEI_X_DSN", 1},
		{"pkgA", "TEI_X_ADMIN_DSN", 1},
		{"pkgA", "TEI_ORHC_ADMIN_DSN", 1},
		{"tools/reference-order-rollout-host-continuity", "TEI_X_DSN", 1},
		{"tools/reference-order-rollout-host-continuity", "TEI_ORHC_ADMIN_DSN", 0},
	} {
		root := writePairingRepo(t, "      - run: |\n          true\n",
			map[string]string{c.pkg + "/target_test.go": strings.ReplaceAll(gatedTestSource(), "TEI_X_PG_DSN", c.dsn)})
		gaps, err := perWorkflowReachability(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(gaps) != c.gaps {
			t.Errorf("%s in %s: want %d gaps, got %+v", c.dsn, c.pkg, c.gaps, gaps)
		}
	}
}

// An exception holds only while its script sets the DSN and runs the package, and
// a workflow runs the script.
func TestEveryDSNRunByAScriptStillHasItsScriptAndWorkflow(t *testing.T) {
	root := filepath.Join("..", "..")
	workflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for key, script := range dsnRunByScript {
		pkg, name := key[0], key[1]
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(script)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(source), `env["`+name+`"] = `) {
			t.Errorf("%s no longer sets %s", script, name)
		}
		if !strings.Contains(string(source), `"./`+pkg+`/"`) {
			t.Errorf("%s no longer runs %s", script, pkg)
		}
		runs := 0
		for _, path := range workflows {
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(text), "python3 "+script) {
				runs++
			}
		}
		if runs == 0 {
			t.Errorf("no workflow runs %s, so the tests that read %s run nowhere", script, name)
		}
	}
}

// Each case is one way the recorded gaps and their plan can disagree with the
// scan; want holds one fragment for each problem that must be reported.
func TestBaselineProblems(t *testing.T) {
	gap := func(pkg, name string) dsnGate {
		return dsnGate{Test: name, Package: pkg, DSN: []string{"TEI_X_PG_DSN"}}
	}
	record := func(pkg, name string) dsnGate {
		r := gap(pkg, name)
		r.Reason = "no workflow sets TEI_X_PG_DSN"
		return r
	}
	step := func(order int, pkg string, gaps int) dsnRemoval {
		return dsnRemoval{Order: order, Package: pkg, Gaps: gaps, ReviewBy: "2027-01-31", Why: "fixture"}
	}
	noReason := record("pkgA", "TestA")
	noReason.Reason = " "
	otherDSN := record("pkgA", "TestA")
	otherDSN.DSN = []string{"TEI_Y_PG_DSN"}
	badDate := step(1, "pkgA", 1)
	badDate.ReviewBy = "2027-02-30"
	oneGap := []dsnGate{gap("pkgA", "TestA")}
	oneRecord := []dsnGate{record("pkgA", "TestA")}
	onePlan := []dsnRemoval{step(1, "pkgA", 1)}

	for _, c := range []struct {
		name    string
		gaps    []dsnGate
		records []dsnGate
		plan    []dsnRemoval
		want    []string
	}{
		{"clean", oneGap, oneRecord, onePlan, nil},
		{
			"a gap that is not recorded",
			[]dsnGate{gap("pkgA", "TestA"), gap("pkgA", "TestB")},
			oneRecord,
			onePlan,
			[]string{"pkgA TestB: reads TEI_X_PG_DSN"},
		},
		{
			"a recorded gap that is gone",
			oneGap,
			[]dsnGate{record("pkgA", "TestA"), record("pkgA", "TestB")},
			[]dsnRemoval{step(1, "pkgA", 2)},
			[]string{"pkgA TestB: the recorded gap is gone"},
		},
		{
			"a duplicate record",
			oneGap,
			[]dsnGate{record("pkgA", "TestA"), record("pkgA", "TestA")},
			[]dsnRemoval{step(1, "pkgA", 2)},
			[]string{"pkgA TestA: recorded more than once"},
		},
		{"an empty reason", oneGap, []dsnGate{noReason}, onePlan, []string{"empty recordedReason"}},
		{
			"another DSN list",
			oneGap,
			[]dsnGate{otherDSN},
			onePlan,
			[]string{"lists dsn [TEI_Y_PG_DSN] but the scan finds [TEI_X_PG_DSN]"},
		},
		{
			"a new gap recorded without raising the plan count",
			[]dsnGate{gap("pkgA", "TestA"), gap("pkgA", "TestB")},
			[]dsnGate{record("pkgA", "TestA"), record("pkgA", "TestB")},
			onePlan,
			[]string{"pkgA counts 1 gaps but 2 are recorded"},
		},
		{
			"records without a plan entry",
			[]dsnGate{gap("pkgA", "TestA"), gap("pkgB", "TestC")},
			[]dsnGate{record("pkgA", "TestA"), record("pkgB", "TestC")},
			onePlan,
			[]string{"pkgB has 1 recorded gaps but no entry"},
		},
		{
			"a plan entry without records",
			oneGap,
			oneRecord,
			[]dsnRemoval{step(1, "pkgA", 1), step(2, "pkgB", 1)},
			[]string{"pkgB has an entry but no recorded gap"},
		},
		{
			"a plan entry listed twice",
			oneGap,
			oneRecord,
			[]dsnRemoval{step(1, "pkgA", 1), step(2, "pkgA", 1)},
			[]string{"pkgA is listed twice"},
		},
		{
			"an order that is not 1..n",
			oneGap,
			oneRecord,
			[]dsnRemoval{step(2, "pkgA", 1)},
			[]string{"order 2 at position 1"},
		},
		{"not a date", oneGap, oneRecord, []dsnRemoval{badDate}, []string{"is not a date"}},
	} {
		got := baselineProblems(c.gaps, dsnBaseline{Gaps: c.records, RemovalPlan: c.plan})
		if len(got) != len(c.want) {
			t.Errorf("%s: want %d problems, got %q", c.name, len(c.want), got)
			continue
		}
		for _, fragment := range c.want {
			if !strings.Contains(strings.Join(got, "\n"), fragment) {
				t.Errorf("%s: no problem says %q; got %q", c.name, fragment, got)
			}
		}
	}
}
