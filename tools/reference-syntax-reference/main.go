// Command reference-syntax-reference generates docs/syntax-reference.md from the
// parser's own top-level declaration table. The table is the one source of the
// words and their placement; a document written by hand would drift from the
// parser that produces the diagnostics (#4169 owner decision, 2026-12-12).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	parserPath = "internal/syntax/parser.go"
	docPath    = "docs/syntax-reference.md"
)

// entry matches one `{"keyword", "description", "directory", []string{"example"}}`
// row of topLevelDeclarations.
var entryRe = regexp.MustCompile(`\{"([^"]+)", "([^"]+)", "([^"]+)", \[\]string\{"([^"]+)"\}\}`)

type declaration struct {
	Keyword     string
	Description string
	Directory   string
	Example     string
}

func parseDeclarations(source string) ([]declaration, error) {
	start := strings.Index(source, "var topLevelDeclarations = []topLevelDeclaration{")
	if start < 0 {
		return nil, fmt.Errorf("%s has no topLevelDeclarations table", parserPath)
	}
	end := strings.Index(source[start:], "\n}")
	if end < 0 {
		return nil, fmt.Errorf("%s topLevelDeclarations has no closing brace", parserPath)
	}
	block := source[start : start+end]
	matches := entryRe.FindAllStringSubmatch(block, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("%s topLevelDeclarations has no entries", parserPath)
	}
	out := make([]declaration, 0, len(matches))
	for _, match := range matches {
		out = append(out, declaration{Keyword: match[1], Description: match[2], Directory: match[3], Example: match[4]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Keyword < out[j].Keyword })
	return out, nil
}

func render(declarations []declaration) string {
	var b strings.Builder
	b.WriteString("# TEI 構文の参照（宣言の置き場所）\n\n")
	b.WriteString("この文書は `internal/syntax/parser.go` の `topLevelDeclarations` から生成しています。手で編集しないでください。\n")
	b.WriteString("`tei validate` が「この語はここに置けない」と述べるときの配置も、同じ表を読みます。\n\n")
	b.WriteString("| 宣言 | 何を宣言するか | 置き場所 | 例 |\n| --- | --- | --- | --- |\n")
	for _, d := range declarations {
		fmt.Fprintf(&b, "| `%s` | %s | `%s/` | `%s` |\n", d.Keyword, d.Description, d.Directory, d.Example)
	}
	b.WriteString("\n生成: `go run ./tools/reference-syntax-reference -out docs/syntax-reference.md`\n")
	return b.String()
}

func generate(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(parserPath)))
	if err != nil {
		return "", err
	}
	declarations, err := parseDeclarations(string(raw))
	if err != nil {
		return "", err
	}
	return render(declarations), nil
}

func main() {
	out := flag.String("out", docPath, "path of the generated reference document")
	check := flag.Bool("check", false, "compare the generated document with the file and exit non-zero on a difference")
	flag.Parse()
	root := "."
	generated, err := generate(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *check {
		current, err := os.ReadFile(*out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cannot read %s: %v\n", *out, err)
			os.Exit(1)
		}
		if string(current) != generated {
			fmt.Fprintf(os.Stderr, "%s is stale; run `go run ./tools/reference-syntax-reference -out %s`\n", *out, *out)
			os.Exit(1)
		}
		return
	}
	if err := os.WriteFile(*out, []byte(generated), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
