package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// commandCatalogDocument is the subset of `tei command-catalog` this test reads.
// The full document is owned by cmd/tei; this consumer only needs the typed
// input surface, which is the part an MCP client has to agree with.
type commandCatalogDocument struct {
	SchemaVersion string                `json:"schemaVersion"`
	Commands      []commandCatalogEntry `json:"commands"`
}

type commandCatalogEntry struct {
	Name           string                     `json:"name"`
	Namespace      string                     `json:"namespace,omitempty"`
	Verb           string                     `json:"verb,omitempty"`
	Advertised     bool                       `json:"advertised"`
	Effect         string                     `json:"effect,omitempty"`
	RequiredFlags  []string                   `json:"requiredFlags,omitempty"`
	OptionalFlags  []string                   `json:"optionalFlags,omitempty"`
	ArgumentValues map[string][]string        `json:"argumentValues,omitempty"`
	Subcommands    []commandCatalogSubcommand `json:"subcommands,omitempty"`
}

type commandCatalogSubcommand struct {
	Name           string              `json:"name"`
	Verb           string              `json:"verb,omitempty"`
	RequiredFlags  []string            `json:"requiredFlags,omitempty"`
	OptionalFlags  []string            `json:"optionalFlags,omitempty"`
	Effect         string              `json:"effect,omitempty"`
	JSONContract   string              `json:"jsonContract,omitempty"`
	ArgumentValues map[string][]string `json:"argumentValues,omitempty"`
}

// TestToolInputSchemasAgreeWithTheCommandCatalogue ties the adapter's tool
// definitions to the CLI's one machine-readable command system (#1158,
// ADR-0048 §2.6). The older discovery parity test compares tool names and
// response schemaVersions against `tei commands`; this one compares the typed
// input surface  Eflag names and closed value sets  Eagainst
// `tei command-catalog`, which is the document a DSL Shell or an external AI
// reads. A tool that accepts an argument the CLI does not read, or that
// advertises an enum the CLI rejects, is drift between two entrances.
func TestToolInputSchemasAgreeWithTheCommandCatalogue(t *testing.T) {
	cliPath := buildCommandCatalogCLI(t)
	stdout, stderr, err := runCLI(t, cliPath, "command-catalog")
	if err != nil {
		t.Fatalf("command-catalog: %v (%s)", err, stderr)
	}
	var catalog commandCatalogDocument
	if err := json.Unmarshal([]byte(stdout), &catalog); err != nil {
		t.Fatalf("command-catalog is not JSON: %v\n%s", err, stdout)
	}
	if catalog.SchemaVersion != "tei.cli.command-catalog/v0" {
		t.Fatalf("command-catalog schemaVersion = %q", catalog.SchemaVersion)
	}

	for _, tool := range toolList() {
		cliCommand, ok := cliCommandNameForTool[tool.Name]
		if !ok {
			t.Errorf("tool %q has no CLI command in cliCommandNameForTool", tool.Name)
			continue
		}
		entry, found := resolveCommandCatalogEntry(catalog.Commands, cliCommand)
		if !found {
			t.Errorf("tool %q maps to %q, which command-catalog does not list", tool.Name, cliCommand)
			continue
		}
		if !entry.Advertised || entry.Effect != "read-only" {
			t.Errorf("%q must be advertised read-only, got advertised=%v effect=%q",
				cliCommand, entry.Advertised, entry.Effect)
		}
		if entry.Namespace == "" || (entry.Verb == "" && len(entry.Subcommands) == 0) {
			t.Errorf("%q has no namespace/verb in command-catalog", cliCommand)
		}
		if !strings.Contains(tool.Description, "`tei "+cliCommand) {
			t.Errorf("tool %q description does not name `tei %s`: %q", tool.Name, cliCommand, tool.Description)
		}
		assertToolSchemaMatchesEntry(t, tool, cliCommand, entry)
	}
}

// assertToolSchemaMatchesEntry checks every declared input against the CLI
// command's flags and value sets.
func assertToolSchemaMatchesEntry(t *testing.T, tool tool, cliCommand string, entry commandCatalogEntry) {
	t.Helper()
	properties, ok := tool.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("tool %q has no properties object", tool.Name)
	}
	required := stringSet(tool.InputSchema["required"])
	for propertyName, raw := range properties {
		flag := camelCaseToCLIFlag(propertyName)
		if !sliceContains(entry.RequiredFlags, flag) && !sliceContains(entry.OptionalFlags, flag) {
			t.Errorf("tool %q accepts %q, but `tei %s` does not read -%s (required=%v optional=%v)",
				tool.Name, propertyName, cliCommand, flag, entry.RequiredFlags, entry.OptionalFlags)
			continue
		}
		if required[propertyName] && !sliceContains(entry.RequiredFlags, flag) {
			t.Errorf("tool %q requires %q, but `tei %s` does not require -%s",
				tool.Name, propertyName, cliCommand, flag)
		}
		prop, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		enumValues, hasEnum := stringList(prop["enum"])
		if !hasEnum {
			continue
		}
		catalogValues, ok := entry.ArgumentValues[flag]
		if !ok {
			t.Errorf("tool %q advertises an enum for %q, but `tei %s` advertises no value set for -%s",
				tool.Name, propertyName, cliCommand, flag)
			continue
		}
		if !sameStringSet(enumValues, catalogValues) {
			t.Errorf("tool %q enum for %q = %v, `tei %s` advertises %v",
				tool.Name, propertyName, enumValues, cliCommand, catalogValues)
		}
	}
}

// resolveCommandCatalogEntry finds a top-level command or a parent subcommand
// by the display name the mapping table uses (`model catalog`).
func resolveCommandCatalogEntry(commands []commandCatalogEntry, displayName string) (commandCatalogEntry, bool) {
	words := strings.SplitN(displayName, " ", 2)
	for _, entry := range commands {
		if len(words) == 1 {
			if entry.Name == displayName {
				return entry, true
			}
			continue
		}
		if entry.Name != words[0] {
			continue
		}
		for _, sub := range entry.Subcommands {
			if sub.Name != words[1] {
				continue
			}
			return commandCatalogEntry{
				Name:           displayName,
				Advertised:     true,
				Effect:         sub.Effect,
				Namespace:      entry.Namespace,
				Verb:           sub.Verb,
				RequiredFlags:  sub.RequiredFlags,
				OptionalFlags:  sub.OptionalFlags,
				ArgumentValues: sub.ArgumentValues,
			}, true
		}
	}
	return commandCatalogEntry{}, false
}

// camelCaseToCLIFlag maps an MCP argument name to the CLI flag it names
// (subjectKind -> subject-kind).
func camelCaseToCLIFlag(name string) string {
	var out strings.Builder
	for index, r := range name {
		if unicode.IsUpper(r) {
			if index > 0 {
				out.WriteByte('-')
			}
			out.WriteRune(unicode.ToLower(r))
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func buildCommandCatalogCLI(t *testing.T) string {
	t.Helper()
	cliPath := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cliPath += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", cliPath, "../../cmd/tei").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	return cliPath
}

func runCLI(t *testing.T, cliPath string, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(cliPath, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func stringSet(raw any) map[string]bool {
	values, _ := stringList(raw)
	set := map[string]bool{}
	for _, value := range values {
		set[value] = true
	}
	return set
}

// stringList accepts either the []string a schema literal carries or the
// []any a JSON round-trip produces.
func stringList(raw any) ([]string, bool) {
	switch typed := raw.(type) {
	case []string:
		return typed, true
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			value, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, value)
		}
		return out, true
	}
	return nil, false
}

func sliceContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func sameStringSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	sortedLeft := append([]string(nil), left...)
	sortedRight := append([]string(nil), right...)
	sort.Strings(sortedLeft)
	sort.Strings(sortedRight)
	for index := range sortedLeft {
		if sortedLeft[index] != sortedRight[index] {
			return false
		}
	}
	return true
}
