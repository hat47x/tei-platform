package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tei/internal/okf"
	"tei/internal/workspace"
)

// okfBundleValue is the CLI projection of one read-only OKF bundle pass. Format is
// the F0 verdict on what was read; Completeness says whether everything was read.
// A caller must look at both: a conformant but incomplete read is a partial one.
//
// ok:true and exit 0 are NOT acceptance: a partial or F0-non-conformant read still
// returns ok:true, and every projection candidate is a proposal only. Read format,
// completeness and projection.candidateSetComplete before relying on a result.
//
// In mode=concept the concept list is omitted and the single selected concept is
// projected. The bundle root path is deliberately not echoed.
type okfBundleValue struct {
	OkfVersion   string            `json:"okfVersion"`
	Revision     okf.Revision      `json:"bundleRevision"`
	Concepts     []okf.Concept     `json:"concepts,omitempty"`
	Concept      *okf.Concept      `json:"concept,omitempty"`
	Indexes      []okf.Index       `json:"indexes"`
	Logs         []okf.Log         `json:"logs"`
	Unresolved   []okf.ResolvedRef `json:"unresolvedReferences"`
	Format       okf.Format        `json:"format"`
	Completeness okf.Completeness  `json:"completeness"`
	Diagnostics  []okf.Diagnostic  `json:"diagnostics"`
	NotEvaluated okf.NotEvaluated  `json:"notEvaluated"`
	Options      okf.Options       `json:"options"`
	// Projection is present only with -project: TEI structure candidates (proposals only) and the
	// loss manifest of the bundle that was just read (the whole bundle, also in
	// mode=concept). It carries the read's completeness and never an acceptance.
	Projection *okf.Projection `json:"projection,omitempty"`
}

// newOKFBundleValue projects the reader's result. Every slice is non-nil so an
// empty bundle answers the same JSON type as a populated one.
func newOKFBundleValue(bundle *okf.Bundle) okfBundleValue {
	value := okfBundleValue{
		OkfVersion:   bundle.OkfVersion,
		Revision:     bundle.Revision,
		Concepts:     append([]okf.Concept{}, bundle.Concepts...),
		Indexes:      append([]okf.Index{}, bundle.Indexes...),
		Logs:         append([]okf.Log{}, bundle.Logs...),
		Unresolved:   append([]okf.ResolvedRef{}, bundle.UnresolvedReferences...),
		Format:       bundle.Format,
		Completeness: bundle.Completeness,
		Diagnostics:  append([]okf.Diagnostic{}, bundle.Diagnostics...),
		NotEvaluated: bundle.NotEvaluated,
		Options:      bundle.Options,
	}
	if value.Format.FormatErrors == nil {
		value.Format.FormatErrors = []okf.Diagnostic{}
	}
	if value.Completeness.Reasons == nil {
		value.Completeness.Reasons = []okf.Diagnostic{}
	}
	return value
}

// okfBundleJSON is `tei okf-bundle`. Exit 0 / ok:true means the command ran, not that
// the bundle is complete, conformant or accepted; -project candidates are proposals
// only. It reads an OKF bundle and reports format
// conformance, completeness and the documented entities. It performs no network
// access, starts no process, loads no plugin, and writes no file: the only output
// is this process's own stdout. No message names a path the caller did not type.
func okfBundleJSON(
	out io.Writer,
	rootPath, conceptID, expectedRevision, workspacePath, worldPath string,
	maxFileBytes, maxBundleBytes, maxConcepts int64,
	project bool,
	extraArgs int,
) (int, error) {
	const command = "okf-bundle"
	if rootPath == "" {
		return resultInvalidArgument(out, command, "okf-bundle requires -root")
	}
	if worldPath != "" {
		return resultInvalidArgument(out, command, "okf-bundle reads a bundle directory; it does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, command, "okf-bundle does not take positional arguments")
	}

	// The workspace identity is attached only when the bundle root physically lies
	// inside the named workspace. If that cannot be established, refuse rather than
	// attach an identity the read did not observe.
	var identity *workspace.WorkspaceIdentity
	if workspacePath != "" {
		inside, err := physicallyWithin(workspacePath, rootPath)
		if err != nil {
			return resultInvalidArgument(out, command, "okf-bundle: the relation between -workspace and -root could not be established")
		}
		if !inside {
			return resultInvalidArgument(out, command,
				"okf-bundle: -workspace names a workspace that does not contain -root; omit -workspace or point it at the containing workspace")
		}
		loaded, err := workspace.Load(workspacePath)
		if err != nil {
			// The loader's text may carry absolute paths; the caller typed the path.
			return resultInvalidArgument(out, command, "okf-bundle: -workspace could not be loaded")
		}
		identity = workspaceIdentityPointer(loaded)
	}

	bundle, err := okf.Read(rootPath, okf.Options{
		MaxFileBytes:   maxFileBytes,
		MaxBundleBytes: maxBundleBytes,
		MaxConcepts:    int(maxConcepts),
	})
	if err != nil {
		// A root that cannot be opened is the caller's argument problem. The
		// reader returns a fixed text with no path.
		return resultInvalidArgument(out, command, "okf-bundle: "+err.Error())
	}

	if expectedRevision != "" && bundle.Revision.Value != expectedRevision {
		return resultInvalidArgument(out, command,
			fmt.Sprintf("okf-bundle: bundle revision is %s (scope %s), expected %s", bundle.Revision.Value, bundle.Revision.Scope, expectedRevision))
	}

	mode := resultModeBundle
	value := newOKFBundleValue(bundle)
	if project {
		projection := okf.Project(bundle)
		value.Projection = &projection
	}
	if conceptID != "" {
		mode = resultModeConcept
		var selected *okf.Concept
		for i := range bundle.Concepts {
			if bundle.Concepts[i].ConceptID == conceptID {
				c := bundle.Concepts[i]
				selected = &c
				break
			}
		}
		if selected == nil {
			// The caller asked for one concept and there is none: an argument
			// problem, not an empty success. When the read was partial the
			// concept may exist but be unread, so say that instead of "absent".
			if !bundle.Completeness.Complete {
				return resultInvalidArgument(out, command, fmt.Sprintf(
					"okf-bundle: concept %q was not found, but the read was incomplete (%d reason(s)), so it may exist unread; run without -concept to see completeness.reasons",
					conceptID, len(bundle.Completeness.Reasons)))
			}
			return resultInvalidArgument(out, command, fmt.Sprintf("okf-bundle: no concept %q in this bundle", conceptID))
		}
		value.Concept = selected
		value.Concepts = nil
	}
	return emitResult(out, resultEnvelopeWithWorkspace(command, mode, value, identity), 0)
}

// physicallyWithin reports whether candidate is workspaceRoot or lies under it,
// judged on the real directories: symlinks and ".." are resolved by the OS, and
// the ancestors of the candidate are compared with os.SameFile, so path spelling
// (case on a case-insensitive filesystem, 8.3 names, symlinked parents) cannot
// make a different directory look like the workspace. Any failure to resolve is
// returned as an error and must be treated as "not established".
func physicallyWithin(workspaceRoot, candidate string) (bool, error) {
	wsReal, err := filepath.EvalSymlinks(workspaceRoot)
	if err != nil {
		return false, err
	}
	candReal, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return false, err
	}
	if wsReal, err = filepath.Abs(wsReal); err != nil {
		return false, err
	}
	if candReal, err = filepath.Abs(candReal); err != nil {
		return false, err
	}
	wsInfo, err := os.Stat(wsReal)
	if err != nil || !wsInfo.IsDir() {
		return false, fmt.Errorf("workspace is not a directory")
	}
	// Fast, lexical accept/deny on the resolved paths; the SameFile walk below
	// covers what string comparison cannot.
	if rel, err := filepath.Rel(wsReal, candReal); err == nil && rel != ".." && !hasParentPrefix(rel) {
		return true, nil
	}
	for dir := candReal; ; {
		info, err := os.Stat(dir)
		if err != nil {
			return false, err
		}
		if os.SameFile(info, wsInfo) {
			return true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

func hasParentPrefix(rel string) bool {
	return len(rel) > 2 && rel[:2] == ".." && os.IsPathSeparator(rel[2])
}
