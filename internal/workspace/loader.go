package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/plugin"
	"tei/internal/plugin/implementation"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/standardcomponent"
	"tei/internal/stdlib"
	"tei/internal/syntax"
)

type SourceLocation struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type ManagedFile struct {
	Path       string `json:"path"`
	SourceRoot string `json:"sourceRoot"`
	Extension  string `json:"extension,omitempty"`
	// ReadByLoader reports whether a domain loader consumed the file's bytes
	// during Load. false means the file is managed but not interpreted: it is
	// inventoried, not parsed. It does not mean the parser accepted the content.
	ReadByLoader bool `json:"readByLoader"`
}

type SourceContribution struct {
	Subject sourceindex.Subject
	File    string
	Role    sourceindex.Role
}

type Result struct {
	syntaxErrors                *SourceErrors
	Imports                     []ResolvedImport `json:"imports,omitempty"`
	World                       ir.World
	PluginImplementations       []implementation.Source
	PluginImplementationSources map[string]SourceLocation
	Sources                     map[string]SourceLocation
	ManagedFiles                []ManagedFile
	// SourceRootFindings are manifest source-root problems found before any
	// domain loader read the root. They are source-direct findings: an unknown
	// or missing root has no Canonical Subject.
	SourceRootFindings  []WorkspaceSourceRootFinding
	SourceContributions []SourceContribution
	// AuthoringSources lists the TEI Markdown sources a selected authoring
	// language read in this Load. It is an observation, not an acceptance.
	AuthoringSources []AuthoringSourceRead
	// OperatorImplementations are the implementation selections of the
	// manifest. Every selected operator is declared in World; whether the
	// running tei carries the named implementation is decided where a rule is
	// evaluated, not by Load.
	OperatorImplementations []OperatorImplementationSelection
	// Limits are the `limits:` section of the manifest, exactly as written.
	// The loader attaches no meaning to the numbers: a generator decides
	// whether a limit applies to its output and what an unset one means.
	Limits WorkspaceLimits

	// Exact declaration ranges recorded by the Load-time parse of sources whose
	// language is not the native .tei grammar. Keyed like Sources.
	sourceAnchors map[string]loadSourceAnchor
	// Case tables read during Load, attached to their operators once every
	// source is read. Empty in a returned Result.
	pendingOperatorCases []pendingOperatorCases
	// pendingOperatorRowCases is the same for the table that states one example
	// of an operator reading every row (section 8.1).
	pendingOperatorRowCases []pendingOperatorRowCases
	// RuleExamples are the example tables of the Workspace, resolved against
	// the World. They are not part of the World.
	RuleExamples        []RuleExample
	pendingRuleExamples []pendingRuleExample
	// DecisionTables are the business decisions written as tables, resolved
	// against the operators their marks name. They are not part of the World:
	// a decision states an answer for a record, it does not change what the
	// Data, the items or the rules are.
	DecisionTables        []DecisionTable
	pendingDecisionTables []pendingDecisionTable
	// SettingsSheets are the settings tables of the Workspace, resolved against
	// the World's types. They are not part of the World: a sheet's structure is
	// a definition, but which owner holds its values is a separate decision.
	SettingsSheets        []SettingsSheet
	pendingSettingsSheets []pendingSettingsSheet
	// MessageTables are the message tables of the Workspace. They are not part
	// of the World: a display text is not a business rule, and a translation
	// change must not read as a model change.
	MessageTables []MessageTable
	// StandardComponents and StandardBindings are declarations read from the
	// `standard-components` and `standard-bindings` source roots. They are not
	// part of the Canonical World: a binding names which case attribute fills a
	// plugin-declared item, and does not change the Data, the item or the rule.
	StandardComponents []standardcomponent.Component
	StandardBindings   []standardcomponent.Binding
	// FeatureIndexes are the feature indexes of the Workspace, in source order.
	// They are not part of the World: an index names design units and their
	// reading order; it defines no meaning.
	FeatureIndexes []FeatureIndex
	// decisionUsages are the navigation references resolved decision tables
	// state: the operator a table is of, the decisions it is applied after,
	// and the rules that derive its inputs. They are read through
	// DecisionSubjectUsages and deliberately kept out of the recorded Source
	// Index, the way rule operands are kept out of it.
	decisionUsages []sourceindex.Reference

	// Private, transient read provenance. Not part of Canonical World or a
	// serialized Source Index; only Load may populate this snapshot.
	sourceSnapshotRoot  string
	sourceSnapshot      map[string][]byte
	semanticSourceFiles []string

	// Exact file membership as observed by this Parser Load, not a rescan.
	semanticFilesByNamespace map[string][]string

	// Load-time bytes of managed files that no domain loader parsed (for
	// example a forward-compatible source root asset). Kept separate from
	// sourceSnapshot so the parser-bound meaning of that map, and of
	// IndexedLoadedSnapshot, does not change. BuildSourceIndex may use these
	// bytes instead of re-reading the filesystem after Load.
	sourceManagedExtra map[string][]byte
	// Load-time identity of the workspace manifest and whether it declared
	// imports. The manifest is NOT a Source Index Artifact (adding it would
	// change every accepted revision); it is recorded here instead.
	sourceManifest        ManifestIdentity
	sourceManifestName    string
	sourceImportsDeclared bool

	// Retained privately for the selected nested Provider's same-Load input.
	// Do not include raw Manifest or Provider Source in a public projection.
	sourceManifestBytes *manifestReadBytes
	importedParsedLoads map[string]*importedParsedLoad

	// Format version declared by the Workspace manifest. Semantic files may
	// declare their own header; when they do, it must agree with this value.
	manifestFormatVersion int

	// Only populated during Load. One pinned directory handle protects all
	// domain Source reads from a Workspace root pathname being replaced.
	// Never retain an open OS handle in the returned Result.
	sourceReadRoot *os.Root
}

// ErrImportsNotBound is returned by BuildSourceIndexFromLoad for a Workspace
// that declares imports. The imported provider's semantic Namespace enters
// World.Semantics, but the provider's bytes are in no Load-time map and a
// pinned semanticDigest is optional, so the Source Index could not identify
// them. The strict path fails closed instead of reporting a World as bound.
var ErrImportsNotBound = errors.New("WORKSPACE_IMPORTS_NOT_BOUND: imported Workspace content is not part of the Source Index")

// ManifestIdentity is the path and sha256 of the manifest bytes Load read.
// The manifest decides source roots and imports, yet it is NOT part of the
// Source Index, so an accepted record does not bind it. Compare this value
// yourself if the manifest matters.
type ManifestIdentity struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// ManifestIdentity reports the manifest bytes read by Load (zero for a Result
// not produced by Load).
func (r Result) ManifestIdentity() ManifestIdentity { return r.sourceManifest }

// WorkspaceIdentity names which Workspace a read result came from. Several
// Workspaces may declare the same Canonical IDs with different meanings, and
// worldFingerprint describes content, not the Workspace, so a caller that
// mixes results needs this. Name is the author-written `workspace:` value and
// may be empty (a manifest without it still loads). Manifest is the bytes
// identity and FormatVersion the declared version. None of these is an
// acceptance record, a path, or a lock.
type WorkspaceIdentity struct {
	Name          string           `json:"name,omitempty"`
	FormatVersion int              `json:"formatVersion,omitempty"`
	Manifest      ManifestIdentity `json:"manifest"`
}

// Identity reports the Workspace identity Load recorded (#3181).
func (r Result) Identity() WorkspaceIdentity {
	return WorkspaceIdentity{
		Name:          r.sourceManifestName,
		FormatVersion: r.manifestFormatVersion,
		Manifest:      r.sourceManifest,
	}
}

// LoadForValidation collects independent syntax errors in the pinned load.
// On any syntax error it returns no partial Result.
func LoadForValidation(root string) (Result, error) {
	return loadWithStackHooks(root, map[string]bool{}, loadHooks{collectSyntax: true})
}

func Load(root string) (Result, error) {
	return loadWithStack(root, map[string]bool{})
}

func loadWithStack(root string, visiting map[string]bool) (Result, error) {
	return loadWithStackHook(root, visiting, nil)
}

// loadWithStackHook is the private test seam of Load. afterParse, when
// non-nil, runs after every domain loader and import has finished and before
// the unparsed managed files are captured. Production callers pass nil. It is
// a parameter, not a package-level variable, so tests cannot leak it.
func loadWithStackHook(root string, visiting map[string]bool, afterParse func()) (Result, error) {
	return loadWithStackHooks(root, visiting, loadHooks{afterParse: afterParse})
}

// loadHooks are private options and test seams of Load. afterPin runs once
// the Workspace root is pinned and its manifest and managed files are read.
type loadHooks struct {
	collectSyntax bool
	afterPin      func()
	afterParse    func()
	// afterLoad observes the completed snapshot of each successful Load,
	// including nested provider Loads. It receives no open root handle.
	afterLoad func(Result)
	// checkImportInputs verifies a provider Load before namespace selection.
	checkImportInputs func(Result) error
	// authoringProviders replaces the built-in authoring language
	// implementations. Production callers leave it nil.
	authoringProviders []authoringLanguageProvider
}

func loadWithStackHooks(root string, visiting map[string]bool, hooks loadHooks) (Result, error) {
	afterParse := hooks.afterParse
	// Canonicalize once, then pin the directory before reading the manifest.
	// Otherwise a rename between manifest and domain-source reads could
	// silently redirect the second read to an unrelated Workspace.
	rootReal, err := canonicalWorkspaceRoot(root)
	if err != nil {
		return Result{}, err
	}
	if visiting[rootReal] {
		return Result{}, fmt.Errorf("cyclic Workspace import at %s", root)
	}
	sourceRoot, err := openWorkspaceRoot(rootReal)
	if err != nil {
		return Result{}, err
	}
	defer sourceRoot.Close()
	visiting[rootReal] = true
	defer delete(visiting, rootReal)

	manifestYAML := filepath.Join(root, "tei.workspace.yaml")
	manifestTEI := filepath.Join(root, "tei.workspace.tei")
	var roots []string
	var imports []WorkspaceImport
	var languages []AuthoringLanguageSelection
	var operatorImplementations []OperatorImplementationSelection
	var manifestLimits WorkspaceLimits
	var manifestID ManifestIdentity
	var manifestRaw []byte
	manifestName := ""
	manifestFormatVersion := 0
	if src, err := readPinnedWorkspaceFile(sourceRoot, "tei.workspace.yaml"); err == nil {
		manifest, parseErr := parseWorkspaceManifestYAML(string(src))
		if parseErr != nil {
			return Result{}, fmt.Errorf("%s: %w", manifestYAML, parseErr)
		}
		// The format version is recorded in the manifest. Supported versions are
		// 1 and 2 (Owner decision 2026-11-02); an unknown future version fails
		// closed, and a missing version is rejected instead of defaulted. Frozen
		// artifacts that cannot be rewritten must opt in explicitly; the
		// historical runner parity test does so for its pre-formatVersion
		// comparison tree (#1920).
		switch {
		case manifest.FormatVersion == 1 || manifest.FormatVersion == 2:
		case manifest.FormatVersion == 0 && os.Getenv("TEI_WORKSPACE_ALLOW_UNSPECIFIED_FORMAT") == "1":
			// Explicit frozen-artifact opt-in.
		case manifest.FormatVersion == 0:
			return Result{}, fmt.Errorf("%s: missing formatVersion (supported: 1, 2)", manifestYAML)
		default:
			return Result{}, fmt.Errorf("%s: unsupported workspace formatVersion %d (supported: 1, 2)", manifestYAML, manifest.FormatVersion)
		}
		manifestFormatVersion = manifest.FormatVersion
		manifestName = manifest.Name
		roots, imports, languages = manifest.Sources, manifest.Imports, manifest.Languages
		operatorImplementations = manifest.OperatorImplementations
		manifestLimits = manifest.Limits
		manifestID = ManifestIdentity{Path: "tei.workspace.yaml", SHA256: sourceindex.Fingerprint(src)}
		manifestRaw = append([]byte(nil), src...)
	} else if src, legacyErr := readPinnedWorkspaceFile(sourceRoot, "tei.workspace.tei"); legacyErr == nil {
		manifestID = ManifestIdentity{Path: "tei.workspace.tei", SHA256: sourceindex.Fingerprint(src)}
		manifestRaw = append([]byte(nil), src...)
		var parseErr error
		manifestName, roots, parseErr = syntax.NewParser(string(src)).ParseWorkspace()
		if parseErr != nil {
			return Result{}, fmt.Errorf("%s: %w", manifestTEI, parseErr)
		}
	} else {
		return Result{}, fmt.Errorf("TEI workspace manifest not found: expected %s", manifestYAML)
	}
	if err := validateWorkspaceSourceRoots(roots); err != nil {
		return Result{}, err
	}
	// Inventory and verify the physical boundary before any domain loader can
	// read a Source file or parse a symlink to an outside target. Containment
	// failures keep their existing fail-closed error and are never reclassified
	// as a finding.
	managedFiles, err := scanManagedFiles(sourceRoot, roots)
	if err != nil {
		return Result{}, err
	}
	// .tei.md is the TEI authoring suffix. A file is read only by the one
	// implementation of a language the manifest selected; the suffix alone
	// selects nothing. Every other .tei.md file stops the Load here, before a
	// domain loader could leave it unread behind a successful result.
	authoringProviders := hooks.authoringProviders
	if authoringProviders == nil {
		authoringProviders = builtinAuthoringLanguageProviders()
	}
	selectedLanguages, err := resolveAuthoringLanguages(languages, authoringProviders)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", manifestYAML, err)
	}
	admittedAuthoring, err := admitTEIMarkdownSources(managedFiles, selectedLanguages, authoringProviders)
	if err != nil {
		return Result{}, err
	}
	// Classify declared roots after the physical boundary is verified, so a
	// misspelling is reported as itself rather than as a downstream cascade and
	// an escaping symlink keeps the original containment error. Managed but
	// not interpreted files are named separately from root findings. Neither
	// becomes a semantic Diagnostic: there is no Subject.
	sourceRootFindings, err := checkWorkspaceSourceRoots(sourceRoot, roots)
	if err != nil {
		return Result{}, err
	}
	for _, finding := range CheckWorkspaceManagedFileNames(managedFiles) {
		// A source admitted to a selected language is read; the native-suffix
		// near-miss warning does not apply to it.
		if _, admitted := admittedAuthoring[finding.File]; !admitted {
			sourceRootFindings = append(sourceRootFindings, finding)
		}
	}
	r := Result{
		Sources:                     map[string]SourceLocation{},
		PluginImplementationSources: map[string]SourceLocation{},
		ManagedFiles:                managedFiles,
		SourceRootFindings:          sourceRootFindings,
		sourceSnapshotRoot:          rootReal,
		sourceSnapshot:              make(map[string][]byte),
		sourceReadRoot:              sourceRoot,
		sourceManifest:              manifestID,
		sourceManifestName:          manifestName,
		sourceImportsDeclared:       len(imports) > 0,
		sourceManifestBytes:         &manifestReadBytes{content: manifestRaw},
		manifestFormatVersion:       manifestFormatVersion,
	}
	if hooks.collectSyntax {
		r.syntaxErrors = &SourceErrors{}
	}
	r.sourceManifestBytes = &manifestReadBytes{content: manifestRaw}
	// TEI standard semantic types are a library prelude, not Micro Kernel kinds.
	r.World.Semantics = append(r.World.Semantics, stdlib.SemanticNamespace())
	if hooks.afterPin != nil {
		hooks.afterPin()
	}
	for _, sourceRoot := range roots {
		switch sourceRoot {
		case "plugins":
			if err := loadPlugins(root, &r); err != nil {
				return Result{}, err
			}
		case "plugin-implementations":
			if err := loadPluginImplementations(root, &r); err != nil {
				return Result{}, err
			}
		case "implementations":
			return Result{}, fmt.Errorf("workspace source root %q is ambiguous; use plugin-implementations for Plugin implementation Source", sourceRoot)
		case "bundles":
			if err := loadBundles(root, &r); err != nil {
				return Result{}, err
			}
		case "semantic":
			if err := loadSemantics(root, &r); err != nil {
				return Result{}, err
			}
		case "applications":
			if err := loadApplications(root, &r); err != nil {
				return Result{}, err
			}
			if err := loadHeaderDetailContractQueryBindings(root, &r); err != nil {
				return Result{}, err
			}
		case "standard-components":
			if err := loadStandardComponents(root, &r); err != nil {
				return Result{}, err
			}
		case "standard-bindings":
			if err := loadStandardBindings(root, &r); err != nil {
				return Result{}, err
			}
		case "databases":
			if err := loadDatabases(root, &r); err != nil {
				return Result{}, err
			}
			if err := loadContractQueryRealizations(root, &r); err != nil {
				return Result{}, err
			}
		case "environments":
			if err := loadEnvironments(root, &r); err != nil {
				return Result{}, err
			}
			if err := loadContractQueryExecutorBindings(root, &r); err != nil {
				return Result{}, err
			}
		case "releases":
			if err := loadReleases(root, &r); err != nil {
				return Result{}, err
			}
		default:
			// Other source roots are accepted for forward-compatible workspace layout.
		}
		// Selected authoring languages read their sources after the native
		// loader of the same root, so a rule can constrain Data the root declares.
		if err := loadAuthoringSources(root, &r, sourceRoot, admittedAuthoring); err != nil {
			return Result{}, err
		}
	}
	if r.syntaxErrors == nil || len(r.syntaxErrors.Errors) == 0 {
		if err := validatePluginImplementationDefinitions(&r); err != nil {
			return Result{}, err
		}
	}
	if err := loadWorkspaceImports(root, imports, &r, visiting, hooks); err != nil {
		return Result{}, err
	}
	if err := attachOperatorCases(&r); err != nil {
		return Result{}, err
	}
	if err := resolveRuleExamples(&r); err != nil {
		return Result{}, err
	}
	if err := resolveDecisionTables(&r); err != nil {
		return Result{}, err
	}
	if err := resolveSettingsSheets(&r); err != nil {
		return Result{}, err
	}
	if r.syntaxErrors != nil && len(r.syntaxErrors.Errors) > 0 {
		return Result{}, r.syntaxErrors
	}
	// Test seam (a parameter, not a global): runs after every loader parsed its
	// files and before the managed-only bytes are captured, so a test can change
	// a file in that window.
	if afterParse != nil {
		afterParse()
	}
	// Capture the bytes of managed files that no loader parsed (see
	// source_snapshot.go). Imported Workspaces are loaded by their own call and
	// are not covered.
	if err := captureManagedExtra(&r); err != nil {
		return Result{}, err
	}
	// An implementation may be selected only for an operator the loaded model
	// declares. A selection for anything else would sit in the manifest
	// looking effective while deciding nothing.
	if err := checkOperatorImplementationSelections(operatorImplementations, r.World); err != nil {
		return Result{}, fmt.Errorf("%s: %w", manifestYAML, err)
	}
	r.OperatorImplementations = operatorImplementations
	r.Limits = manifestLimits
	markManagedFilesReadByLoader(&r)
	// Only now is ReadByLoader known, so the unread-source report has to come
	// after the marking rather than with the other managed-file findings.
	r.SourceRootFindings = append(r.SourceRootFindings, CheckWorkspaceUnreadSources(r.ManagedFiles)...)
	Normalize(&r.World)
	// The loader snapshot stays available, but an OS handle must not escape
	// the Load lifetime. Imports close their own pinned roots independently.
	r.sourceReadRoot = nil
	if hooks.afterLoad != nil {
		hooks.afterLoad(r)
	}
	return r, nil
}

// markManagedFilesReadByLoader records which managed files a domain loader
// consumed. The sourceSnapshot holds exactly the bytes read through
// readSourceForLoad; sourceManagedExtra holds the rest. ManagedFile.Path and
// snapshot keys share the normalized slash form.
func markManagedFilesReadByLoader(result *Result) {
	for i := range result.ManagedFiles {
		path, err := sourceindex.NormalizeWorkspacePath(result.ManagedFiles[i].Path)
		if err != nil {
			continue
		}
		_, result.ManagedFiles[i].ReadByLoader = result.sourceSnapshot[path]
	}
}

// parseWorkspaceYAML is retained for existing callers of the source-root-only API.
func parseWorkspaceYAML(src string) ([]string, error) {
	manifest, err := parseWorkspaceManifestYAML(src)
	return manifest.Sources, err
}

// Source roots are portable Workspace-relative directory names. In particular,
// OS-specific separators and drive prefixes must not change which files are
// managed when the same Workspace is opened on another Target.
func validateWorkspaceSourceRoot(sourceRoot string) error {
	if sourceRoot == "" || sourceRoot == "." || !filepath.IsLocal(sourceRoot) ||
		strings.ContainsAny(sourceRoot, "\\\\:") || path.Clean(sourceRoot) != sourceRoot {
		return fmt.Errorf("must be a clean Workspace-relative path")
	}
	return nil
}

// A declared source must be owned by exactly one source root. Duplicate and
// ancestor/descendant roots could otherwise parse one canonical declaration
// more than once or create duplicate Source Index artifacts.
func validateWorkspaceSourceRoots(roots []string) error {
	for i, sourceRoot := range roots {
		if err := validateWorkspaceSourceRoot(sourceRoot); err != nil {
			return fmt.Errorf("workspace source root %q: %w", sourceRoot, err)
		}
		for _, prior := range roots[:i] {
			if sourceRoot == prior || strings.HasPrefix(sourceRoot, prior+"/") ||
				strings.HasPrefix(prior, sourceRoot+"/") {
				return fmt.Errorf("workspace source roots %q and %q overlap", prior, sourceRoot)
			}
		}
	}
	return nil
}

// scanManagedFiles inventories native files without granting them semantic
// authority. Missing optional roots remain forward-compatible; unreadable,
// escaped, broken-linked or non-regular source entries fail instead of being
// silently omitted or introduced as Workspace-managed artifacts.
// scanManagedFiles inventories managed files through the same pinned root
// used by Load's manifest and source reads. Never use filepath.WalkDir or
// EvalSymlinks here: their independent pathname lookups may be redirected
// when the Workspace directory or an ancestor is renamed.
//
// This is not an atomic multi-file snapshot. Entries and contents may change
// in place during Load; the individual rooted source read remains authoritative
// for the actual bytes parsed and captured by the Source Index.
func scanManagedFiles(rootHandle *os.Root, roots []string) ([]ManagedFile, error) {
	var out []ManagedFile
	type seenSource struct {
		path string
		info os.FileInfo
	}
	var seen []seenSource
	for _, sourceRoot := range roots {
		if err := validateWorkspaceSourceRoot(sourceRoot); err != nil {
			return nil, fmt.Errorf("workspace source root %q: %w", sourceRoot, err)
		}
		prefix := ""
		missingOptionalRoot := false
		// Distinguish a genuinely missing optional root from an existing
		// broken or escaping link. Keep source roots as directories; file
		// symlinks within those directories remain valid managed assets.
		for _, component := range strings.Split(sourceRoot, "/") {
			if prefix == "" {
				prefix = component
			} else {
				prefix += "/" + component
			}
			info, err := rootHandle.Lstat(prefix)
			if errors.Is(err, os.ErrNotExist) {
				missingOptionalRoot = true
				break
			}
			if err != nil {
				return nil, fmt.Errorf("stat workspace source root %q at %s: %w", sourceRoot, prefix, err)
			}
			if _, err := rootHandle.Stat(prefix); err != nil {
				return nil, fmt.Errorf("resolve workspace source root %q at %s outside the Workspace or inaccessible: %w", sourceRoot, prefix, err)
			}
			if !info.IsDir() {
				return nil, fmt.Errorf("workspace source root %q must be a directory", sourceRoot)
			}
		}
		if missingOptionalRoot {
			continue
		}
		// fs.WalkDir uses Root.FS to resolve every traversal within the
		// pinned directory handle. The callback re-stats each leaf through
		// that handle; even a swapped symlink cannot redirect it outside.
		err := fs.WalkDir(rootHandle.FS(), sourceRoot, func(logicalPath string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return fmt.Errorf("scan managed source %s outside the Workspace or inaccessible: %w", logicalPath, walkErr)
			}
			if d.IsDir() {
				return nil
			}
			info, err := rootHandle.Stat(logicalPath)
			if err != nil {
				return fmt.Errorf("managed source %s resolves outside the Workspace or is inaccessible: %w", logicalPath, err)
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("managed source %s is not a regular file", logicalPath)
			}
			// Compare actual file identity, not just the textual path:
			// hard links and in-Workspace symlink aliases must not produce
			// multiple canonical Source Index artifacts for one file.
			for _, previous := range seen {
				if os.SameFile(previous.info, info) {
					return fmt.Errorf("managed sources %q and %q resolve to the same physical file", previous.path, logicalPath)
				}
			}
			seen = append(seen, seenSource{path: logicalPath, info: info})
			out = append(out, ManagedFile{
				Path: logicalPath, SourceRoot: sourceRoot,
				Extension: strings.ToLower(filepath.Ext(d.Name())),
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// listPinnedDomainSources enumerates files through the same Root used for
// Source reads, rather than through independently resolved Workspace paths.
// Direct per-domain loader tests may not have a Load root; those calls open a
// temporary rooted handle instead. This inventories names, not an atomic
// snapshot of file contents: the later pinned read remains authoritative.
func listPinnedDomainSources(root string, r *Result, directory string, keep func(string) bool) ([]string, error) {
	rootHandle := r.sourceReadRoot
	if rootHandle == nil {
		var err error
		rootHandle, err = os.OpenRoot(root)
		if err != nil {
			return nil, fmt.Errorf("open Workspace root for %s listing: %w", directory, err)
		}
		defer rootHandle.Close()
	}
	var files []string
	err := fs.WalkDir(rootHandle.FS(), directory, func(logical string, d fs.DirEntry, walkErr error) error {
		if errors.Is(walkErr, os.ErrNotExist) && logical == directory {
			return nil // Optional absent domain root.
		}
		if walkErr != nil {
			return fmt.Errorf("list Workspace source %s: %w", logical, walkErr)
		}
		if d.IsDir() || !keep(d.Name()) {
			return nil
		}
		info, err := rootHandle.Stat(logical)
		if err != nil {
			return fmt.Errorf("resolve Workspace source %s: %w", logical, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("Workspace source %s is not a regular file", logical)
		}
		files = append(files, filepath.Join(root, filepath.FromSlash(logical)))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func loadPlugins(root string, r *Result) error {
	files, err := listPinnedDomainSources(root, r, "plugins", func(name string) bool {
		return name == "plugin.tei"
	})
	if err != nil {
		return err
	}

	for _, path := range files {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		d, err := syntax.NewParser(string(src)).ParsePlugin()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		r.World.Plugins = append(r.World.Plugins, d)
		r.Sources["plugin:"+string(d.ID)+"@"+d.Version] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	}
	return nil
}

func loadBundles(root string, r *Result) error {
	files, err := listPinnedDomainSources(root, r, "bundles", func(name string) bool {
		return name == "bundle.tei"
	})
	if err != nil {
		return err
	}

	for _, path := range files {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		b, err := syntax.NewParser(string(src)).ParseBundle()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		r.World.Bundles = append(r.World.Bundles, b)
		r.Sources["bundle:"+string(b.ID)+"@"+b.Version] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	}
	return nil
}

// loadStandardComponents reads the `standard-components` root. The declaration
// is a plugin's standard business part: its item groups, Context and injected
// functions. The loader reads it verbatim; it does not select a plugin, accept
// the declaration or resolve it against an Application.
func loadStandardComponents(root string, r *Result) error {
	files, err := listPinnedDomainSources(root, r, "standard-components", func(name string) bool {
		return strings.HasSuffix(name, ".tei")
	})
	if err != nil {
		return err
	}
	for _, path := range files {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		component, err := syntax.ParseStandardComponent(string(src))
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		key := "standard-component:" + string(component.ID) + "@" + component.Version
		location := SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		if previous, exists := r.Sources[key]; exists {
			return fmt.Errorf("duplicate standard declaration %s: %s and %s", key, previous.File, location.File)
		}
		r.StandardComponents = append(r.StandardComponents, component)
		r.Sources[key] = location
	}
	return nil
}

// loadStandardBindings reads the `standard-bindings` root. A binding names the
// case's semantic attribute for each plugin item and the Context values. It is
// not part of the Canonical World and does not accept either side.
func loadStandardBindings(root string, r *Result) error {
	files, err := listPinnedDomainSources(root, r, "standard-bindings", func(name string) bool {
		return strings.HasSuffix(name, ".tei")
	})
	if err != nil {
		return err
	}
	for _, path := range files {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		binding, err := syntax.ParseStandardBinding(string(src))
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		key := "standard-binding:" + string(binding.Application) + "@" + string(binding.Component) + "@" + binding.Version
		location := SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		if previous, exists := r.Sources[key]; exists {
			return fmt.Errorf("duplicate standard declaration %s: %s and %s", key, previous.File, location.File)
		}
		r.StandardBindings = append(r.StandardBindings, binding)
		r.Sources[key] = location
	}
	return nil
}

func loadSemantics(root string, r *Result) error {
	files, err := listPinnedDomainSources(root, r, "semantic", func(name string) bool {
		return strings.HasSuffix(name, ".tei")
	})
	if err != nil {
		return err
	}

	// Seed the index with namespaces already in the World, which includes the
	// in-process prelude. A Workspace may add a type to `std` (for example
	// `type email from std.text`); that declaration joins the prelude
	// namespace instead of creating a second `std`, which validate reported as
	// DUPLICATE_SEMANTIC_NAMESPACE and left the declaration invisible to
	// declarationCounts (#3851).
	byNamespace := map[core.CanonicalID]int{}
	for i, existing := range r.World.Semantics {
		byNamespace[existing.ID] = i
	}
	for _, path := range files {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		ns, err := syntax.NewParser(string(src)).ParseSemanticFile()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		if ns.FormatVersion > 2 {
			return sourceErr(path, fmt.Errorf("unsupported semantic formatVersion %d (supported: 1, 2)", ns.FormatVersion))
		}
		if ns.FormatVersion != 0 && r.manifestFormatVersion != 0 && ns.FormatVersion != r.manifestFormatVersion {
			return sourceErr(path, fmt.Errorf("semantic formatVersion %d does not match the Workspace formatVersion %d", ns.FormatVersion, r.manifestFormatVersion))
		}
		// Version 2 makes the header mandatory: the inherited default is
		// materialized, so a version 2 Workspace cannot silently read headerless
		// files as version 1.
		if ns.FormatVersion == 0 && r.manifestFormatVersion == 2 {
			return sourceErr(path, fmt.Errorf("workspace formatVersion 2 requires an explicit semantic formatVersion header"))
		}
		r.semanticSourceFiles = append(r.semanticSourceFiles, relPath(root, path))
		if r.semanticFilesByNamespace == nil {
			r.semanticFilesByNamespace = make(map[string][]string)
		}
		r.semanticFilesByNamespace[string(ns.ID)] = append(
			r.semanticFilesByNamespace[string(ns.ID)], relPath(root, path),
		)
		idx, ok := byNamespace[ns.ID]
		if !ok {
			idx = len(r.World.Semantics)
			byNamespace[ns.ID] = idx
			r.World.Semantics = append(r.World.Semantics, semantic.Namespace{ID: ns.ID})
			r.Sources["semantic:"+string(ns.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
		r.World.Semantics[idx].Types = append(r.World.Semantics[idx].Types, ns.Types...)
		r.World.Semantics[idx].Data = append(r.World.Semantics[idx].Data, ns.Data...)
		r.World.Semantics[idx].Capabilities = append(r.World.Semantics[idx].Capabilities, ns.Capabilities...)
		r.World.Semantics[idx].Validations = append(r.World.Semantics[idx].Validations, ns.Validations...)
		r.World.Semantics[idx].Calendars = append(r.World.Semantics[idx].Calendars, ns.Calendars...)
		r.World.Semantics[idx].Periods = append(r.World.Semantics[idx].Periods, ns.Periods...)
		r.World.Semantics[idx].EffectRules = append(r.World.Semantics[idx].EffectRules, ns.EffectRules...)
		r.World.Semantics[idx].RunPlans = append(r.World.Semantics[idx].RunPlans, ns.RunPlans...)
		for _, typ := range ns.Types {
			r.Sources["semantic-type:"+string(typ.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
		for _, d := range ns.Data {
			r.Sources["semantic-data:"+string(d.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
			for _, a := range d.Attributes {
				r.Sources["semantic-attribute:"+string(a.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
			}
			for _, relation := range d.Relations {
				r.Sources["semantic-relation:"+string(relation.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
			}
			for _, key := range d.CandidateKeys {
				r.Sources["semantic-candidate-key:"+string(key.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
			}
			for _, fd := range d.FunctionalDependencies {
				r.Sources["semantic-functional-dependency:"+string(fd.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
			}
		}
		for _, c := range ns.Capabilities {
			r.Sources["semantic-capability:"+string(c.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
		for _, validation := range ns.Validations {
			r.Sources["semantic-validation:"+string(validation.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
		// Periods, calendars, effect rules and run plans are declared semantic
		// elements. The loader parsed and validated them but recorded no source
		// for them, so the Source Index could not place them and inspect
		// reported them as `not-indexed` with no sources, even though the
		// declaration is in a file the Workspace already read (#1130).
		for _, period := range ns.Periods {
			r.Sources["semantic-period:"+string(period.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
		for _, calendar := range ns.Calendars {
			r.Sources["semantic-calendar:"+string(calendar.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
		for _, rule := range ns.EffectRules {
			r.Sources["semantic-effect-rule:"+string(rule.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
		for _, plan := range ns.RunPlans {
			r.Sources["semantic-run-plan:"+string(plan.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		}
	}
	return nil
}

func loadApplications(root string, r *Result) error {
	manifests, err := listPinnedUnitFiles(root, r, filepath.Join(root, "applications"), nil, "application.tei")
	if err != nil {
		return err
	}
	for _, path := range manifests {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		a, err := syntax.NewParser(string(src)).ParseApplication()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		r.Sources["application:"+string(a.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
		unitDir := filepath.Dir(path)
		patternFiles, _ := listPinnedFiles(root, r, filepath.Join(unitDir, "patterns"), "*.tei")
		for _, patternPath := range patternFiles {
			patternSource, err := readSourceForLoad(root, r, patternPath)
			if err != nil {
				return err
			}
			pattern, err := syntax.NewParser(string(patternSource)).ParseApplicationPattern()
			if err != nil {
				if err := r.collectSourceError(patternPath, err); err != nil {
					return err
				}
				continue
			}
			a.Patterns = append(a.Patterns, pattern)
			r.Sources["application-pattern:"+string(pattern.ID)] = SourceLocation{File: relPath(root, patternPath), Line: 1, Column: 1}
		}
		packageFiles, _ := listPinnedFiles(root, r, filepath.Join(unitDir, "packages"), "*.tei")
		for _, packagePath := range packageFiles {
			packageSource, err := readSourceForLoad(root, r, packagePath)
			if err != nil {
				return err
			}
			pkg, err := syntax.NewParser(string(packageSource)).ParseApplicationPackage()
			if err != nil {
				if err := r.collectSourceError(packagePath, err); err != nil {
					return err
				}
				continue
			}
			a.Packages = append(a.Packages, pkg)
			r.Sources["application-package:"+string(pkg.ID)] = SourceLocation{File: relPath(root, packagePath), Line: 1, Column: 1}
		}
		r.World.Applications = append(r.World.Applications, a)
		qfiles, _ := listPinnedFiles(root, r, filepath.Join(unitDir, "queries"), "*.tei")
		for _, qpath := range qfiles {
			qsrc, err := readSourceForLoad(root, r, qpath)
			if err != nil {
				return err
			}
			authoring, err := syntax.NewParser(string(qsrc)).ParseQueryAuthoring(a.ID)
			if err != nil {
				if err := r.collectSourceError(qpath, err); err != nil {
					return err
				}
				continue
			}
			q := authoring.Value
			if authoring.NativeSQLPath != "" {
				nativePath, err := resolveNativeSQLFile(root, qpath, authoring.NativeSQLPath)
				if err != nil {
					return fmt.Errorf("%s: SQL file %q: %w", qpath, authoring.NativeSQLPath, err)
				}
				sqlSource, err := readSourceForLoad(root, r, nativePath)
				if err != nil {
					return fmt.Errorf("%s: read SQL file %q: %w", qpath, authoring.NativeSQLPath, err)
				}
				q.Source = strings.TrimSpace(string(sqlSource))
				r.SourceContributions = append(r.SourceContributions, SourceContribution{
					Subject: sourceindex.Subject{Kind: "query", ID: string(q.ID)},
					File:    relPath(root, nativePath),
					Role:    sourceindex.RoleAuthoring,
				})
			}
			r.World.Queries = append(r.World.Queries, q)
			r.Sources["query:"+string(q.ID)] = SourceLocation{File: relPath(root, qpath), Line: 1, Column: 1}
		}
		bfiles, _ := listPinnedFiles(root, r, filepath.Join(unitDir, "realizations"), "*.tei")
		for _, bpath := range bfiles {
			bsrc, err := readSourceForLoad(root, r, bpath)
			if err != nil {
				return err
			}
			b, err := syntax.NewParser(string(bsrc)).ParseRealization()
			if err != nil {
				if err := r.collectSourceError(bpath, err); err != nil {
					return err
				}
				continue
			}
			b.Application = a.ID
			r.World.Bindings = append(r.World.Bindings, b)
			r.Sources["binding:"+b.Identity()] = SourceLocation{File: relPath(root, bpath), Line: 1, Column: 1}
		}
	}
	return nil
}

func loadDatabases(root string, r *Result) error {
	manifests, err := listPinnedUnitFiles(root, r, filepath.Join(root, "databases"), nil, "database.tei")
	if err != nil {
		return err
	}
	for _, path := range manifests {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		d, err := syntax.NewParser(string(src)).ParseDatabase()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		contractFiles, _ := listPinnedFiles(root, r, filepath.Join(filepath.Dir(path), "contracts"), "*.tei")
		for _, cpath := range contractFiles {
			csrc, err := readSourceForLoad(root, r, cpath)
			if err != nil {
				return err
			}
			c, err := syntax.NewParser(string(csrc)).ParseContract()
			if err != nil {
				if err := r.collectSourceError(cpath, err); err != nil {
					return err
				}
				continue
			}
			d.Contracts = append(d.Contracts, c)
			contractSource := SourceLocation{File: relPath(root, cpath), Line: 1, Column: 1}
			r.Sources["database-contract:"+string(c.ID)] = contractSource
			for _, query := range c.Queries {
				r.Sources["database-contract-query:"+string(c.ID)+"/"+string(query.Name)] = contractSource
			}
		}
		persistenceFiles, _ := listPinnedFiles(root, r, filepath.Join(filepath.Dir(path), "persistence"), "*.tei")
		for _, ppath := range persistenceFiles {
			psrc, err := readSourceForLoad(root, r, ppath)
			if err != nil {
				return err
			}
			m, err := syntax.NewParser(string(psrc)).ParsePersistence()
			if err != nil {
				if err := r.collectSourceError(ppath, err); err != nil {
					return err
				}
				continue
			}
			r.World.Persistence = append(r.World.Persistence, m)
			r.Sources["persistence:"+string(m.ID)] = SourceLocation{File: relPath(root, ppath), Line: 1, Column: 1}
		}
		providerPath := filepath.Join(filepath.Dir(path), "migration-provider.tei")
		if psrc, err := readSourceForLoad(root, r, providerPath); err == nil {
			cfg, err := syntax.NewParser(string(psrc)).ParseMigrationProvider()
			if err != nil {
				if err := r.collectSourceError(providerPath, err); err != nil {
					return err
				}
				continue
			}
			r.World.MigrationProviders = append(r.World.MigrationProviders, cfg)
			r.Sources["migration-provider:"+string(cfg.Database)] = SourceLocation{File: relPath(root, providerPath), Line: 1, Column: 1}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		migrationFiles, _ := listPinnedUnitFiles(root, r, filepath.Join(filepath.Dir(path), "migrations"), nil, "migration.tei")
		for _, mpath := range migrationFiles {
			msrc, err := readSourceForLoad(root, r, mpath)
			if err != nil {
				return err
			}
			m, err := syntax.NewParser(string(msrc)).ParseMigration()
			if err != nil {
				if err := r.collectSourceError(mpath, err); err != nil {
					return err
				}
				continue
			}
			r.World.Migrations = append(r.World.Migrations, m)
			r.Sources["migration:"+string(m.Database)+"/"+m.ID] = SourceLocation{File: relPath(root, mpath), Line: 1, Column: 1}
		}
		r.World.Databases = append(r.World.Databases, d)
		r.Sources["database:"+string(d.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	}
	return nil
}

func loadReleases(root string, r *Result) error {
	appFiles, err := listPinnedUnitFiles(root, r, filepath.Join(root, "releases", "applications"), nil, "*.tei")
	if err != nil {
		return err
	}
	for _, path := range appFiles {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		rel, err := syntax.NewParser(string(src)).ParseApplicationRelease()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		r.World.ApplicationReleases = append(r.World.ApplicationReleases, rel)
		r.Sources["application-release:"+string(rel.Application)+"/"+rel.Version] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	}

	dbFiles, err := listPinnedUnitFiles(root, r, filepath.Join(root, "releases", "databases"), nil, "*.tei")
	if err != nil {
		return err
	}
	for _, path := range dbFiles {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		rel, err := syntax.NewParser(string(src)).ParseDatabaseRelease()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		r.World.DatabaseReleases = append(r.World.DatabaseReleases, rel)
		r.Sources["database-release:"+string(rel.Database)+"/"+rel.Version] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	}

	solutionFiles, err := listPinnedUnitFiles(root, r, filepath.Join(root, "releases", "solutions"), nil, "*.tei")
	if err != nil {
		return err
	}
	for _, path := range solutionFiles {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		rel, err := syntax.NewParser(string(src)).ParseSolutionRelease()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		r.World.SolutionReleases = append(r.World.SolutionReleases, rel)
		r.Sources["solution-release:"+string(rel.ID)+"/"+rel.Version] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	}
	return nil
}

func loadEnvironments(root string, r *Result) error {
	manifests, err := listPinnedUnitFiles(root, r, filepath.Join(root, "environments"), nil, "environment.tei")
	if err != nil {
		return err
	}
	for _, path := range manifests {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		e, err := syntax.NewParser(string(src)).ParseEnvironment()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		r.World.Environments = append(r.World.Environments, e)
		r.Sources["environment:"+string(e.ID)] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	}
	return nil
}

func resolveNativeSQLFile(root, declarationPath, rawRef string) (string, error) {
	ref := strings.TrimSpace(rawRef)
	if ref == "" {
		return "", fmt.Errorf("path is empty")
	}
	ref = strings.ReplaceAll(ref, "\\", "/")
	refPath := filepath.FromSlash(ref)
	if filepath.IsAbs(refPath) || filepath.VolumeName(refPath) != "" {
		return "", fmt.Errorf("path must be relative to the Query declaration")
	}
	if strings.ToLower(filepath.Ext(refPath)) != ".sql" {
		return "", fmt.Errorf("path must refer to a .sql file")
	}

	candidate := filepath.Clean(filepath.Join(filepath.Dir(declarationPath), refPath))
	logicalRel, err := filepath.Rel(root, candidate)
	if err != nil || logicalRel == ".." || strings.HasPrefix(logicalRel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes the Workspace")
	}

	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve Workspace root: %w", err)
	}
	candidateReal, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	realRel, err := filepath.Rel(rootReal, candidateReal)
	if err != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path resolves outside the Workspace")
	}

	info, err := os.Stat(candidateReal)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("path does not refer to a regular file")
	}
	return candidate, nil
}

// pinnedDirMatches lists the entries of the directory dir (slash separated,
// relative to the pinned Root) whose NAME matches pattern, in name order. The
// pattern is always a fixed file-name pattern chosen by a loader (or "*"); it is
// never built from a directory name found in the Workspace, so a name that
// contains glob metacharacters is matched like any other. A directory that does
// not exist or cannot be listed yields no entries, as filepath.Glob did.
// Entries of any type are returned (a later pinned read rejects non-regular
// ones), including a directory named like a file.
func pinnedDirMatches(fsys fs.FS, dir, pattern string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, nil
	}
	var names []string
	for _, entry := range entries {
		matched, err := path.Match(pattern, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("Workspace listing pattern %q: %w", pattern, err)
		}
		if matched {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// pinnedListingRoot returns the Root pinned by Load, or a temporary rooted
// handle for direct per-domain loader tests, and the function that releases it.
func pinnedListingRoot(root string, r *Result, what string) (*os.Root, func(), error) {
	if r.sourceReadRoot != nil {
		return r.sourceReadRoot, func() {}, nil
	}
	handle, err := openWorkspaceRoot(root)
	if err != nil {
		return nil, nil, fmt.Errorf("open Workspace root for %s listing: %w", what, err)
	}
	return handle, func() { handle.Close() }, nil
}

func logicalListingPath(root, directory string) (string, error) {
	logical, err := filepath.Rel(root, directory)
	if err != nil {
		return "", fmt.Errorf("Workspace listing directory %q relative to Workspace: %w", directory, err)
	}
	return filepath.ToSlash(logical), nil
}

// listPinnedFiles lists the entries of directory whose name matches the fixed
// file-name pattern, through the Root pinned by Load. It returns absolute paths
// below root in sorted order and no error for a missing directory.
func listPinnedFiles(root string, r *Result, directory, pattern string) ([]string, error) {
	logical, err := logicalListingPath(root, directory)
	if err != nil {
		return nil, err
	}
	handle, release, err := pinnedListingRoot(root, r, logical)
	if err != nil {
		return nil, err
	}
	defer release()
	names, err := pinnedDirMatches(handle.FS(), logical, pattern)
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(names))
	for _, name := range names {
		files = append(files, filepath.Join(directory, name))
	}
	sort.Strings(files)
	return files, nil
}

// listPinnedUnitFiles lists <parent>/<unit>/<below...>/<pattern> for every
// entry <unit> of parent. The unit directories are enumerated from the pinned
// directory listing and joined by name; no pattern is built from them, so unit
// names that contain glob metacharacters are listed. Only the final file-name
// pattern is matched. Results are absolute paths in sorted order; missing
// directories contribute nothing.
func listPinnedUnitFiles(root string, r *Result, parent string, below []string, pattern string) ([]string, error) {
	logicalParent, err := logicalListingPath(root, parent)
	if err != nil {
		return nil, err
	}
	handle, release, err := pinnedListingRoot(root, r, logicalParent)
	if err != nil {
		return nil, err
	}
	defer release()
	units, err := pinnedDirMatches(handle.FS(), logicalParent, "*")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, unit := range units {
		elements := append([]string{logicalParent, unit}, below...)
		logicalDir := path.Join(elements...)
		names, err := pinnedDirMatches(handle.FS(), logicalDir, pattern)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			files = append(files, filepath.Join(root, filepath.FromSlash(logicalDir), name))
		}
	}
	sort.Strings(files)
	return files, nil
}

func relPath(root, path string) string {
	x, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(x)
}
func sourceErr(path string, err error) error { return wrapSourceError(path, err) }

func Normalize(w *ir.World) {
	for i := range w.Plugins {
		w.Plugins[i] = plugin.NormalizeDefinition(w.Plugins[i])
	}
	sort.Slice(w.Plugins, func(i, j int) bool {
		if w.Plugins[i].ID == w.Plugins[j].ID {
			return w.Plugins[i].Version < w.Plugins[j].Version
		}
		return w.Plugins[i].ID < w.Plugins[j].ID
	})
	for i := range w.Bundles {
		sort.Slice(w.Bundles[i].Plugins, func(a, b int) bool { return w.Bundles[i].Plugins[a].Plugin < w.Bundles[i].Plugins[b].Plugin })
	}
	sort.Slice(w.Bundles, func(i, j int) bool {
		if w.Bundles[i].ID == w.Bundles[j].ID {
			return w.Bundles[i].Version < w.Bundles[j].Version
		}
		return w.Bundles[i].ID < w.Bundles[j].ID
	})
	sort.Slice(w.Semantics, func(i, j int) bool { return w.Semantics[i].ID < w.Semantics[j].ID })
	for i := range w.Semantics {
		sort.Slice(w.Semantics[i].Types, func(a, b int) bool { return w.Semantics[i].Types[a].ID < w.Semantics[i].Types[b].ID })
		sort.Slice(w.Semantics[i].Data, func(a, b int) bool { return w.Semantics[i].Data[a].ID < w.Semantics[i].Data[b].ID })
		for j := range w.Semantics[i].Data {
			sort.Slice(w.Semantics[i].Data[j].Attributes, func(a, b int) bool {
				return w.Semantics[i].Data[j].Attributes[a].ID < w.Semantics[i].Data[j].Attributes[b].ID
			})
			sort.Slice(w.Semantics[i].Data[j].Relations, func(a, b int) bool {
				return w.Semantics[i].Data[j].Relations[a].ID < w.Semantics[i].Data[j].Relations[b].ID
			})
		}
		for j := range w.Semantics[i].Capabilities {
			sort.Slice(w.Semantics[i].Capabilities[j].Outcomes, func(a, b int) bool {
				return w.Semantics[i].Capabilities[j].Outcomes[a].Name < w.Semantics[i].Capabilities[j].Outcomes[b].Name
			})
		}
		sort.Slice(w.Semantics[i].Capabilities, func(a, b int) bool { return w.Semantics[i].Capabilities[a].ID < w.Semantics[i].Capabilities[b].ID })
		sort.Slice(w.Semantics[i].Validations, func(a, b int) bool { return w.Semantics[i].Validations[a].ID < w.Semantics[i].Validations[b].ID })
		sort.Slice(w.Semantics[i].Operators, func(a, b int) bool { return w.Semantics[i].Operators[a].ID < w.Semantics[i].Operators[b].ID })
	}
	sort.Slice(w.Applications, func(i, j int) bool { return w.Applications[i].ID < w.Applications[j].ID })
	sort.Slice(w.Databases, func(i, j int) bool { return w.Databases[i].ID < w.Databases[j].ID })
	sort.Slice(w.Persistence, func(i, j int) bool { return w.Persistence[i].ID < w.Persistence[j].ID })
	sort.Slice(w.MigrationProviders, func(i, j int) bool { return w.MigrationProviders[i].Database < w.MigrationProviders[j].Database })
	sort.Slice(w.ApplicationReleases, func(i, j int) bool {
		if w.ApplicationReleases[i].Application == w.ApplicationReleases[j].Application {
			return w.ApplicationReleases[i].Version < w.ApplicationReleases[j].Version
		}
		return w.ApplicationReleases[i].Application < w.ApplicationReleases[j].Application
	})
	sort.Slice(w.SolutionReleases, func(i, j int) bool {
		if w.SolutionReleases[i].ID == w.SolutionReleases[j].ID {
			return w.SolutionReleases[i].Version < w.SolutionReleases[j].Version
		}
		return w.SolutionReleases[i].ID < w.SolutionReleases[j].ID
	})
	sort.Slice(w.DatabaseReleases, func(i, j int) bool {
		if w.DatabaseReleases[i].Database == w.DatabaseReleases[j].Database {
			return w.DatabaseReleases[i].Version < w.DatabaseReleases[j].Version
		}
		return w.DatabaseReleases[i].Database < w.DatabaseReleases[j].Database
	})
	sort.Slice(w.Migrations, func(i, j int) bool {
		if w.Migrations[i].Database == w.Migrations[j].Database {
			return w.Migrations[i].ID < w.Migrations[j].ID
		}
		return w.Migrations[i].Database < w.Migrations[j].Database
	})
	for i := range w.Databases {
		sort.Slice(w.Databases[i].Contracts, func(a, b int) bool { return w.Databases[i].Contracts[a].ID < w.Databases[i].Contracts[b].ID })
	}
	sort.Slice(w.Environments, func(i, j int) bool { return w.Environments[i].ID < w.Environments[j].ID })
	sort.Slice(w.Queries, func(i, j int) bool { return w.Queries[i].ID < w.Queries[j].ID })
	sort.Slice(w.Bindings, func(i, j int) bool { return w.Bindings[i].Capability < w.Bindings[j].Capability })
	sort.Slice(w.HeaderDetailContractQueryBindings, func(i, j int) bool {
		return w.HeaderDetailContractQueryBindings[i].Identity() < w.HeaderDetailContractQueryBindings[j].Identity()
	})
	sort.Slice(w.ContractQueryExecutorBindings, func(i, j int) bool {
		return w.ContractQueryExecutorBindings[i].Identity() < w.ContractQueryExecutorBindings[j].Identity()
	})
	sort.Slice(w.ContractQuerySQLRealizations, func(i, j int) bool {
		return w.ContractQuerySQLRealizations[i].Identity() < w.ContractQuerySQLRealizations[j].Identity()
	})
	sort.Slice(w.ContractQueryCallableRealizations, func(i, j int) bool {
		return w.ContractQueryCallableRealizations[i].Identity() < w.ContractQueryCallableRealizations[j].Identity()
	})
	for i := range w.Applications {
		sort.Slice(w.Applications[i].Databases, func(a, b int) bool {
			return w.Applications[i].Databases[a].Alias < w.Applications[i].Databases[b].Alias
		})
		sort.Slice(w.Applications[i].Patterns, func(a, b int) bool {
			return w.Applications[i].Patterns[a].ID < w.Applications[i].Patterns[b].ID
		})
	}
	for i := range w.Environments {
		sort.Slice(w.Environments[i].Plugins, func(a, b int) bool { return w.Environments[i].Plugins[a].ID < w.Environments[i].Plugins[b].ID })
		sort.Slice(w.Environments[i].Bundles, func(a, b int) bool { return w.Environments[i].Bundles[a].ID < w.Environments[i].Bundles[b].ID })
		sort.Slice(w.Environments[i].Features, func(a, b int) bool { return w.Environments[i].Features[a] < w.Environments[i].Features[b] })
		sort.Slice(w.Environments[i].Instances, func(a, b int) bool { return w.Environments[i].Instances[a].ID < w.Environments[i].Instances[b].ID })
		sort.Slice(w.Environments[i].Bindings, func(a, b int) bool {
			x, y := w.Environments[i].Bindings[a], w.Environments[i].Bindings[b]
			if x.Application == y.Application {
				return x.Alias < y.Alias
			}
			return x.Application < y.Application
		})
	}
}

// ParseRef is kept here for later loader-level qualified references.
func ParseRef(kind core.Kind, id string) core.Ref {
	return core.Ref{Kind: kind, ID: core.MustCanonicalID(strings.TrimSpace(id))}
}
