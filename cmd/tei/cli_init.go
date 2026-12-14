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
	if fs.NArg() != 0 {
		return fmt.Errorf("tei init: unexpected positional argument %q", fs.Arg(0))
	}
	if *outDir == "" {
		return fmt.Errorf("tei init: -out is required")
	}
	files, err := templates.Files(*templateName)
	if err != nil {
		return fmt.Errorf("tei init: %w", err)
	}
	// The parent may already exist; acquire the output directory itself with
	// one exclusive mkdir, rather than checking and later writing into it.
	root := filepath.Clean(*outDir)
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		return fmt.Errorf("tei init: create parent directory: %w", err)
	}
	if err := os.Mkdir(root, 0o755); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("tei init: %s already exists; write into a directory that does not exist yet", *outDir)
		}
		return fmt.Errorf("tei init: create %s: %w", *outDir, err)
	}
	// Do not delete a partially written directory: another tool may have
	// added files to it. The caller can inspect it and choose a new location.
	partial := func(err error) error {
		return fmt.Errorf("tei init: %s may be partially created; inspect it and retry at a new directory: %w", *outDir, err)
	}
	for _, file := range files {
		target := filepath.Join(root, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return partial(fmt.Errorf("create directory for %s: %w", file.Path, err))
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return partial(fmt.Errorf("create %s: %w", file.Path, err))
		}
		_, writeErr := f.Write(file.Content)
		closeErr := f.Close()
		if writeErr != nil {
			return partial(fmt.Errorf("write %s: %w", file.Path, writeErr))
		}
		if closeErr != nil {
			return partial(fmt.Errorf("close %s: %w", file.Path, closeErr))
		}
	}
	fmt.Fprintf(stdout, "wrote %d files to %s (template %s)\n", len(files), *outDir, *templateName)
	fmt.Fprintln(stdout, "next: in the new workspace directory, run tei validate -workspace .")
	fmt.Fprintf(stdout, "then rename change-me (tei.workspace.yaml) and change_me (*.tei) to your own names; templates/README.md in the repository explains the rename rules\n")
	return nil
}
