package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// A Markdown file that carries the Unicode replacement character (U+FFFD) has
// lost bytes: something wrote it through a buffer that could not represent the
// text, so the Japanese prose a reader needs is now `���`. Measured on
// 2026-12-04: docs/plugins.md held 7682 of them across 164 lines, introduced by
// one commit and left in place by three later ones, and every existing check
// passed because a replacement character is valid UTF-8.
//
// The expectation is that no tracked Markdown file contains the character. A
// document may legitimately want to *discuss* U+FFFD, so this test allows it on
// a line that spells the character out by name, and nowhere else.
// Check UTF-8 validity separately: a damaged byte sequence need not contain
// an encoded U+FFFD.
func markdownEncodingProblems(root string) ([]string, error) {
	const replacement = "\uFFFD"
	// A line that names the character is discussing it, not a casualty of a
	// bad write.
	mentions := func(line string) bool {
		return strings.Contains(line, "U+FFFD") || strings.Contains(line, "replacement character")
	}

	var problems []string
	err := walkMarkdown(root, func(rel, text string) {
		if !utf8.ValidString(text) {
			problems = append(problems, fmt.Sprintf("%s is not valid UTF-8", rel))
			return
		}
		if !strings.Contains(text, replacement) {
			return
		}
		for number, line := range strings.Split(text, "\n") {
			if !strings.Contains(line, replacement) || mentions(line) {
				continue
			}
			problems = append(problems,
				fmt.Sprintf("%s:%d carries U+FFFD; the file lost text when it was written", rel, number+1))
		}
	})
	return problems, err
}

func TestNoMarkdownFileCarriesReplacementCharacters(t *testing.T) {
	problems, err := markdownEncodingProblems(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("Markdown files carry invalid UTF-8 or replacement characters:\n%s",
			strings.Join(problems, "\n"))
	}
}

func TestMarkdownEncodingScanReadsOriginalBytes(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"normal.md", []byte("# 正常な日本語\n")},
		{"bom.md", []byte("\ufeff# 正常な見出し\r\n")},
		{"invalid.md", []byte{0xe3, 0x81}},
		{"replacement.md", []byte("# 壊れた\ufffd文書\n")},
	} {
		if err := os.WriteFile(filepath.Join(root, tc.name), tc.body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := markdownEncodingProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"invalid.md is not valid UTF-8",
		"replacement.md:1 carries U+FFFD; the file lost text when it was written",
	}
	if len(problems) != len(want) {
		t.Fatalf("got %v, want %v", problems, want)
	}
	for _, expected := range want {
		found := false
		for _, problem := range problems {
			if problem == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing %q in %v", expected, problems)
		}
	}
}
