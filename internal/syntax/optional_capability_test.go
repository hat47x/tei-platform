package syntax

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/plugin"
)

// mustParsePlugin parses a plugin declaration or fails the test.
func mustParsePlugin(t *testing.T, source string) plugin.Definition {
	t.Helper()
	definition, err := NewParser(source).ParsePlugin()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return definition
}

func mustID(t *testing.T, id string) core.CanonicalID {
	t.Helper()
	parsed, err := core.ParseCanonicalID(id)
	if err != nil {
		t.Fatalf("id %q: %v", id, err)
	}
	return parsed
}

// `optional` marks a need the package can run without. It changes what the
// resolver does with the requirement, not how the requirement is read, so the
// parser only records the flag.
func TestOptionalCapabilityRequirementIsParsed(t *testing.T) {
	definition := mustParsePlugin(t, `plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires capability optional database-provider database.any
    requires capability observation-provider observation.required
}
`)
	if len(definition.RequiresCapabilities) != 2 {
		t.Fatalf("requiresCapabilities = %+v", definition.RequiresCapabilities)
	}
	optional := definition.RequiresCapabilities[0]
	if !optional.Optional {
		t.Fatalf("optional flag lost: %+v", optional)
	}
	if optional.Kind != plugin.CapabilityDatabaseProvider {
		t.Fatalf("kind = %q", optional.Kind)
	}
	if optional.ID != mustID(t, "database.any") {
		t.Fatalf("id = %q", optional.ID)
	}
	required := definition.RequiresCapabilities[1]
	if required.Optional {
		t.Fatalf("a requirement without the flag must not be optional: %+v", required)
	}
}

// `optional` cannot be attached to a plugin-id requirement: the two forms stay
// apart in the model, and an optional plugin-id dependency has no meaning the
// resolver can honour today.
func TestOptionalKeywordDoesNotApplyToPluginRequirement(t *testing.T) {
	_, err := NewParser(`plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires optional plugin tei.runtime.other ^1
}
`).ParsePlugin()
	if err == nil {
		t.Fatal("optional on a plugin requirement must be refused")
	}
}

// The parser does not silently drop a misplaced `optional`: a word where a kind
// belongs is refused with the accepted kinds, which is what a typo produces.
func TestOptionalWithAnUnknownKindIsRefused(t *testing.T) {
	_, err := NewParser(`plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires capability optional no-such-kind database.any
}
`).ParsePlugin()
	if err == nil {
		t.Fatal("an unknown capability kind must be refused even when optional")
	}
	if !strings.Contains(err.Error(), "capability kind") {
		t.Fatalf("the message does not name the problem: %v", err)
	}
}

// The optional flag survives the round trip into the model, so the projection
// that reports satisfaction reads what the author wrote.
func TestOptionalFlagReachesTheModel(t *testing.T) {
	definition := mustParsePlugin(t, `plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires capability optional editor-intelligence editor.any
}
`)
	if len(definition.RequiresCapabilities) != 1 {
		t.Fatalf("requiresCapabilities = %+v", definition.RequiresCapabilities)
	}
	requirement := definition.RequiresCapabilities[0]
	if requirement.Kind != plugin.CapabilityEditorIntelligence {
		t.Fatalf("kind = %q", requirement.Kind)
	}
	if requirement.ID != mustID(t, "editor.any") {
		t.Fatalf("id = %q", requirement.ID)
	}
	if !requirement.Optional {
		t.Fatal("the optional flag did not reach the model")
	}
}
