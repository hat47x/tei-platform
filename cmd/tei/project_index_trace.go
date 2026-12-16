package main

import (
	"fmt"
	"io"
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
	return projectIndexTraceCommandWithGeneration(out, workspacePath, worldPath, format, traceID, "", extraArgs)
}

// projectIndexTraceCommandWithGeneration also reports which lowered rules of a
// published generation the traced unit declares. The generation is read before
// any projection is written, so a record that cannot be read fails the command
// instead of half-answering.
func projectIndexTraceCommandWithGeneration(out io.Writer, workspacePath, worldPath, format, traceID, generationDir string, extraArgs int) (int, error) {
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
		read, err := readProjectIndexGeneration(generationDir)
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
	index := projectindex.Build(result.ManagedFiles, result.FeatureIndexes, sources)
	trace, found := index.TraceFeatureWithSources(id, sources)
	if !found {
		return emitResult(out, resultFailure("project-index", "PROJECT_INDEX_FEATURE_UNKNOWN",
			fmt.Errorf("feature %s is not in this Workspace's feature map", id)), 1)
	}
	if generation != nil {
		generation.markScopes(trace.Declares, subtreeDeclaredSubjects(index, sources, id))
		generation.markFreshness(result.Identity(), sourceindex.ModelRevision(sources))
	}
	if format == "text" {
		if err := writeProjectIndexTraceText(out, trace); err != nil {
			return 2, err
		}
		if generation != nil {
			writeGenerationText(out, trace, *generation)
		}
		return 0, nil
	}
	value := projectIndexTraceValue{Trace: trace}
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
		fmt.Fprintf(&b, "\n宣言する意味:\n")
		for _, subject := range trace.Declares {
			fmt.Fprintf(&b, "  %s\n", subject)
		}
	}

	fmt.Fprintf(&b, "\n変更範囲（この単位が宣言する意味を読む箇所）:\n")
	if len(trace.Readers) == 0 {
		fmt.Fprintf(&b, "  なし（この Load の Source Index が参照を観測していない。未使用や変更安全の証明ではない）\n")
	}
	for _, reader := range trace.Readers {
		place := reader.ArtifactPath
		if reader.HasRange && reader.Range.Start.Line > 0 {
			place = fmt.Sprintf("%s:%d", reader.ArtifactPath, reader.Range.Start.Line)
		}
		who := string(reader.Feature)
		if who == "" {
			who = "所有フィーチャなし"
		}
		if reader.Feature == trace.Feature.ID {
			who += "・同じ単位"
		}
		fmt.Fprintf(&b, "  %s <- %s (%s) %s\n", reader.Subject, who, readerRole(reader.Role), place)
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
