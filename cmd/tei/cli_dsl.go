package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	dsl "tei/reference/tei-dsl-surface"
)

type dslFilesFlag []string

func (f *dslFilesFlag) String() string { return strings.Join(*f, ",") }
func (f *dslFilesFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

// runDslCommand exposes the read-only DSL surface reference through the product
// CLI. It parses no plugin, provider or acceptance state: it lowers a source or
// reads a Workspace with the product's own loader, and answers with the
// reference Shell's exit codes (0 satisfied/all matched, 1 not-satisfied/
// mismatch, 2 undecided, 3 refused). The reference package is a candidate, so
// this command is an observation path, not an admission path.
// verifySavedPacket reads one written -explain packet and checks its citations
// against the Workspace bytes as they are now. A packet that cites bytes the
// Workspace no longer holds is stale: the reviewer must not act on it, and the
// findings name which citations moved.
func verifySavedPacket(packetPath, workspaceRoot string, jsonOut bool, out io.Writer) (int, error) {
	data, err := os.ReadFile(packetPath)
	if err != nil {
		return 2, fmt.Errorf("read packet %s: %w", packetPath, err)
	}
	var packet dsl.Explanation
	if err := json.Unmarshal(data, &packet); err != nil {
		return 2, fmt.Errorf("decode packet %s: %w", packetPath, err)
	}
	if !packet.HasIndexedCitations() {
		return 2, fmt.Errorf("packet %s has no indexed citations to verify", packetPath)
	}
	findings := packet.VerifyProvenance(dslWorkspaceReader(workspaceRoot))
	if len(findings) == 0 {
		if !jsonOut {
			fmt.Fprintln(out, "\nProvenance: every citation matches the bytes it cites.")
		}
		return 0, nil
	}
	if jsonOut {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(findings); err != nil {
			return 3, err
		}
		return 1, nil
	}
	fmt.Fprintf(out, "\n## Provenance findings\n\n| artifact | subject | code | message |\n| --- | --- | --- | --- |\n")
	for _, finding := range findings {
		fmt.Fprintf(out, "| %s | `%s:%s` | `%s` | %s |\n",
			finding.ArtifactPath, finding.SubjectKind, finding.SubjectID, finding.Code, finding.Message)
	}
	return 1, nil
}

// dslWorkspaceReader returns a reader that opens the artifacts a -workspace
// packet cites. The paths the Source Index records are workspace-relative; one
// that is absolute or escapes the root is refused rather than read, so a
// citation pointing outside the Workspace is a finding and not a licence to
// follow it.
func dslWorkspaceReader(root string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		clean := strings.ReplaceAll(strings.TrimSpace(path), "\\", "/")
		if clean == "" || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || clean == ".." || filepath.IsAbs(filepath.FromSlash(clean)) {
			return nil, fmt.Errorf("artifact path %q is not workspace-relative", path)
		}
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(clean)))
	}
}

func writeDslExplanation(out io.Writer, packet dsl.Explanation, jsonOut bool) error {
	if jsonOut {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(packet)
	}
	_, err := fmt.Fprint(out, packet.Markdown())
	return err
}

func exampleRoleDeclarations(roles []dsl.RoleBinding) []dsl.ExplainedDeclaration {
	var out []dsl.ExplainedDeclaration
	for _, role := range roles {
		if role.Role != dsl.RoleExample {
			continue
		}
		positionSource := "reader"
		if role.Source.Origin != "" {
			positionSource = role.Source.Origin
		}
		out = append(out, dsl.ExplainedDeclaration{
			File: role.Source.File, Subject: role.Subject, Role: role.Role,
			Line: role.Source.Line, Col: role.Source.Col, PositionSource: positionSource,
			Keys: append([]string(nil), role.Keys...),
			Citation: dsl.SourceCitation{
				SubjectKind: "semantic-data", SubjectID: role.Subject,
			},
		})
	}
	return out
}

func runDslCommand(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("dsl", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var files dslFilesFlag
	fs.Var(&files, "file", "surface source to load (repeatable)")
	workspaceRoot := fs.String("workspace", "", "read a product Workspace with workspace.Load instead of -file")
	namespace := fs.String("namespace", "", "semantic namespace to project when -workspace is used")
	rowsPath := fs.String("rows", "", "row-set JSON file")
	decide := fs.String("decide", "", "canonical rule id to decide")
	jsonOut := fs.Bool("json", false, "write the decision as JSON")
	scriptPath := fs.String("script", "", "script file of :commands; absent reads standard input")
	project := fs.Bool("project", false, "write operators and rules as tei.authoring/v1 Markdown and exit")
	projectNative := fs.Bool("project-native", false, "write types and data as the native .tei grammar and exit")
	projectExamples := fs.Bool("project-examples", false, "write example tables as tei: example Markdown and exit")
	checkProjectability := fs.Bool("check-projectability", false, "list declarations the product rule-authoring surface would refuse and exit")
	explain := fs.Bool("explain", false, "print the comprehension packet: reader forms, rules, types, macro provenance and diagnostics; exits before -decide/-project")
	verifyProvenance := fs.Bool("verify", false, "with -explain on a -workspace load: check every citation against the Workspace bytes and report stale ones")
	packetPath := fs.String("packet", "", "verify a written -explain packet (JSON) against the Workspace bytes instead of a fresh one")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprint(out, dslUsageText())
			return 0, nil
		}
		return 2, err
	}
	if fs.NArg() > 0 {
		return 2, fmt.Errorf("dsl takes no positional argument, got %q", fs.Arg(0))
	}

	var ws *dsl.Workspace
	var authoredForms []dsl.Form
	var err error
	if *workspaceRoot != "" {
		ws, err = dsl.LoadWorkspace(*workspaceRoot, *namespace)
	} else {
		if len(files) == 0 {
			return 2, fmt.Errorf("dsl needs -file or -workspace")
		}
		var forms []dsl.Form
		var tables []dsl.ExampleTable
		for _, path := range files {
			b, readErr := os.ReadFile(path)
			if readErr != nil {
				return 2, readErr
			}
			var parsed []dsl.Form
			if strings.HasSuffix(path, ".md") {
				parsed, readErr = dsl.ReadMarkdownFile(path, string(b))
				if readErr == nil {
					var ex []dsl.ExampleTable
					ex, readErr = dsl.ReadExamplesFile(path, string(b))
					tables = append(tables, ex...)
				}
			} else {
				parsed, readErr = dsl.ReadFile(path, b)
			}
			if readErr != nil {
				if !*explain || (*verifyProvenance && *packetPath != "") {
					return 2, fmt.Errorf("%s: %w", path, readErr)
				}
				// Only show forms from the refused file; positions from prior
				// inputs would otherwise look relative to this file as well.
				packet := dsl.ExplainReadResult(parsed, readErr)
				for i := range packet.Diagnostics {
					packet.Diagnostics[i].File = path
				}
				if err := writeDslExplanation(out, packet, *jsonOut); err != nil {
					return 3, err
				}
				return 1, nil
			}
			forms = append(forms, parsed...)
			authoredForms = append(authoredForms, parsed...)
		}
		ws, err = dsl.Lower(forms)
		if err == nil {
			ws.AttachExamples(tables)
		}
	}
	// A written packet is verified against the Workspace as it is now: this is
	// the state a reviewer is actually in, because a packet saved yesterday
	// cites bytes that may have changed since. The CLI re-reading both sides on
	// every run cannot observe that, so the packet is read from its file and
	// only the Workspace bytes are read fresh.
	if *verifyProvenance && *packetPath != "" {
		if !*explain {
			return 2, fmt.Errorf("-packet needs -explain, because it is an -explain packet")
		}
		if *workspaceRoot == "" {
			return 2, fmt.Errorf("-packet needs -workspace, whose bytes the packet's citations are checked against")
		}
		return verifySavedPacket(*packetPath, *workspaceRoot, *jsonOut, out)
	}

	if *explain {
		// Observation only: the packet is a review aid, not an admission path.
		// A refused source is still explained, because the packet is how the
		// author finds the refusal. The -file path keeps the authored forms;
		// a -workspace load explains its lowered view.
		var packet dsl.Explanation
		if *workspaceRoot == "" {
			// Explain the authored forms to preserve macro call provenance. Add
			// the attached example roles from the already-lowered file Workspace;
			// their navigation position is separate from the meaning digest.
			packet = dsl.ExplainForms(authoredForms)
			if ws != nil {
				packet.Declarations = append(packet.Declarations, exampleRoleDeclarations(ws.Roles)...)
			}
			sort.SliceStable(packet.Declarations, func(i, j int) bool {
				if packet.Declarations[i].Line != packet.Declarations[j].Line {
					return packet.Declarations[i].Line < packet.Declarations[j].Line
				}
				if packet.Declarations[i].Col != packet.Declarations[j].Col {
					return packet.Declarations[i].Col < packet.Declarations[j].Col
				}
				return packet.Declarations[i].Subject < packet.Declarations[j].Subject
			})
		} else {
			if err != nil {
				return 3, err
			}
			packet = dsl.ExplainWorkspace(ws)
		}
		if err := writeDslExplanation(out, packet, *jsonOut); err != nil {
			return 3, err
		}
		if len(packet.Diagnostics) > 0 {
			return 1, nil
		}
		// -verify checks the packet's citations against the Workspace bytes.
		// It is only meaningful on a packet whose positions come from the
		// Source Index, which is the -workspace path.
		if *verifyProvenance {
			if len(authoredForms) > 0 {
				return 2, fmt.Errorf("-verify needs a packet whose positions come from the Source Index; -file reads the source itself")
			}
			root := ""
			if *workspaceRoot != "" {
				root = *workspaceRoot
			} else {
				root = ws.Root
			}
			if root == "" {
				return 2, fmt.Errorf("-verify needs the Workspace directory; pass -workspace")
			}
			if !packet.HasIndexedCitations() {
				return 2, fmt.Errorf("-verify: no indexed citations to verify")
			}
			findings := packet.VerifyProvenance(dslWorkspaceReader(root))
			if len(findings) == 0 {
				if !*jsonOut {
					fmt.Fprintln(out, "\nProvenance: every citation matches the bytes it cites.")
				}
				return 0, nil
			}
			if *jsonOut {
				encoder := json.NewEncoder(out)
				encoder.SetIndent("", "  ")
				if err := encoder.Encode(findings); err != nil {
					return 3, err
				}
				return 1, nil
			}
			fmt.Fprintf(out, "\n## Provenance findings\n\n| artifact | subject | code | message |\n| --- | --- | --- | --- |\n")
			for _, finding := range findings {
				fmt.Fprintf(out, "| %s | `%s:%s` | `%s` | %s |\n",
					finding.ArtifactPath, finding.SubjectKind, finding.SubjectID, finding.Code, finding.Message)
			}
			return 1, nil
		}
		return 0, nil
	}

	if err != nil {
		return 3, err
	}

	if *checkProjectability {
		// Observation only: the reference accepts these declarations, but the
		// product surface would refuse them (D5/D6 in the acceptance brief).
		boundaries := dsl.ProjectabilityBoundaries(ws)
		for _, d := range boundaries {
			fmt.Fprintf(out, "product boundary %s: %s\n", d.Code, d.Message)
		}
		if len(boundaries) > 0 {
			return 1, nil
		}
		fmt.Fprintln(out, "ok projectability")
		return 0, nil
	}

	sh := &dsl.Shell{Workspace: ws, Out: out, Rows: dsl.Rows{}}
	if *projectNative {
		text, err := dsl.ProjectNativeTEI(ws)
		if err != nil {
			return 3, err
		}
		fmt.Fprint(out, text)
		return 0, nil
	}
	if *projectExamples {
		var tables []dsl.ExampleTable
		for _, path := range files {
			if !strings.HasSuffix(path, ".md") {
				continue
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return 2, err
			}
			parsed, err := dsl.ReadExamplesFile(path, string(b))
			if err != nil {
				return 3, err
			}
			tables = append(tables, parsed...)
		}
		if len(tables) == 0 {
			return 2, fmt.Errorf("dsl -project-examples needs a Markdown source with example tables")
		}
		text, err := dsl.ProjectExamples(ws, tables)
		if err != nil {
			return 3, err
		}
		fmt.Fprint(out, text)
		return 0, nil
	}
	if *project {
		text, err := dsl.ProjectMarkdown(ws)
		if err != nil {
			return 3, err
		}
		fmt.Fprint(out, text)
		return 0, nil
	}
	if *rowsPath != "" {
		rows, err := dsl.LoadRowsFile(*rowsPath)
		if err != nil {
			return 2, err
		}
		sh.Rows = rows
	}
	if *decide != "" {
		decision, err := ws.Decide(*decide, sh.Rows)
		if err != nil {
			return 3, err
		}
		if *jsonOut {
			b, err := json.Marshal(decision)
			if err != nil {
				return 3, err
			}
			fmt.Fprintln(out, string(b))
		} else {
			fmt.Fprintf(out, "%s %s %s %s\n", decision.Rule, decision.State, decision.Reason, decision.Coverage)
		}
		switch decision.State {
		case dsl.StateSatisfied:
			return 0, nil
		case dsl.StateNotSatisfied:
			return 1, nil
		default:
			return 2, nil
		}
	}
	if *scriptPath == "" {
		code, err := sh.Run(os.Stdin)
		return int(code), err
	}
	b, err := os.ReadFile(*scriptPath)
	if err != nil {
		return 2, err
	}
	code, err := sh.RunScript(string(b))
	return int(code), err
}

func dslUsageText() string {
	return "usage: tei dsl [options]\n" +
		"  -file string\n    \tsurface source to load (repeatable)\n" +
		"  -workspace string\n    \tread a product Workspace with workspace.Load instead of -file\n" +
		"  -namespace string\n    \tsemantic namespace to project when -workspace is used\n" +
		"  -rows string\n    \trow-set JSON file\n" +
		"  -decide string\n    \tcanonical rule id to decide\n" +
		"  -json\n    \twrite the decision as JSON\n" +
		"  -script string\n    \tfile of :commands; absent reads standard input\n" +
		"  -project\n    \twrite operators and rules as tei.authoring/v1 Markdown and exit\n" +
		"  -project-native\n    \twrite types and data as the native .tei grammar and exit\n  -check-projectability\n    \tlist declarations the product surface would refuse and exit (0 clean, 1 boundaries)\n  -project-examples\n    \twrite example tables as tei: example Markdown and exit\n"
}
