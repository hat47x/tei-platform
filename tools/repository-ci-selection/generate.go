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
				out[pattern] = normalizeRegionPackage(m[1])
				break
			}
		}
	}
	return out
}

// normalizeRegionPackage is the package name the catalog states: no leading "./"
// and no trailing slash (a step may write ./pkg/ whereas the package is pkg).
func normalizeRegionPackage(pkg string) string {
	pkg = strings.TrimPrefix(pkg, "./")
	return strings.TrimSuffix(pkg, "/")
}

var regionTargetRe = regexp.MustCompile(`^\s+(\./[A-Za-z0-9_.\-/]+)( 2>&1)? \| tee (?:-a )?"\$log"$`)

// A migration may move the package to the command's first argument and leave only
// the redirect on the last line (`go test ./pkg ... \` … `2>&1 | tee`); the
// generated region states the package on its own line either way.
var regionTeeOnlyRe = regexp.MustCompile(`^\s+( 2>&1)? \| tee (?:-a )?"\$log"$`)

// packageArgRe is the package the command names as its first argument.
var packageArgRe = regexp.MustCompile(`^go test (\./[A-Za-z0-9_.\-/]+)`)

// singleLineTeeRe captures a one-line `go test ... | tee "$log"` step and whether
// it merged stderr first.
var singleLineTeeRe = regexp.MustCompile(`^(.*?)( 2>&1)? \| tee (?:-a )?"\$log"$`)

// anyPackageRe finds the package a command runs when the flags come first.
var anyPackageRe = regexp.MustCompile(`(\./[A-Za-z0-9_.\-/]+)`)

// singleLineRegion migrates a step whose whole invocation is one line ending in
// `| tee "$log"`. Regions select tests, so a command without -run is refused; the
// flags it reads (including a missing -timeout) are carried unchanged.
func singleLineRegion(line, pattern, generated string) (string, string, error) {
	m := singleLineTeeRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return "", "", fmt.Errorf("run region %q is one line but does not end with a tee pipeline", pattern)
	}
	invocation := strings.TrimSpace(m[1])
	if !strings.HasPrefix(invocation, "go test ") {
		return "", "", fmt.Errorf("run region %q does not state a go test command", pattern)
	}
	pkgMatch := anyPackageRe.FindStringSubmatchIndex(invocation)
	if pkgMatch == nil {
		return "", "", fmt.Errorf("run region %q states no package to run", pattern)
	}
	packageExpr := normalizeRegionPackage(invocation[pkgMatch[2]:pkgMatch[3]])
	invocation = strings.TrimSpace(invocation[:pkgMatch[2]] + strings.TrimSpace(invocation[pkgMatch[3]:]))
	matches := runPatternRe.FindAllStringSubmatchIndex(invocation, -1)
	if len(matches) != 1 {
		return "", "", fmt.Errorf("run region %q must state exactly one -run selector", pattern)
	}
	arg := matches[0]
	if invocation[arg[2]:arg[3]] != pattern {
		return "", "", fmt.Errorf("run region %q disagrees with its command's selector", pattern)
	}
	tee := ` | tee -a "$log"`
	if m[2] == " 2>&1" {
		tee = ` 2>&1 | tee -a "$log"`
	}
	command := invocation[:arg[2]] + generated + invocation[arg[3]:] + ` \`
	return command, regionIndent + "  ./" + packageExpr + tee, nil
}

// Rewrite only the selector of this occurrence. The catalog does not own the
// invocation flags or package, even when another step uses the same selector.
// The marked body may spread the invocation over several continued lines (a step
// that puts -run on its own line, for example), but it must end with the package
// | tee line and contain exactly one -run; generation folds it into the two-line
// shape the rest of the regions use.
func regionCommand(lines []string, start int, pattern, generated string) (string, string, error) {
	end := -1
	for j := start + 1; j < len(lines); j++ {
		if isEndMarker(lines[j]) {
			end = j
			break
		}
	}
	if end < 0 {
		return "", "", fmt.Errorf("run region %q has no END marker", pattern)
	}
	body := lines[start+1 : end]
	if len(body) == 0 {
		return "", "", fmt.Errorf("run region %q encloses no command", pattern)
	}
	if len(body) == 1 {
		return singleLineRegion(body[0], pattern, generated)
	}
	target := regionTargetRe.FindStringSubmatch(body[len(body)-1])
	teeOnly := regionTeeOnlyRe.FindStringSubmatch(body[len(body)-1])
	if target == nil && teeOnly == nil {
		return "", "", fmt.Errorf("run region %q must end with a package or redirect | tee line", pattern)
	}
	commandParts := make([]string, 0, len(body)-1)
	for _, line := range body[:len(body)-1] {
		if !strings.HasSuffix(line, ` \`) {
			return "", "", fmt.Errorf("unsupported go test command line in run region %q: %q", pattern, line)
		}
		commandParts = append(commandParts, strings.TrimSpace(strings.TrimSuffix(line, ` \`)))
	}
	invocation := strings.TrimSpace(strings.Join(commandParts, " "))
	if !strings.HasPrefix(invocation, "go test ") {
		return "", "", fmt.Errorf("unsupported go test command in run region %q", pattern)
	}
	// The package the region runs is either stated on the tee line or is the
	// command's first argument; the generated region states it on its own line.
	packageExpr := ""
	if target != nil {
		packageExpr = normalizeRegionPackage(target[1])
	} else {
		m := packageArgRe.FindStringSubmatchIndex(invocation)
		if m == nil {
			return "", "", fmt.Errorf("run region %q states no package to run", pattern)
		}
		packageExpr = normalizeRegionPackage(invocation[m[2]:m[3]])
		invocation = strings.TrimSpace(invocation[:m[2]] + strings.TrimSpace(invocation[m[3]:]))
	}
	matches := runPatternRe.FindAllStringSubmatchIndex(invocation, -1)
	if len(matches) != 1 {
		return "", "", fmt.Errorf("run region %q must state exactly one -run selector", pattern)
	}
	arg := matches[0]
	if invocation[arg[2]:arg[3]] != pattern {
		return "", "", fmt.Errorf("run region %q disagrees with its command's selector", pattern)
	}
	// The region keeps the step's stderr handling: a command that merged stderr
	// into the log keeps `2>&1`, so migration does not silently stop capturing
	// failures that only the log records.
	tee := ` | tee -a "$log"`
	mergedStderr := ""
	if target != nil && len(target) > 2 {
		mergedStderr = target[2]
	}
	if teeOnly != nil && len(teeOnly) > 1 {
		mergedStderr = teeOnly[1]
	}
	if mergedStderr == " 2>&1" {
		tee = ` 2>&1 | tee -a "$log"`
	}
	command := invocation[:arg[2]] + generated + invocation[arg[3]:] + ` \`
	return command, regionIndent + "  ./" + packageExpr + tee, nil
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
				regionIndent+command,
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
