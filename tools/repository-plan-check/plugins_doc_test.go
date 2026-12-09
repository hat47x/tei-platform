package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every plugin command the CLI advertises must be named in docs/plugins.md, so
// a reader who reads the document finds every entry the product publishes.
// Measured on 2026-12-06: four plugin commands were advertised but not named
// (plugin-lock, plugin-runtime-plan, plugin-inventory,
// plugin-package-materialize), and the document's own introduction says it
// describes the plugin surface.
//
// The expectation is a statement about the document, not about the commands:
// the names come from the catalogue the product builds, and the document has
// to carry each of them. A command added without a paragraph makes the
// document quietly smaller than the product.
func TestPluginsDocNamesEveryAdvertisedPluginCommand(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "plugins.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(doc)

	catalogue, err := os.ReadFile(filepath.Join("..", "..", "cmd", "tei", "cli_contract.go"))
	if err != nil {
		t.Fatal(err)
	}
	// The migrated rows are declared once in cli_command_decl.go and published
	// through <name>CommandDecl.record(); scan that file too.
	declaration, declErr := os.ReadFile(filepath.Join("..", "..", "cmd", "tei", "cli_command_decl.go"))
	if declErr == nil {
		catalogue = append(catalogue, []byte("\n")...)
		catalogue = append(catalogue, declaration...)
	}

	advertised := map[string]bool{}
	for _, line := range strings.Split(string(catalogue), "\n") {
		// The command table states each command as `Name: "..."`, and the
		// declaration file states each migrated command the same way.
		if !strings.Contains(line, "Name: \"") {
			continue
		}
		start := strings.Index(line, "Name: \"")
		rest := line[start+len("Name: \""):]
		end := strings.Index(rest, "\"")
		if end < 0 {
			continue
		}
		name := rest[:end]
		if strings.HasPrefix(name, "plugin-") {
			advertised[name] = true
		}
	}
	if len(advertised) == 0 {
		t.Fatal("no plugin commands were read from the command table; the check would be vacuous")
	}

	for name := range advertised {
		if !strings.Contains(text, name) {
			t.Errorf("the plugin document does not name the advertised command %q; a reader would not find it", name)
		}
	}
}
