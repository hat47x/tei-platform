package architecturecheck

import (
	"os"
	"path/filepath"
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
