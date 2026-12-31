package workspace

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// BuildSourceIndex projects workspace source metadata into the M0.23
// source-side index. Physical source metadata remains outside ir.World.
// Subjects with an exact syntax anchor use the identifier token range; other
// subjects continue to use the loader's legacy point location until their
// parser anchors are introduced.
func BuildSourceIndex(root string, result Result) (sourceindex.Index, error) {
	return buildSourceIndex(root, result, false)
}

// BuildSourceIndexFromLoad builds the Source Index only from bytes captured by
// Load: the parsed-file snapshot plus the Load-time capture of managed files
// that no loader parsed. It never reads the filesystem; a path outside both
// is an error, as is a Result without a Load snapshot or from another root.
//
// Identity is bound to Load-time bytes for managed files of this Workspace.
// This is NOT an atomic multi-file snapshot (scan, domain reads and the extra
// capture happen at different moments), does not detect files that never
// entered ManagedFiles, does not cover imported Workspaces, and adds no
// authority. It also refuses (ErrImportsNotBound) a Workspace that declares
// imports, and it does not bind the workspace manifest: see
// Result.ManifestIdentity.
func BuildSourceIndexFromLoad(root string, result Result) (sourceindex.Index, error) {
	return buildSourceIndex(root, result, true)
}

func buildSourceIndex(root string, result Result, strict bool) (sourceindex.Index, error) {
	rootReal, err := canonicalWorkspaceRoot(root)
	if err != nil {
		return sourceindex.Index{}, err
	}
	if strict && (result.sourceSnapshot == nil || result.sourceManagedExtra == nil) {
		return sourceindex.Index{}, fmt.Errorf("Result has no Load-time source bytes; it was not produced by Load")
	}
	if strict && (result.sourceImportsDeclared || len(result.Imports) > 0) {
		return sourceindex.Index{}, ErrImportsNotBound
	}
	if result.sourceSnapshot != nil && result.sourceSnapshotRoot != rootReal {
		return sourceindex.Index{}, fmt.Errorf("loaded source snapshot belongs to another Workspace")
	}
	idx := sourceindex.Index{}
	// 意味定義ファイルの構文解析結果は、この呼出し内の同一バイト列に限って共有する。
	// 呼出しをまたいで保持せず、Revisionに束縛しない永続キャッシュは持たない。
	anchorTables := map[string]*semanticAnchorTable{}
	contents := map[string][]byte{}
	artifacts := map[string]sourceindex.Artifact{}

	read := func(rawPath string) ([]byte, error) {
		p, err := sourceindex.NormalizeWorkspacePath(rawPath)
		if err != nil {
			return nil, err
		}
		if content, ok := contents[p]; ok {
			return content, nil
		}
		// For a Result produced by Load, use the exact bytes parsed by
		// the domain loader. A forged/standalone Result has no snapshot
		// and retains the existing checked filesystem read fallback.
		if snapshot, ok := result.sourceSnapshot[p]; ok {
			// Load retained an independent copy of the parsed bytes. Source
			// Index only reads it; a second full-file copy is unnecessary.
			contents[p] = snapshot
			return snapshot, nil
		}
		// Managed files that no domain loader parsed are still captured at
		// Load through the same pinned Root. Use those bytes so Source Index
		// does not re-read the filesystem after Load. They are deliberately
		// not exposed by IndexedLoadedSnapshot, which attests parsed bytes.
		if extra, ok := result.sourceManagedExtra[p]; ok {
			contents[p] = extra
			return extra, nil
		}
		if strict {
			// BuildSourceIndexFromLoad never falls back to the filesystem: a path
			// outside the Load-time bytes is an error, not a re-read.
			return nil, fmt.Errorf("source %q is not covered by the Load-time bytes", p)
		}
		// Standalone Results and intentionally partial snapshots use a
		// traversal-resistant rooted open per read. This is NOT a pinned
		// multi-file Workspace snapshot, unlike the bytes retained by Load.
		content, err := readWorkspaceFile(rootReal, p)
		if err != nil {
			return nil, err
		}
		contents[p] = content
		return content, nil
	}

	ensureArtifact := func(rawPath string) (sourceindex.Artifact, error) {
		p, err := sourceindex.NormalizeWorkspacePath(rawPath)
		if err != nil {
			return sourceindex.Artifact{}, err
		}
		if artifact, ok := artifacts[p]; ok {
			return artifact, nil
		}
		content, err := read(p)
		if err != nil {
			return sourceindex.Artifact{}, fmt.Errorf("read managed source %s: %w", p, err)
		}
		artifact, err := sourceindex.NewArtifact(p, content)
		if err != nil {
			return sourceindex.Artifact{}, err
		}
		artifacts[p] = artifact
		idx.Artifacts = append(idx.Artifacts, artifact)
		return artifact, nil
	}

	for _, managed := range result.ManagedFiles {
		if _, err := ensureArtifact(managed.Path); err != nil {
			return sourceindex.Index{}, err
		}
	}

	for key, location := range result.Sources {
		artifact, err := ensureArtifact(location.File)
		if err != nil {
			return sourceindex.Index{}, fmt.Errorf("source %s: %w", key, err)
		}
		content := contents[artifact.Path]
		subject := subjectFromSourceKey(key)
		var rng sourceindex.Range
		var exact bool
		if anchor, recorded := result.sourceAnchors[key]; recorded {
			// The Load-time parse of a selected authoring language already
			// recorded this range. Parsing the file again with the native
			// grammar would be a second, different reading.
			anchorPath, pathErr := sourceindex.NormalizeWorkspacePath(anchor.File)
			if pathErr != nil || anchorPath != artifact.Path {
				return sourceindex.Index{}, fmt.Errorf("source %s: recorded anchor belongs to %q, not %s", key, anchor.File, artifact.Path)
			}
			rng, err = sourceindex.RangeFromOffsets(content, anchor.Start, anchor.End)
			exact = true
		} else {
			rng, exact, err = exactSubjectRange(content, subject, anchorTables, artifact.Path)
		}
		if err != nil {
			return sourceindex.Index{}, fmt.Errorf("source %s in %s: %w", key, artifact.Path, err)
		}
		if !exact {
			line, column := location.Line, location.Column
			if line < 1 {
				line = 1
			}
			if column < 1 {
				column = 1
			}
			rng, err = sourceindex.PointRangeAt(content, line, column)
			if err != nil {
				return sourceindex.Index{}, fmt.Errorf("source %s at %s:%d:%d: %w", key, artifact.Path, line, column, err)
			}
		}
		idx.References = append(idx.References, sourceindex.Reference{
			Subject:      subject,
			ArtifactPath: artifact.Path,
			Range:        rng,
			Role:         sourceindex.RoleDefinition,
		})
	}

	// A subject referenced without being declared has a usage site, not a
	// definition. Recording it lets a rename answer "where is this used" and
	// not only "where is it defined". The role stays distinct, so a consumer
	// that counts definitions is unaffected.
	// A usage lives in the file that references the subject, not in the file
	// that declares it, so every artifact is read rather than only the
	// declaring sources: the attribute below is declared in order.tei and read
	// by a rule in validation.tei.
	// Only the files the semantic loader actually read can carry a validation
	// body. A path prefix is not the same question: a Workspace may place a
	// `semantic/` directory the semantic loader does not read (a draft tree
	// under a custom source root), and parsing that as a semantic source would
	// fail the whole index on a file the World never saw.
	parsedSemantic := make(map[string]bool, len(result.semanticSourceFiles))
	for _, path := range result.semanticSourceFiles {
		if normalized, err := sourceindex.NormalizeWorkspacePath(path); err == nil {
			parsedSemantic[normalized] = true
		}
	}
	// The declared value types a capability token can name: data first, then
	// type — the same order the validation resolves them
	// (semanticValueTypeExists). A token naming neither is not indexed: the
	// validation reports it as an unknown type, and an index entry for an
	// undeclared subject would be unresolvable for every consumer.
	declaredData := map[string]bool{}
	declaredTypes := map[string]bool{}
	for _, namespace := range result.World.Semantics {
		for _, element := range namespace.Data {
			declaredData[string(element.ID)] = true
		}
		for _, declared := range namespace.Types {
			declaredTypes[string(declared.ID)] = true
		}
	}
	for _, artifact := range idx.Artifacts {
		content := contents[artifact.Path]
		if !parsedSemantic[artifact.Path] {
			continue
		}
		table := buildSemanticAnchorTable(content)
		if table.err != nil {
			return sourceindex.Index{}, fmt.Errorf("source %s: %w", artifact.Path, table.err)
		}
		subjects := make([]sourceindex.Subject, 0, len(table.usages))
		for subject := range table.usages {
			subjects = append(subjects, subject)
		}
		sort.Slice(subjects, func(i, j int) bool {
			if subjects[i].Kind != subjects[j].Kind {
				return subjects[i].Kind < subjects[j].Kind
			}
			return subjects[i].ID < subjects[j].ID
		})
		for _, subject := range subjects {
			for _, span := range table.usages[subject] {
				rng, err := sourceindex.RangeFromOffsets(content, span[0], span[1])
				if err != nil {
					return sourceindex.Index{}, err
				}
				idx.References = append(idx.References, sourceindex.Reference{
					Subject:      subject,
					ArtifactPath: artifact.Path,
					Range:        rng,
					Role:         sourceindex.RoleUsage,
				})
			}
		}
		// The capability's input, output and effect tokens name a value type
		// the World declares. #7248 kept them as role-only edit targets
		// because their text cannot say whether they name data or a type; the
		// World resolves that here, data first then type — the order the
		// validation uses. Indexing them as usages puts the capability's own
		// tokens into the back-reference and rename plans of the data or type
		// they name, the same way an effect rule's capability reference is
		// indexed (#8177).
		typeTokenIDs := make([]string, 0, len(table.valueTypes))
		for id := range table.valueTypes {
			typeTokenIDs = append(typeTokenIDs, id)
		}
		sort.Strings(typeTokenIDs)
		for _, id := range typeTokenIDs {
			kind := ""
			if declaredData[id] {
				kind = "semantic-data"
			} else if declaredTypes[id] {
				kind = "semantic-type"
			}
			if kind == "" {
				continue
			}
			for _, span := range table.valueTypes[id] {
				rng, err := sourceindex.RangeFromOffsets(content, span[0], span[1])
				if err != nil {
					return sourceindex.Index{}, err
				}
				idx.References = append(idx.References, sourceindex.Reference{
					Subject:      sourceindex.Subject{Kind: kind, ID: id},
					ArtifactPath: artifact.Path,
					Range:        rng,
					Role:         sourceindex.RoleUsage,
				})
			}
		}
	}

	// A decision table names its operator and, after `derives`, the rules that
	// derive an input. Those names are usages of the declarations (#2482).
	for _, table := range result.DecisionTables {
		if _, err := ensureArtifact(table.File); err != nil {
			return sourceindex.Index{}, fmt.Errorf("decision table %s: %w", table.File, err)
		}
		use := func(kind, id string, rng sourceindex.Range) {
			idx.References = append(idx.References, sourceindex.Reference{
				Subject:      sourceindex.Subject{Kind: kind, ID: id},
				ArtifactPath: table.File,
				Range:        rng,
				Role:         sourceindex.RoleUsage,
			})
		}
		use("semantic-operator", string(table.Operator), table.OperatorRange)
		for _, derivation := range table.Derivations {
			for i, rule := range derivation.Rules {
				if i < len(derivation.RuleRanges) {
					use("semantic-validation", string(rule), derivation.RuleRanges[i])
				}
			}
		}
	}

	// Index declarations are nested inside Persistence Mapping files and do not
	// have their own loader entry. Derive their source references from the
	// canonical Mapping plus its already-known source artifact. The subject is
	// path-independent so file moves only change the Source Index locator.
	for _, mapping := range result.World.Persistence {
		location, ok := result.Sources["persistence:"+string(mapping.ID)]
		if !ok {
			continue
		}
		artifact, err := ensureArtifact(location.File)
		if err != nil {
			return sourceindex.Index{}, fmt.Errorf("persistence %s: %w", mapping.ID, err)
		}
		content := contents[artifact.Path]
		seenIndexNames := make(map[string]struct{}, len(mapping.Indexes))
		for _, index := range mapping.Indexes {
			name := strings.TrimSpace(index.Name)
			if _, exists := seenIndexNames[name]; exists {
				return sourceindex.Index{}, fmt.Errorf("persistence %s declares duplicate index name %q; persistence-index source identity must be unique within a mapping", mapping.ID, index.Name)
			}
			seenIndexNames[name] = struct{}{}
			anchor, err := syntax.PersistenceIndexIdentifierAnchor(string(content), string(mapping.ID), index.Name)
			if err != nil {
				return sourceindex.Index{}, fmt.Errorf("persistence index %s/%s in %s: %w", mapping.ID, index.Name, artifact.Path, err)
			}
			rng, err := sourceindex.RangeFromOffsets(content, anchor.Start.Offset, anchor.End.Offset)
			if err != nil {
				return sourceindex.Index{}, err
			}
			idx.References = append(idx.References, sourceindex.Reference{
				Subject: sourceindex.Subject{
					Kind: "persistence-index",
					ID:   persistenceIndexSubjectID(string(mapping.ID), index.Name),
				},
				ArtifactPath: artifact.Path,
				Range:        rng,
				Role:         sourceindex.RoleDefinition,
			})
		}
	}

	for _, contribution := range result.SourceContributions {
		artifact, err := ensureArtifact(contribution.File)
		if err != nil {
			return sourceindex.Index{}, fmt.Errorf("source contribution %s:%s: %w", contribution.Subject.Kind, contribution.Subject.ID, err)
		}
		content := contents[artifact.Path]
		rng, err := sourceindex.RangeFromOffsets(content, 0, len(content))
		if err != nil {
			return sourceindex.Index{}, err
		}
		idx.References = append(idx.References, sourceindex.Reference{
			Subject:      contribution.Subject,
			ArtifactPath: artifact.Path,
			Range:        rng,
			Role:         contribution.Role,
		})
	}

	idx.Normalize()
	if err := idx.Validate(read); err != nil {
		return sourceindex.Index{}, err
	}
	return idx, nil
}

// semanticAnchorTable は1ファイル分の構文解析結果。解析の成否も保持し、
// 失敗したファイルでは従来と同じ誤りを同じ文言で返す。
type semanticAnchorTable struct {
	err error
	// offsets maps a subject to the byte range of its one declaration. A
	// second declaration of the same subject is a defect the caller reports;
	// this map keeps the first so the error message can name a position.
	offsets map[sourceindex.Subject][2]int
	// usages maps a subject to every place that references it without
	// declaring it, in Source order. A validation rule's `attribute` and
	// `relation` members land here. A rename has to list these or it cannot
	// claim it updated every reference.
	usages map[sourceindex.Subject][][2]int
	// valueTypes maps a value-type identity to every capability token that
	// names it, in Source order. A capability's input, output and effect name
	// a value type without declaring one; the anchor keeps every span, and
	// the declared kind (data or type) is resolved at index build time, where
	// the World is available.
	valueTypes map[string][][2]int
}

func buildSemanticAnchorTable(content []byte) *semanticAnchorTable {
	anchored, err := syntax.ParseSemanticFileAnchored(string(content))
	if err != nil {
		return &semanticAnchorTable{err: err}
	}
	table := &semanticAnchorTable{
		offsets:    make(map[sourceindex.Subject][2]int, len(anchored.Anchors)),
		usages:     make(map[sourceindex.Subject][][2]int),
		valueTypes: make(map[string][][2]int),
	}
	for _, item := range anchored.Anchors {
		key := sourceindex.Subject{Kind: item.Kind, ID: item.ID}
		span := [2]int{item.Anchor.Start.Offset, item.Anchor.End.Offset}
		if item.Kind == "semantic-capability-type" {
			// Every capability token is kept: a capability's input, output and
			// effect can name the same value type, and each token is its own
			// occurrence in a rename.
			table.valueTypes[item.ID] = append(table.valueTypes[item.ID], span)
			continue
		}
		if item.Usage {
			// Every usage is kept: one rule per reference, and the same
			// subject may be read by several rules in one file.
			table.usages[key] = append(table.usages[key], span)
			continue
		}
		if _, exists := table.offsets[key]; !exists {
			table.offsets[key] = span
		}
	}
	return table
}

func exactSubjectRange(content []byte, subject sourceindex.Subject, tables map[string]*semanticAnchorTable, path string) (sourceindex.Range, bool, error) {
	if isSemanticSubjectKind(subject.Kind) {
		table, ok := tables[path]
		if !ok {
			table = buildSemanticAnchorTable(content)
			tables[path] = table
		}
		if table.err != nil {
			return sourceindex.Range{}, true, table.err
		}
		if span, found := table.offsets[subject]; found {
			rng, err := sourceindex.RangeFromOffsets(content, span[0], span[1])
			return rng, true, err
		}
		return sourceindex.Range{}, true, fmt.Errorf("semantic subject %s:%s has no syntax anchor", subject.Kind, subject.ID)
	}
	if subject.Kind == "binding" {
		_, capabilityID, ok := strings.Cut(subject.ID, "/")
		if !ok || strings.TrimSpace(capabilityID) == "" {
			return sourceindex.Range{}, true, fmt.Errorf("binding subject %q must contain application/capability identity", subject.ID)
		}
		anchor, err := syntax.DeclarationIdentifierAnchor(string(content), "realize", capabilityID)
		if err != nil {
			return sourceindex.Range{}, true, err
		}
		rng, err := sourceindex.RangeFromOffsets(content, anchor.Start.Offset, anchor.End.Offset)
		return rng, true, err
	}
	return declarationIdentifierRange(content, subject)
}

func isSemanticSubjectKind(kind string) bool {
	switch kind {
	case "semantic", "semantic-type", "semantic-data", "semantic-attribute", "semantic-relation", "semantic-candidate-key", "semantic-functional-dependency", "semantic-capability", "semantic-validation",
		// A period, calendar, effect rule and run plan are declared semantic
		// elements with a Source position (syntax/semantic_anchor.go writes
		// each anchor) and with their own validation diagnostics. Leaving them
		// out of the index made them unreadable: `tei inspect` answered
		// UNSUPPORTED_SUBJECT_KIND for a declaration the Workspace had already
		// parsed and validated, and the catalog counted zero periods and zero
		// run plans (#1130).
		"semantic-period", "semantic-calendar", "semantic-effect-rule", "semantic-run-plan":
		return true
	default:
		return false
	}
}

func declarationIdentifierRange(content []byte, subject sourceindex.Subject) (sourceindex.Range, bool, error) {
	if subject.Kind == "database-contract-query" {
		_, queryName, ok := strings.Cut(subject.ID, "/")
		if !ok || strings.TrimSpace(queryName) == "" {
			return sourceindex.Range{}, true, fmt.Errorf("database-contract-query subject %q must contain contract/query identity", subject.ID)
		}
		anchor, err := syntax.ContractQueryDeclarationAnchor(string(content), queryName)
		if err != nil {
			return sourceindex.Range{}, true, err
		}
		rng, err := sourceindex.RangeFromOffsets(content, anchor.Start.Offset, anchor.End.Offset)
		return rng, true, err
	}

	switch subject.Kind {
	case "migration", "application-release", "database-release", "solution-release":
		// The key is "database/migration" or "owner/version"; the declaration
		// writes the migration or the owner right after the keyword.
		word, name, _ := strings.Cut(subject.ID, "/")
		if subject.Kind == "migration" {
			word = name
		}
		anchor, err := syntax.DeclarationIdentifierAnchor(string(content), subject.Kind, word)
		if err != nil {
			// Not worth failing the whole index: the file is still recorded.
			return sourceindex.Range{}, false, nil
		}
		rng, err := sourceindex.RangeFromOffsets(content, anchor.Start.Offset, anchor.End.Offset)
		return rng, true, err
	}

	var keyword string
	switch subject.Kind {
	case "application":
		keyword = "application"
	case "application-pattern":
		keyword = "pattern"
	case "database":
		keyword = "database"
	case "database-contract":
		keyword = "contract"
	case "query":
		keyword = "query"
	default:
		return sourceindex.Range{}, false, nil
	}
	anchor, err := syntax.DeclarationIdentifierAnchor(string(content), keyword, subject.ID)
	if err != nil {
		return sourceindex.Range{}, true, err
	}
	rng, err := sourceindex.RangeFromOffsets(content, anchor.Start.Offset, anchor.End.Offset)
	return rng, true, err
}

func persistenceIndexSubjectID(mappingID, indexName string) string {
	return mappingID + "/" + indexName
}

func subjectFromSourceKey(key string) sourceindex.Subject {
	kind, id, ok := strings.Cut(key, ":")
	if !ok || strings.TrimSpace(kind) == "" || strings.TrimSpace(id) == "" {
		return sourceindex.Subject{Kind: "workspace", ID: key}
	}
	return sourceindex.Subject{Kind: kind, ID: id}
}
