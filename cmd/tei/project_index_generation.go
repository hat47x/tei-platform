package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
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
	// RecordedManifestSHA256 is the Workspace manifest digest the generation
	// read. Comparing it with the current Load's manifest is the only way this
	// projection can tell whether the record describes this Workspace at all;
	// the record does not carry the Workspace name.
	RecordedManifestSHA256 string `json:"recordedManifestSha256,omitempty"`
	// ManifestMatches is false when the record's manifest digest differs from
	// the current Load's. False means the intersection below is about another
	// Workspace file, not this one.
	ManifestMatches bool `json:"manifestMatches"`
	// CurrentSourceRevision is the managed Source set digest of this Load. It
	// is compared with SourceRevision so a reader knows whether the generation
	// was made from the version now on disk.
	CurrentSourceRevision string `json:"currentSourceRevision,omitempty"`
	// SourcesMatch is true when the generation read the same managed Source
	// set this Load sees. False means the intersection is about an older
	// version: still true of that version, not of this one.
	SourcesMatch bool `json:"sourcesMatch"`
}

// projectIndexLowered is one design element the generation lowered, with the
// position the input record named.
type projectIndexLowered struct {
	Subject      sourceindex.Subject `json:"subject"`
	ArtifactPath string              `json:"artifactPath"`
	Range        sourceindex.Range   `json:"range"`
	Role         string              `json:"role"`
	// Scope is "unit" when the traced unit declares this element and "subtree"
	// when a unit below it does. Empty means neither: the generation lowered it
	// for some other part of the Workspace.
	Scope string `json:"scope,omitempty"`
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
		Directory:              dir,
		Target:                 input.Target,
		RecordedManifestSHA256: input.Workspace.SHA256,
		SourceRevision:         input.SourceRevision,
		Files:                  len(manifest.Files),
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

// markScopes sets Scope on each lowered element: the traced unit's own
// declarations first, then the declarations of the units below it. A parent
// declares little itself, so without the subtree pass tracing a parent would
// report that the generation lowered none of its meaning while its children's
// rules were lowered.
func (g *projectIndexGeneration) markScopes(declares []string, subtree map[string]bool) {
	own := map[string]bool{}
	for _, id := range declares {
		own[id] = true
	}
	for i := range g.Rules {
		switch {
		case own[g.Rules[i].Subject.ID]:
			g.Rules[i].Scope = "unit"
		case subtree[g.Rules[i].Subject.ID]:
			g.Rules[i].Scope = "subtree"
		}
	}
}

// subtreeDeclaredSubjects is the set of subject IDs the units below the traced
// one declare. It walks the same projected tree (parent links) the reading
// order uses and asks the Source Index which file declares what, so the answer
// is the same map, not a second reading of the Workspace.
func subtreeDeclaredSubjects(index projectindex.Index, sources sourceindex.Index, root core.CanonicalID) map[string]bool {
	owner := map[string]core.CanonicalID{}
	for _, feature := range index.Features {
		for _, file := range feature.Files {
			owner[file] = feature.ID
		}
	}
	below := map[core.CanonicalID]bool{}
	for _, feature := range index.Features {
		if feature.ID == root {
			continue
		}
		seen := map[core.CanonicalID]bool{}
		for current := feature.ID; ; {
			if seen[current] {
				break
			}
			seen[current] = true
			var parent *core.CanonicalID
			for _, candidate := range index.Features {
				if candidate.ID == current {
					parent = candidate.Parent
					break
				}
			}
			if parent == nil {
				break
			}
			if *parent == root {
				below[feature.ID] = true
				break
			}
			current = *parent
		}
	}
	subjects := map[string]bool{}
	for _, reference := range sources.References {
		if reference.Role != sourceindex.RoleDefinition {
			continue
		}
		if below[owner[reference.ArtifactPath]] {
			subjects[reference.Subject.ID] = true
		}
	}
	return subjects
}

// markFreshness compares the record with this Load. A generation made from
// another Workspace file or from an older managed Source set answers about
// that version; without naming the difference the intersection reads as an
// answer about the files now on disk.
func (g *projectIndexGeneration) markFreshness(identity workspace.WorkspaceIdentity, currentSourceRevision string) {
	g.ManifestMatches = g.RecordedManifestSHA256 != "" && g.RecordedManifestSHA256 == identity.Manifest.SHA256
	g.CurrentSourceRevision = currentSourceRevision
	g.SourcesMatch = g.SourceRevision != "" && g.SourceRevision == currentSourceRevision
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
	fmt.Fprintf(&b, "  対象: %s、生成物: %d ファイル\n", target, generation.Files)
	fmt.Fprintf(&b, "  記録の sourceRevision: %s\n", emptyAsNone(generation.SourceRevision))
	switch {
	case !generation.ManifestMatches:
		fmt.Fprintf(&b, "  版: **この記録は別の作業領域の manifest（%s）を読んだ**。以下の交差はこの作業領域についての答えではない\n",
			generation.RecordedManifestSHA256)
	case generation.SourcesMatch:
		fmt.Fprintf(&b, "  版: 現在の Source と同じ版の生成（sourceRevision が一致）\n")
	default:
		fmt.Fprintf(&b, "  版: **記録は別の版の Source から作られた**（現在: %s）。交差はその版についての答えであり、いまの版の答えではない\n",
			emptyAsNone(generation.CurrentSourceRevision))
	}
	matched := 0
	for _, scope := range []string{"unit", "subtree"} {
		first := true
		for _, rule := range generation.Rules {
			if rule.Scope != scope {
				continue
			}
			if first {
				if scope == "unit" {
					fmt.Fprintf(&b, "  この単位が宣言する意味のうち、生成に入った規則:\n")
				} else {
					fmt.Fprintf(&b, "  下位が宣言する意味のうち、生成に入った規則:\n")
				}
				first = false
			}
			matched++
			place := rule.ArtifactPath
			if rule.Range.Start.Line > 0 {
				place = fmt.Sprintf("%s:%d", rule.ArtifactPath, rule.Range.Start.Line)
			}
			fmt.Fprintf(&b, "    %s — 規則 %s（%s）\n", rule.Subject.ID, rule.Subject.ID, place)
		}
	}
	if matched == 0 {
		fmt.Fprintf(&b, "  なし（この単位もその下位も、この生成が下げた規則に含まれない。生成物が意味を読まないことの証明ではない）\n")
	}
	io.WriteString(out, b.String())
}

func emptyAsNone(value string) string {
	if value == "" {
		return "なし"
	}
	return value
}
