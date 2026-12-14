package main

import (
	"fmt"
	"io"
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
func projectIndexCommand(out io.Writer, workspacePath, worldPath, format string, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "project-index", "project-index requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "project-index", "project-index does not accept positional arguments")
	}
	if format != "json" && format != "text" {
		return resultInvalidArgument(out, "project-index", "project-index -format must be json or text")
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
	if format == "text" {
		writeProjectIndexText(out, index)
		return 0, nil
	}
	return emitResult(out, resultEnvelope("project-index", "", projectIndexValue{
		Index:     index,
		Workspace: workspaceIdentityPointer(result),
	}), 0)
}

// writeProjectIndexText writes the newcomer path in the order a reader can
// follow without knowing feature IDs. It states what the projection does not
// prove at the end, so a successful read is not mistaken for an acceptance.
func writeProjectIndexText(out io.Writer, index projectindex.Index) {
	var b strings.Builder
	switch index.Mode {
	case projectindex.ModeUnindexed:
		fmt.Fprintf(&b, "設計資産: 未索引 (unindexed)\n")
		fmt.Fprintf(&b, "この作業領域には index.tei.md がまだありません。索引は任意です。\n")
		fmt.Fprintf(&b, "管理対象ファイル: %d 件\n", index.Coverage.ManagedFiles)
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
	fmt.Fprintf(&b, "\n被覆: %d/%d ファイルを所有\n", index.Coverage.OwnedFiles, index.Coverage.ManagedFiles)
	if len(index.Coverage.Unowned) > 0 {
		fmt.Fprintf(&b, "所有外: %s\n", strings.Join(index.Coverage.Unowned, ", "))
	}
	fmt.Fprintf(&b, "\nこの読みは、実装・検証・実行の証明ではありません。観測参照はこの Load の Source Index に限ります。\n")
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
