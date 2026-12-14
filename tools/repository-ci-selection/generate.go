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
// What is not generated: the timeout and the package. Those are step design and
// are read from the region's current text. The log handling IS rewritten: the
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

// regionCommand returns the command line and its continuation line for a
// selection, using the package and timeout the workflow already states.
//
// Both are read from the region's current text rather than from the catalog: a
// package and a timeout are step design, and the catalog records selections, not
// steps. Reading them here keeps the catalog free of fields another half of the
// tool would have to maintain.
func regionCommand(body, pattern string, tests []string) (string, string, error) {
	timeout, pkg, err := readRegionShape(body, pattern)
	if err != nil {
		return "", "", err
	}
	generated := canonicalExpression(tests)
	return regionIndent + "go test -count=1 -v -timeout " + timeout + " -run '" + generated + `' \`,
		regionIndent + "  " + pkg + ` | tee -a "$log"`, nil
}

// readRegionShape finds the `-timeout` and the package of the command that the
// region named by pattern encloses.
func readRegionShape(body, pattern string) (string, string, error) {
	lines := strings.Split(body, "\n")
	start := -1
	for i, line := range lines {
		if named, ok := markedPattern(line); ok && named == pattern {
			start = i
			break
		}
	}
	if start < 0 {
		return "", "", fmt.Errorf("no generated region names %q", pattern)
	}
	timeoutRe := timeoutPatternRe
	pkgRe := packageTargetRe
	for i := start + 1; i < len(lines); i++ {
		if isEndMarker(lines[i]) {
			break
		}
		if !strings.Contains(lines[i], "go test ") {
			continue
		}
		timeout := ""
		if m := timeoutRe.FindStringSubmatch(lines[i]); m != nil {
			timeout = m[1]
		}
		packageArg := ""
		if m := pkgRe.FindStringSubmatch(lines[i]); m != nil {
			packageArg = "./" + m[1]
		}
		if packageArg == "" && i+1 < len(lines) {
			if m := pkgRe.FindStringSubmatch(lines[i+1]); m != nil {
				packageArg = "./" + m[1]
			}
		}
		if timeout == "" || packageArg == "" {
			return "", "", fmt.Errorf("the command in the region %q states no timeout or no package", pattern)
		}
		return timeout, packageArg, nil
	}
	return "", "", fmt.Errorf("the region %q encloses no go test command", pattern)
}

// Generate rewrites every marked region in one workflow body from the catalog.
// It refuses a body whose markers do not pair up, and a marked pattern the
// catalog does not hold: a region nobody can regenerate is exactly the drift
// this tool exists to stop.
func Generate(body string, selectionsForWorkflow []selection, required []string) (string, error) {
	byPattern := map[string]selection{}
	for _, part := range selectionsForWorkflow {
		byPattern[part.Pattern] = part
	}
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
			part, known := byPattern[named]
			if !known {
				return "", fmt.Errorf("the workflow has a generated region naming %q that the catalog does not hold", named)
			}
			if len(part.Tests) == 0 {
				return "", fmt.Errorf("the region %q selects no test; refusing to generate an empty -run", named)
			}
			command, continuation, err := regionCommand(body, named, part.Tests)
			if err != nil {
				return "", err
			}
			generated := canonicalExpression(part.Tests)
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
