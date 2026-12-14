// Package templates ships the workspace skeletons `tei init` writes.
//
// The bytes embedded here are the files under templates/<name>/ in the
// repository: the same directory a reader can copy by hand. `tei init` writes
// this embedded copy, and cmd/tei's tests compare what it wrote with the
// shipped directory in both directions, so a template added or edited on disk
// cannot leave an older copy behind in the binary (#6612 C).
package templates

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

//go:embed minimal with-database with-plugin
var shipped embed.FS

// order is the order a reader outgrows the templates, so usage and error text
// stay stable.
var order = []string{"minimal", "with-database", "with-plugin"}

// Names returns the template names in the order a reader outgrows them.
func Names() []string {
	return append([]string(nil), order...)
}

// File is one file a template writes, at its path under the new workspace root.
type File struct {
	Path    string
	Content []byte
}

// Files returns the files of one template, sorted by workspace-relative path.
//
// README.md documents the template directory for a human reader and is not
// part of a workspace, so it is not written by `tei init`. Every other regular
// file under templates/<name>/ is.
func Files(name string) ([]File, error) {
	known := false
	for _, candidate := range order {
		if candidate == name {
			known = true
			break
		}
	}
	if !known {
		return nil, fmt.Errorf("unknown template %q; known templates are %s",
			name, strings.Join(order, ", "))
	}
	root, err := fs.Sub(shipped, name)
	if err != nil {
		return nil, fmt.Errorf("template %q: %w", name, err)
	}
	var files []File
	err = fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || path == "README.md" {
			return nil
		}
		content, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		files = append(files, File{Path: path, Content: content})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("template %q: %w", name, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("template %q ships no files", name)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}
