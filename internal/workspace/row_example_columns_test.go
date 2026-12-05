//go:build !tei_repair_only

package workspace_test

import (
	"strconv"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// A row example table states one column per declared input, and each direction of
// that rule has its own diagnostic. Neither diagnostic had a test: the messages
// "has no column for it" and "a row example column is one of its input names"
// appeared only in the loader.
//
// Measured with the shipped CLI before writing this test:
//
//	declare value/low/high, table has `value` only
//	  -> operator sales.every_within declares input "low", but this row example
//	     has no column for it
//	  -> ... declares input "high", but this row example has no column for it
//	declare value/low/high, table has an extra `limit` column
//	  -> operator ... declares no input named "limit"; a row example column is
//	     one of its input names
//
// Both refuse at Load, and both name the input. One direction must not be
// reported as the other.
func TestRuleAuthoringRowExampleColumnsMatchDeclaredInputs(t *testing.T) {
	const declaration = "namespace sales\n" +
		"operator sales.every_within:\n" +
		"  takes value: number of each row\n" +
		"  takes low: number\n" +
		"  takes high: number\n" +
		"  refutes on some rows\n"

	table := func(header, row string) string {
		cells := strings.Count(header, "|") + 1
		delimiter := strings.TrimSuffix(strings.Repeat("| --- ", cells), " ")
		return "```tei\n" + declaration + "```\n\n" +
			"<!-- tei: cases of sales.every_within expecting satisfied -->\n" +
			"| " + header + " |\n" +
			delimiter + "|\n" +
			"| " + row + " |\n"
	}

	for _, tc := range []struct {
		name       string
		body       string
		wants      []string
		unexpected string
	}{
		// Load is all-or-nothing and reports the first problem in the source,
		// so each missing input gets its own case. The CLI prints both because
		// its loader collects within a region; Load returns one.
		{
			name:       "declared input low has no column",
			body:       table("value | high", "2 | 10"),
			wants:      []string{`declares input "low"`},
			unexpected: `declares no input named`,
		},
		{
			name:       "declared input high has no column",
			body:       table("value | low", "2 | 0"),
			wants:      []string{`declares input "high"`},
			unexpected: `declares no input named`,
		},
		{
			name:       "column names no declared input",
			body:       table("value | low | high | limit", "2 | 0 | 10 | 5"),
			wants:      []string{`declares no input named "limit"`},
			unexpected: `has no column for it`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeProbeWorkspaceFile(t, root, "tei.workspace.yaml",
				"workspace: probe\nformatVersion: 1\nsources:\n  - semantic\n"+
					"languages:\n  - tei.authoring/v1\n"+
					"implementations:\n  - operator: sales.every_within\n"+
					"    use: tei.number.every-within\n")
			writeProbeWorkspaceFile(t, root, "semantic/probe.tei.md", tc.body)

			_, err := workspace.Load(root)
			if err == nil {
				t.Fatalf("%s was accepted at Load", tc.name)
			}
			for _, want := range tc.wants {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("the refusal does not say %q: %v", want, err)
				}
			}
			// The diagnostic points into the source, not at the file start.
			// Matching only "probe.tei.md:" would accept 1:1, which is what the
			// comment above rules out, so the line is checked to be past the
			// first line of the fenced block.
			position := sourcePositionOf(err.Error())
			if position == "" {
				t.Fatalf("the refusal carries no source position: %v", err)
			}
			// A dropped span renders as 0:0 or 1:1; both say "no real position",
			// and the offending table is never on the first line of the file.
			line, _ := strconv.Atoi(strings.Split(position, ":")[0])
			if line <= 1 {
				t.Fatalf("the refusal points at %s, not at the offending table: %v", position, err)
			}
			// One direction must not be reported as the other, judged by which
			// sentence the loader chose rather than by word overlap.
			if tc.unexpected != "" && strings.Contains(err.Error(), tc.unexpected) {
				t.Fatalf("the wrong diagnostic was chosen: %v", err)
			}
		})
	}
}

// sourcePositionOf returns the "line:col" the loader rendered, or "".
//
// The loader renders "<path>:<line>:<col>: <message>". The path can itself hold
// colons (a Windows drive) and spaces, so the position is taken from the END of
// the prefix: the two integer groups immediately before the ": " that begins the
// message.
func sourcePositionOf(message string) string {
	index := strings.Index(message, ": ")
	if index < 0 {
		return ""
	}
	prefix := message[:index]
	last := strings.LastIndex(prefix, ":")
	if last < 0 {
		return ""
	}
	col := prefix[last+1:]
	if _, err := strconv.Atoi(col); err != nil {
		return ""
	}
	prev := strings.LastIndex(prefix[:last], ":")
	if prev < 0 {
		return ""
	}
	line := prefix[prev+1 : last]
	if _, err := strconv.Atoi(line); err != nil {
		return ""
	}
	return line + ":" + col
}
