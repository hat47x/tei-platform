package workspace

import (
	"bytes"
	"fmt"

	"tei/internal/sourceindex"
)

// IndexedLoadedSnapshot binds one Source Index to exactly the bytes consumed
// by Load. It returns a read-only, indexed, in-memory source reader. It never
// opens a file during evidence inspection, so a subsequent filesystem rename
// or symlink change cannot redirect that inspection to a different file.
//
// This is an authoring snapshot, NOT proof of the *current* filesystem state.
// Load reads manifests and parsed domain Source bytes from a single pinned
// os.Root. Managed files that no domain loader parsed are captured separately
// at Load for Source Index, but this reader deliberately exposes only
// parser-consumed bytes: it cannot attest an unparsed asset and fails closed
// for it. In-place modifications remain possible; Load is not an atomic
// multi-file snapshot.
func IndexedLoadedSnapshot(root string, loaded Result) (sourceindex.Index, func(string) ([]byte, error), error) {
	var empty sourceindex.Index
	physical, err := canonicalWorkspaceRoot(root)
	if err != nil {
		return empty, nil, err
	}
	if loaded.sourceSnapshotRoot == "" || loaded.sourceSnapshotRoot != physical || loaded.sourceSnapshot == nil {
		return empty, nil, fmt.Errorf("Source evidence requires a Load snapshot of the same Workspace")
	}
	index, err := BuildSourceIndex(root, loaded)
	if err != nil {
		return empty, nil, err
	}
	snapshot := make(map[string][]byte, len(index.Artifacts))
	for _, artifact := range index.Artifacts {
		content, err := ReadParsedLoadedArtifact(loaded, artifact)
		if err != nil {
			return empty, nil, err
		}
		snapshot[artifact.Path] = content
	}
	read := func(raw string) ([]byte, error) {
		p, err := sourceindex.NormalizeWorkspacePath(raw)
		if err != nil {
			return nil, err
		}
		if p != raw {
			return nil, fmt.Errorf("source path %q is not normalized", raw)
		}
		content, exists := snapshot[p]
		if !exists {
			return nil, fmt.Errorf("source %q is not indexed in this Load snapshot", p)
		}
		return bytes.Clone(content), nil
	}
	if err := index.Validate(read); err != nil {
		return empty, nil, fmt.Errorf("Load snapshot Source Index: %w", err)
	}
	return index, read, nil
}

// ReadParsedLoadedArtifact returns the parser-consumed bytes for one indexed
// artifact from this Load. It never opens the filesystem. Callers that require
// a whole Workspace revision should obtain its index with BuildSourceIndexFromLoad.
func ReadParsedLoadedArtifact(loaded Result, artifact sourceindex.Artifact) ([]byte, error) {
	content, ok := loaded.sourceSnapshot[artifact.Path]
	if !ok {
		return nil, fmt.Errorf("source %q has no parsed Load snapshot", artifact.Path)
	}
	copied := bytes.Clone(content)
	if sourceindex.Fingerprint(copied) != artifact.Fingerprint {
		return nil, fmt.Errorf("source %q snapshot does not match Source Index", artifact.Path)
	}
	return copied, nil
}

// ReadSourceFromLoad returns the bytes one file had at Load, without opening
// the filesystem. It serves both bytes a domain loader parsed and managed
// files the Load captured without parsing them (a README beside a database,
// for instance), because a caller interested in one file has no reason to
// require that every other managed file was parsed.
//
// Use ReadParsedLoadedArtifact or IndexedLoadedSnapshot when the caller must
// know the bytes were parser-consumed; this function only promises they are
// the bytes this Load read.
func ReadSourceFromLoad(loaded Result, rawPath string) ([]byte, error) {
	path, err := sourceindex.NormalizeWorkspacePath(rawPath)
	if err != nil {
		return nil, err
	}
	if content, ok := loaded.sourceSnapshot[path]; ok {
		return bytes.Clone(content), nil
	}
	if content, ok := loaded.sourceManagedExtra[path]; ok {
		return bytes.Clone(content), nil
	}
	return nil, fmt.Errorf("source %q is not covered by the bytes this Load read", path)
}
