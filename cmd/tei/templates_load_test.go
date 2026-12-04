package main

import (
	"path/filepath"
	"testing"

	"tei/internal/workspace"
)

// The shipped templates are what a reader copies before they understand the
// format, so a template that does not load hands the first failure to the person
// least able to diagnose it. templates/README.md states that every template
// validates; this is the check behind that sentence.
//
// The test loads each template through the same Loader the CLI uses. It does not
// run `desired-schema` or resolve plugins: those are stated per template in its
// own README, and a failure there is about a projection, not about the template
// being loadable.
func TestShippedTemplatesLoad(t *testing.T) {
	root := filepath.Join("..", "..", "templates")
	for _, name := range []string{"minimal", "with-database", "with-plugin"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(root, name)
			loaded, err := workspace.Load(dir)
			if err != nil {
				t.Fatalf("template %s failed to load: %v", name, err)
			}
			if len(loaded.SourceRootFindings) > 0 {
				t.Fatalf("template %s has source root findings: %+v", name, loaded.SourceRootFindings)
			}
			if len(loaded.World.Semantics) == 0 {
				t.Fatalf("template %s declares no semantic namespace", name)
			}
		})
	}
}

// The templates state in their READMEs that they need no external connection and
// no credentials. A template that grew an environment or a plugin without
// saying so would make `tei validate` depend on a resolution the reader cannot
// supply. This pins the shape the READMEs describe.
func TestShippedTemplatesDeclareTheShapeTheirReadmeStates(t *testing.T) {
	root := filepath.Join("..", "..", "templates")

	minimal, err := workspace.Load(filepath.Join(root, "minimal"))
	if err != nil {
		t.Fatal(err)
	}
	if len(minimal.World.Databases) != 0 || len(minimal.World.Plugins) != 0 {
		t.Fatalf("minimal must stay semantics-only: databases=%d plugins=%d",
			len(minimal.World.Databases), len(minimal.World.Plugins))
	}

	withDatabase, err := workspace.Load(filepath.Join(root, "with-database"))
	if err != nil {
		t.Fatal(err)
	}
	if len(withDatabase.World.Databases) != 1 || len(withDatabase.World.Persistence) != 1 {
		t.Fatalf("with-database must carry one database and one mapping: databases=%d persistence=%d",
			len(withDatabase.World.Databases), len(withDatabase.World.Persistence))
	}
	if len(withDatabase.World.Environments) != 0 || len(withDatabase.World.Plugins) != 0 {
		t.Fatalf("with-database must not select a plugin: environments=%d plugins=%d",
			len(withDatabase.World.Environments), len(withDatabase.World.Plugins))
	}

	withPlugin, err := workspace.Load(filepath.Join(root, "with-plugin"))
	if err != nil {
		t.Fatal(err)
	}
	if len(withPlugin.World.Plugins) != 1 || len(withPlugin.World.Environments) != 1 {
		t.Fatalf("with-plugin must carry one plugin and one environment: plugins=%d environments=%d",
			len(withPlugin.World.Plugins), len(withPlugin.World.Environments))
	}
}
