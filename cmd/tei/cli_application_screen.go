package main

import (
	"encoding/json"
	"fmt"
	"os"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// runApplicationScreenCommand prints the screen composition of one application:
// which operations are placed on which screen, and how the screens connect.
// It is a consumer of the operation contracts, so a screen carries nothing the
// contracts do not state.
func runApplicationScreenCommand(workspacePath, applicationID, format, outPath, commandBase string) error {
	if workspacePath == "" {
		return fmt.Errorf("application-screen requires -workspace")
	}
	if applicationID == "" {
		return fmt.Errorf("application-screen requires -application")
	}
	switch format {
	case "", "json", "text", "html":
	default:
		return fmt.Errorf("application-screen -format supports json, text or html, not %q", format)
	}
	// CLI arguments are untrusted. MustCanonicalID would panic for a typo and
	// turn an input rejection into a process crash. Refuse it before I/O.
	application, err := core.ParseCanonicalID(applicationID)
	if err != nil {
		return fmt.Errorf("application-screen -application: %w", err)
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	screen, err := operations.BuildApplicationScreen(loaded.World, application)
	if err != nil {
		return err
	}
	if format == "text" {
		return writeApplicationScreenText(screen)
	}
	if format == "html" {
		// The base is the deployment's promise of an address, not a claim that
		// the endpoint exists: the document keeps the authority limit either way.
		markup := operations.WithCommandBase(operations.BuildScreenMarkup(screen), commandBase)
		if outPath == "" {
			return writeApplicationScreenHTML(markup)
		}
		return writeApplicationScreenHTMLFile(markup, outPath)
	}
	if outPath == "" {
		writeJSON(screen)
		return nil
	}
	encoded, err := json.MarshalIndent(screen, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}

// writeApplicationScreenText is the readable form: one line per screen, one line
// per placed operation, one line per transition, and the unplaced operations.
func writeApplicationScreenText(screen operations.ApplicationScreen) error {
	for _, dataScreen := range screen.Screens {
		if _, err := fmt.Fprintf(os.Stdout, "%s\t%s\t%s\n", dataScreen.Target, dataScreen.Kind, dataScreen.Title); err != nil {
			return err
		}
		for _, operation := range dataScreen.Operations {
			binding := operation.Binding
			if binding == "" {
				binding = "-"
			}
			if _, err := fmt.Fprintf(os.Stdout, "  %s\t%s\t%s\n", operation.Kind, operation.ID, binding); err != nil {
				return err
			}
		}
	}
	for _, transition := range screen.Navigation {
		if _, err := fmt.Fprintf(os.Stdout, "->\t%s\t%s\t%s\n", transition.From, transition.To, transition.Kind); err != nil {
			return err
		}
	}
	for _, gap := range screen.Unplaced {
		if _, err := fmt.Fprintf(os.Stdout, "unplaced\t%s\t%s\t%s\n", gap.Operation, gap.Kind, gap.Reason); err != nil {
			return err
		}
	}
	return nil
}
