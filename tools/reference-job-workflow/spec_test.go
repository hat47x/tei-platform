package jobflow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSpec(t *testing.T, directory, name, body string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write the definition: %v", err)
	}
	return path
}

func minimalSpec(step string) string {
	return `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "probe",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "one"},
  "steps": [` + step + `]
}`
}

func TestSpecRefusesUnknownField(t *testing.T) {
	path := writeSpec(t, t.TempDir(), "spec.json", minimalSpec(
		`{"id":"only","kind":"command","program":"go","retries":3}`))
	_, _, err := LoadSpec(path)
	if err == nil {
		t.Fatal("an unknown field was accepted; a silently ignored option is exactly what the closed grammar must refuse")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("the error does not name the unknown field: %v", err)
	}
}

func TestSpecLevelsPlaceEveryStepAfterAllDependencies(t *testing.T) {
	body := minimalSpec(`
		{"id":"a","kind":"command","program":"go"},
		{"id":"b","kind":"command","program":"go","dependsOn":["a"]},
		{"id":"c","kind":"command","program":"go","dependsOn":["b"]},
		{"id":"d","kind":"command","program":"go","dependsOn":["a","c"]}`)
	path := writeSpec(t, t.TempDir(), "levels.json", body)
	spec, _, err := LoadSpec(path)
	if err != nil {
		t.Fatal(err)
	}
	order, levels, err := spec.Order()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "a,b,c,d" {
		t.Fatalf("order=%v", order)
	}
	if got := fmt.Sprint(levels); got != "[[a] [b] [c] [d]]" {
		t.Fatalf("levels=%v; want longest-path levels", levels)
	}
	levelOf := map[string]int{}
	for index, level := range levels {
		for _, id := range level {
			levelOf[id] = index
		}
	}
	for _, step := range spec.Steps {
		for _, dep := range step.DependsOn {
			if levelOf[step.ID] <= levelOf[dep] {
				t.Fatalf("dependency %s not before %s: levels=%v", dep, step.ID, levels)
			}
		}
	}
}

func TestSpecOrderPreservesDeclarationOrderWithinDependencyLevels(t *testing.T) {
	body := minimalSpec(`
		{"id":"a","kind":"command","program":"go"},
		{"id":"b","kind":"command","program":"go"},
		{"id":"c","kind":"command","program":"go","dependsOn":["b"]},
		{"id":"d","kind":"command","program":"go","dependsOn":["a"]}`)
	path := writeSpec(t, t.TempDir(), "order.json", body)
	spec, _, err := LoadSpec(path)
	if err != nil {
		t.Fatal(err)
	}
	order, levels, err := spec.Order()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, ","); got != "a,b,c,d" {
		t.Fatalf("order=%s; want stable topological declaration order", got)
	}
	if got := fmt.Sprint(levels); got != "[[a b] [c d]]" {
		t.Fatalf("levels=%s; want declaration order within each depth", got)
	}
}

func TestSpecRefusesDependencyCycle(t *testing.T) {
	path := writeSpec(t, t.TempDir(), "spec.json", minimalSpec(`{"id":"a","kind":"command","program":"go","dependsOn":["b"]},
    {"id":"b","kind":"command","program":"go","dependsOn":["a"]}`))
	_, _, err := LoadSpec(path)
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("a dependency cycle was not refused: %v", err)
	}
}

func TestSpecRefusesUnknownTemplate(t *testing.T) {
	path := writeSpec(t, t.TempDir(), "spec.json", minimalSpec(
		`{"id":"a","kind":"command","program":"go","args":["{{secret}}"]}`))
	_, _, err := LoadSpec(path)
	if err == nil || !strings.Contains(err.Error(), "unknown placeholder") {
		t.Fatalf("an unknown placeholder was not refused: %v", err)
	}
}

func TestSpecRefusesEKIParameters(t *testing.T) {
	path := writeSpec(t, t.TempDir(), "spec.json", minimalSpec(
		`{"id":"a","kind":"eki","eki":{"executor":"dev.example.transform","parameters":{"mode":"normalize"}}}`))
	_, _, err := LoadSpec(path)
	if err == nil || !strings.Contains(err.Error(), "not deliver") {
		t.Fatalf("ek i parameters were accepted although the contract does not deliver them: %v", err)
	}
}

func TestSpecAcceptsEKIStepWithoutParameters(t *testing.T) {
	path := writeSpec(t, t.TempDir(), "spec.json", minimalSpec(
		`{"id":"a","kind":"eki","eki":{"executor":"dev.example.transform","cpuMillis":1000,"memoryBytes":268435456,"wallSeconds":300,"outputBytesMax":16777216,"networkBytesMax":134217728}}`))
	spec, _, err := LoadSpec(path)
	if err != nil {
		t.Fatalf("a parameter-free eki step was refused: %v", err)
	}
	digest, err := spec.Digest()
	if err != nil || digest == "" {
		t.Fatalf("digest: %v", err)
	}
}

func TestSpecDigestIgnoresFormattingAndTracksMeaning(t *testing.T) {
	compact := `{"schemaVersion":"tei.reference.job-workflow/v0","id":"probe","revision":"1","runKey":{"value":"one"},"steps":[{"id":"a","kind":"command","program":"go"}]}`
	spaced := `{
	  "schemaVersion": "tei.reference.job-workflow/v0",
	  "id": "probe",
	  "revision": "1",
	  "runKey": {"value": "one"},
	  "steps": [{"id": "a", "kind": "command", "program": "go"}]
	}`
	first, _, err := LoadSpec(writeSpec(t, t.TempDir(), "a.json", compact))
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := LoadSpec(writeSpec(t, t.TempDir(), "b.json", spaced))
	if err != nil {
		t.Fatal(err)
	}
	firstDigest, _ := first.Digest()
	secondDigest, _ := second.Digest()
	if firstDigest != secondDigest {
		t.Fatalf("formatting changed the semantic digest: %s vs %s", firstDigest, secondDigest)
	}
	changedBody := strings.Replace(spaced, `"program": "go"`, `"program": "go", "args": ["version"]`, 1)
	changed, _, err := LoadSpec(writeSpec(t, t.TempDir(), "c.json", changedBody))
	if err != nil {
		t.Fatal(err)
	}
	changedDigest, _ := changed.Digest()
	if changedDigest == firstDigest {
		t.Fatal("adding an argument did not change the semantic digest")
	}
}

func TestDesignDoesNotResolveRuntimePlaceholders(t *testing.T) {
	directory := t.TempDir()
	path := writeSpec(t, directory, "spec.json", minimalSpec(
		`{"id":"a","kind":"command","program":"go","outputs":[{"name":"out","path":"{{runDir}}/out.txt"}]}`))
	report, err := Design(Options{SpecPath: path, BaseDir: directory})
	if err != nil {
		t.Fatalf("design: %v", err)
	}
	if !report.OK {
		t.Fatal("design did not report ok")
	}
	if got := report.Steps[0].Outputs[0].Path; got != "{{runDir}}/out.txt" {
		t.Fatalf("design rewrote the runtime placeholder to %q", got)
	}
}

func TestFanoutWarnsThatItemsFileIsReadAtRunTime(t *testing.T) {
	body := minimalSpec(`{"id":"items","kind":"fanout","program":"go","itemsFile":"{{baseDir}}/items.json"}`)
	path := writeSpec(t, t.TempDir(), "fanout-warning.json", body)
	spec, _, err := LoadSpec(path)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(spec.Warnings(), " ")
	if !strings.Contains(joined, "itemsFile is read at run time") {
		t.Fatalf("warnings=%q; want the run-time item-set warning", joined)
	}
	if !strings.Contains(joined, "1..100") {
		t.Fatalf("warnings=%q; want the item-count bound", joined)
	}
}
