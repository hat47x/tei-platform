package workspace_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// copyExample copies examples/first-plugin into a temporary directory so a test
// can change one thing without touching the shipped example.
func copyExample(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "examples", "first-plugin")
	dst := t.TempDir()
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// rewrite replaces one occurrence of old with new in rel, failing if the text is
// not there: a silent no-op edit would make the negative case pass for the wrong
// reason.
func rewrite(t *testing.T, root, rel, old, new string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, old) {
		t.Fatalf("%s does not contain %q, so the negative case cannot be set up", rel, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFirstPluginExampleLoads checks the structural claim examples/first-plugin
// makes: the shipped workspace loads, and the plugin and the environment that
// selects it both reach the model.
//
// It does not claim the example's README steps or its refusal cases: those are
// stated for the CLI in the README, and this test is the Load-level control that
// keeps the example from rotting into a directory the Loader no longer reads.
func TestFirstPluginExampleLoads(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "first-plugin")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the shipped example failed to load: %v", err)
	}
	if len(loaded.SourceRootFindings) > 0 {
		t.Fatalf("the shipped example has source root findings: %+v", loaded.SourceRootFindings)
	}
	if got := len(loaded.World.Plugins); got != 1 {
		t.Fatalf("plugins = %d, want 1", got)
	}
	if got := len(loaded.World.Environments); got != 1 {
		t.Fatalf("environments = %d, want 1", got)
	}
	if id := string(loaded.World.Plugins[0].ID); id != "tei.memo.store" {
		t.Fatalf("plugin id = %q, want tei.memo.store", id)
	}
	if id := string(loaded.World.Environments[0].ID); id != "development" {
		t.Fatalf("environment = %q, want development", id)
	}
}

// TestFirstPluginExampleKeepsTheVersionDirectoryOptional pins the claim in step
// 6 of the example's README: the version directory is not required, and a
// plugin.tei directly under plugins/<name>/ is still read.
func TestFirstPluginExampleKeepsTheVersionDirectoryOptional(t *testing.T) {
	root := copyExample(t)
	from := filepath.Join(root, "plugins", "tei-memo-store", "1.0.0", "plugin.tei")
	to := filepath.Join(root, "plugins", "tei-memo-store", "plugin.tei")
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(from); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("a plugin.tei without a version directory failed to load: %v", err)
	}
	if got := len(loaded.World.Plugins); got != 1 {
		t.Fatalf("plugins = %d, want 1", got)
	}
}

// TestFirstPluginExampleReportsAPluginThatNoLoaderReads pins the claim in step 6
// of the example's README: a .tei file under plugins/ that is not named
// plugin.tei is managed but never read, and is reported.
func TestFirstPluginExampleReportsAPluginThatNoLoaderReads(t *testing.T) {
	root := copyExample(t)
	from := filepath.Join(root, "plugins", "tei-memo-store", "1.0.0", "plugin.tei")
	to := filepath.Join(root, "plugins", "tei-memo-store", "1.0.0", "notes.tei")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("an unread plugin file made Load fail: %v", err)
	}
	if got := len(loaded.World.Plugins); got != 0 {
		t.Fatalf("plugins = %d, want 0: a file not named plugin.tei was read", got)
	}
	var reported bool
	for _, f := range loaded.SourceRootFindings {
		if f.File == "plugins/tei-memo-store/1.0.0/notes.tei" {
			reported = true
		}
	}
	if !reported {
		t.Fatalf("the unread plugin file was not reported: %+v", loaded.SourceRootFindings)
	}
}
