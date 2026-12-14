//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// The two change handbooks are the product acceptance for "one change to an
// order". #2018 compares the work of the first change with later changes, and
// plan/NOW.md says the two must not be mixed. Until now that comparison had no
// machine-readable basis: "3 files" was prose. This test reads the handbooks
// and the hand-authored expectations, derives what can be counted without
// judgement, and compares it with the record an Owner can hand to #2018.
//
// What is counted is what the documents and fixtures state: the step headings,
// the shell blocks, the ./tei invocations, the files each handbook edits, and
// how many row/relation answers each expected file carries. Time, human effort
// and model cost are not counted anywhere.
type changeWorkload struct {
	SchemaVersion string `json:"schemaVersion"`
	Date          string `json:"date"`
	Scope         string `json:"scope"`
	FirstChange   struct {
		Guide          string   `json:"guide"`
		Headings       []string `json:"headings"`
		ShellBlocks    int      `json:"shellBlocks"`
		TeiInvocations int      `json:"teiInvocations"`
		EditedFiles    []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"editedFiles"`
		Expected struct {
			Before expectationCounts `json:"before"`
			After  expectationCounts `json:"after"`
		} `json:"expected"`
	} `json:"firstChange"`
	SecondChange struct {
		Guide          string   `json:"guide"`
		Headings       []string `json:"headings"`
		ShellBlocks    int      `json:"shellBlocks"`
		TeiInvocations int      `json:"teiInvocations"`
		EditedFiles    []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"editedFiles"`
		Expected struct {
			Before expectationCounts `json:"before"`
			After  expectationCounts `json:"after"`
		} `json:"expected"`
	} `json:"secondChange"`
	Comparison struct {
		FilesEdited       []int `json:"filesEdited"`
		FilesEditedDiffer bool  `json:"filesEditedDiffer"`
		ShellBlocks       []int `json:"shellBlocks"`
		TeiInvocations    []int `json:"teiInvocations"`
	} `json:"comparison"`
}

type expectationCounts struct {
	LineAnswers     []int `json:"lineAnswers"`
	RelationAnswers []int `json:"relationAnswers"`
}

var headingPattern = regexp.MustCompile(`^## ([0-9]+)\.`)
var fencePattern = regexp.MustCompile("^```(\\w*)")

// markdownBashBlocks returns every fenced block whose info string is `bash`.
func markdownBashBlocks(markdown string) []string {
	lines := strings.Split(markdown, "\n")
	var blocks []string
	for index := 0; index < len(lines); index++ {
		match := fencePattern.FindStringSubmatch(lines[index])
		if match == nil {
			continue
		}
		body := []string{}
		index++
		for index < len(lines) && !strings.HasPrefix(lines[index], "```") {
			body = append(body, lines[index])
			index++
		}
		if match[1] == "bash" {
			blocks = append(blocks, strings.Join(body, "\n"))
		}
	}
	return blocks
}

// markdownHeadings returns the numbered `## N.` headings of a handbook.
func markdownHeadings(markdown string) []string {
	var out []string
	for _, line := range strings.Split(markdown, "\n") {
		if match := headingPattern.FindStringSubmatch(line); match != nil {
			out = append(out, match[1])
		}
	}
	return out
}

// expectedCounts reads one expected file and returns, per order in the order the
// file lists them, how many row answers and relation answers it holds.
func expectedCounts(t *testing.T, path string) expectationCounts {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var document struct {
		Orders map[string]struct {
			PerLine  map[string]map[string]string `json:"perLine"`
			PerOrder map[string]string            `json:"perOrder"`
		} `json:"orders"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	ids := make([]string, 0, len(document.Orders))
	for id := range document.Orders {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	counts := expectationCounts{}
	for _, id := range ids {
		lines := 0
		for _, answers := range document.Orders[id].PerLine {
			lines += len(answers)
		}
		counts.LineAnswers = append(counts.LineAnswers, lines)
		counts.RelationAnswers = append(counts.RelationAnswers, len(document.Orders[id].PerOrder))
	}
	return counts
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTheChangeWorkloadRecordMatchesTheHandbooksAndFixtures(t *testing.T) {
	fixtures := destinationFixtureRoot(t)
	recordPath := filepath.Join(fixtures, "workload.json")
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("read the workload record: %v", err)
	}
	var record changeWorkload
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the workload record: %v", err)
	}
	if record.SchemaVersion != "tei.guide.change-workload/v0" {
		t.Fatalf("schemaVersion=%q", record.SchemaVersion)
	}

	root := repoRootForGuide(t)
	for _, part := range []struct {
		name        string
		guide       string
		headings    []string
		shellBlocks int
		tei         int
		edited      []string
		before      expectationCounts
		after       expectationCounts
	}{
		{
			name:        "firstChange",
			guide:       record.FirstChange.Guide,
			headings:    record.FirstChange.Headings,
			shellBlocks: record.FirstChange.ShellBlocks,
			tei:         record.FirstChange.TeiInvocations,
			edited:      editedPaths(record.FirstChange.EditedFiles),
			before:      record.FirstChange.Expected.Before,
			after:       record.FirstChange.Expected.After,
		},
		{
			name:        "secondChange",
			guide:       record.SecondChange.Guide,
			headings:    record.SecondChange.Headings,
			shellBlocks: record.SecondChange.ShellBlocks,
			tei:         record.SecondChange.TeiInvocations,
			edited:      editedPaths(record.SecondChange.EditedFiles),
			before:      record.SecondChange.Expected.Before,
			after:       record.SecondChange.Expected.After,
		},
	} {
		t.Run(part.name, func(t *testing.T) {
			markdown, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(part.guide)))
			if err != nil {
				t.Fatalf("read %s: %v", part.guide, err)
			}
			text := string(markdown)
			blocks := markdownBashBlocks(text)
			if len(blocks) != part.shellBlocks {
				t.Fatalf("%s has %d bash blocks, the record says %d", part.guide, len(blocks), part.shellBlocks)
			}
			invocations := 0
			for _, block := range blocks {
				for _, line := range strings.Split(block, "\n") {
					if strings.Contains(line, "./tei ") {
						invocations++
					}
				}
			}
			if invocations != part.tei {
				t.Fatalf("%s invokes ./tei %d times, the record says %d", part.guide, invocations, part.tei)
			}
			if got := markdownHeadings(text); !sameStrings(got, part.headings) {
				t.Fatalf("%s headings=%v, the record says %v", part.guide, got, part.headings)
			}
			want := []string{"applications/order-entry/application.tei", "semantic/sales/unit-price.tei.md"}
			if part.name == "secondChange" {
				want = append(want, "tei.workspace.yaml")
			}
			if !sameStrings(part.edited, want) {
				t.Fatalf("%s edited paths=%v, want %v for the reference Workspace", part.guide, part.edited, want)
			}
			for _, path := range part.edited {
				if !strings.Contains(text, path) {
					t.Fatalf("%s no longer names the edited file %s", part.guide, path)
				}
			}
		})
	}

	// The expectations are the hand-authored fixtures, not the handbooks'
	// prose: a change to either file must move the record with it.
	for _, part := range []struct {
		name string
		file string
		want expectationCounts
	}{
		{name: "firstChange.before", file: "expected-before.json", want: record.FirstChange.Expected.Before},
		{name: "firstChange.after", file: "expected-after.json", want: record.FirstChange.Expected.After},
		{name: "secondChange.before", file: "expected-after.json", want: record.SecondChange.Expected.Before},
		{name: "secondChange.after", file: "expected-rewrite-after.json", want: record.SecondChange.Expected.After},
	} {
		got := expectedCounts(t, filepath.Join(fixtures, part.file))
		if !sameInts(got.LineAnswers, part.want.LineAnswers) {
			t.Fatalf("%s: %s line answers=%v, the record says %v", part.name, part.file, got.LineAnswers, part.want.LineAnswers)
		}
		if !sameInts(got.RelationAnswers, part.want.RelationAnswers) {
			t.Fatalf("%s: %s relation answers=%v, the record says %v", part.name, part.file, got.RelationAnswers, part.want.RelationAnswers)
		}
	}

	// Both handbooks address the same three Source paths. The first writes
	// language selection only if absent; the reference already declares it.
	// The second appends operator implementation selection.
	firstText := mustRead(t, filepath.Join(root, filepath.FromSlash(record.FirstChange.Guide)))
	secondText := mustRead(t, filepath.Join(root, filepath.FromSlash(record.SecondChange.Guide)))
	firstBlocks := strings.Join(markdownBashBlocks(string(firstText)), "\n")
	secondBlocks := strings.Join(markdownBashBlocks(string(secondText)), "\n")
	if !strings.Contains(firstBlocks, "tei.authoring/v1") || strings.Contains(firstBlocks, "sales.non_negative") {
		t.Fatal("the first change no longer edits the language selection the record describes")
	}
	if !strings.Contains(secondBlocks, "sales.non_negative") || strings.Contains(secondBlocks, "tei.authoring/v1") {
		t.Fatal("the second change no longer edits the implementation selection the record describes")
	}
	firstPaths := editedPaths(record.FirstChange.EditedFiles)
	secondPaths := editedPaths(record.SecondChange.EditedFiles)
	if record.Comparison.FilesEditedDiffer != !sameStrings(firstPaths, secondPaths) {
		t.Fatal("comparison.filesEditedDiffer disagrees with the edited path sets")
	}
	if !sameInts(record.Comparison.FilesEdited, []int{len(firstPaths), len(secondPaths)}) ||
		!sameInts(record.Comparison.ShellBlocks, []int{record.FirstChange.ShellBlocks, record.SecondChange.ShellBlocks}) ||
		!sameInts(record.Comparison.TeiInvocations, []int{record.FirstChange.TeiInvocations, record.SecondChange.TeiInvocations}) {
		t.Fatalf("comparison counts disagree with the individual records: %+v", record.Comparison)
	}
}

func editedPaths(files []struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}) []string {
	out := make([]string, 0, len(files))
	for _, file := range files {
		out = append(out, file.Path)
	}
	sort.Strings(out)
	return out
}

// TestChangeWorkloadRecordMatchesGuideEdits compares the three Source paths
// addressed by the handbooks before and after their actual edit blocks.
// It does not measure the whole Workspace, elapsed time or effort.
func TestChangeWorkloadRecordMatchesGuideEdits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the published edit blocks require a POSIX shell")
	}
	var record changeWorkload
	if err := json.Unmarshal(mustRead(t, filepath.Join(destinationFixtureRoot(t), "workload.json")), &record); err != nil {
		t.Fatal(err)
	}
	repo := repoRootForGuide(t)
	root := t.TempDir()
	copyWorkspaceForRuleChange(t, filepath.Join(repo, "reference", "workspace"), root)
	paths := []string{"applications/order-entry/application.tei", "semantic/sales/unit-price.tei.md", "tei.workspace.yaml"}
	type fileState struct {
		Present bool
		Content string
	}
	snapshot := func() map[string]fileState {
		out := make(map[string]fileState)
		for _, path := range paths {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			out[path] = fileState{Present: err == nil, Content: string(raw)}
		}
		return out
	}
	for _, step := range []struct {
		guide, from, to string
		want            []string
	}{
		{record.FirstChange.Guide, "## 3. 規則を一つ足す", "## 4. 確かめて、読み直す", editedPaths(record.FirstChange.EditedFiles)},
		{record.SecondChange.Guide, "## 1. 規則と例を書き換える", "## 2. 検査する", editedPaths(record.SecondChange.EditedFiles)},
	} {
		before := snapshot()
		block := documentedGuideShellStep(t, string(mustRead(t, filepath.Join(repo, step.guide))), step.from, step.to)
		cmd := exec.Command("sh", "-eu", "-c", block)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "TEI_FIRST_WORKSPACE="+root)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", step.guide, err, output)
		}
		after := snapshot()
		var changed []string
		for _, path := range paths {
			if before[path] != after[path] {
				changed = append(changed, path)
			}
		}
		if !sameStrings(changed, step.want) {
			t.Fatalf("%s changed %v, record says %v", step.guide, changed, step.want)
		}
	}
}
