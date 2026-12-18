package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// projectIndexGeneration names one published generation whose lowering a trace
// can report against. It is a read-only projection of records the generator
// already wrote: the input record says which design elements were lowered, and
// the manifest says which files were written.
//
// It does NOT claim that a design element produced a particular file. The input
// digest binds a whole input record to the manifest, and the manifest inventories
// bundle members; neither record associates a lowered Rule with one file. The
// unit/scope intersection in Rules is a separate feature-membership answer, not
// per-file causality. Filenames and digests cannot fill that missing edge.
type projectIndexGeneration struct {
	Directory      string           `json:"directory"`
	Target         record.TargetPin `json:"target"`
	SourceRevision string           `json:"sourceRevision"`
	Files          int              `json:"files"`
	// InputRecordDigest is the manifest's digest of the sibling input-record.json.
	// It identifies that input record, not the manifest or output files.
	InputRecordDigest string `json:"inputRecordDigest,omitempty"`
	// ManifestFiles is the manifest's exact file inventory. Its entries are
	// recorded bundle members; they do not link individual rules to files or
	// prove that the current output bytes still match their recorded digests.
	ManifestFiles []record.ManifestFile `json:"manifestFiles"`
	Rules         []projectIndexLowered `json:"rules"`
	// RecordedManifestSHA256 is the Workspace manifest digest the generation
	// read. A digest comparison checks manifest bytes, not Workspace identity.
	RecordedManifestSHA256 string `json:"recordedManifestSha256,omitempty"`
	// ManifestMatches is true only when the recorded digest is present and
	// equals the current Load's manifest digest.
	ManifestMatches bool `json:"manifestMatches"`
	// CurrentSourceRevision is the managed Source set digest of this Load. It
	// is compared with SourceRevision so a reader knows whether the generation
	// was made from the version now on disk.
	CurrentSourceRevision string `json:"currentSourceRevision,omitempty"`
	// SourcesMatch reports equality with a present recorded Source revision.
	// If false, the projection leaves current feature ownership unclassified.
	SourcesMatch   bool                        `json:"sourcesMatch"`
	MemberEvidence *projectIndexMemberEvidence `json:"memberEvidence,omitempty"`
}

type projectIndexMemberEvidence struct {
	InputRecordAvailable                              bool                 `json:"inputRecordAvailable"`
	ManifestListedBytesMatchedRecordedDigestsWhenRead bool                 `json:"manifestListedBytesMatchedRecordedDigestsWhenRead"`
	Members                                           []projectIndexMember `json:"members"`
}

type projectIndexMember struct {
	Path                          string                `json:"path"`
	SHA256                        string                `json:"sha256"`
	HeaderIDs                     []string              `json:"headerIds"`
	RecordedSubjectsNamedByHeader []sourceindex.Subject `json:"recordedSubjectsNamedByHeader"`
}

// Only publish's recorded rules supply kinds. Header IDs alone never
// participate in the current Workspace scope lookup.
func memberEvidence(trace publish.GenerationTrace, input record.InputRecord) *projectIndexMemberEvidence {
	named := make(map[string][]sourceindex.Subject)
	for _, rule := range trace.Rules {
		for _, path := range rule.Members {
			named[path] = append(named[path], sourceindex.Subject{Kind: rule.Kind, ID: rule.ID})
		}
	}
	e := &projectIndexMemberEvidence{
		InputRecordAvailable:                              trace.InputRecordPresent,
		ManifestListedBytesMatchedRecordedDigestsWhenRead: true,
		Members: make([]projectIndexMember, 0, len(trace.Members)),
	}
	for _, member := range trace.Members {
		e.Members = append(e.Members, projectIndexMember{
			Path:                          member.Path,
			SHA256:                        member.Digest,
			HeaderIDs:                     append([]string{}, member.Subjects...),
			RecordedSubjectsNamedByHeader: append([]sourceindex.Subject{}, named[member.Path]...),
		})
	}
	return e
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
func readProjectIndexGeneration(dir string, members bool) (projectIndexGeneration, error) {
	var manifest record.Manifest
	var input record.InputRecord
	var evidence *projectIndexMemberEvidence
	var err error
	if members {
		var trace publish.GenerationTrace
		manifest, input, trace, err = publish.ReadGenerationTrace(dir)
		if err == nil {
			evidence = memberEvidence(trace, input)
		}
	} else {
		var exists bool
		manifest, input, exists, err = publish.ReadPrevious(dir)
		if err == nil && !exists {
			err = fmt.Errorf("%s holds no published generation (no %s)", dir, publish.ManifestName)
		}
	}
	if err != nil {
		return projectIndexGeneration{}, err
	}
	generation := projectIndexGeneration{
		MemberEvidence:         evidence,
		Directory:              dir,
		Target:                 input.Target,
		RecordedManifestSHA256: input.Workspace.SHA256,
		SourceRevision:         input.SourceRevision,
		Files:                  len(manifest.Files),
		InputRecordDigest:      manifest.Input,
		ManifestFiles:          append([]record.ManifestFile{}, manifest.Files...),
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

// markScopes only joins recorded elements to declarations of the same kind
// and ID. The caller checks record freshness before using current ownership.
func (g *projectIndexGeneration) markScopes(declared map[sourceindex.Subject]string) {
	for i := range g.Rules {
		g.Rules[i].Scope = declared[g.Rules[i].Subject]
	}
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
	writeGenerationProvenanceText(out, trace, generation, generation.MemberEvidence)
}

func writeGenerationProvenanceText(out io.Writer, trace projectindex.Trace, generation projectIndexGeneration, evidence *projectIndexMemberEvidence) {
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
		fmt.Fprintf(&b, "  版: manifest の一致を確認できない（記録: %s）\n",
			generation.RecordedManifestSHA256)
	case generation.SourcesMatch:
		fmt.Fprintf(&b, "  版: 現在の Source と同じ版の生成（sourceRevision が一致）\n")
	default:
		fmt.Fprintf(&b, "  版: **記録は別の版の Source から作られた**（現在: %s）。現在の索引での所属は判定しない\n",
			emptyAsNone(generation.CurrentSourceRevision))
	}
	if !generation.ManifestMatches || !generation.SourcesMatch {
		fmt.Fprintln(&b, "  現在の単位・下位への所属: 未判定（記録の規則と位置は JSON を参照）")
		io.WriteString(out, b.String())
		if evidence != nil {
			writeMemberEvidenceText(out, evidence)
		}
		return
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
	if evidence != nil {
		writeMemberEvidenceText(out, evidence)
	}
}

func writeMemberEvidenceText(out io.Writer, evidence *projectIndexMemberEvidence) {
	fmt.Fprintln(out, "\n生成記録とファイルのヘッダー（読み取り時点）:")
	if !evidence.InputRecordAvailable {
		fmt.Fprintln(out, "  入力記録なし。規則との照合はありません。")
	} else {
		fmt.Fprintln(out, "  manifest に載った各ファイルのバイト列は、読み取り時に記録済みのダイジェストと一致しました。")
	}
	for _, member := range evidence.Members {
		fmt.Fprintf(out, "  %s — ヘッダーの ID: %s\n", member.Path, emptyAsNone(strings.Join(member.HeaderIDs, ", ")))
		if len(member.RecordedSubjectsNamedByHeader) == 0 {
			fmt.Fprintln(out, "    生成記録の規則 ID との一致なし")
		}
		for _, subject := range member.RecordedSubjectsNamedByHeader {
			fmt.Fprintf(out, "    ヘッダーにある生成記録の規則 ID: %s（%s）\n", subject.ID, subject.Kind)
		}
	}
}

func emptyAsNone(value string) string {
	if value == "" {
		return "なし"
	}
	return value
}
