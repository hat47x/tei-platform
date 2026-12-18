package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// projectIndexTraceCommand projects one feature's reading path from the same
// feature map as projectIndexCommand. -format text is the newcomer form;
// JSON is the same Trace value. It is read-only and grants no authority.
// projectIndexTraceCommand is the trace without a published generation: the
// reading path itself. The generation form below takes the extra argument, so
// existing callers do not have to name an empty one.
func projectIndexTraceCommand(out io.Writer, workspacePath, worldPath, format, traceID string, extraArgs int) (int, error) {
	return projectIndexTraceCommandWithGeneration(out, workspacePath, worldPath, format, traceID, "", false, extraArgs)
}

// projectIndexTraceCommandWithGeneration also reports which lowered rules of a
// published generation the traced unit declares. The generation is read before
// any projection is written, so a record that cannot be read fails the command
// instead of half-answering.
func projectIndexTraceCommandWithGeneration(out io.Writer, workspacePath, worldPath, format, traceID, generationDir string, members bool, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "project-index", "project-index requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "project-index", "project-index does not accept positional arguments")
	}
	if format != "json" && format != "text" {
		return resultInvalidArgument(out, "project-index", "project-index -format must be json or text")
	}
	var generation *projectIndexGeneration
	if generationDir != "" {
		// A record that cannot be read is refused before any projection is
		// written: a trace that half-answers is worse than no trace.
		read, err := readProjectIndexGeneration(generationDir, members)
		if err != nil {
			return emitResult(out, resultFailure("project-index", "PROJECT_INDEX_GENERATION_FAILED", err), 2)
		}
		generation = &read
	}
	id, err := core.ParseCanonicalID(traceID)
	if err != nil {
		return resultInvalidArgument(out, "project-index", fmt.Sprintf("-trace must name a canonical feature ID: %v", err))
	}
	result, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "project-index", err)
	}
	sources, err := workspace.BuildSourceIndex(workspacePath, result)
	if err != nil {
		return emitResult(out, resultFailure("project-index", resultCodeSourceIndexFailed, err), 2)
	}
	// Two kinds of navigation site are recorded by Load but deliberately kept
	// out of the recorded Source Index, because a Markdown token must not be
	// claimed as rewritable by an edit plan:
	//   - a decision table names its operator, its predecessors and the rules
	//     that derive its inputs in a Markdown comment;
	//   - a rule written as Markdown names the attributes and named operator
	//     inputs it reads.
	// The change scope merges both here, the way the Source trace merges rule
	// operand sites. Without this a table would answer for records while the
	// projection said nothing reads the operator it is of, and a rule's own
	// reads of the attributes this feature owns would be invisible.
	navigation := result.AllNavigationReferences()
	if len(navigation) > 0 {
		merged := sources
		merged.References = append(append([]sourceindex.Reference(nil), sources.References...), navigation...)
		merged.Normalize()
		sources = merged
	}
	index := projectindex.Build(result.ManagedFiles, result.FeatureIndexes, sources)
	trace, found := index.TraceFeatureWithSources(id, sources)
	if !found {
		return emitResult(out, resultFailure("project-index", "PROJECT_INDEX_FEATURE_UNKNOWN",
			fmt.Errorf("feature %s is not in this Workspace's feature map", id)), 1)
	}
	declared := declaredSubjectsByScope(index, sources, trace.Feature)
	if generation != nil {
		generation.markFreshness(result.Identity(), sourceindex.ModelRevision(sources))
		if generation.ManifestMatches && generation.SourcesMatch {
			generation.markScopes(declared)
		}
	}
	operationsProjection, err := projectIndexOperationsFor(result, declared)
	if err != nil {
		return emitResult(out, resultFailure("project-index", resultCodeWorkspaceLoadFailed, err), 2)
	}
	if format == "text" {
		if err := writeProjectIndexTraceText(out, trace, index); err != nil {
			return 2, err
		}
		if generation != nil {
			writeGenerationText(out, trace, *generation)
		}
		writeOperationsText(out, operationsProjection)
		return 0, nil
	}
	value := projectIndexTraceValue{Trace: trace, Operations: &operationsProjection}
	if generation != nil {
		value.Generation = generation
	}
	if identity := result.Identity(); identity.Name != "" || identity.Manifest.Path != "" {
		value.Workspace = &identity
	}
	code, err := emitResult(out, resultEnvelope("project-index", resultModeTrace, value), 0)
	if err != nil {
		return 2, err
	}
	return code, nil
}

type projectIndexTraceValue struct {
	projectindex.Trace
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
	// Generation is present only when the caller named a published generation.
	// It does not claim a file was produced by a design element; it reports
	// which lowered rules the traced unit declares.
	Generation *projectIndexGeneration `json:"generation,omitempty"`
	// Operations is the Operation Surface projected onto the subjects this unit
	// declares. It is derived from the same Load, so its targets are this
	// Workspace's canonical Data IDs.
	Operations *projectIndexOperations `json:"operations,omitempty"`
}

func writeProjectIndexTraceText(out io.Writer, trace projectindex.Trace, index projectindex.Index) error {
	var b strings.Builder
	fmt.Fprintf(&b, "フィーチャ: %s (%s)\n", trace.Feature.ID, trace.Feature.Title)
	if trace.Feature.Summary != "" {
		fmt.Fprintf(&b, "要約: %s\n", trace.Feature.Summary)
	}
	if trace.ReadingOrder > 0 {
		fmt.Fprintf(&b, "読み順: %d 番目\n", trace.ReadingOrder)
	} else {
		fmt.Fprintf(&b, "読み順: startHere には含まれない\n")
	}
	fmt.Fprintf(&b, "索引: %s\n", trace.Feature.File)

	fmt.Fprintf(&b, "\n階層:\n")
	for i, step := range trace.Path {
		if i == 0 {
			fmt.Fprintf(&b, "[%s] %s (深さ%d, %s)\n", step.ID, step.Title, step.Depth, step.ParentSource)
			continue
		}
		fmt.Fprintf(&b, "%s└ [%s] %s (深さ%d, %s)\n", strings.Repeat("  ", i-1), step.ID, step.Title, step.Depth, step.ParentSource)
	}

	fmt.Fprintf(&b, "\n最初に読む:\n")
	if len(trace.Feature.Entries) == 0 {
		fmt.Fprintf(&b, "  なし\n")
	}
	for _, entry := range trace.Feature.Entries {
		if entry.Derived {
			fmt.Fprintf(&b, "  %s（所有から導出）\n", entry.Path)
			continue
		}
		fmt.Fprintf(&b, "  %s\n", entry.Path)
	}

	if len(trace.Feature.Files) > 0 {
		fmt.Fprintf(&b, "\n所有ファイル:\n")
		for _, file := range trace.Feature.Files {
			fmt.Fprintf(&b, "  %s\n", file)
		}
	}

	if len(trace.Feature.Requires) > 0 {
		fmt.Fprintf(&b, "\n要求:\n")
		for _, requirement := range trace.Feature.Requires {
			mark := "宣言のみ"
			if requirement.Observed {
				mark = "宣言・観測"
			}
			fmt.Fprintf(&b, "  %s (%s) %s\n", requirement.ID, requirement.Kind, mark)
		}
	}

	if len(trace.Declares) > 0 {
		// A large unit declares every attribute of every Data. Listing all of
		// them is a wall of identifiers a reader cannot use; the questions a
		// change starts from are "which Data and types does this unit own" and
		// "how far does it reach". The Data and type identities are named,
		// attribute-level ones are counted, and the JSON keeps every ID for a
		// machine consumer.
		own := []string{}
		attributes := map[string]int{}
		other := []string{}
		for _, subject := range trace.Declares {
			switch {
			case strings.HasSuffix(subject, ".id") || strings.Count(subject, ".") >= 2:
				owner := subject
				if i := strings.LastIndexByte(subject, '.'); i > 0 {
					owner = subject[:i]
				}
				attributes[owner]++
			case strings.Count(subject, ".") <= 1:
				own = append(own, subject)
			default:
				other = append(other, subject)
			}
		}
		fmt.Fprintf(&b, "\n宣言する意味（Data・型）:\n")
		if len(own) == 0 {
			fmt.Fprintf(&b, "  なし\n")
		}
		for _, subject := range own {
			if count := attributes[subject]; count > 0 {
				fmt.Fprintf(&b, "  %s（属性 %d 件）\n", subject, count)
				delete(attributes, subject)
				continue
			}
			fmt.Fprintf(&b, "  %s\n", subject)
		}
		// An attribute of a Data the unit does not otherwise declare is still
		// named: its owner is not in the list above, so counting it under a
		// heading the reader cannot find would lose it.
		var owners []string
		for owner := range attributes {
			owners = append(owners, owner)
		}
		sort.Strings(owners)
		for _, owner := range owners {
			fmt.Fprintf(&b, "  %s の属性 %d 件\n", owner, attributes[owner])
		}
		for _, subject := range other {
			fmt.Fprintf(&b, "  %s\n", subject)
		}
	}

	// The question a change starts from is "what outside this unit reads it".
	// Group same-unit observations by file, separately from cross-unit ones.
	// This classifies the observed reading locations, not the impact of an edit.
	var outside, inside []projectindex.SubjectReader
	for _, reader := range trace.Readers {
		if reader.Feature == trace.Feature.ID {
			inside = append(inside, reader)
			continue
		}
		outside = append(outside, reader)
	}
	fmt.Fprintf(&b, "\n変更範囲（この単位の外から読む箇所）:\n")
	switch {
	case len(outside) == 0:
		fmt.Fprintf(&b, "  なし（この単位の外に、Source Index が観測した読取りは無い。未使用や変更安全の証明ではない）\n")
	case len(outside) <= shownSubtreeReaders:
		for _, reader := range outside {
			fmt.Fprintf(&b, "  %s\n", changeScopeLine(reader))
		}
	default:
		// The same wall as the subtree section: a shared rule can be read from
		// scores of positions in one file. Name who reaches in and how much.
		fmt.Fprintf(&b, "  %d 件（%d 単位・%d ファイルから。位置は JSON の readers にある）\n",
			len(outside), countReadersBy(outside, func(r projectindex.SubjectReader) string {
				if r.Feature == "" {
					return "所有フィーチャなし"
				}
				return string(r.Feature)
			}), countReadersBy(outside, func(r projectindex.SubjectReader) string { return r.ArtifactPath }))
		for _, line := range readerCountLines(outside, func(r projectindex.SubjectReader) string {
			if r.Feature == "" {
				return "所有フィーチャなし"
			}
			return string(r.Feature)
		}) {
			fmt.Fprintf(&b, "    %s\n", line)
		}
		for _, line := range readerCountLines(outside, func(r projectindex.SubjectReader) string { return r.ArtifactPath }) {
			fmt.Fprintf(&b, "    %s\n", line)
		}
	}
	if len(inside) > 0 {
		byFile := map[string]int{}
		var files []string
		for _, reader := range inside {
			if byFile[reader.ArtifactPath] == 0 {
				files = append(files, reader.ArtifactPath)
			}
			byFile[reader.ArtifactPath]++
		}
		sort.Strings(files)
		fmt.Fprintf(&b, "\n同じ単位の中の参照 %d 件（観測した読取り箇所の分類。変更の影響が単位内に限られるという意味ではない）:\n", len(inside))
		for _, file := range files {
			fmt.Fprintf(&b, "  %s から %d 件\n", file, byFile[file])
		}
	}

	if len(trace.Feature.Children) > 0 {
		// A parent's own files declare little, so its own scope reads as
		// "nothing here changes anything" while the rules and data sit in its
		// children. The subtree scope answers the question the parent was
		// asked: what below this unit is read from outside it.
		fmt.Fprintf(&b, "\n下位を含む変更範囲（この単位の下が宣言する意味を、外から読む箇所）:\n")
		fmt.Fprintf(&b, "  下位が宣言する意味: %d 件\n", trace.SubtreeDeclares)
		switch {
		case len(trace.SubtreeReaders) == 0:
			fmt.Fprintf(&b, "  なし（下位が宣言する意味を、この下位の外から読む箇所は観測されていない。未使用の証明ではない）\n")
		case len(trace.SubtreeReaders) <= shownSubtreeReaders:
			for _, reader := range trace.SubtreeReaders {
				fmt.Fprintf(&b, "  %s\n", changeScopeLine(reader))
			}
		default:
			// Above a handful, one line per position becomes a wall: a root of a
			// large tree can be read from one file at scores of positions. The
			// reader needs which units and files reach into the subtree, and
			// how much, not every byte offset.
			byUnit := func(r projectindex.SubjectReader) string {
				if r.Feature == "" {
					return "所有フィーチャなし"
				}
				return string(r.Feature)
			}
			byFile := func(r projectindex.SubjectReader) string { return r.ArtifactPath }
			fmt.Fprintf(&b, "  %d 件（%d 単位・%d ファイルから。位置は JSON の subtreeReaders にある）\n",
				len(trace.SubtreeReaders), countReadersBy(trace.SubtreeReaders, byUnit),
				countReadersBy(trace.SubtreeReaders, byFile))
			for _, line := range readerCountLines(trace.SubtreeReaders, byUnit) {
				fmt.Fprintf(&b, "    %s\n", line)
			}
			for _, line := range readerCountLines(trace.SubtreeReaders, byFile) {
				fmt.Fprintf(&b, "    %s\n", line)
			}
		}
	}

	fmt.Fprintf(&b, "\n参照:\n")
	fmt.Fprintf(&b, "  incoming はフィーチャ宛ての辺のみです。変更範囲の節が、所有する意味IDを読む箇所を別に示します。\n")
	if len(trace.Outgoing) == 0 && len(trace.Incoming) == 0 {
		fmt.Fprintf(&b, "  なし（この Load の Source Index で観測された辺を含む）\n")
	}
	for _, reference := range trace.Outgoing {
		fmt.Fprintf(&b, "  -> %s (%s) %s\n", reference.To, reference.Kind, referenceMark(reference))
		for _, evidence := range reference.Evidence {
			fmt.Fprintf(&b, "    根拠: %s:%d\n", evidence.Path, evidence.Range.Start.Line)
		}
	}
	for _, reference := range trace.Incoming {
		fmt.Fprintf(&b, "  <- %s (%s) %s\n", reference.From, reference.Kind, referenceMark(reference))
		for _, evidence := range reference.Evidence {
			fmt.Fprintf(&b, "    根拠: %s:%d\n", evidence.Path, evidence.Range.Start.Line)
		}
	}

	if len(trace.Findings) > 0 {
		fmt.Fprintf(&b, "\n読取り経路の指摘・索引全体のエラー:\n")
		for _, finding := range trace.Findings {
			place := finding.Path
			if finding.Range != nil && finding.Range.Start.Line > 0 {
				place = fmt.Sprintf("%s:%d", finding.Path, finding.Range.Start.Line)
			}
			fmt.Fprintf(&b, "  %s %s (%s): %s\n", finding.Severity, finding.Code, place, finding.Message)
		}
	} else {
		fmt.Fprintf(&b, "\n読取り経路の指摘・索引全体のエラー: なし\n")
	}

	if len(trace.Feature.Children) > 0 {
		// A root of a large tree has dozens of children, and a flat list of
		// names is not a reading plan: the reader cannot tell which child holds
		// three units and which holds thirty. Each child is named with the units
		// below it and the document to open first, and the list stops after ten
		// so the answer stays one screen.
		features := map[core.CanonicalID]projectindex.Feature{}
		for _, feature := range index.Features {
			features[feature.ID] = feature
		}
		fmt.Fprintf(&b, "\n下位フィーチャ:\n")
		units, depth := subtreeSize(features, trace.Feature.ID)
		fmt.Fprintf(&b, "  この単位の下に %d 単位（最大深さ %d）、直下 %d\n", units, depth, len(trace.Feature.Children))
		const shownChildren = 10
		for i, childID := range trace.Feature.Children {
			if i == shownChildren {
				fmt.Fprintf(&b, "  …他 %d\n", len(trace.Feature.Children)-shownChildren)
				break
			}
			child, ok := features[childID]
			if !ok {
				fmt.Fprintf(&b, "  %s\n", childID)
				continue
			}
			childUnits, childDepth := subtreeSize(features, childID)
			size := ""
			if childUnits > 0 {
				size = fmt.Sprintf("（下に %d 単位・深さ %d）", childUnits, childDepth)
			}
			fmt.Fprintf(&b, "  %s%s — %s\n", child.ID, size, child.Title)
			if len(child.Entries) > 0 {
				fmt.Fprintf(&b, "    最初に読む: %s\n", child.Entries[0].Path)
			}
		}
	}
	fmt.Fprintf(&b, "\nこの読みは、実装・検証・実行の証明ではありません。参照は宣言とこの Load の Source Index の観測だけです。\n")
	_, err := io.WriteString(out, b.String())
	return err
}

// shownSubtreeReaders is the number of outside readers printed one by one. The
// own-scope section prints the same shape, so both read the same way.
const shownSubtreeReaders = 5

// changeScopeLine renders one outside reader the way the own-scope section
// does: subject, reading unit, role and position.
func changeScopeLine(reader projectindex.SubjectReader) string {
	place := reader.ArtifactPath
	if reader.HasRange && reader.Range.Start.Line > 0 {
		place = fmt.Sprintf("%s:%d", reader.ArtifactPath, reader.Range.Start.Line)
	}
	who := string(reader.Feature)
	if who == "" {
		who = "所有フィーチャなし"
	}
	return fmt.Sprintf("%s <- %s (%s) %s", reader.Subject, who, readerRole(reader.Role), place)
}

// countReadersBy counts the distinct values a reader key names, so a summary
// says how many units and files reach in without listing every position.
func countReadersBy(readers []projectindex.SubjectReader, key func(projectindex.SubjectReader) string) int {
	seen := map[string]bool{}
	for _, reader := range readers {
		seen[key(reader)] = true
	}
	return len(seen)
}

// readerCountLines renders "name から N 件" per distinct key, in name order.
func readerCountLines(readers []projectindex.SubjectReader, key func(projectindex.SubjectReader) string) []string {
	counts := map[string]int{}
	var names []string
	for _, reader := range readers {
		name := key(reader)
		if counts[name] == 0 {
			names = append(names, name)
		}
		counts[name]++
	}
	sort.Strings(names)
	lines := make([]string, 0, len(names))
	for _, name := range names {
		lines = append(lines, fmt.Sprintf("%s から %d 件", name, counts[name]))
	}
	return lines
}

func readerRole(role string) string {
	switch role {
	case "usage":
		return "使用"
	case "implementation":
		return "実装"
	case "authoring":
		return "オーサリング"
	case "derived":
		return "導出"
	default:
		return role
	}
}

func referenceMark(reference projectindex.Reference) string {
	switch {
	case reference.Declared && reference.Observed:
		return "宣言・観測"
	case reference.Declared:
		return "宣言のみ"
	default:
		return "観測のみ（requires 未宣言）"
	}
}

// subtreeSize counts the units below one unit and the depth of the deepest
// one. Feature.Children holds IDs, so the walk reads the same flat map the
// projection returned instead of a second copy of the tree.
func subtreeSize(features map[core.CanonicalID]projectindex.Feature, id core.CanonicalID) (int, int) {
	units, depth := 0, 0
	var walk func(core.CanonicalID, int)
	walk = func(current core.CanonicalID, level int) {
		for _, child := range features[current].Children {
			units++
			if level+1 > depth {
				depth = level + 1
			}
			walk(child, level+1)
		}
	}
	walk(id, 0)
	return units, depth
}
