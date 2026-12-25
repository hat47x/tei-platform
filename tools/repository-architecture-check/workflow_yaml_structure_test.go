package architecturecheck

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The workflow checks in this package read `.github/workflows/*.yml` as text.
// That is deliberate for diagnostics, but it cannot tell whether a generated
// region or a `required=( … )` block actually sits inside one step's `run:`
// script: a marker moved into `with:`/`env:`/a comment would still be found by
// the text scan and silently stop being executed.
//
// This file adds the missing structural reading (#8515 PR1, #8239 judgment 1):
// parse the YAML once, then prove that every generated region and every
// required block is inside exactly one `run` block, and that the text parser
// and the parsed structure agree about where `go test` statements live.

type workflowRunBlock struct {
	workflow string
	job      string
	step     string
	text     string
}

// yamlStepRunTexts parses one workflow and returns the `run:` text of every
// step. A shape this function cannot read is reported instead of skipped: a
// parser that silently returns nothing would make every check below vacuous.
func yamlStepRunTexts(path string, body []byte) ([]workflowRunBlock, error) {
	var doc struct {
		Jobs map[string]struct {
			Steps []map[string]any `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	if len(doc.Jobs) == 0 {
		return nil, &yamlShapeError{path: path, reason: "no jobs"}
	}
	var out []workflowRunBlock
	for jobName, job := range doc.Jobs {
		if len(job.Steps) == 0 {
			return nil, &yamlShapeError{path: path, reason: "job " + jobName + " has no steps"}
		}
		for index, step := range job.Steps {
			raw, present := step["run"]
			if !present {
				continue
			}
			text, ok := raw.(string)
			if !ok {
				return nil, &yamlShapeError{path: path, reason: "job " + jobName + " step without a string run"}
			}
			// `step["name"]` is diagnostic only; a nameless step is fine.
			out = append(out, workflowRunBlock{
				workflow: filepath.Base(path),
				job:      jobName,
				step:     "steps[" + strconv.Itoa(index) + "]",
				text:     text,
			})
		}
	}
	return out, nil
}

type yamlShapeError struct {
	path   string
	reason string
}

func (e *yamlShapeError) Error() string { return e.path + ": " + e.reason }

func readParsedWorkflowRuns(t *testing.T) []workflowRunBlock {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.yml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no workflow files: %v", err)
	}
	var runs []workflowRunBlock
	for _, path := range paths {
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		parsed, parseErr := yamlStepRunTexts(path, body)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		runs = append(runs, parsed...)
	}
	if len(runs) < 60 {
		t.Fatalf("parsed only %d run blocks from %d workflows; the parser found too little to judge", len(runs), len(paths))
	}
	return runs
}

// normalizedShellLine strips layout and the shell continuation marker, which
// YAML keeps inside a block scalar but a joined statement drops.
func normalizedShellLine(line string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), `\`))
}

// trimmedLinePresent reports whether one shell line occurs in a run text.
func trimmedLinePresent(text, line string) bool {
	want := normalizedShellLine(line)
	if want == "" {
		return true // blank lines are layout, not content
	}
	for _, candidate := range strings.Split(text, "\n") {
		if normalizedShellLine(candidate) == want {
			return true
		}
	}
	return false
}

// generatedRegions splits a workflow body into the text between a BEGIN marker
// and the matching END marker with the same pattern. A region without an END is
// reported by TestGenerateRefusesAnUnpairedRegion in the selection tool; here it
// is simply not a region.
func generatedRegions(body string) []string {
	var out []string
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "# BEGIN generated: ci-selection run ") {
			continue
		}
		pattern := trimmed
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "# END generated: ci-selection run "+strings.TrimPrefix(pattern, "# BEGIN generated: ci-selection run ") {
				out = append(out, strings.Join(lines[i:j+1], "\n"))
				break
			}
		}
	}
	return out
}

// TestGeneratedRegionsAreInsideOneRunStep pins the generator's output shape.
func TestGeneratedRegionsAreInsideOneRunStep(t *testing.T) {
	root := filepath.Join("..", "..")
	runs := readParsedWorkflowRuns(t)
	var problems []string
	regions := 0
	for _, workflow := range readWorkflows(t, root) {
		for _, region := range generatedRegions(workflow.text) {
			regions++
			var containing []string
			for _, run := range runs {
				if run.workflow != workflow.name {
					continue
				}
				inside := true
				for _, line := range strings.Split(region, "\n") {
					if !trimmedLinePresent(run.text, line) {
						inside = false
						break
					}
				}
				if inside {
					containing = append(containing, run.job+"/"+run.step)
				}
			}
			switch len(containing) {
			case 1: // the only good case
			case 0:
				problems = append(problems, workflow.name+": a generated region is not inside any step's run: block")
			default:
				problems = append(problems, workflow.name+": a generated region spans "+
					strings.Join(containing, ", ")+" (it must sit in exactly one run: step)")
			}
		}
	}
	if regions == 0 {
		t.Fatal("no generated run region found; the check would pass without judging any")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("%d generated-region placement problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}
}

// TestRequiredBlocksAreInsideOneRunStep pins the generated `required=( … )`.
func TestRequiredBlocksAreInsideOneRunStep(t *testing.T) {
	root := filepath.Join("..", "..")
	runs := readParsedWorkflowRuns(t)
	var problems []string
	blocks := 0
	for _, workflow := range readWorkflows(t, root) {
		for _, block := range requiredBlockRe.FindAllString(workflow.text, -1) {
			blocks++
			var containing []string
			for _, run := range runs {
				if run.workflow != workflow.name {
					continue
				}
				inside := true
				for _, line := range strings.Split(block, "\n") {
					if !trimmedLinePresent(run.text, line) {
						inside = false
						break
					}
				}
				if inside {
					containing = append(containing, run.job+"/"+run.step)
				}
			}
			if len(containing) != 1 {
				problems = append(problems, workflow.name+": a required block is inside "+
					strings.Join(containing, ", ")+" run steps (want exactly one)")
			}
		}
	}
	if blocks == 0 {
		t.Fatal("no required block found; the check would pass without judging any")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("%d required-block placement problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}
}

// rawGoTestStatements returns each `go test` shell statement as its trimmed
// lines (continuation lines included, without the trailing backslash). Only
// lines that begin with `go test ` are statements: a step name or an echo
// string that mentions go test is not one.
func rawGoTestStatements(text string) [][]string {
	lines := strings.Split(text, "\n")
	var out [][]string
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "go test ") {
			continue
		}
		var pieces []string
		for {
			line := strings.TrimSpace(trimmed)
			continued := strings.HasSuffix(line, `\`)
			pieces = append(pieces, strings.TrimSpace(strings.TrimSuffix(line, `\`)))
			if !continued || i+1 >= len(lines) {
				break
			}
			i++
			trimmed = lines[i]
		}
		out = append(out, pieces)
	}
	return out
}

// TestTextParserAgreesWithParsedRunSteps is the consistency guard: every
// `go test` statement the text scan finds for a workflow must occur inside one
// step's `run:` text. Otherwise a textual check could judge a line that YAML
// does not execute. The same statement may legitimately appear in two steps,
// so the rule is "at least one run step contains all of its lines".
func TestTextParserAgreesWithParsedRunSteps(t *testing.T) {
	root := filepath.Join("..", "..")
	runs := readParsedWorkflowRuns(t)
	checked := 0
	var problems []string
	for _, workflow := range readWorkflows(t, root) {
		for _, pieces := range rawGoTestStatements(workflow.text) {
			checked++
			var containing []string
			for _, run := range runs {
				if run.workflow != workflow.name {
					continue
				}
				inside := true
				for _, piece := range pieces {
					if !trimmedLinePresent(run.text, piece) {
						inside = false
						break
					}
				}
				if inside {
					containing = append(containing, run.job+"/"+run.step)
				}
			}
			if len(containing) == 0 {
				problems = append(problems, workflow.name+": go test statement is not inside any run: step: "+
					strings.Join(pieces, " "))
			}
		}
	}
	if checked == 0 {
		t.Fatal("no go test statement parsed; the check would pass without judging any")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("%d text/run placement problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}
}
