// Package projectindex builds the feature map of a Workspace from its
// index.tei.md documents.
//
// The map answers the questions a first-time reader has before the model
// details matter: which units exist, which one is the parent of which, where a
// unit starts reading, which files it owns, and what it reads from elsewhere.
// It is a projection of authored indexes plus the Workspace's already-built
// Source Index. It is not a second meaning model, not a build graph, and not
// evidence that a feature works.
//
// Scaling is deliberate: no index means the Workspace is unindexed and still
// valid; one index means one feature; nested indexes form a physical tree, and
// a declared parent turns the tree semantic without moving files. The reader
// never requires every file to be indexed, so a single *.tei.md can grow into a
// large system one unit at a time.
package projectindex

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// Mode names what the projection found: indexed, or unindexed.
const (
	ModeIndexed   = "indexed"
	ModeUnindexed = "unindexed"
)

// Severity is the reading a finding asks for.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Finding is one problem of the feature map. Path and Range point into the
// authored index when the problem has an authoring position; a file-coverage
// finding points at the unowned file and has no range.
type Finding struct {
	Code     string             `json:"code"`
	Severity Severity           `json:"severity"`
	Message  string             `json:"message"`
	Path     string             `json:"path,omitempty"`
	Range    *sourceindex.Range `json:"range,omitempty"`
}

// Entry is one first-reading document of a feature, resolved against the
// Workspace. Declared is the path as the index wrote it.
type Entry struct {
	Path string `json:"path"`
	// Declared is the row as the index wrote it; empty for a derived entry.
	Declared string `json:"declared"`
	// DeclaredEntry is true when the reading order came from an `entry` row.
	// Derived is true when the index stated no entry rows and the projection
	// offers the owned documents in path order instead.
	DeclaredEntry bool              `json:"declaredEntry,omitempty"`
	Derived       bool              `json:"derived,omitempty"`
	Range         sourceindex.Range `json:"range,omitempty"`
	HasRange      bool              `json:"hasRange,omitempty"`
}

// Requirement is one `requires` row, after deciding whether it named a feature
// or a semantic subject. Kind is the edge category (`feature` or `subject`);
// SubjectKind identifies the target (`feature` for a feature, otherwise the
// resolved Source Index subject kind such as `semantic-data`). Observed says
// whether the Source Index or the feature files actually read it; Declared is
// always true for a requirement that reached this list.
type Requirement struct {
	subject sourceindex.Subject

	ID          core.CanonicalID `json:"id"`
	Kind        string           `json:"kind"`
	SubjectKind string           `json:"subjectKind,omitempty"`
	Observed    bool             `json:"observed"`
	Evidence    []Evidence       `json:"evidence,omitempty"`
}

// Evidence is one place a reference was observed.
type Evidence struct {
	Path  string            `json:"path"`
	Range sourceindex.Range `json:"range,omitempty"`
	Role  string            `json:"role,omitempty"`
}

// Feature is one unit of the design assets.
type Feature struct {
	ID      core.CanonicalID  `json:"id"`
	Title   string            `json:"title"`
	Summary string            `json:"summary"`
	File    string            `json:"file"`
	Dir     string            `json:"dir"`
	Parent  *core.CanonicalID `json:"parent,omitempty"`
	// ParentSource says how the parent was decided: "declared" by the index,
	// "directory" by the nearest enclosing index, or "root" for a unit with no
	// parent. A missing declared parent falls back to the directory and is
	// reported as a finding, so the tree still shows the authored layout.
	ParentSource string             `json:"parentSource"`
	Depth        int                `json:"depth"`
	Entries      []Entry            `json:"entries"`
	Requires     []Requirement      `json:"requires"`
	Files        []string           `json:"files"`
	Children     []core.CanonicalID `json:"children"`
}

// Reference is one dependency edge. Kind is the edge category (`feature` for
// an edge between units, `subject` for a declared semantic subject); SubjectKind
// identifies the target (`feature` or the resolved Source Index subject kind).
// Observed-only feature edges carry SubjectKind `feature` as well.
type Reference struct {
	From        core.CanonicalID `json:"from"`
	To          string           `json:"to"`
	Kind        string           `json:"kind"`
	SubjectKind string           `json:"subjectKind,omitempty"`
	Declared    bool             `json:"declared"`
	Observed    bool             `json:"observed"`
	Evidence    []Evidence       `json:"evidence,omitempty"`
}

// Coverage reports how much of the managed inventory the feature map owns. It
// is a count of files, not a measure of design completeness.
type Coverage struct {
	IndexedRoots []string `json:"indexedRoots"`
	ManagedFiles int      `json:"managedFiles"`
	OwnedFiles   int      `json:"ownedFiles"`
	Unowned      []string `json:"unowned"`
}

// StartHere is one step of the newcomer reading order: the feature's name,
// purpose, index, and the documents to open first.
type StartHere struct {
	ID      core.CanonicalID `json:"id"`
	Title   string           `json:"title"`
	Summary string           `json:"summary"`
	File    string           `json:"file"`
	Depth   int              `json:"depth"`
	Entries []Entry          `json:"entries"`
}

// Index is the whole feature map.
type Index struct {
	Mode       string             `json:"mode"`
	Roots      []core.CanonicalID `json:"roots"`
	Features   []Feature          `json:"features"`
	References []Reference        `json:"references"`
	Findings   []Finding          `json:"findings"`
	Coverage   Coverage           `json:"coverage"`
	StartHere  []StartHere        `json:"startHere"`
	// observedOnly holds unit-level uses that no `requires` row declared. It
	// is merged into References so a reader sees both declarations and what
	// this Load actually read; it is not serialized separately.
	observedOnly []Reference
}

// Build projects the feature map from the Load's managed inventory, the
// feature indexes it read, and the Source Index built from the same Load.
// A Workspace with no indexes is not an error: it returns ModeUnindexed and an
// empty tree, which is what a single *.tei.md looks like before it grows.
func Build(managed []workspace.ManagedFile, indexes []workspace.FeatureIndex, sources sourceindex.Index) Index {
	out := Index{
		Mode: ModeUnindexed, Roots: []core.CanonicalID{}, Features: []Feature{},
		References: []Reference{}, Findings: []Finding{}, StartHere: []StartHere{},
		Coverage: Coverage{ManagedFiles: len(managed), Unowned: []string{}, IndexedRoots: []string{}},
	}
	out.Coverage.IndexedRoots = indexedRoots(managed, indexes)
	if len(indexes) == 0 {
		return out
	}
	out.Mode = ModeIndexed

	sorted := append([]workspace.FeatureIndex(nil), indexes...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].File < sorted[j].File })
	accepted := acceptedIndexes(sorted, &out)
	if len(accepted) == 0 {
		return out
	}

	byID := map[core.CanonicalID]int{}
	raw := map[core.CanonicalID]workspace.FeatureIndex{}
	for i, index := range accepted {
		byID[index.ID] = i
		raw[index.ID] = index
		feature := Feature{
			ID: index.ID, Title: index.Title, Summary: index.Summary,
			File: index.File, Dir: index.Dir,
			Entries: []Entry{}, Requires: []Requirement{},
			Files: []string{}, Children: []core.CanonicalID{},
		}
		if index.HasParent {
			parent := index.Parent
			feature.Parent = &parent
		}
		out.Features = append(out.Features, feature)
	}

	owned := ownerMap(managed, accepted)
	assignFiles(out.Features, byID, accepted, owned)
	assignEntries(out.Features, byID, accepted, owned, &out)
	assignParents(out.Features, byID, raw, &out)
	assignRequirements(out.Features, byID, accepted, sources, &out)
	assignObserved(out.Features, byID, owned, sources, &out)
	assignCoverage(&out, managed, owned)

	for i := range out.Features {
		sort.Strings(out.Features[i].Files)
		sort.Slice(out.Features[i].Children, func(a, b int) bool { return out.Features[i].Children[a] < out.Features[i].Children[b] })
		sortRequirements(out.Features[i].Requires)
	}
	out.Roots = rootsOf(out.Features)
	out.StartHere = startHere(out.Features)
	out.References = referencesOf(out.Features)
	for _, observed := range out.observedOnly {
		out.References = append(out.References, observed)
	}
	sortReferences(out.References)
	sortFindings(out.Findings)
	return out
}

// rangePointer keeps an authoring position absent when a finding has none.
// A zero sourceindex.Range would otherwise serialize as line 0, which reads as
// a position rather than as "this finding has no authored place".
func rangePointer(r sourceindex.Range) *sourceindex.Range { return &r }

func indexedRoots(managed []workspace.ManagedFile, indexes []workspace.FeatureIndex) []string {
	byPath := make(map[string]string, len(managed))
	for _, file := range managed {
		byPath[file.Path] = file.SourceRoot
	}
	seen := map[string]bool{}
	roots := []string{}
	for _, index := range indexes {
		root, ok := byPath[index.File]
		if !ok {
			continue
		}
		if !seen[root] {
			seen[root] = true
			roots = append(roots, root)
		}
	}
	sort.Strings(roots)
	return roots
}

// acceptedIndexes keeps the first index for each feature id and directory.
// A duplicate id is an error: two units with one identity would make every
// reference to it ambiguous. The later declaration is dropped, but its
// position is reported.
func acceptedIndexes(sorted []workspace.FeatureIndex, out *Index) []workspace.FeatureIndex {
	seenID := map[core.CanonicalID]workspace.FeatureIndex{}
	seenDir := map[string]workspace.FeatureIndex{}
	var accepted []workspace.FeatureIndex
	for _, index := range sorted {
		if prior, duplicate := seenID[index.ID]; duplicate {
			out.Findings = append(out.Findings, Finding{
				Code: "FEATURE_INDEX_DUPLICATE_ID", Severity: SeverityError,
				Message: fmt.Sprintf("feature %s is already declared at %s; one identity cannot have two indexes", index.ID, prior.File),
				Path:    index.File, Range: rangePointer(index.IDRange),
			})
			continue
		}
		if prior, duplicate := seenDir[index.Dir]; duplicate {
			out.Findings = append(out.Findings, Finding{
				Code: "FEATURE_INDEX_DUPLICATE_DIR", Severity: SeverityError,
				Message: fmt.Sprintf("directory %s already has the index of %s at %s; one unit has one entry index", index.Dir, prior.ID, prior.File),
				Path:    index.File, Range: rangePointer(index.IDRange),
			})
			continue
		}
		seenID[index.ID] = index
		seenDir[index.Dir] = index
		accepted = append(accepted, index)
	}
	return accepted
}

// ownerMap assigns every managed file to the deepest feature directory that
// encloses it. A file under a nested feature belongs to that child, not to
// every ancestor, so adding a unit moves ownership by one directory level.
func ownerMap(managed []workspace.ManagedFile, accepted []workspace.FeatureIndex) map[string]core.CanonicalID {
	dirs := map[string]core.CanonicalID{}
	for _, index := range accepted {
		dirs[index.Dir] = index.ID
	}
	owned := map[string]core.CanonicalID{}
	for _, file := range managed {
		if id, ok := ownerOf(file.Path, dirs); ok {
			owned[file.Path] = id
		}
	}
	return owned
}

func ownerOf(file string, dirs map[string]core.CanonicalID) (core.CanonicalID, bool) {
	dir := path.Dir(file)
	for {
		if id, ok := dirs[dir]; ok {
			return id, true
		}
		if dir == "." || dir == "/" {
			return "", false
		}
		next := path.Dir(dir)
		if next == dir {
			return "", false
		}
		dir = next
	}
}

func assignFiles(features []Feature, byID map[core.CanonicalID]int, accepted []workspace.FeatureIndex, owned map[string]core.CanonicalID) {
	for file, id := range owned {
		at, ok := byID[id]
		if ok {
			features[at].Files = append(features[at].Files, file)
		}
	}
}

// hasDotDotSegment reports whether a feature-relative path tries to leave its
// directory. The Markdown parser already refuses it; this check keeps the
// builder total for callers that construct an index without the parser.
func hasDotDotSegment(p string) bool {
	for _, segment := range strings.Split(p, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

func assignEntries(features []Feature, byID map[core.CanonicalID]int, accepted []workspace.FeatureIndex, owned map[string]core.CanonicalID, out *Index) {
	for _, index := range accepted {
		at := byID[index.ID]
		seen := map[string]bool{}
		for _, entry := range index.Entries {
			if path.IsAbs(entry.Path) || hasDotDotSegment(entry.Path) {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_ENTRY_OUTSIDE", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s entry %q leaves the feature directory", index.ID, entry.Path),
					Path:    index.File, Range: rangePointer(entry.Range),
				})
				continue
			}
			resolved := path.Join(index.Dir, entry.Path)
			if resolved == "" || strings.HasPrefix(resolved, "../") || path.IsAbs(resolved) {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_ENTRY_OUTSIDE", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s entry %q leaves the feature directory", index.ID, entry.Path),
					Path:    index.File, Range: rangePointer(entry.Range),
				})
				continue
			}
			ownedID, isOwned := owned[resolved]
			if !isOwned {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_ENTRY_MISSING", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s entry %q resolves to %s, which is not a managed file of this Workspace", index.ID, entry.Path, resolved),
					Path:    index.File, Range: rangePointer(entry.Range),
				})
				continue
			}
			if ownedID != index.ID {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_ENTRY_NOT_OWNED", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s entry %q resolves to %s, which belongs to feature %s; an entry is a document this unit owns", index.ID, entry.Path, resolved, ownedID),
					Path:    index.File, Range: rangePointer(entry.Range),
				})
				continue
			}
			if seen[resolved] {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_ENTRY_DUPLICATE", Severity: SeverityWarning,
					Message: fmt.Sprintf("feature %s lists entry %s twice; the reading order should name it once", index.ID, resolved),
					Path:    index.File, Range: rangePointer(entry.Range),
				})
				continue
			}
			seen[resolved] = true
			features[at].Entries = append(features[at].Entries, Entry{
				Path: resolved, Declared: entry.Path, Range: entry.Range, HasRange: true, DeclaredEntry: true,
			})
		}
	}
	// An index that states no reading order does not leave the reader with
	// nothing: ownership already names the documents, so the projection offers
	// them in path order and marks every such entry as derived. The author keeps
	// the reading order only when the order itself is a decision (a rule before
	// its examples, a contract before its store). Duplicating the owned file
	// list as entry rows is therefore optional, not required maintenance.
	for _, index := range accepted {
		// Rejected authored rows are not an omitted reading order.
		if len(index.Entries) > 0 {
			continue
		}
		i := byID[index.ID]
		var derived []string
		for _, file := range features[i].Files {
			if file == features[i].File {
				continue
			}
			derived = append(derived, file)
		}
		sort.Strings(derived)
		for _, file := range derived {
			features[i].Entries = append(features[i].Entries, Entry{
				Path: file, Derived: true,
			})
		}
	}
}

// assignParents decides the parent of every feature. A declared parent wins;
// without one, the nearest enclosing index is the parent. Both decisions are
// reported in ParentSource. A declared parent that does not exist falls back
// to the directory parent so a misspelling still leaves a tree to inspect.
func assignParents(features []Feature, byID map[core.CanonicalID]int, raw map[core.CanonicalID]workspace.FeatureIndex, out *Index) {
	dirs := map[string]core.CanonicalID{}
	for i := range features {
		dirs[features[i].Dir] = features[i].ID
	}
	for i := range features {
		feature := &features[i]
		feature.ParentSource = "root"
		if feature.Parent != nil {
			if *feature.Parent == feature.ID {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_PARENT_CYCLE", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s declares itself as its parent", feature.ID),
					Path:    raw[feature.ID].File, Range: rangePointer(raw[feature.ID].ParentRange),
				})
				feature.Parent = nil
			} else if _, ok := byID[*feature.Parent]; ok {
				feature.ParentSource = "declared"
				continue
			} else {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_PARENT_UNKNOWN", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s declares parent %s, which no index declares; using the nearest enclosing index instead", feature.ID, *feature.Parent),
					Path:    raw[feature.ID].File, Range: rangePointer(raw[feature.ID].ParentRange),
				})
				feature.Parent = nil
			}
		}
		if parent, ok := directoryParent(feature.Dir, feature.ID, dirs); ok {
			feature.Parent = &parent
			feature.ParentSource = "directory"
		}
	}
	breakParentCycles(features, byID, raw, out)
	for i := range features {
		features[i].Depth = depthOf(features[i], byID, features)
	}
	rebuildChildren(features, byID)
}

func directoryParent(dir string, self core.CanonicalID, dirs map[string]core.CanonicalID) (core.CanonicalID, bool) {
	at := path.Dir(dir)
	for {
		if id, ok := dirs[at]; ok && id != self {
			return id, true
		}
		if at == "." || at == "/" {
			return "", false
		}
		next := path.Dir(at)
		if next == at {
			return "", false
		}
		at = next
	}
}

func breakParentCycles(features []Feature, byID map[core.CanonicalID]int, raw map[core.CanonicalID]workspace.FeatureIndex, out *Index) {
	for i := range features {
		id := features[i].ID
		seen := map[core.CanonicalID]bool{}
		cur := id
		for {
			if seen[cur] {
				at := byID[cur]
				features[at].Parent = nil
				features[at].ParentSource = "root"
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_PARENT_CYCLE", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s is part of a parent cycle; the edge to its declared parent is not followed", features[at].ID),
					Path:    raw[features[at].ID].File, Range: rangePointer(raw[features[at].ID].ParentRange),
				})
				break
			}
			seen[cur] = true
			at := byID[cur]
			if features[at].Parent == nil {
				break
			}
			cur = *features[at].Parent
		}
	}
}

func rebuildChildren(features []Feature, byID map[core.CanonicalID]int) {
	for i := range features {
		features[i].Children = []core.CanonicalID{}
	}
	for i := range features {
		if features[i].Parent == nil {
			continue
		}
		at, ok := byID[*features[i].Parent]
		if ok {
			features[at].Children = append(features[at].Children, features[i].ID)
		}
	}
}

func depthOf(feature Feature, byID map[core.CanonicalID]int, features []Feature) int {
	depth, at := 0, feature
	for depth < len(features) {
		if at.Parent == nil {
			return depth
		}
		next, ok := byID[*at.Parent]
		if !ok {
			return depth
		}
		at = features[next]
		depth++
	}
	return depth
}

func assignRequirements(features []Feature, byID map[core.CanonicalID]int, accepted []workspace.FeatureIndex, sources sourceindex.Index, out *Index) {
	declaredSubjects := map[sourceindex.Subject]bool{}
	for _, reference := range sources.References {
		if reference.Role == sourceindex.RoleDefinition {
			declaredSubjects[reference.Subject] = true
		}
	}
	for _, index := range accepted {
		at := byID[index.ID]
		seen := map[core.CanonicalID]bool{}
		for _, require := range index.Requires {
			if seen[require.ID] {
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_REQUIRE_DUPLICATE", Severity: SeverityWarning,
					Message: fmt.Sprintf("feature %s lists requirement %s twice; one reference is one statement", index.ID, require.ID),
					Path:    index.File, Range: rangePointer(require.Range),
				})
				continue
			}
			seen[require.ID] = true
			subject, subjectCount := matchingSubject(declaredSubjects, require.ID)
			_, isFeature := byID[require.ID]
			requirement := Requirement{ID: require.ID}
			switch {
			case isFeature && subjectCount > 0:
				requirement.Kind = "feature"
				requirement.SubjectKind = "feature"
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_REQUIRE_AMBIGUOUS", Severity: SeverityWarning,
					Message: fmt.Sprintf("feature %s requires %s, which is both a feature id and a declared subject id; the feature edge is used", index.ID, require.ID),
					Path:    index.File, Range: rangePointer(require.Range),
				})
			case isFeature:
				requirement.Kind = "feature"
				requirement.SubjectKind = "feature"
			case subjectCount > 1:
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_REQUIRE_AMBIGUOUS", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s requires %s, which names multiple subject kinds; use an unambiguous feature or subject id", index.ID, require.ID),
					Path:    index.File, Range: rangePointer(require.Range),
				})
				continue
			case subjectCount == 1:
				requirement.Kind = "subject"
				requirement.SubjectKind = subject.Kind
				requirement.subject = subject
			default:
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_REQUIRE_UNKNOWN", Severity: SeverityError,
					Message: fmt.Sprintf("feature %s requires %s, but no feature or semantic subject declares it", index.ID, require.ID),
					Path:    index.File, Range: rangePointer(require.Range),
				})
				continue
			}
			features[at].Requires = append(features[at].Requires, requirement)
		}
	}
}

// Only a unique typed Subject may be resolved from an unqualified ID.
func matchingSubject(declared map[sourceindex.Subject]bool, id core.CanonicalID) (sourceindex.Subject, int) {
	var match sourceindex.Subject
	count := 0
	for subject := range declared {
		if core.CanonicalID(subject.ID) == id {
			match = subject
			count++
		}
	}
	if count != 1 {
		return sourceindex.Subject{}, count
	}
	return match, count
}

func assignObserved(features []Feature, byID map[core.CanonicalID]int, owned map[string]core.CanonicalID, sources sourceindex.Index, out *Index) {
	// The feature that declares each subject.
	declaring := map[sourceindex.Subject]core.CanonicalID{}
	for _, reference := range sources.References {
		if reference.Role != sourceindex.RoleDefinition {
			continue
		}
		if id, ok := owned[reference.ArtifactPath]; ok {
			declaring[reference.Subject] = id
		}
	}

	type edge struct {
		from, to core.CanonicalID
		evidence []Evidence
	}
	edges := map[string]*edge{}
	for _, reference := range sources.References {
		from, ok := owned[reference.ArtifactPath]
		if !ok {
			continue
		}
		to, ok := declaring[reference.Subject]
		if !ok || from == to || reference.Role == sourceindex.RoleDefinition {
			continue
		}
		key := string(from) + "->" + string(to)
		e, ok := edges[key]
		if !ok {
			e = &edge{from: from, to: to}
			edges[key] = e
		}
		e.evidence = append(e.evidence, Evidence{
			Path: reference.ArtifactPath, Range: reference.Range, Role: string(reference.Role),
		})
	}

	// A declared subject requirement whose subject is declared in another
	// feature implies an edge to that feature. This lets an author state a
	// dependency at the subject level and still get the unit-level check.
	declaredTargets := map[core.CanonicalID]map[core.CanonicalID]bool{}
	for i := range features {
		declaredTargets[features[i].ID] = map[core.CanonicalID]bool{}
		for _, require := range features[i].Requires {
			switch require.Kind {
			case "feature":
				declaredTargets[features[i].ID][require.ID] = true
			case "subject":
				if target, ok := declaring[require.subject]; ok {
					declaredTargets[features[i].ID][target] = true
				}
			}
		}
	}

	for i := range features {
		for j := range features[i].Requires {
			require := &features[i].Requires[j]
			switch require.Kind {
			case "feature":
				key := string(features[i].ID) + "->" + string(require.ID)
				if observedEdge, ok := edges[key]; ok {
					require.Observed = true
					require.Evidence = observedEdge.evidence
					continue
				}
				out.Findings = append(out.Findings, Finding{
					Code: "FEATURE_INDEX_DEPENDENCY_UNOBSERVED", Severity: SeverityWarning,
					Message: fmt.Sprintf("feature %s requires feature %s, but no Source in its files reads that feature's subjects; the declaration is kept, and the observation is this Load only", features[i].ID, require.ID),
					Path:    features[i].File,
				})
			case "subject":
				for _, reference := range sources.References {
					if reference.Subject != require.subject || reference.Role == sourceindex.RoleDefinition {
						continue
					}
					from, ok := owned[reference.ArtifactPath]
					if !ok || from != features[i].ID {
						continue
					}
					// A subject declared and read in the same feature is not
					// an external requirement.
					if target, ok := declaring[reference.Subject]; ok && target == features[i].ID {
						continue
					}
					require.Observed = true
					require.Evidence = append(require.Evidence, Evidence{
						Path: reference.ArtifactPath, Range: reference.Range, Role: string(reference.Role),
					})
				}
				if !require.Observed {
					out.Findings = append(out.Findings, Finding{
						Code: "FEATURE_INDEX_REQUIRE_UNOBSERVED", Severity: SeverityWarning,
						Message: fmt.Sprintf("feature %s requires subject %s, but no Source in its files reads it; the declaration is kept, and the observation is this Load only", features[i].ID, require.ID),
						Path:    features[i].File,
					})
				}
			}
		}
	}

	for _, observedEdge := range edges {
		if declaredTargets[observedEdge.from][observedEdge.to] {
			continue
		}
		out.Findings = append(out.Findings, Finding{
			Code: "FEATURE_INDEX_DEPENDENCY_UNDECLARED", Severity: SeverityWarning,
			Message: fmt.Sprintf("feature %s reads subjects declared in feature %s, but its index does not require that feature; add a requires row or move the read into a shared unit", observedEdge.from, observedEdge.to),
			Path:    features[byID[observedEdge.from]].File,
		})
		// Keep the observed edge in the reference projection. A reader who asks
		// "what does this unit read" must not have to infer it from a finding's
		// message, and Declared=false says the authored index has no row for it.
		out.observedOnly = append(out.observedOnly, Reference{
			From: observedEdge.from, To: string(observedEdge.to), Kind: "feature", SubjectKind: "feature",
			Declared: false, Observed: true, Evidence: observedEdge.evidence,
		})
	}
}

func assignCoverage(out *Index, managed []workspace.ManagedFile, owned map[string]core.CanonicalID) {
	indexed := map[string]bool{}
	for _, root := range out.Coverage.IndexedRoots {
		indexed[root] = true
	}
	for _, file := range managed {
		if _, ok := owned[file.Path]; ok {
			out.Coverage.OwnedFiles++
			continue
		}
		if !indexed[file.SourceRoot] {
			continue
		}
		out.Coverage.Unowned = append(out.Coverage.Unowned, file.Path)
		out.Findings = append(out.Findings, Finding{
			Code: "FEATURE_INDEX_FILE_UNOWNED", Severity: SeverityWarning,
			Message: fmt.Sprintf("%s is under the indexed root %s, but no feature owns it; add an index for its directory or move it under one", file.Path, file.SourceRoot),
			Path:    file.Path,
		})
	}
	sort.Strings(out.Coverage.Unowned)
}

func rootsOf(features []Feature) []core.CanonicalID {
	roots := []core.CanonicalID{}
	for i := range features {
		if features[i].Parent == nil {
			roots = append(roots, features[i].ID)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i] < roots[j] })
	return roots
}

// startHere walks the tree from every root in pre-order. A reader who does not
// know the feature ids yet can read the steps in order and stop at the first
// unit whose summary matches their task.
func startHere(features []Feature) []StartHere {
	byID := map[core.CanonicalID]int{}
	for i := range features {
		byID[features[i].ID] = i
	}
	children := map[core.CanonicalID][]core.CanonicalID{}
	var roots []core.CanonicalID
	for i := range features {
		if features[i].Parent == nil {
			roots = append(roots, features[i].ID)
			continue
		}
		children[*features[i].Parent] = append(children[*features[i].Parent], features[i].ID)
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i] < roots[j] })
	for id := range children {
		sort.Slice(children[id], func(i, j int) bool { return children[id][i] < children[id][j] })
	}
	var out []StartHere
	var walk func(id core.CanonicalID)
	walk = func(id core.CanonicalID) {
		at, ok := byID[id]
		if !ok {
			return
		}
		out = append(out, StartHere{
			ID: features[at].ID, Title: features[at].Title, Summary: features[at].Summary,
			File: features[at].File, Depth: features[at].Depth, Entries: features[at].Entries,
		})
		for _, child := range children[id] {
			walk(child)
		}
	}
	for _, root := range roots {
		walk(root)
	}
	return out
}

func referencesOf(features []Feature) []Reference {
	out := []Reference{}
	for i := range features {
		for j := range features[i].Requires {
			require := features[i].Requires[j]
			out = append(out, Reference{
				From: features[i].ID, To: string(require.ID), Kind: require.Kind, SubjectKind: require.SubjectKind,
				Declared: true, Observed: require.Observed, Evidence: require.Evidence,
			})
		}
	}
	return out
}

func sortReferences(references []Reference) {
	sort.Slice(references, func(i, j int) bool {
		if references[i].From != references[j].From {
			return references[i].From < references[j].From
		}
		if references[i].Kind != references[j].Kind {
			return references[i].Kind < references[j].Kind
		}
		if references[i].To != references[j].To {
			return references[i].To < references[j].To
		}
		if references[i].Declared != references[j].Declared {
			return references[i].Declared
		}
		return references[i].Observed && !references[j].Observed
	})
}

func sortRequirements(requirements []Requirement) {
	sort.Slice(requirements, func(i, j int) bool {
		if requirements[i].Kind != requirements[j].Kind {
			return requirements[i].Kind < requirements[j].Kind
		}
		return requirements[i].ID < requirements[j].ID
	})
}

func findingOffset(f Finding) int {
	if f.Range == nil {
		return 0
	}
	return f.Range.Start.Offset
}

func sortFindings(findings []Finding) {
	rank := func(severity Severity) int {
		if severity == SeverityError {
			return 0
		}
		return 1
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if rank(findings[i].Severity) != rank(findings[j].Severity) {
			return rank(findings[i].Severity) < rank(findings[j].Severity)
		}
		if findings[i].Path != findings[j].Path {
			return findings[i].Path < findings[j].Path
		}
		if findingOffset(findings[i]) != findingOffset(findings[j]) {
			return findingOffset(findings[i]) < findingOffset(findings[j])
		}
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		// Two observed edges between the same units share the file and have no
		// range, so without the message the order would follow the edge map's
		// iteration and change between identical Loads.
		return findings[i].Message < findings[j].Message
	})
}
