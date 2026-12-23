package architecturecheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// duplicateFinding is one recorded duplicate invocation a workflow is allowed to
// keep. The baseline is shrink-only: a new duplicate fails, and a recorded one
// that disappears also fails (the entry must go with the fix).
type duplicateFinding struct {
	Workflow string `json:"workflow"`
	Package  string `json:"package"`
	Test     string `json:"test"`
	Reason   string `json:"recordedReason"`
}

// measuredDuplicateFindings returns every duplicate as comparable records.
func measuredDuplicateFindings(text, workflow string) []duplicateFinding {
	var out []duplicateFinding
	for _, problem := range duplicateInvocations(text) {
		// "pkg name from N -run expressions (..)"
		fields := strings.SplitN(problem, " ", 3)
		if len(fields) < 3 {
			continue
		}
		out = append(out, duplicateFinding{Workflow: workflow, Package: fields[0], Test: fields[1]})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Workflow != out[j].Workflow {
			return out[i].Workflow < out[j].Workflow
		}
		return out[i].Package+out[i].Test < out[j].Package+out[j].Test
	})
	return out
}

func loadDuplicateBaseline(path string) ([]duplicateFinding, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Gaps []duplicateFinding `json:"gaps"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	return file.Gaps, nil
}

// compareDuplicateFindings returns (new findings, recorded findings that are no
// longer measured).
func compareDuplicateFindings(measured, recorded []duplicateFinding) (extra, stale []duplicateFinding) {
	key := func(f duplicateFinding) string { return f.Workflow + "\x00" + f.Package + "\x00" + f.Test }
	seen := map[string]bool{}
	for _, f := range recorded {
		seen[key(f)] = true
	}
	for _, f := range measured {
		if !seen[key(f)] {
			extra = append(extra, f)
		}
		delete(seen, key(f))
	}
	for _, f := range recorded {
		if seen[key(f)] {
			stale = append(stale, f)
			delete(seen, key(f))
		}
	}
	return extra, stale
}

// duplicateBaselinePath is the recorded set for this repository.
func duplicateBaselinePath(root string) string {
	return filepath.Join(root, "tools", "repository-architecture-check", "testdata", "duplicate_invocation_baseline.json")
}
