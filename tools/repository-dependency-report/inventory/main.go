// Command inventory observes tracked tool assets at a single Git commit.
// It does not infer runtime use or product maturity from textual references.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

type asset struct {
	Path           string `json:"path"`
	Kind           string `json:"kind"`
	TrackedEntries int    `json:"trackedEntries"`
}

type reference struct {
	From       string `json:"from"`
	Line       int    `json:"line"`
	To         string `json:"to"`
	Kind       string `json:"kind"`
	Resolution string `json:"resolution"`
}

type inventory struct {
	Schema        string             `json:"schema"`
	Commit        string             `json:"commit"`
	Scope         string             `json:"scope"`
	NotObserved   []string           `json:"notObserved"`
	GoModules     []string           `json:"goModulePaths"`
	ModuleNames   []moduleName       `json:"goModuleNameCandidates"`
	GoSources     []goSource         `json:"goSources"`
	GoImports     *[]goImportFile    `json:"goImports,omitempty"`
	GoCandidates  *[]importCandidate `json:"goImportCandidates,omitempty"`
	ToolEdges     *[]toolEdge        `json:"toolImportCandidateEdges,omitempty"`
	WorkflowFiles int                `json:"workflowFiles"`
	Assets        []asset            `json:"assets"`
	References    []reference        `json:"references"`
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "-C", root}, args...)...)
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(b), nil
}

// These patterns deliberately observe a limited textual form, not Markdown,
// shell or YAML semantics. A workflow comment can be a candidate too.
var tableLink = regexp.MustCompile("^[|][ \t]*\\[\\x60[^\\x60]+\\x60\\]\\(([^)]+)\\)")
var workflowPath = regexp.MustCompile("(?:\\./)?tools/[A-Za-z0-9_.+-]+")

func pathChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_./+-", rune(c))
}

func collect(root string) (inventory, error) {
	return collectWithImports(root, false)
}

func collectWithImports(root string, includeImports bool) (inventory, error) {
	prefix, err := git(root, "rev-parse", "--show-prefix")
	if err != nil {
		return inventory{}, err
	}
	if strings.TrimSpace(prefix) != "" {
		return inventory{}, fmt.Errorf("root must be the repository root")
	}
	head, err := git(root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return inventory{}, err
	}
	head = strings.TrimSpace(head)
	names, err := git(root, "ls-tree", "--full-tree", "-r", "-z", "--name-only", head, "--", "tools", ".github/workflows")
	if err != nil {
		return inventory{}, err
	}
	modules, sources, blobs, err := modulePaths(root, head)
	if err != nil {
		return inventory{}, err
	}
	moduleNames, err := observeModuleNames(root, head, modules)
	if err != nil {
		return inventory{}, err
	}
	r := inventory{
		ModuleNames: moduleNames,
		GoModules:   modules,
		GoSources:   sources,
		Schema:      "tei.repository.tool-inventory/v1",
		Commit:      head,
		Scope:       "committed Git tree (replacement objects disabled); tools top-level entries; relative README table-link targets; direct workflow YAML literal path candidates; regular tracked go.mod paths, module name candidates and lexical Go source ownership",
		NotObserved: []string{"runtime invocation", "workflow execution and path-filter semantics", "Go import and effective module selection", "dynamic or external consumers", "product maturity and lifecycle decisions"},
		Assets:      []asset{},
		References:  []reference{},
	}
	assets := map[string]asset{}
	workflows := []string{}
	for _, name := range strings.Split(names, "\x00") {
		if strings.HasPrefix(name, "tools/") {
			parts := strings.SplitN(name, "/", 3)
			key := "tools/" + parts[1]
			a := assets[key]
			a.Path = key
			a.Kind = "entry"
			if len(parts) == 3 {
				a.Kind = "directory"
			}
			a.TrackedEntries++
			assets[key] = a
		} else if workflow, ok := strings.CutPrefix(name, ".github/workflows/"); ok &&
			!strings.Contains(workflow, "/") && (strings.HasSuffix(workflow, ".yml") || strings.HasSuffix(workflow, ".yaml")) {
			workflows = append(workflows, name)
		}
	}
	if len(assets) == 0 {
		return inventory{}, fmt.Errorf("no tracked tools entries")
	}
	for _, a := range assets {
		r.Assets = append(r.Assets, a)
	}
	sort.Slice(r.Assets, func(i, j int) bool { return r.Assets[i].Path < r.Assets[j].Path })
	sort.Strings(workflows)
	add := func(from string, line int, to, kind string) {
		status := "top-level-not-found"
		if _, ok := assets[to]; ok {
			status = "top-level-found"
		}
		r.References = append(r.References, reference{from, line, to, kind, status})
	}
	readme, err := git(root, "show", head+":tools/README.md")
	if err != nil {
		return inventory{}, err
	}
	for i, line := range strings.Split(readme, "\n") {
		m := tableLink.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		target, _, _ := strings.Cut(m[1], "#")
		target = strings.TrimPrefix(target, "./")
		first := strings.SplitN(target, "/", 2)[0]
		if first == "" || first == "." || first == ".." || strings.ContainsAny(first, ":?\\") {
			continue
		}
		add("tools/README.md", i+1, "tools/"+first, "readme-table-link")
	}
	for _, name := range workflows {
		content, err := git(root, "show", head+":"+name)
		if err != nil {
			return inventory{}, err
		}
		r.WorkflowFiles++
		for i, line := range strings.Split(content, "\n") {
			for _, loc := range workflowPath.FindAllStringIndex(line, -1) {
				if loc[0] > 0 && pathChar(line[loc[0]-1]) {
					continue
				}
				target := strings.TrimPrefix(line[loc[0]:loc[1]], "./")
				add(name, i+1, target, "workflow-literal-candidate")
			}
		}
	}
	if includeImports {
		imports, err := observeImports(root, sources, blobs)
		if err != nil {
			return inventory{}, err
		}
		r.GoImports = &imports
		candidates := matchImportCandidates(moduleNames, sources, imports)
		r.GoCandidates = &candidates
		edges := aggregateToolEdges(sources, candidates)
		r.ToolEdges = &edges
		r.Scope += "; Go package/import syntax from tracked regular source blobs"
		r.NotObserved[2] = "effective Go import resolution, full module syntax validation and build selection"
	}
	return r, nil
}

func main() {
	root := flag.String("root", ".", "Git repository root; reads committed HEAD only")
	includeImports := flag.Bool("go-imports", false, "observe Go import syntax from committed source blobs")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(2)
	}
	r, err := collectWithImports(*root, *includeImports)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
