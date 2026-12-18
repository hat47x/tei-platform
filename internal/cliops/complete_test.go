package cliops

import "testing"

func completionFixture() Catalog {
	return Catalog{
		SchemaVersion: CatalogSchemaVersion,
		Scope:         CatalogScope,
		Namespaces:    []Namespace{{ID: "plugin", Summary: "plugins"}, {ID: "model", Summary: "model reads"}},
		Commands: []Command{
			{
				Name:          "plugin-lock",
				Namespace:     "plugin",
				Object:        "lock",
				Verb:          "lock",
				Advertised:    true,
				RequiredFlags: []string{"environment", "plugin-lock"},
				OptionalFlags: []string{"workspace", "world"},
			},
			{
				Name:          "plugin-lock-status",
				Namespace:     "plugin",
				Object:        "lock",
				Verb:          "status",
				Advertised:    true,
				RequiredFlags: []string{"environment", "plugin-lock"},
				OptionalFlags: []string{"workspace", "world"},
			},
			{
				Name:           "view",
				Namespace:      "model",
				Verb:           "view",
				Advertised:     true,
				RequiredFlags:  []string{"workspace"},
				OptionalFlags:  []string{"format"},
				ArgumentValues: map[string][]string{"format": {"text", "json", "html"}},
			},
			{
				Name:      "model",
				Namespace: "model",
				Subcommands: []Subcommand{
					{Name: "catalog", Namespace: "model", Verb: "catalog", RequiredFlags: []string{"workspace"}},
					{Name: "locate", Namespace: "model", Verb: "locate", RequiredFlags: []string{"workspace", "subject-kind", "subject-id"}},
				},
			},
			{Name: "validate", Namespace: "rule", Verb: "validate", Advertised: true, RequiredFlags: []string{"workspace"}},
		},
		Aliases: []Alias{
			{Words: []string{"plugin", "lock"}, Command: "plugin-lock"},
			{Words: []string{"plugin", "lock", "status"}, Command: "plugin-lock-status"},
			{Words: []string{"rule", "validate"}, Command: "validate"},
		},
	}
}

// TestCompleteAtTheRoot checks the first-position candidates: dispatched
// commands and namespace words, never duplicates.
func TestCompleteAtTheRoot(t *testing.T) {
	catalog := completionFixture()
	got := Complete(catalog, nil, "")
	if !contains(got, "validate") || !contains(got, "plugin") || !contains(got, "model") {
		t.Fatalf("root candidates = %v", got)
	}
	if duplicates(got) {
		t.Fatalf("root candidates repeat: %v", got)
	}
}

// TestCompleteFollowsAliasesAndSubcommands checks the next word: a longer alias
// spelling and a parent reporting its subcommand.
func TestCompleteFollowsAliasesAndSubcommands(t *testing.T) {
	catalog := completionFixture()
	if got := Complete(catalog, []string{"plugin"}, ""); !contains(got, "lock") {
		t.Fatalf("after plugin = %v", got)
	}
	// `plugin lock` is both a complete command and the prefix of a longer
	// spelling, so status is still offered.
	if got := Complete(catalog, []string{"plugin", "lock"}, ""); !contains(got, "status") {
		t.Fatalf("after plugin lock = %v", got)
	}
	if got := Complete(catalog, []string{"model"}, ""); !contains(got, "catalog") || !contains(got, "locate") {
		t.Fatalf("after model = %v", got)
	}
	if got := Complete(catalog, []string{"plugin", "no-such"}, ""); len(got) != 0 {
		t.Fatalf("unknown prefix completed %v", got)
	}
}

// TestCompleteFlagsAndValues checks that a dash asks for flags and a preceding
// flag asks for its advertised values.
func TestCompleteFlagsAndValues(t *testing.T) {
	catalog := completionFixture()
	got := Complete(catalog, []string{"plugin", "lock"}, "-")
	for _, want := range []string{"-environment", "-plugin-lock", "-workspace", "-h"} {
		if !contains(got, want) {
			t.Errorf("flags after plugin lock = %v, missing %s", got, want)
		}
	}
	if got := Complete(catalog, []string{"view"}, "-f"); !contains(got, "-format") {
		t.Fatalf("flags after view = %v", got)
	}
	if got := Complete(catalog, []string{"view", "-format"}, ""); len(got) != 3 ||
		!contains(got, "text") || !contains(got, "json") || !contains(got, "html") {
		t.Fatalf("values after -format = %v", got)
	}
	// A flag without advertised values completes nothing here; the shell keeps
	// its file completion.
	if got := Complete(catalog, []string{"plugin", "lock", "-environment"}, ""); len(got) != 0 {
		t.Fatalf("unexpected values after -environment = %v", got)
	}
	// A dash after a complete alias leaf still resolves to the canonical command.
	got = Complete(catalog, []string{"rule", "validate"}, "-")
	if !contains(got, "-workspace") {
		t.Fatalf("flags after rule validate = %v", got)
	}
}

// TestCompleteFiltersByThePartialWord checks that `current` is a prefix, not
// just a signal: the caller gets the candidates that extend what was typed.
func TestCompleteFiltersByThePartialWord(t *testing.T) {
	catalog := completionFixture()
	got := Complete(catalog, nil, "plug")
	if !contains(got, "plugin") || contains(got, "validate") {
		t.Fatalf("root prefix plug = %v", got)
	}
	if got := Complete(catalog, nil, "zz"); len(got) != 0 {
		t.Fatalf("unknown prefix completed %v", got)
	}
	if got := Complete(catalog, []string{"view"}, "-f"); len(got) != 1 || got[0] != "-format" {
		t.Fatalf("flag prefix -f = %v", got)
	}
	if got := Complete(catalog, []string{"view", "-format"}, "j"); len(got) != 1 || got[0] != "json" {
		t.Fatalf("value prefix j = %v", got)
	}
	if got := Complete(catalog, []string{"plugin"}, "lo"); len(got) != 1 || got[0] != "lock" {
		t.Fatalf("alias prefix lo = %v", got)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func duplicates(values []string) bool {
	seen := map[string]bool{}
	for _, value := range values {
		if seen[value] {
			return true
		}
		seen[value] = true
	}
	return false
}

// TestCompleteEqualsFlagValue covers `-flag=value`, which Go's flag package
// accepts as one argv token. The closed value set belongs after the `=`, not in
// the flag list; a flag with no advertised values completes nothing.
func TestCompleteEqualsFlagValue(t *testing.T) {
	catalog := completionFixture()
	if got := Complete(catalog, []string{"view"}, "-format=j"); len(got) != 1 || got[0] != "-format=json" {
		t.Fatalf("-format=j candidates = %v", got)
	}
	if got := Complete(catalog, []string{"view"}, "-format="); len(got) != 3 {
		t.Fatalf("-format= candidates = %v", got)
	}
	if got := Complete(catalog, []string{"view"}, "-workspace="); len(got) != 0 {
		t.Fatalf("-workspace= (no closed set) = %v", got)
	}
	if got := Complete(catalog, []string{"view"}, "-nope=x"); len(got) != 0 {
		t.Fatalf("unknown flag = %v", got)
	}
}
