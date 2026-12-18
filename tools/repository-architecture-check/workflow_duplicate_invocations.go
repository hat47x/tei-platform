package architecturecheck

import (
	"regexp"
	"strconv"
	"strings"
)

// runListReInChunk finds every -run argument inside a command chunk.
var runListReInChunk = regexp.MustCompile(`-run '([^']*)'`)

// duplicateInvocations returns the tests a workflow starts twice. A test is
// identified by the package its command runs plus its name: the same name can
// exist in two packages, and two steps that run different packages are not the
// duplicate this check is about.
//
// Whole-package runs are out of scope here: a workflow that runs ./pkg and also
// selects some of its tests starts those tests twice, but separating those
// steps is a design decision (measured separately, not failed here) so this
// check stays about the same test selected by two -run expressions.
func duplicateInvocations(text string) []string {
	type key struct{ pkg, name string }
	selected := map[key][]int{}
	for i, chunkMatch := range goTestChunkRe.FindAllStringSubmatch(text, -1) {
		chunk := chunkMatch[1]
		var packages []string
		for _, target := range goTestTargetRe.FindAllStringSubmatch(chunk, -1) {
			pkg := normalizeGuardPackage(target[1])
			if pkg != "" {
				packages = append(packages, pkg)
			}
		}
		if len(packages) == 0 {
			continue
		}
		var names []string
		for _, m := range runListReInChunk.FindAllStringSubmatch(chunk, -1) {
			for _, name := range runNamesIn(m[1]) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			continue
		}
		for _, pkg := range packages {
			for _, name := range names {
				k := key{pkg, name}
				selected[k] = append(selected[k], i+1)
			}
		}
	}
	var out []string
	for k, invocations := range selected {
		if len(invocations) > 1 {
			out = append(out, k.pkg+" "+k.name+" from "+strconv.Itoa(len(invocations))+" -run expressions ("+joinInts(invocations)+")")
		}
	}
	return out
}

// wholePackageOverlaps reports the packages a workflow runs whole and also
// selects tests from (or runs whole twice). This is measured for the migration
// and reported, not failed, because removing such a step is a design decision.
func wholePackageOverlaps(text string) []string {
	selected := map[string][]string{}
	wholesale := map[string][]int{}
	for i, chunkMatch := range goTestChunkRe.FindAllStringSubmatch(text, -1) {
		chunk := chunkMatch[1]
		var packages []string
		for _, target := range goTestTargetRe.FindAllStringSubmatch(chunk, -1) {
			pkg := normalizeGuardPackage(target[1])
			if pkg != "" {
				packages = append(packages, pkg)
			}
		}
		if len(packages) == 0 {
			continue
		}
		var names []string
		for _, m := range runListReInChunk.FindAllStringSubmatch(chunk, -1) {
			for _, name := range runNamesIn(m[1]) {
				names = append(names, name)
			}
		}
		for _, pkg := range packages {
			if len(names) == 0 {
				wholesale[pkg] = append(wholesale[pkg], i+1)
				continue
			}
			selected[pkg] = append(selected[pkg], names...)
		}
	}
	var out []string
	for pkg, names := range selected {
		if len(wholesale[pkg]) > 0 {
			out = append(out, pkg+" selects "+strconv.Itoa(len(names))+" tests while run whole ("+joinInts(wholesale[pkg])+")")
		}
	}
	for pkg, invocations := range wholesale {
		if len(invocations) > 1 {
			out = append(out, pkg+" run whole "+strconv.Itoa(len(invocations))+" times ("+joinInts(invocations)+")")
		}
	}
	return out
}

// normalizeGuardPackage makes the package a chunk names comparable: no leading
// "./", no trailing slash, and a subtree keeps its "..." marker.
func normalizeGuardPackage(target string) string {
	pkg := strings.TrimPrefix(target, "./")
	return strings.TrimSuffix(pkg, "/")
}

func joinInts(values []int) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		parts = append(parts, strconv.Itoa(v))
	}
	return strings.Join(parts, ",")
}

// runNameRe finds one ^Name$ alternative inside a -run expression.
var runNameRe = regexp.MustCompile(`\^([A-Za-z0-9_]+)\$`)

// runNamesIn returns the anchored test names inside one -run argument.
func runNamesIn(regex string) []string {
	var out []string
	for _, match := range runNameRe.FindAllStringSubmatch(regex, -1) {
		out = append(out, match[1])
	}
	return out
}
