// This file checks that every workflow is valid YAML at the level a CI runner
// needs: a `run: |` block's commands are indented under the block, so a command
// written at the block's own indentation (or at column zero) leaves the scalar.
//
// Measured on main `8192a6e0`: `cmd/tei/coverage_declared_columns_real_db_test.go` was
// written at column zero inside the `postgres-suites` step's `run: |` block. YAML
// then reads that line as a new mapping key, finds no `:`, and refuses the file —
// `yaml.safe_load` failed at line 266 with "could not find expected ':'". The
// workflow never started, so no check that reads workflow text reported it
// (those checks are line parsers and a broken document still answers them);
// #6452 fixed the file.
//
// The Go checks in this package read workflows with text parsers, so this check
// reads the indentation structure instead. It is not a YAML parser: it states the
// one shape a `run:` block cannot take.
package architecturecheck

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// blockScalarOpens reports whether a line opens a block scalar (`|`, `>`, or
// one of their chomping/indent variants) as a value.
func blockScalarOpens(trimmed string) bool {
	var value string
	if i := strings.Index(trimmed, ":"); i >= 0 {
		value = strings.TrimSpace(trimmed[i+1:])
	} else if strings.HasPrefix(trimmed, "- ") {
		value = strings.TrimSpace(trimmed[2:])
	} else {
		return false
	}
	return strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">")
}

// dedentedBlockScalarLines returns the 1-based lines of one workflow that end
// a block scalar at a position YAML does not accept: a non-blank line indented
// less than the scalar's content, which is not a mapping key, a sequence item,
// or a comment.
//
// The content indent is the indent of the first non-blank line after the opener.
// A later non-blank line with a smaller indent ends the scalar; that is legal
// only when the line reads as a mapping entry of the enclosing mapping.
func dedentedBlockScalarLines(text string) []int {
	lines := strings.Split(text, "\n")
	var bad []int
	openerIndent := -1
	contentIndent := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if openerIndent >= 0 {
			if trimmed == "" {
				continue
			}
			if contentIndent < 0 {
				contentIndent = indent
				if contentIndent <= openerIndent {
					// The opener's own next line is not indented under it.
					bad = append(bad, i+1)
					openerIndent, contentIndent = -1, -1
				}
				continue
			}
			if indent >= contentIndent {
				continue
			}
			// The scalar ended. The line must read as a mapping entry.
			openerIndent, contentIndent = -1, -1
			if isMappingEntry(trimmed) {
				continue
			}
			bad = append(bad, i+1)
		}
		if blockScalarOpens(trimmed) {
			openerIndent = indent
			contentIndent = -1
		}
	}
	return bad
}

// isMappingEntry reports whether a dedented line is something YAML reads as a
// mapping key or a sequence item, so leaving a block scalar for it is legal.
func isMappingEntry(trimmed string) bool {
	if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
		return true
	}
	colon := strings.Index(trimmed, ":")
	if colon < 0 {
		return false
	}
	// A key has no whitespace before the colon.
	return !strings.ContainsAny(trimmed[:colon], " \t")
}

// Every workflow's block scalars keep their commands indented under them.
func TestEveryWorkflowBlockScalarKeepsItsCommandsIndented(t *testing.T) {
	root := filepath.Join("..", "..")
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no workflows were found to check")
	}
	var broken []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range dedentedBlockScalarLines(string(raw)) {
			broken = append(broken, filepath.Base(path)+" line "+strconv.Itoa(line))
		}
	}
	if len(broken) > 0 {
		t.Fatalf("workflows whose block scalar leaves a line that is not a mapping entry:\n%s\n"+
			"A line at or below the block's own indent ends the scalar; unless it is a key or a "+
			"sequence item, YAML refuses the whole file and the workflow never starts. "+
			"Indent the line under the block, or write it as a key.",
			strings.Join(broken, "\n"))
	}
}

// The check has to fail on the shape it names, otherwise it cannot keep the
// claim above true. The sample is the measured break from main `8192a6e0`.
func TestTheBlockScalarCheckDetectsAColumnZeroCommand(t *testing.T) {
	const broken = `jobs:
  build:
    steps:
      - name: run
        run: |
          go test ./a \
          go test ./b \
cmd/tei/c.go \
          go test ./d
`
	bad := dedentedBlockScalarLines(broken)
	if len(bad) != 1 || bad[0] != 8 {
		t.Fatalf("lines=%v, want exactly the column-zero command at line 8", bad)
	}
}

// A key written at the enclosing indent legally ends a block scalar, so it is
// not reported.
func TestTheBlockScalarCheckAcceptsAKeyAfterTheBlock(t *testing.T) {
	const fine = `jobs:
  build:
    steps:
      - run: |
          go test ./a
        name: after
`
	if bad := dedentedBlockScalarLines(fine); len(bad) != 0 {
		t.Fatalf("a key after a block scalar was reported: %v", bad)
	}
}

// A comment at column zero legally ends a block scalar too.
func TestTheBlockScalarCheckAcceptsACommentAfterTheBlock(t *testing.T) {
	const fine = `jobs:
  build:
    steps:
      - run: |
          go test ./a
# a note
`
	if bad := dedentedBlockScalarLines(fine); len(bad) != 0 {
		t.Fatalf("a comment after a block scalar was reported: %v", bad)
	}
}

// A command indented under the block is the ordinary case and is not reported.
func TestTheBlockScalarCheckAcceptsAnIndentedCommand(t *testing.T) {
	const fine = `jobs:
  build:
    steps:
      - run: |
          go test ./a
          go test ./b
`
	if bad := dedentedBlockScalarLines(fine); len(bad) != 0 {
		t.Fatalf("an indented command was reported: %v", bad)
	}
}

// A command dedented only part way (to the block opener's own indent) also
// leaves the scalar, so the file is refused even though no line reaches column
// zero. The repository's other workflow shape check
// (workflow_structure_test.go) reads column zero only, so this sample is the
// case only this check catches.
func TestTheBlockScalarCheckDetectsAPartlyDedentedCommand(t *testing.T) {
	const broken = `jobs:
	  build:
	    steps:
	      - name: run
	        run: |
	          go test ./a \
	        go test ./b
	`
	bad := dedentedBlockScalarLines(broken)
	if len(bad) != 1 || bad[0] != 7 {
		t.Fatalf("lines=%v, want exactly the command at the opener's indent (line 7)", bad)
	}
}
