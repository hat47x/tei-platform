package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// errInitHelp reports that the caller asked `tei init -h`: main.go answers it
// with the same listing the help branch writes, so the two spellings of "what
// does init read" stay one answer.
var errInitHelp = fmt.Errorf("help requested")

// workspaceTemplates are the three shapes a first workspace takes, in the order
// a reader outgrows them. The bytes are the same ones templates/<name>/ ships,
// and initTemplateMatchesShippedFiles keeps the two from drifting: a template
// that validates in the repository but not through `tei init` would hand the
// first failure to the person least able to diagnose it (#6612 C).
var workspaceTemplates = map[string][]workspaceTemplateFile{
	"minimal": {
		{Path: "tei.workspace.yaml", Content: "workspace: change-me\nformatVersion: 1\nsources:\n  - semantic\n"},
		{Path: "semantic/example.tei", Content: "namespace change_me\n\ndata Example {\n    attribute exampleId type std.identifier\n    attribute name type std.text\n}\n"},
	},
	"with-database": {
		{Path: "tei.workspace.yaml", Content: "workspace: change-me\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n  - applications\n"},
		{Path: "semantic/customer.tei", Content: "namespace change_me\n\ndata Customer {\n    attribute customerId type std.identifier\n    attribute name type std.text\n    attribute email type std.text\n}\n"},
		{Path: "databases/customer-core/database.tei", Content: "database customer_core {\n    kind relational\n    ownership managed-here\n    uses semantic change_me\n}\n"},
		{Path: "databases/customer-core/persistence/customer.tei", Content: "persist customer_core.customer {\n    database customer_core\n    semantic change_me.customer\n    table public.customers\n\n    column change_me.customer.customer_id -> customer_id storage varchar required\n    column change_me.customer.name -> name storage varchar required\n    column change_me.customer.email -> email storage varchar optional\n\n    primary-key change_me.customer.customer_id\n}\n"},
		{Path: "applications/customer-app/application.tei", Content: "application customer_app {\n    uses semantic change_me\n}\n"},
	},
	"with-plugin": {
		{Path: "tei.workspace.yaml", Content: "workspace: change-me\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n  - plugins\n  - environments\n"},
		{Path: "semantic/note.tei", Content: "namespace change_me\n\ndata Note {\n    attribute noteId type std.identifier\n    attribute body type std.text\n}\n"},
		{Path: "databases/note-core/database.tei", Content: "database note_core {\n    kind relational\n    ownership managed-here\n    uses semantic change_me\n}\n"},
		{Path: "databases/note-core/persistence/note.tei", Content: "persist note_core.note {\n    database note_core\n    semantic change_me.note\n    table public.notes\n\n    column change_me.note.note_id -> note_id storage varchar required\n    column change_me.note.body -> body storage text required\n\n    primary-key change_me.note.note_id\n}\n"},
		{Path: "plugins/note-store/1.0.0/plugin.tei", Content: "plugin change_me.note.store v1.0.0 {\n    runtime builtin\n\n    provides database-provider database.note {\n        provider postgres\n    }\n}\n"},
		{Path: "environments/development/environment.tei", Content: "environment development {\n    plugin change_me.note.store ^1\n\n    database-instance note_core.dev {\n        definition note_core\n        provider postgres\n    }\n}\n"},
	},
}

// workspaceTemplateFile is one file a template writes, at its path under the
// new workspace root.
type workspaceTemplateFile struct {
	Path    string
	Content string
}

// workspaceTemplateNames lists the template names in the order a reader
// outgrows them, so usage and error text stay stable.
func workspaceTemplateNames() []string {
	return []string{"minimal", "with-database", "with-plugin"}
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
	files, ok := workspaceTemplates[*templateName]
	if !ok {
		return fmt.Errorf("tei init: unknown template %q; known templates are %s", *templateName, strings.Join(workspaceTemplateNames(), ", "))
	}
	if _, err := os.Stat(*outDir); err == nil {
		return fmt.Errorf("tei init: %s already exists; write into a directory that does not exist yet", *outDir)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("tei init: cannot inspect %s: %w", *outDir, err)
	}
	sorted := append([]workspaceTemplateFile(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	for _, file := range sorted {
		target := filepath.Join(*outDir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("tei init: create directory for %s: %w", file.Path, err)
		}
		if err := os.WriteFile(target, []byte(file.Content), 0o644); err != nil {
			return fmt.Errorf("tei init: write %s: %w", file.Path, err)
		}
	}
	fmt.Fprintf(stdout, "wrote %d files to %s (template %s)\n", len(sorted), *outDir, *templateName)
	fmt.Fprintf(stdout, "next: tei validate -workspace %s\n", *outDir)
	fmt.Fprintf(stdout, "then rename change-me (tei.workspace.yaml) and change_me (*.tei) to your own names; templates/README.md in the repository explains the rename rules\n")
	return nil
}
