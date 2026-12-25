// Command reference-standard-component-binding reads one Workspace, one
// standard-component catalogue and one application binding declaration, then
// prints the read-only binding report.
//
// It is a design-time reference. It does not select, install or invoke a
// plugin, does not accept the semantic meaning of either declaration, and does
// not grant execution authority.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"tei/internal/standardcomponent"
	"tei/internal/workspace"
)

const (
	exitResolved   = 0
	exitUnresolved = 1
	exitUsage      = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is separated from main so a test can fix the flags, the report and the
// exit codes without spawning a process.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("reference-standard-component-binding", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: reference-standard-component-binding -workspace <dir> -components <json> -bindings <json> [-pretty=true]")
		fs.PrintDefaults()
	}
	var (
		workspacePath  string
		componentsPath string
		bindingsPath   string
		pretty         bool
	)
	fs.StringVar(&workspacePath, "workspace", "", "Workspace directory to load")
	fs.StringVar(&componentsPath, "components", "", "JSON file holding a []standardcomponent.Component")
	fs.StringVar(&bindingsPath, "bindings", "", "JSON file holding a []standardcomponent.Binding")
	fs.BoolVar(&pretty, "pretty", true, "indent the JSON report")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if workspacePath == "" || componentsPath == "" || bindingsPath == "" {
		fmt.Fprintln(stderr, "workspace, components and bindings are all required")
		fs.Usage()
		return exitUsage
	}

	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		fmt.Fprintf(stderr, "load workspace %s: %v\n", workspacePath, err)
		return exitUsage
	}
	components, err := standardcomponent.LoadComponentsFile(componentsPath)
	if err != nil {
		fmt.Fprintf(stderr, "read components %s: %v\n", componentsPath, err)
		return exitUsage
	}
	bindings, err := standardcomponent.LoadBindingsFile(bindingsPath)
	if err != nil {
		fmt.Fprintf(stderr, "read bindings %s: %v\n", bindingsPath, err)
		return exitUsage
	}

	report, err := standardcomponent.Resolve(loaded.World, components, bindings)
	if err != nil {
		fmt.Fprintf(stderr, "resolve: %v\n", err)
		return exitUsage
	}
	if err := writeReport(stdout, report, pretty); err != nil {
		fmt.Fprintf(stderr, "write report: %v\n", err)
		return exitUsage
	}
	if resolved(report) {
		return exitResolved
	}
	return exitUnresolved
}

func resolved(report standardcomponent.Report) bool {
	if len(report.Diagnostics) != 0 {
		return false
	}
	for _, app := range report.Applications {
		if app.Status == standardcomponent.StatusUnresolved {
			return false
		}
	}
	return true
}

func writeReport(stdout io.Writer, report standardcomponent.Report, pretty bool) error {
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	if pretty {
		encoder.SetIndent("", "  ")
	}
	return encoder.Encode(report)
}
