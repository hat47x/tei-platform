package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
)

// projectIndexGeneration names one published generation whose lowering a trace
// can report against. It is a read-only projection of records the generator
// already wrote: the input record says which design elements were lowered, and
// the manifest says which files were written.
//
// It does NOT claim that a design element produced a particular file. The record
// does not carry that edge (the manifest lists files, the input record lists the
// lowered rules), and inventing it from file names or digests would be a guess.
type projectIndexGeneration struct {
	Directory      string                `json:"directory"`
	Target         record.TargetPin      `json:"target"`
	SourceRevision string                `json:"sourceRevision"`
	Files          int                   `json:"files"`
	Rules          []projectIndexLowered `json:"rules"`
}

// projectIndexLowered is one design element the generation lowered, with the
// position the input record named.
type projectIndexLowered struct {
	Subject      sourceindex.Subject `json:"subject"`
	ArtifactPath string              `json:"artifactPath"`
	Range        sourceindex.Range   `json:"range"`
	Role         string              `json:"role"`
	// Declared is true when this traced feature declares the element, so the
	// reader can see the intersection without recomputing it.
	Declared bool `json:"declared"`
}

// readProjectIndexGeneration reads a published generation directory. A
// directory without the records is refused with the same guidance the publish
// path gives, so a caller is not left guessing which of the two cases it has.
func readProjectIndexGeneration(dir string) (projectIndexGeneration, error) {
	manifest, input, exists, err := publish.ReadPrevious(dir)
	if err != nil {
		return projectIndexGeneration{}, err
	}
	if !exists {
		return projectIndexGeneration{}, fmt.Errorf("%s holds no published generation (no %s)", dir, publish.ManifestName)
	}
	generation := projectIndexGeneration{
		Directory:      dir,
		Target:         input.Target,
		SourceRevision: input.SourceRevision,
		Files:          len(manifest.Files),
	}
	rules := input.Rules
	if len(rules) == 0 && input.Rule.Subject.ID != "" {
		rules = []record.SourcePin{input.Rule}
	}
	for _, rule := range rules {
		generation.Rules = append(generation.Rules, projectIndexLowered{
			Subject:      sourceindex.Subject{Kind: rule.Subject.Kind, ID: rule.Subject.ID},
			ArtifactPath: rule.ArtifactPath,
			Range:        sourceRangeFromRecord(rule.Range),
			Role:         rule.Role,
		})
	}
	return generation, nil
}

// sourceRangeFromRecord converts the record's half-open span into the Source
// Index range the rest of the CLI already prints. Both count UTF-8 bytes and
// 1-based lines and columns; the conversion is written out rather than shared so
// the two packages stay independent.
func sourceRangeFromRecord(r record.SourceRange) sourceindex.Range {
	return sourceindex.Range{
		Start: sourceindex.Position{Offset: r.Start.Offset, Line: r.Start.Line, Column: r.Start.Column},
		End:   sourceindex.Position{Offset: r.End.Offset, Line: r.End.Line, Column: r.End.Column},
	}
}

// markDeclared sets Declared on each lowered element the feature declares.
func (g *projectIndexGeneration) markDeclared(declares []string) {
	declared := map[string]bool{}
	for _, id := range declares {
		declared[id] = true
	}
	for i := range g.Rules {
		g.Rules[i].Declared = declared[g.Rules[i].Subject.ID]
	}
}

// writeGenerationText prints the generation the trace reported. An empty
// intersection says what it is: the traced unit's meaning was not lowered by
// this generation, which is not proof that no generated file reads it.
func writeGenerationText(out io.Writer, trace projectindex.Trace, generation projectIndexGeneration) {
	var b strings.Builder
	fmt.Fprintf(&b, "\n生成への入力（公開された生成記録から）:\n")
	fmt.Fprintf(&b, "  記録: %s\n", generation.Directory)
	target := generation.Target.Language
	if generation.Target.Package != "" {
		target += " " + generation.Target.Package
	}
	if target == "" {
		target = "なし"
	}
	fmt.Fprintf(&b, "  対象: %s、sourceRevision: %s、生成物: %d ファイル\n",
		target, emptyAsNone(generation.SourceRevision), generation.Files)
	matched := 0
	for _, rule := range generation.Rules {
		if !rule.Declared {
			continue
		}
		if matched == 0 {
			fmt.Fprintf(&b, "  この単位が宣言する意味のうち、生成に入った規則:\n")
		}
		matched++
		place := rule.ArtifactPath
		if rule.Range.Start.Line > 0 {
			place = fmt.Sprintf("%s:%d", rule.ArtifactPath, rule.Range.Start.Line)
		}
		fmt.Fprintf(&b, "    %s — 規則 %s（%s）\n", rule.Subject.ID, rule.Subject.ID, place)
	}
	if matched == 0 {
		fmt.Fprintf(&b, "  なし（この単位が宣言する意味は、この生成が下げた規則に含まれない。生成物が意味を読まないことの証明ではない）\n")
	}
	io.WriteString(out, b.String())
}

func emptyAsNone(value string) string {
	if value == "" {
		return "なし"
	}
	return value
}
