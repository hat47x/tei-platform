package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tei/templates"
)

// errInitHelp reports that the caller asked `tei init -h`: main.go answers it
// with the same listing the help branch writes, so the two spellings of "what
// does init read" stay one answer.
var errInitHelp = fmt.Errorf("help requested")

// workspaceTemplateNames lists the template names in the order a reader
// outgrows them, so usage and error text stay stable. The names and the bytes
// live in the templates package, which embeds templates/<name>/ (#6612 C).
func workspaceTemplateNames() []string {
	return templates.Names()
}

// runInitCommand writes one workspace template into a new directory. It refuses
// to write into an existing directory: a first `tei init` that silently merged
// into someone's project would be the exact accident the command exists to
// prevent. The command is write-only and offline — it contacts no database, no
// network and no registry, and it does not run validate itself; the caller
// validates with `tei validate -workspace <out>` (#6612 C).
func runInitCommand(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	templateName := fs.String("template", "minimal", "workspace template: minimal|with-database|with-plugin")
	outDir := fs.String("out", "", "directory to create; it must not exist yet")
	if err := fs.Parse(args); err != nil {
		// `-h` asks this command to explain itself, not to fail: the listing is
		// the same one the dedicated branch in cli_commands.go answers with, so
		// the two stay one answer rather than a help text and an error.
		if err == flag.ErrHelp {
			return errInitHelp
		}
		return fmt.Errorf("tei init: %w", err)
	}
	if *outDir == "" {
		return fmt.Errorf("tei init: -out is required")
	}
	files, err := templates.Files(*templateName)
	if err != nil {
		return fmt.Errorf("tei init: %w", err)
	}
	if _, err := os.Stat(*outDir); err == nil {
		return fmt.Errorf("tei init: %s already exists; write into a directory that does not exist yet", *outDir)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("tei init: cannot inspect %s: %w", *outDir, err)
	}
	for _, file := range files {
		target := filepath.Join(*outDir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("tei init: create directory for %s: %w", file.Path, err)
		}
		if err := os.WriteFile(target, file.Content, 0o644); err != nil {
			return fmt.Errorf("tei init: write %s: %w", file.Path, err)
		}
	}
	fmt.Fprintf(stdout, "wrote %d files to %s (template %s)\n", len(files), *outDir, *templateName)
	fmt.Fprintf(stdout, "next: tei validate -workspace %s\n", *outDir)
	fmt.Fprintf(stdout, "then rename change-me (tei.workspace.yaml) and change_me (*.tei) to your own names; templates/README.md in the repository explains the rename rules\n")
	return nil
}
