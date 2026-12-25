package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// These repository helpers are read-only; cache their snapshots once per test
// process and root. Returned collections are copied so consumers cannot mutate
// the memoized state. Temporary fixture roots receive independent snapshots.
type workflowDocument struct {
	name string
	text string
}

type repositorySnapshot struct {
	workflowsOnce sync.Once
	workflows     []workflowDocument
	workflowsErr  error
	testNamesOnce sync.Once
	testNames     map[string]map[string]bool
	testNamesErr  error
	topNamesOnce  sync.Once
	topNames      map[string]bool
	topNamesErr   error
}

var repositorySnapshots sync.Map // clean absolute root -> *repositorySnapshot

func snapshotFor(root string) (*repositorySnapshot, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	abs = filepath.Clean(abs)
	created := &repositorySnapshot{}
	actual, _ := repositorySnapshots.LoadOrStore(abs, created)
	return actual.(*repositorySnapshot), nil
}

func cachedWorkflows(root string) ([]workflowDocument, error) {
	s, err := snapshotFor(root)
	if err != nil {
		return nil, err
	}
	s.workflowsOnce.Do(func() { s.workflows, s.workflowsErr = scanWorkflows(root) })
	if s.workflowsErr != nil {
		return nil, s.workflowsErr
	}
	return append([]workflowDocument(nil), s.workflows...), nil
}

func cachedTestNamesByDir(root string) (map[string]map[string]bool, error) {
	s, err := snapshotFor(root)
	if err != nil {
		return nil, err
	}
	s.testNamesOnce.Do(func() { s.testNames, s.testNamesErr = scanTestNamesByDir(root) })
	if s.testNamesErr != nil {
		return nil, s.testNamesErr
	}
	copyByDir := make(map[string]map[string]bool, len(s.testNames))
	for dir, names := range s.testNames {
		copyNames := make(map[string]bool, len(names))
		for name, present := range names {
			copyNames[name] = present
		}
		copyByDir[dir] = copyNames
	}
	return copyByDir, nil
}

func cachedTopLevelTestNames(root string) (map[string]bool, error) {
	s, err := snapshotFor(root)
	if err != nil {
		return nil, err
	}
	s.topNamesOnce.Do(func() { s.topNames, s.topNamesErr = scanTopLevelTestNames(root) })
	if s.topNamesErr != nil {
		return nil, s.topNamesErr
	}
	copyNames := make(map[string]bool, len(s.topNames))
	for name, present := range s.topNames {
		copyNames[name] = present
	}
	return copyNames, nil
}

func writeSnapshotFixture(t *testing.T, root, workflow, pkg, testName string) {
	t.Helper()
	write := func(relative, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".github/workflows/"+workflow, "name: "+workflow+"\n")
	write(pkg+"/snapshot_test.go", "package fixture\n\nfunc "+testName+"(t *testing.T) {}\n")
}

func TestRepositorySnapshotIsRootSpecificAndReturnsDefensiveCopies(t *testing.T) {
	rootA, rootB := t.TempDir(), t.TempDir()
	writeSnapshotFixture(t, rootA, "a.yml", "internal/alpha", "TestAlpha")
	writeSnapshotFixture(t, rootB, "b.yml", "internal/beta", "TestBeta")

	workflowsA, err := cachedWorkflows(rootA)
	if err != nil || len(workflowsA) != 1 || workflowsA[0].name != "a.yml" {
		t.Fatalf("root A workflows=%v err=%v", workflowsA, err)
	}
	workflowsA[0].text = "mutated by consumer"
	againA, err := cachedWorkflows(rootA)
	if err != nil || len(againA) != 1 || againA[0].text != "name: a.yml\n" {
		t.Fatalf("workflow cache was mutable: workflows=%v err=%v", againA, err)
	}
	workflowsB, err := cachedWorkflows(rootB)
	if err != nil || len(workflowsB) != 1 || workflowsB[0].name != "b.yml" {
		t.Fatalf("root B workflows=%v err=%v", workflowsB, err)
	}

	namesA, err := cachedTestNamesByDir(rootA)
	if err != nil || !namesA["internal/alpha"]["TestAlpha"] {
		t.Fatalf("root A names=%v err=%v", namesA, err)
	}
	delete(namesA["internal/alpha"], "TestAlpha")
	namesA["injected"] = map[string]bool{"TestInjected": true}
	againNamesA, err := cachedTestNamesByDir(rootA)
	if err != nil || !againNamesA["internal/alpha"]["TestAlpha"] || againNamesA["injected"] != nil {
		t.Fatalf("test-name cache was mutable: names=%v err=%v", againNamesA, err)
	}
	namesB, err := cachedTestNamesByDir(rootB)
	if err != nil || !namesB["internal/beta"]["TestBeta"] || namesB["internal/alpha"] != nil {
		t.Fatalf("root B names=%v err=%v", namesB, err)
	}

	topA, err := cachedTopLevelTestNames(rootA)
	if err != nil || !topA["TestAlpha"] {
		t.Fatalf("top-level names root A=%v err=%v", topA, err)
	}
	delete(topA, "TestAlpha")
	topAgainA, err := cachedTopLevelTestNames(rootA)
	if err != nil || !topAgainA["TestAlpha"] {
		t.Fatalf("top-level name cache was mutable: names=%v err=%v", topAgainA, err)
	}
	topB, err := cachedTopLevelTestNames(rootB)
	if err != nil || !topB["TestBeta"] || topB["TestAlpha"] {
		t.Fatalf("top-level names root B=%v err=%v", topB, err)
	}
}

func TestScanWorkflowsFailsWhenNoneExist(t *testing.T) {
	if _, err := scanWorkflows(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no workflows found") {
		t.Fatalf("scanWorkflows error=%v, want explicit empty-input error", err)
	}
}

func TestSnapshotFixtureUsesIndependentRoots(t *testing.T) {
	root := t.TempDir()
	if _, err := scanWorkflows(root); err == nil || !strings.Contains(err.Error(), "no workflows found") {
		t.Fatalf("empty workflow root error=%v", err)
	}
	writeSnapshotFixture(t, root, "created-after-failed-scan.yml", "internal/created", "TestCreated")
	workflows, err := cachedWorkflows(root)
	if err != nil || len(workflows) != 1 || workflows[0].name != "created-after-failed-scan.yml" {
		t.Fatalf("fixture root workflows=%v err=%v", workflows, err)
	}
}
