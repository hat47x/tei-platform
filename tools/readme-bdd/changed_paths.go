package main

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Only a single, simple inline link occupying the provenance cell is a
// machine-readable hint. Other Markdown remains human-readable provenance.
var provenanceLink = regexp.MustCompile("^\\[[^\\[\\]\\r\\n]+\\]\\(([A-Za-z0-9_./-]+)(?:#[A-Za-z0-9_.-]+)?\\)$")

type pathCandidate struct {
	Readme      string `json:"readme"`
	CaseID      string `json:"caseId"`
	ChangedPath string `json:"changedPath"`
	Basis       string `json:"basis"`
}

// notSelectedCase names a case that no explicit path hint selected. Callers
// can use it as the existing-behaviour side of a change: the cases that
// describe what the code already promises. The list is not evidence that a
// change leaves those cases unaffected; only an execution shows that.
type notSelectedCase struct {
	Readme string `json:"readme"`
	CaseID string `json:"caseId"`
}

// selectedCase is one distinct case that the changed side must re-verify.
// Candidates carry one entry per basis, so a case named by several hints
// appears more than once there but exactly once here.
type selectedCase struct {
	Readme string `json:"readme"`
	CaseID string `json:"caseId"`
}

type pathSelection struct {
	Scope          string            `json:"scope"`
	Candidates     []pathCandidate   `json:"candidates"`
	Cases          []selectedCase    `json:"cases"`
	UnmatchedPaths []string          `json:"unmatchedPaths"`
	NotSelected    []notSelectedCase `json:"notSelected"`
}

func validRepoPath(p string) bool {
	if p == "." || !fs.ValidPath(p) || strings.ContainsAny(p, "\\:\r\n\x00") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func normalizeChangedPath(p string) (string, error) {
	// Accept ordinary Windows-relative separators on Windows command lines,
	// but reject drive-qualified and UNC roots before separator normalization.
	if strings.HasPrefix(p, `\`) || (len(p) >= 2 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) && p[1] == ':') || strings.HasPrefix(p, `//`) {
		return "", fmt.Errorf("-changed-path: absolute drive and UNC paths are not repository-relative: %q", p)
	}
	p = strings.ReplaceAll(p, `\`, "/")
	if !validRepoPath(p) {
		return "", fmt.Errorf("-changed-path: expected a repository-relative slash path, got %q", p)
	}
	return p, nil
}

func validateChangedPaths(paths []string) error {
	for i, p := range paths {
		normalized, err := normalizeChangedPath(p)
		if err != nil {
			return err
		}
		paths[i] = normalized
	}
	return nil
}

func provenancePath(readme, provenance string) string {
	m := provenanceLink.FindStringSubmatch(provenance)
	if !validRepoPath(readme) || m == nil || strings.HasPrefix(m[1], "/") {
		return ""
	}
	p := path.Join(path.Dir(readme), m[1])
	if !validRepoPath(p) {
		return ""
	}
	return p
}

// caseArgvPaths returns the repository-relative paths that a case names in its
// arguments, resolved against the case cwd. Only tokens that are already valid
// repository-relative slash paths count: flags, subcommands, prose and
// non-path values stay unmatched. The result is a name-level hint (the case
// invokes this path), not evidence that a change to it alters the observation.
func caseArgvPaths(c catalogCase) []string {
	cwd := c.Cwd
	if cwd == "" {
		cwd = "."
	}
	if cwd != "." && !validRepoPath(cwd) {
		return nil
	}
	paths := make([]string, 0, len(c.Argv))
	for _, token := range c.Argv {
		if token == "" || strings.HasPrefix(token, "-") || strings.ContainsAny(token, "\\:\r\n\x00") || !fs.ValidPath(token) {
			continue
		}
		p := path.Join(cwd, token)
		if !validRepoPath(p) {
			continue
		}
		paths = append(paths, p)
	}
	return paths
}

// selectPaths joins names only. It does not open link targets, resolve
// symlinks, check reachability, or infer dependencies from a missing match.
func selectPaths(docs []catalogDocument, changed []string) *pathSelection {
	if len(changed) == 0 {
		return nil
	}
	s := &pathSelection{Scope: "explicit-path-matches-only", Candidates: []pathCandidate{}, Cases: []selectedCase{}, UnmatchedPaths: []string{}, NotSelected: []notSelectedCase{}}
	matched := make(map[string]bool, len(changed))
	normalized := make([]string, 0, len(changed))
	for _, input := range changed {
		p, err := normalizeChangedPath(input)
		if err != nil {
			continue // validateChangedPaths reports invalid CLI inputs before selection.
		}
		if _, seen := matched[p]; !seen {
			matched[p] = false
			normalized = append(normalized, p)
		}
	}
	selected := make(map[string]bool)
	emitted := make(map[string]bool)
	addCandidate := func(readme, caseID, changedPath, basis string) {
		key := readme + "\x00" + caseID + "\x00" + changedPath + "\x00" + basis
		if emitted[key] {
			return
		}
		emitted[key] = true
		s.Candidates = append(s.Candidates, pathCandidate{readme, caseID, changedPath, basis})
		selected[readme+"\x00"+caseID] = true
	}
	for _, d := range docs {
		links := make(map[string]string, len(d.Constraints))
		for _, c := range d.Constraints {
			links[c.ID] = provenancePath(d.Readme, c.Provenance)
		}
		for _, c := range d.Cases {
			if _, ok := matched[d.Readme]; ok {
				addCandidate(d.Readme, c.ID, d.Readme, "readme")
				matched[d.Readme] = true
			}
			if p := links[c.Constraint]; p != d.Readme {
				if _, ok := matched[p]; ok {
					addCandidate(d.Readme, c.ID, p, "provenance-link")
					matched[p] = true
				}
			}
			for _, argPath := range caseArgvPaths(c) {
				if _, ok := matched[argPath]; ok {
					addCandidate(d.Readme, c.ID, argPath, "argv-path")
					matched[argPath] = true
				}
				for _, cp := range normalized {
					if strings.HasPrefix(cp, argPath+"/") {
						addCandidate(d.Readme, c.ID, cp, "argv-dir")
						matched[cp] = true
					}
				}
			}
		}
	}
	for _, d := range docs {
		for _, c := range d.Cases {
			if selected[d.Readme+"\x00"+c.ID] {
				s.Cases = append(s.Cases, selectedCase{d.Readme, c.ID})
			} else {
				s.NotSelected = append(s.NotSelected, notSelectedCase{d.Readme, c.ID})
			}
		}
	}
	for p, found := range matched {
		if !found {
			s.UnmatchedPaths = append(s.UnmatchedPaths, p)
		}
	}
	sort.Strings(s.UnmatchedPaths)
	return s
}
