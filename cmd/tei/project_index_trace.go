package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/workspace"
)

// projectIndexTraceCommand projects one feature's reading path from the same
// feature map as projectIndexCommand. -format text is the newcomer form;
// JSON is the same Trace value. It is read-only and grants no authority.
func projectIndexTraceCommand(out io.Writer, workspacePath, worldPath, format, traceID string, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "project-index", "project-index requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "project-index", "project-index does not accept positional arguments")
	}
	if format != "json" && format != "text" {
		return resultInvalidArgument(out, "project-index", "project-index -format must be json or text")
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
	index := projectindex.Build(result.ManagedFiles, result.FeatureIndexes, sources)
	trace, found := index.TraceFeature(id)
	if !found {
		return emitResult(out, resultFailure("project-index", "PROJECT_INDEX_FEATURE_UNKNOWN",
			fmt.Errorf("feature %s is not in this Workspace's feature map", id)), 1)
	}
	if format == "text" {
		if err := writeProjectIndexTraceText(out, trace); err != nil {
			return 2, err
		}
		return 0, nil
	}
	code, err := emitResult(out, resultEnvelope("project-index", resultModeTrace, projectIndexTraceValue{
		Trace:     trace,
		Workspace: workspaceIdentityPointer(result),
	}), 0)
	if err != nil {
		return 2, err
	}
	return code, nil
}

type projectIndexTraceValue struct {
	projectindex.Trace
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

func writeProjectIndexTraceText(out io.Writer, trace projectindex.Trace) error {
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

	fmt.Fprintf(&b, "\n参照:\n")
	fmt.Fprintf(&b, "  入ってくる参照はフィーチャ宛ての辺のみです。所有する意味IDの全利用者を列挙するものではありません。\n")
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

	if len(trace.Children) > 0 {
		fmt.Fprintf(&b, "\n下位フィーチャ:\n")
		for _, child := range trace.Children {
			fmt.Fprintf(&b, "  %s (%s)\n", child.ID, child.Title)
		}
	}
	fmt.Fprintf(&b, "\nこの読みは、実装・検証・実行の証明ではありません。参照は宣言とこの Load の Source Index の観測だけです。\n")
	_, err := io.WriteString(out, b.String())
	return err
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
