package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

type goImport struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

type goImportFile struct {
	Source  string     `json:"source"`
	Status  string     `json:"status"`
	Imports []goImport `json:"imports"`
	Error   string     `json:"error,omitempty"`
}

// observeImports reads the immutable blob IDs recorded by the tree walk. One
// batch process avoids a separate Git invocation for every Go source file.
func observeImports(root string, sources []goSource, blobs map[string]string) ([]goImportFile, error) {
	var input strings.Builder
	for _, source := range sources {
		id := blobs[source.Path]
		if id == "" {
			return nil, fmt.Errorf("missing blob ID for %q", source.Path)
		}
		input.WriteString(id + "\n")
	}
	cmd := exec.Command("git", "--no-replace-objects", "-C", root, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(input.String())
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git cat-file --batch: %w", err)
	}
	r := bufio.NewReader(bytes.NewReader(out))
	result := make([]goImportFile, 0, len(sources))
	for _, source := range sources {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("read blob header for %q: %w", source.Path, err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[0] != blobs[source.Path] || fields[1] != "blob" {
			return nil, fmt.Errorf("unexpected blob header for %q: %q", source.Path, header)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || size >= len(out) {
			return nil, fmt.Errorf("invalid blob size for %q", source.Path)
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, fmt.Errorf("read blob for %q: %w", source.Path, err)
		}
		if separator, err := r.ReadByte(); err != nil || separator != '\n' {
			return nil, fmt.Errorf("invalid blob separator for %q", source.Path)
		}
		result = append(result, parseImports(source.Path, data))
	}
	if _, err := r.ReadByte(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing batch output")
	}
	return result, nil
}

func parseImports(name string, data []byte) goImportFile {
	result := goImportFile{Source: name, Status: "parsed-imports", Imports: []goImport{}}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, data, parser.ImportsOnly)
	if err != nil {
		result.Status, result.Error = "parse-error", err.Error()
		return result
	}
	for _, spec := range f.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			result.Status, result.Error = "parse-error", err.Error()
			result.Imports = []goImport{}
			return result
		}
		result.Imports = append(result.Imports, goImport{Path: p, Line: fset.PositionFor(spec.Path.Pos(), false).Line})
	}
	return result
}
