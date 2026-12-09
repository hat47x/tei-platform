package outputpath

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resolve identifies the file an output path would write,
// including existing file links and newly created files under linked dirs.
// Calling EvalSymlinks on the original path spelling (before filepath.Abs)
// preserves symlink/.. traversal. An unresolved output-file symlink is an
// error rather than silently identifying the link's own pathname.
func Resolve(path string) (string, error) {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if _, err := filepath.EvalSymlinks(path); err != nil {
			return "", err
		}
	}
	missing := []string{}
	current := path
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Abs(resolved)
		}
		// Split preserves unclean parent segments, unlike filepath.Dir.
		trimmed := strings.TrimRightFunc(current, func(ch rune) bool { return ch == '/' || ch == rune(os.PathSeparator) })
		if trimmed == "" {
			return "", fmt.Errorf("出力先 %q を解決できません: %w", path, err)
		}
		parent, leaf := filepath.Split(trimmed)
		if leaf == "" {
			return "", fmt.Errorf("出力先 %q を解決できません: %w", path, err)
		}
		missing = append(missing, leaf)
		if parent == "" {
			current = "."
		} else {
			current = parent
		}
	}
}

// SameFile compares both resolved path spellings
// and, for existing files, filesystem identities. Path comparison alone is
// insufficient: two different hard-link names can overwrite the same input
// file or cause accept's derived World to be replaced by its Decision JSON.
// Unresolvable destinations other than newly created files fail closed.
func SameFile(left, right string) (bool, error) {
	leftPath, err := Resolve(left)
	if err != nil {
		return false, err
	}
	rightPath, err := Resolve(right)
	if err != nil {
		return false, err
	}
	if ComparisonKey(leftPath) == ComparisonKey(rightPath) {
		return true, nil
	}
	leftInfo, err := os.Stat(leftPath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rightInfo, err := os.Stat(rightPath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(leftInfo, rightInfo), nil
}

// ComparisonKey matches protected paths conservatively even on hosts
// whose filesystem ignores case. False positives on case-sensitive hosts are
// preferable to allowing a baseline write on a case-insensitive mount.
func ComparisonKey(path string) string {
	return strings.ToLower(filepath.ToSlash(path))
}
