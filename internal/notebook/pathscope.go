package notebook

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Path confinement. A notebook is a trial surface that may be written by
// someone other than the person running it. A cell that says
// `save(rows, "../outside.csv")` must not be able to place a file beside the
// notebook's directory, and a cell that reads `../../secret` must not turn a
// data analysis into an unbounded read. The root is therefore a boundary, not
// a default: both reads and writes are resolved inside it, including through
// symlinks and junctions.

// confineRead resolves a path inside the session's root. An absolute path is
// accepted only when it is already inside the root, so a notebook can use a
// path it was given without gaining a way to leave.
func (s *Session) confineRead(requested string) (string, error) {
	return resolveWithin(s.root, requested, "load")
}

// confineWrite resolves a write path inside the root. The same rule applies;
// there is no write-only escape hatch.
func (s *Session) confineWrite(requested string) (string, error) {
	return resolveWithin(s.root, requested, "save")
}

// resolveWithin canonicalises the root and the requested path, resolves
// existing symlinks on the longest existing prefix, and refuses a result
// outside the root. The error names the operation so a reader knows whether a
// data file or an output file was involved.
func resolveWithin(root, requested, operation string) (string, error) {
	if strings.TrimSpace(requested) == "" {
		return "", fmt.Errorf("%s: path is empty", operation)
	}
	if root == "" {
		return "", fmt.Errorf("%s: the notebook has no root directory", operation)
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("%s: resolve root %s: %w", operation, root, err)
	}
	canonicalRoot, err := filepath.EvalSymlinks(absoluteRoot)
	if err != nil {
		return "", fmt.Errorf("%s: root %s: %w", operation, root, err)
	}
	requestedAbsolute := requested
	if !filepath.IsAbs(requestedAbsolute) {
		requestedAbsolute = filepath.Join(canonicalRoot, requested)
	}
	requestedAbsolute = filepath.Clean(requestedAbsolute)
	// A lexical check rejects `..` before touching the filesystem. The
	// canonical check below then covers a symlink whose target leaves the root.
	if !withinRoot(canonicalRoot, requestedAbsolute) {
		return "", fmt.Errorf("%s: %s is outside the notebook root %s", operation, requested, canonicalRoot)
	}
	resolved, err := longestExistingPath(requestedAbsolute)
	if err != nil {
		return "", fmt.Errorf("%s: resolve %s: %w", operation, requested, err)
	}
	if !withinRoot(canonicalRoot, resolved) {
		return "", fmt.Errorf("%s: %s resolves outside the notebook root %s", operation, requested, canonicalRoot)
	}
	return resolved, nil
}

func withinRoot(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if relative == "." {
		return true
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

// longestExistingPath resolves the symlinks of the longest existing prefix and
// re-appends the components that do not exist yet. A save() target is usually
// absent, while its directory must be checked.
func longestExistingPath(target string) (string, error) {
	existing := target
	var remainder []string
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			// No existing ancestor at all (a relative name at the drive root
			// was already made absolute, so this is unreachable in practice).
			return target, nil
		}
		remainder = append([]string{filepath.Base(existing)}, remainder...)
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return "", err
	}
	for _, part := range remainder {
		resolved = filepath.Join(resolved, part)
	}
	return resolved, nil
}
