package main

import (
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/workspace"
)

// projectIndexValue is the CLI projection of the feature map. Workspace is
// carried outside the projectindex.Index so the projection itself stays
// independent of the CLI envelope: a caller that builds the map from a Load
// gets the same fields.
type projectIndexValue struct {
	projectindex.Index
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

// projectIndexCommand reads the Workspace's feature indexes and projects the
// feature map. It is read-only: it writes no index, changes no Source, and
// grants no authority over the design.
//
// -format text is the first-time-reader form: the reading order, each unit's
// purpose and first documents, then references and findings. It is the same
// projection as JSON, not a second computation.
func projectIndexCommand(out io.Writer, workspacePath, worldPath, format, recordedPath string, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "project-index", "project-index requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "project-index", "project-index does not accept positional arguments")
	}
	if format != "json" && format != "text" && format != "markdown" {
		return resultInvalidArgument(out, "project-index", "project-index -format must be json, text or markdown")
	}
	result, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "project-index", err)
	}
	sources, err := workspace.BuildSourceIndex(workspacePath, result)
	if err != nil {
		return emitResult(out, resultFailure("project-index", resultCodeSourceIndexFailed, err), 2)
	}
	index := projectindex.Build(result.ManagedFiles, result.FeatureIndexes, sources)
	if recordedPath != "" {
		if format == "markdown" {
			return resultInvalidArgument(out, "project-index", "-recorded does not accept -format markdown; use text or json")
		}
		recorded, err := readRecordedProjectIndex(recordedPath)
		if err != nil {
			return resultInvalidArgument(out, "project-index", fmt.Sprintf("read -recorded: %v", err))
		}
		report := compareProjectIndexes(recorded, index, result.Identity())
		if format == "text" {
			writeProjectIndexRecordedText(out, report)
			return 0, nil
		}
		return emitResult(out, resultEnvelope("project-index", "", report), 0)
	}
	switch format {
	case "text":
		writeProjectIndexText(out, index, result.ManagedFiles)
		return 0, nil
	case "markdown":
		writeProjectIndexMarkdown(out, index)
		return 0, nil
	}
	return emitResult(out, resultEnvelope("project-index", "", projectIndexValue{
		Index:     index,
		Workspace: workspaceIdentityPointer(result),
	}), 0)
}

// writeIndexCandidates names the directories that could carry an index. An
// unindexed Workspace used to answer only "there is no index and one is
// optional", which leaves a reader of a large asset with nowhere to start: the
// units are the directories holding the design sources, and saying which they
// are turns adding an index into one mechanical step per unit instead of an
// exploration.
//
// It is text-only guidance, not a second map: the JSON contract and the
// projection's authority do not change, and a suggested directory is not a
// feature until an index.tei.md declares one.
func writeIndexCandidates(b *strings.Builder, managed []workspace.ManagedFile) {
	// Only a root the authoring language reads can carry a feature index: a
	// probe that placed index.tei.md under applications/order-entry/patterns of
	// the reference Workspace was not read, and the projection stayed unindexed.
	// A `.tei.md` file is what the Markdown authoring loader parses, so its root
	// is the root where an index is read. Listing the other roots would send a
	// reader to write an index nothing will read.
	rootCarriesIndex := map[string]bool{}
	for _, file := range managed {
		if strings.HasSuffix(file.Path, ".tei.md") {
			rootCarriesIndex[file.SourceRoot] = true
		}
	}
	counts := map[string]int{}
	parts := map[string]string{}
	for _, file := range managed {
		if !rootCarriesIndex[file.SourceRoot] {
			continue
		}
		if !strings.HasSuffix(file.Path, ".tei") && !strings.HasSuffix(file.Path, ".tei.md") {
			continue
		}
		dir := path.Dir(file.Path)
		counts[dir]++
		parts[file.SourceRoot] = file.SourceRoot
	}
	if len(counts) == 0 {
		fmt.Fprintf(b, "\n索引の候補: なし（`.tei.md` を持つ source root が無い。索引は `.tei.md` を読む root にだけ置ける）\n")
		return
	}
	var dirs []string
	for dir := range counts {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	const shown = 20
	fmt.Fprintf(b, "\n索引の候補（`.tei`／`.tei.md` を持つディレクトリ。source root: %s）:\n",
		strings.Join(sortedKeys(parts), "・"))
	for i, dir := range dirs {
		if i == shown {
			fmt.Fprintf(b, "  …他 %d ディレクトリ\n", len(dirs)-shown)
			break
		}
		fmt.Fprintf(b, "  %s（%d 件）\n", dir, counts[dir])
	}
	fmt.Fprintf(b, "一つ置くと、そのディレクトリが一つの単位になり、所有と読み順が投影されます。\n")
}

// writeProjectIndexText writes the newcomer path in the order a reader can
// follow without knowing feature IDs. It states what the projection does not
// prove at the end, so a successful read is not mistaken for an acceptance.
func writeProjectIndexText(out io.Writer, index projectindex.Index, managed []workspace.ManagedFile) {
	var b strings.Builder
	switch index.Mode {
	case projectindex.ModeUnindexed:
		fmt.Fprintf(&b, "設計資産: 未索引 (unindexed)\n")
		fmt.Fprintf(&b, "この作業領域には index.tei.md がまだありません。索引は任意です。\n")
		fmt.Fprintf(&b, "管理対象ファイル: %d 件\n", index.Coverage.ManagedFiles)
		writeIndexCandidates(&b, managed)
		fmt.Fprintf(&b, "\nこの読みは、実装・検証・実行の証明ではありません。\n")
		io.WriteString(out, b.String())
		return
	}

	fmt.Fprintf(&b, "設計資産: %d フィーチャ (%s)\n", len(index.Features), index.Mode)
	fmt.Fprintf(&b, "根: %s\n", joinFeatureIDs(index.Roots))
	fmt.Fprintf(&b, "\n読み順:\n")
	for i, step := range index.StartHere {
		fmt.Fprintf(&b, "%d. [%s] %s — 深さ%d\n", i+1, step.ID, step.Title, step.Depth)
		fmt.Fprintf(&b, "   %s\n", step.Summary)
		fmt.Fprintf(&b, "   索引: %s\n", step.File)
		for _, entry := range step.Entries {
			if entry.Derived {
				fmt.Fprintf(&b, "   最初に読む（所有から導出）: %s\n", entry.Path)
				continue
			}
			fmt.Fprintf(&b, "   最初に読む: %s\n", entry.Path)
		}
	}

	if len(index.References) > 0 {
		fmt.Fprintf(&b, "\n参照:\n")
		for _, reference := range index.References {
			mark := "宣言のみ"
			switch {
			case reference.Declared && reference.Observed:
				mark = "宣言・観測"
			case !reference.Declared && reference.Observed:
				mark = "観測のみ（requires 未宣言）"
			}
			fmt.Fprintf(&b, "- %s -> %s (%s) %s\n", reference.From, reference.To, reference.Kind, mark)
			for i := range reference.Evidence {
				fmt.Fprintf(&b, "    根拠: %s:%d\n", reference.Evidence[i].Path, reference.Evidence[i].Range.Start.Line)
			}
		}
	}

	if len(index.Findings) > 0 {
		fmt.Fprintf(&b, "\n指摘:\n")
		for _, finding := range index.Findings {
			place := finding.Path
			if finding.Range != nil && finding.Range.Start.Line > 0 {
				place = fmt.Sprintf("%s:%d", finding.Path, finding.Range.Start.Line)
			}
			fmt.Fprintf(&b, "- %s %s: %s", finding.Severity, finding.Code, finding.Message)
			if place != "" {
				fmt.Fprintf(&b, " (%s)", place)
			}
			fmt.Fprintf(&b, "\n")
		}
	} else {
		fmt.Fprintf(&b, "\n指摘: なし\n")
	}
	// The three numbers a reader sees must reconcile. Owned and unowned are
	// counted only inside the indexed roots; the rest of the managed files are
	// outside the index by design (plugins, applications, databases...), so
	// "11/64 owned" alone reads as 53 files nobody owns. Name the split.
	roots := strings.Join(index.Coverage.IndexedRoots, "・")
	if roots == "" {
		roots = "なし"
	}
	outside := index.Coverage.ManagedFiles - index.Coverage.OwnedFiles - len(index.Coverage.Unowned)
	if outside < 0 {
		outside = 0
	}
	fmt.Fprintf(&b, "\n被覆: 索引された root（%s）の %d ファイルをすべて所有", roots, index.Coverage.OwnedFiles+len(index.Coverage.Unowned))
	if outside > 0 {
		fmt.Fprintf(&b, "（管理対象 %d ファイルのうち %d は索引の対象外）", index.Coverage.ManagedFiles, outside)
	}
	if len(index.Coverage.Unowned) > 0 {
		fmt.Fprintf(&b, "。索引された root の中で所有者の無いファイル %d 件:\n", len(index.Coverage.Unowned))
		for _, file := range index.Coverage.Unowned {
			fmt.Fprintf(&b, "  %s\n", file)
		}
	} else {
		fmt.Fprintf(&b, "。索引された root に所有者の無いファイルは無い\n")
	}
	if len(index.Coverage.Unowned) > 0 {
		fmt.Fprintf(&b, "所有外: %s\n", strings.Join(index.Coverage.Unowned, ", "))
	}
	fmt.Fprintf(&b, "\nこの読みは、実装・検証・実行の証明ではありません。観測参照はこの Load の Source Index に限ります。\n")
	io.WriteString(out, b.String())
}

// writeProjectIndexMarkdown writes a section a README can carry. The markers
// make the generated range exact, so a reader or a checker can replace it
// without touching surrounding prose. Links are workspace-relative.
func writeProjectIndexMarkdown(out io.Writer, index projectindex.Index) {
	var b strings.Builder
	fmt.Fprintf(&b, "<!-- project-index:start -->\n")
	fmt.Fprintf(&b, "## 設計資産の読み順\n\n")
	if index.Mode == projectindex.ModeUnindexed {
		fmt.Fprintf(&b, "索引はまだありません。`index.tei.md` を一枚足すと、この節に読み順が入ります。\n")
		fmt.Fprintf(&b, "<!-- project-index:end -->\n")
		io.WriteString(out, b.String())
		return
	}
	for i, step := range index.StartHere {
		indent := strings.Repeat("  ", step.Depth)
		fmt.Fprintf(&b, "%s- [%s](%s) — %s（読み順 %d）\n", indent, step.Title, step.File, step.Summary, i+1)
		for _, entry := range step.Entries {
			if entry.Derived {
				fmt.Fprintf(&b, "%s  - 最初に読む（所有から導出）: [%s](%s)\n", indent, entry.Path, entry.Path)
				continue
			}
			fmt.Fprintf(&b, "%s  - 最初に読む: [%s](%s)\n", indent, entry.Path, entry.Path)
		}
	}
	fmt.Fprintf(&b, "<!-- project-index:end -->\n")
	io.WriteString(out, b.String())
}

func joinFeatureIDs(ids []core.CanonicalID) string {
	if len(ids) == 0 {
		return "(なし)"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, string(id))
	}
	return strings.Join(parts, ", ")
}
