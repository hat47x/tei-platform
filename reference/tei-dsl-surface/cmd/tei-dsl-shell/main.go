// Command tei-dsl-shell runs the read-only TEI DSL surface reference.
//
// It loads one or more surface files, optionally one row set, and then either
// decides a rule or runs a script of read-only commands. It is a reference
// entry point, not the product CLI: no workspace is resolved, no acceptance is
// recorded, and no provider is called.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	dsl "tei/reference/tei-dsl-surface"
)

type filesFlag []string

func (f *filesFlag) String() string { return strings.Join(*f, ",") }
func (f *filesFlag) Set(v string) error {
	*f = append(*f, v)
	return nil
}

func main() {
	var files filesFlag
	flag.Var(&files, "file", "surface source to load (repeatable)")
	rowsPath := flag.String("rows", "", "row-set JSON file")
	decide := flag.String("decide", "", "canonical rule id to decide")
	jsonOut := flag.Bool("json", false, "write the decision as JSON")
	scriptPath := flag.String("script", "", "script file of :commands; '-' reads standard input")
	project := flag.Bool("project", false, "write the lowered operators and rules as tei.authoring/v1 Markdown and exit")
	projectNative := flag.Bool("project-native", false, "write types and data as the native .tei grammar and exit")
	projectExamples := flag.Bool("project-examples", false, "write example tables as tei: example Markdown and exit")
	workspaceRoot := flag.String("workspace", "", "read a product Workspace with workspace.Load instead of -file")
	namespace := flag.String("namespace", "", "semantic namespace to project when -workspace is used")
	flag.Parse()

	var ws *dsl.Workspace
	var examples []dsl.ExampleTable
	var err error
	if *workspaceRoot != "" {
		ws, err = dsl.LoadWorkspace(*workspaceRoot, *namespace)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
			os.Exit(2)
		}
	} else {
		if len(files) == 0 {
			fmt.Fprintln(os.Stderr, "dsl-shell: -file or -workspace is required")
			os.Exit(2)
		}
		forms, parsedExamples, readErr := readAll(files)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", readErr)
			os.Exit(2)
		}
		ws, err = dsl.Lower(forms)
		if err == nil {
			examples = parsedExamples
			ws.AttachExamples(examples)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
			os.Exit(2)
		}
	}

	sh := &dsl.Shell{Workspace: ws, Out: os.Stdout}
	if *projectNative {
		tei, err := dsl.ProjectNativeTEI(ws)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
			os.Exit(3)
		}
		fmt.Print(tei)
		os.Exit(0)
	}
	if *projectExamples {
		if len(examples) == 0 {
			fmt.Fprintln(os.Stderr, "dsl-shell: no example tables in the Markdown sources")
			os.Exit(2)
		}
		md, err := dsl.ProjectExamples(ws, examples)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
			os.Exit(3)
		}
		fmt.Print(md)
		os.Exit(0)
	}
	if *project {
		md, err := dsl.ProjectMarkdown(ws)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
			os.Exit(3)
		}
		fmt.Print(md)
		os.Exit(0)
	}
	if *rowsPath != "" {
		rows, err := dsl.LoadRowsFile(*rowsPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
			os.Exit(2)
		}
		sh.Rows = rows
	}

	if *decide != "" {
		d, err := ws.Decide(*decide, sh.Rows)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
			os.Exit(3)
		}
		if *jsonOut {
			b, err := json.Marshal(d)
			if err != nil {
				fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
				os.Exit(3)
			}
			fmt.Println(string(b))
		} else {
			fmt.Printf("%s %s %s %s\n", d.Rule, d.State, d.Reason, d.Coverage)
		}
		switch d.State {
		case dsl.StateSatisfied:
			os.Exit(0)
		case dsl.StateNotSatisfied:
			os.Exit(1)
		default:
			os.Exit(2)
		}
	}

	var exit dsl.ShellExit
	if *scriptPath == "" || *scriptPath == "-" {
		// No script file: a session. A refused command is reported and the
		// session continues; :quit or EOF ends it.
		exit, err = sh.Run(os.Stdin)
	} else {
		var b []byte
		b, err = os.ReadFile(*scriptPath)
		if err == nil {
			exit, err = sh.RunScript(string(b))
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "dsl-shell: %v\n", err)
		os.Exit(3)
	}
	os.Exit(int(exit))
}

func readAll(paths []string) ([]dsl.Form, []dsl.ExampleTable, error) {
	var forms []dsl.Form
	var tables []dsl.ExampleTable
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		var f []dsl.Form
		if strings.HasSuffix(path, ".md") {
			// A Markdown source is read through the product's own region
			// scanner; its example tables travel with it as data.
			f, err = dsl.ReadMarkdown(string(b))
			if err == nil {
				var ex []dsl.ExampleTable
				ex, err = dsl.ReadExamplesFile(path, string(b))
				tables = append(tables, ex...)
			}
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", path, err)
			}
		} else {
			f, err = dsl.Read(b)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", path, err)
			}
		}
		forms = append(forms, f...)
	}
	return forms, tables, nil
}
