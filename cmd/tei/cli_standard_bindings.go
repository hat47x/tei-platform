package main

import (
	"encoding/json"
	"fmt"
	"io"

	"tei/internal/standardcomponent"
	"tei/internal/workspace"
)

// runStandardBindingsCommand loads the Workspace and resolves either the
// workspace-declared standard components/bindings (the default) or the two JSON
// files named on the command line. It prints the read-only report and returns
// 0 only when every binding is resolved and there are no diagnostics.
//
// It does not select, install or invoke a plugin, does not accept meaning and
// does not grant execution authority. See internal/standardcomponent.
func runStandardBindingsCommand(workspacePath, componentsPath, bindingsPath, applicationFilter string, form, pretty bool, out io.Writer) (int, error) {
	if workspacePath == "" {
		return 0, fmt.Errorf("standard-bindings requires -workspace")
	}
	if componentsPath == "" && bindingsPath == "" {
		// The default route reads the declarations beside the Workspace.
	} else if componentsPath == "" || bindingsPath == "" {
		return 0, fmt.Errorf("standard-bindings requires both -components and -bindings, or neither to use the Workspace declarations")
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return 0, fmt.Errorf("load workspace %s: %w", workspacePath, err)
	}
	var components []standardcomponent.Component
	var bindings []standardcomponent.Binding
	if componentsPath == "" {
		components, bindings, err = workspace.ReadStandardDeclarations(loaded)
		if err != nil {
			return 0, fmt.Errorf("read workspace standard declarations: %w", err)
		}
	} else {
		components, err = standardcomponent.LoadComponentsFile(componentsPath)
		if err != nil {
			return 0, fmt.Errorf("read components %s: %w", componentsPath, err)
		}
		bindings, err = standardcomponent.LoadBindingsFile(bindingsPath)
		if err != nil {
			return 0, fmt.Errorf("read bindings %s: %w", bindingsPath, err)
		}
	}
	report, err := standardcomponent.Resolve(loaded.World, components, bindings)
	if err != nil {
		return 0, fmt.Errorf("resolve standard components: %w", err)
	}
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if pretty {
		encoder.SetIndent("", "  ")
	}
	var payload any = report
	if form {
		forms, err := standardcomponent.ResolveForms(loaded.World, components, bindings, applicationFilter)
		if err != nil {
			return 0, fmt.Errorf("resolve standard component forms: %w", err)
		}
		payload = forms
	}
	if err := encoder.Encode(payload); err != nil {
		return 0, err
	}
	if form {
		return 0, nil
	}
	for _, app := range report.Applications {
		if app.Status == standardcomponent.StatusUnresolved {
			return 1, nil
		}
	}
	if len(report.Diagnostics) != 0 {
		return 1, nil
	}
	return 0, nil
}
