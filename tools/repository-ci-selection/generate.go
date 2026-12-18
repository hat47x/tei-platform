// Generation half of #8515: rewrite the `-run` selections that carry a marker
// from the catalog, so a test name is written once (in the catalog) instead of
// twice (once in the workflow's `-run` and once in its `required` array).
//
// The catalog this tool already builds is the source: it holds each `-run`
// expression and the test names it selects. A region in a workflow may be
// marked
//
//	# BEGIN generated: ci-selection run "<pattern currently written>"
//	...
//	# END generated: ci-selection run "<pattern currently written>"
//
// and the generator replaces the command inside it with a canonical expression
// built from that selection's tests (each anchored, sorted). The marker is
// rewritten to name the canonical expression, so the next run finds the region
// by the new pattern and produces the same text: the loop reaches a fixed point
// after one write.
//
// Why canonical expressions: an unanchored `-run 'TestFoo|TestBar'` also matches
// a longer test called `TestFooBar`, and the catalog's expanded test list shows
// that. Re-emitting the expansion with anchors makes what the job runs explicit
// and keeps the expansion equal to the expression, which is what makes the two
// guards (expansion and generation) agree.
//
// Test flags other than -run and the package are step design and are kept from
// the current region. The log handling IS rewritten: the
// region's second line is always emitted as `<pkg> | tee -a "$log"`, so a step
// that truncated its log with `| tee "$log"` becomes an append when it is
// migrated. The required array is generated too, from requiredByWorkflow.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var timeoutPatternRe = regexp.MustCompile(`-timeout ([0-9]+m)`)

const (
	beginPrefix   = "# BEGIN generated: ci-selection run "
	endPrefix     = "# END generated: ci-selection run "
	requiredBegin = "# BEGIN generated: ci-selection required"
	requiredEnd   = "# END generated: ci-selection required"
	regionIndent  = "          "
)

// canonicalExpression is the `-run` expression a selection's tests imply: each
// name anchored, sorted, joined by "|".
func canonicalExpression(tests []string) string {
	sorted := append([]string(nil), tests...)
	sort.Strings(sorted)
	anchored := make([]string, 0, len(sorted))
	for _, name := range sorted {
		anchored = append(anchored, "^"+name+"$")
	}
	return strings.Join(anchored, "|")
}

// markedPattern returns the pattern a BEGIN marker names, and whether a line is
// a BEGIN marker at all.
func markedPattern(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, beginPrefix) {
		return "", false
	}
	return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, beginPrefix)), `"`), true
}

// isEndMarker reports whether a line closes a generated region.
func isEndMarker(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), endPrefix)
}

// generatedRegionPackages reports the package each marked region names, keyed by
// the expression its BEGIN marker carries. A workflow with two regions naming the
// same expression keeps the first package here; generation checks each
// occurrence's own body, so the map is only a catalog-building helper.
func generatedRegionPackages(body string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(body, "\n")
	for i := 0; i < len(lines); i++ {
		pattern, ok := markedPattern(lines[i])
		if !ok {
			continue
		}
		if _, seen := out[pattern]; seen {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if isEndMarker(lines[j]) {
				break
			}
			if m := regionTargetRe.FindStringSubmatch(lines[j]); m != nil {
				out[pattern] = strings.TrimPrefix(m[1], "./")
				break
			}
		}
	}
	return out
}

var regionTargetRe = regexp.MustCompile(`^\s+(\./[A-Za-z0-9_.\-/]+) \| tee (?:-a )?"\$log"$`)

// Rewrite only the selector of this occurrence. The catalog does not own the
// invocation flags or package, even when another step uses the same selector.
func regionCommand(lines []string, start int, pattern, generated string) (string, string, error) {
	if start+3 >= len(lines) || strings.TrimSpace(lines[start+3]) != endPrefix+`"`+pattern+`"` {
		return "", "", fmt.Errorf("run region %q must enclose exactly two command lines and a matching END marker", pattern)
	}
	command := lines[start+1]
	matches := runPatternRe.FindAllStringSubmatchIndex(command, -1)
	target := regionTargetRe.FindStringSubmatch(lines[start+2])
	if !strings.HasPrefix(strings.TrimSpace(command), "go test ") || !strings.HasSuffix(command, ` \`) ||
		!timeoutPatternRe.MatchString(command) || len(matches) != 1 || target == nil {
		return "", "", fmt.Errorf("unsupported go test command in run region %q", pattern)
	}
	arg := matches[0]
	if command[arg[2]:arg[3]] != pattern {
		return "", "", fmt.Errorf("run region %q disagrees with its command's selector", pattern)
	}
	return command[:arg[2]] + generated + command[arg[3]:],
		regionIndent + "  " + target[1] + ` | tee -a "$log"`, nil
}

// Generate rewrites every marked region in one workflow body from the catalog.
// It refuses a body whose markers do not pair up, and a marked pattern the
// catalog does not hold: a region nobody can regenerate is exactly the drift
// this tool exists to stop.
func Generate(body string, selectionsForWorkflow []selection, required []string) (string, error) {
	// A region is keyed by (expression, occurrence). The expression it currently
	// carries may be either the pattern recorded before a migration or the
	// canonical expression built from the tests, so both are lookup keys; the
	// occurrence counter picks the k-th region with the same expression when a
	// workflow states it twice.
	byExpression := map[string][]selection{}
	for _, part := range selectionsForWorkflow {
		if len(part.Tests) == 0 {
			continue
		}
		canonical := canonicalExpression(part.Tests)
		byExpression[part.Pattern] = append(byExpression[part.Pattern], part)
		if canonical != part.Pattern {
			byExpression[canonical] = append(byExpression[canonical], part)
		}
	}
	used := map[string]int{}
	lines := strings.Split(body, "\n")
	var out []string
	inside := false
	currentPattern := ""
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == requiredBegin {
			if inside {
				return "", fmt.Errorf("a required BEGIN marker appears inside the unterminated region %q", currentPattern)
			}
			// The required list is emitted from the catalog, sorted, one name
			// per line so a diff shows exactly which name changed.
			if len(required) == 0 {
				return "", fmt.Errorf("the workflow carries a required region but the catalog holds no required names")
			}
			inside = true
			currentPattern = requiredBegin
			out = append(out, regionIndent+requiredBegin, regionIndent+"required=(")
			sorted := append([]string(nil), required...)
			sort.Strings(sorted)
			for _, name := range sorted {
				out = append(out, regionIndent+"  '"+name+"'")
			}
			out = append(out, regionIndent+")", regionIndent+requiredEnd)
			continue
		}
		if named, ok := markedPattern(line); ok {
			if inside {
				return "", fmt.Errorf("a BEGIN marker appears inside the unterminated region %q", currentPattern)
			}
			inside = true
			currentPattern = named
			candidates := byExpression[named]
			if len(candidates) == 0 {
				return "", fmt.Errorf("the workflow has a generated region naming %q that the catalog does not hold", named)
			}
			index := used[named]
			if index >= len(candidates) {
				index = len(candidates) - 1
			}
			used[named]++
			part := candidates[index]
			if len(part.Tests) == 0 {
				return "", fmt.Errorf("the region %q selects no test; refusing to generate an empty -run", named)
			}
			generated := canonicalExpression(part.Tests)
			command, continuation, err := regionCommand(lines, i, named, generated)
			if err != nil {
				return "", err
			}
			out = append(out,
				regionIndent+beginPrefix+`"`+generated+`"`,
				command,
				continuation,
				regionIndent+endPrefix+`"`+generated+`"`,
			)
			continue
		}
		if isEndMarker(line) || strings.TrimSpace(line) == requiredEnd {
			if !inside {
				return "", fmt.Errorf("an END marker closes no region")
			}
			if strings.TrimSpace(line) == requiredEnd && currentPattern != requiredBegin {
				return "", fmt.Errorf("a required END marker closes the region %q", currentPattern)
			}
			if strings.TrimSpace(line) != requiredEnd && currentPattern == requiredBegin {
				return "", fmt.Errorf("a run END marker closes the required region")
			}
			inside = false
			currentPattern = ""
			continue
		}
		if inside {
			// Old region body: replaced by the generated text above.
			continue
		}
		out = append(out, line)
	}
	if inside {
		return "", fmt.Errorf("the workflow ends inside the unterminated region %q", currentPattern)
	}
	return strings.Join(out, "\n"), nil
}

// generateWorkflows rewrites every workflow that carries a generated region.
// It returns the files it changed. A workflow without a region is not touched,
// which is what lets the migration proceed one step at a time.
func generateWorkflows(root string, built catalog) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	byWorkflow := map[string][]selection{}
	for _, part := range built.Selections {
		byWorkflow[part.Workflow] = append(byWorkflow[part.Workflow], part)
	}
	var changed []string
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		body := string(raw)
		if !strings.Contains(body, beginPrefix) && !strings.Contains(body, requiredBegin) {
			continue
		}
		workflow := filepath.Base(path)
		generated, genErr := Generate(body, byWorkflow[workflow], built.RequiredByWorkflow[workflow])
		if genErr != nil {
			return nil, fmt.Errorf("%s: %w", workflow, genErr)
		}
		if generated == body {
			continue
		}
		if writeErr := os.WriteFile(path, []byte(generated), 0o644); writeErr != nil {
			return nil, writeErr
		}
		changed = append(changed, workflow)
	}
	return changed, nil
}

// checkWorkflows compares every workflow that carries a generated region with
// what the catalog would generate, without writing anything. It is the read-only
// half of generation: `-check` answers "are the committed workflows still the
// generation from the committed catalog", and the catalog is the input, not a
// projection rebuilt from the workflows (#8515 PR3).
func checkWorkflows(root string, built catalog) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	byWorkflow := map[string][]selection{}
	for _, part := range built.Selections {
		byWorkflow[part.Workflow] = append(byWorkflow[part.Workflow], part)
	}
	var mismatched []string
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		body := string(raw)
		if !strings.Contains(body, beginPrefix) && !strings.Contains(body, requiredBegin) {
			continue
		}
		workflow := filepath.Base(path)
		generated, genErr := Generate(body, byWorkflow[workflow], built.RequiredByWorkflow[workflow])
		if genErr != nil {
			return nil, fmt.Errorf("%s: %w", workflow, genErr)
		}
		if generated != body {
			mismatched = append(mismatched, workflow)
		}
	}
	return mismatched, nil
}

// requiredRegions reads the committed required list of every workflow that
// carries a generated required region, so the catalog records what the workflow
// demands today and `-generate` emits the same set sorted.
func requiredRegions(root string) (map[string][]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		lines := strings.Split(string(raw), "\n")
		inRegion := false
		var names []string
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			switch {
			case trimmed == requiredBegin:
				inRegion = true
				names = nil
			case trimmed == requiredEnd:
				if !inRegion {
					return nil, fmt.Errorf("%s: a required END marker closes no region", filepath.Base(path))
				}
				inRegion = false
				out[filepath.Base(path)] = names
			case inRegion && strings.HasPrefix(trimmed, "'"):
				names = append(names, strings.Trim(strings.TrimSuffix(strings.TrimPrefix(trimmed, "'"), "'"), "'"))
			}
		}
		if inRegion {
			return nil, fmt.Errorf("%s: the required region is unterminated", filepath.Base(path))
		}
	}
	return out, nil
}
