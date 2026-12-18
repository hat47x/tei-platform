package main

import (
	"fmt"
	"os"
	"strings"

	"tei/internal/cliops"
)

// loadServedTools reads the CLI command catalogue and returns the tool list the
// server advertises: the static templates with schemas derived from the
// catalogue. It verifies both the static definitions and the derived ones
// against the catalogue, so a disagreement stops startup before a client sees
// either list.
func loadServedTools(path string) ([]tool, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	catalog, err := cliops.DecodeReader(file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if err := verifyToolsAgainstCatalog(toolList(), catalog); err != nil {
		return nil, err
	}
	derived, err := toolListFromCatalog(catalog)
	if err != nil {
		return nil, err
	}
	if err := verifyToolsAgainstCatalog(derived, catalog); err != nil {
		return nil, err
	}
	return derived, nil
}

// mcpToolArgumentProjection names the CLI flags each tool exposes as
// input-schema properties, in the order a reader should see them. The
// projection is declared because the two surfaces intentionally expose
// different subsets: the fixed Workspace is never an argument, and `validate`
// exposes none. Everything else about the schema (type, required, enum,
// minimum, maximum) is derived from the command catalogue (P0-2/C5, #3420).
var mcpToolArgumentProjection = map[string][]string{
	"tei_model_catalog":  {"namespace"},
	"tei_model_locate":   {"subject-kind", "subject-id", "limit"},
	"tei_model_overview": {"limit"},
	"tei_inspect":        {"subject-kind", "subject-id"},
	"tei_trace": {
		"scope", "subject-kind", "subject-id", "direction", "mode",
		"offset", "limit", "expected-fingerprint",
	},
	"tei_validate": {},
}

// mcpArgumentForFlag turns a CLI flag into the camelCase property name the
// adapter advertises: subject-kind -> subjectKind. It is the inverse of
// catalogCLIFlagForArgument, which the startup check already applies.
func mcpArgumentForFlag(flag string) string {
	parts := strings.Split(flag, "-")
	var out strings.Builder
	for index, part := range parts {
		if part == "" {
			continue
		}
		if index == 0 {
			out.WriteString(part)
			continue
		}
		out.WriteString(strings.ToUpper(part[:1]))
		out.WriteString(part[1:])
	}
	return out.String()
}

// deriveToolInputSchema builds one tool's input schema from the command
// catalogue. It fails closed: a tool it cannot map, or a projected flag the
// catalogue does not list for that command, is an error rather than a silently
// narrower or wider schema.
func deriveToolInputSchema(toolName string, catalog cliops.Catalog) (map[string]any, error) {
	command, ok := mcpToolCLICommand[toolName]
	if !ok {
		return nil, fmt.Errorf("tool %q has no CLI command mapping", toolName)
	}
	projection, ok := mcpToolArgumentProjection[toolName]
	if !ok {
		return nil, fmt.Errorf("tool %q has no argument projection", toolName)
	}
	entry, found := cliops.LookupCommand(catalog, command)
	if !found {
		return nil, fmt.Errorf("tool %q maps to %q, which the command catalogue does not list", toolName, command)
	}
	properties := map[string]any{}
	var required []string
	for _, flag := range projection {
		if !stringSetContains(entry.RequiredFlags, flag) && !stringSetContains(entry.OptionalFlags, flag) {
			return nil, fmt.Errorf("tool %q projects -%s, but `tei %s` does not read it", toolName, flag, command)
		}
		property := map[string]any{"type": "string"}
		if constraint, ok := entry.ArgumentConstraints[flag]; ok {
			if constraint.Type != "" {
				property["type"] = constraint.Type
			}
			if constraint.Minimum != nil {
				property["minimum"] = *constraint.Minimum
			}
			if constraint.Maximum != nil {
				property["maximum"] = *constraint.Maximum
			}
		} else if argumentType := entry.ArgumentType[flag]; argumentType != "" {
			property["type"] = argumentType
		}
		if values := entry.ArgumentValues[flag]; len(values) > 0 {
			property["enum"] = append([]string(nil), values...)
		}
		properties[mcpArgumentForFlag(flag)] = property
		if stringSetContains(entry.RequiredFlags, flag) {
			required = append(required, mcpArgumentForFlag(flag))
		}
	}
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		// Keep the catalogue's required order: it is the order the CLI prose
		// lists, and a caller that reads the array sees one stable order.
		schema["required"] = required
	}
	return schema, nil
}

// deriveToolDescription builds the tool description from the command
// catalogue. The name mapping is declared because the two surfaces name an
// operation differently; the response version, the accepted flags and the
// command's namespace (with the catalogue's one-line summary, P0-2 §5.4/§6.3)
// are not repeated here (ADR-0048 §2.6, #3420).
func deriveToolDescription(toolName string, entry cliops.Command, namespaces []cliops.Namespace) string {
	command := entry.Name
	if command == "" {
		command = mcpToolCLICommand[toolName]
	}
	response := entry.SchemaVersion
	if response == "" {
		response = "unpublished"
	}
	required := "none"
	if len(entry.RequiredFlags) > 0 {
		required = strings.Join(entry.RequiredFlags, " ")
	}
	optional := "none"
	if len(entry.OptionalFlags) > 0 {
		optional = strings.Join(entry.OptionalFlags, " ")
	}
	description := fmt.Sprintf("Run `tei %s` (read-only CLI command; response schemaVersion %s).",
		command, response)
	if namespace := describeNamespace(entry.Namespace, namespaces); namespace != "" {
		description += " " + namespace + "."
	}
	return description + fmt.Sprintf(" Required flags: %s. Optional flags: %s.", required, optional)
}

// describeNamespace renders the catalogue's namespace classification for a
// tool description: the ID always, and the one-line summary only when the
// catalogue namespaces[] carries one for that ID. An unknown namespace keeps
// the ID alone; it is never filled from a guess.
func describeNamespace(namespace string, namespaces []cliops.Namespace) string {
	if namespace == "" {
		return ""
	}
	for _, entry := range namespaces {
		if entry.ID != namespace {
			continue
		}
		if entry.Summary == "" {
			return "Namespace: " + namespace
		}
		return "Namespace: " + namespace + " — " + entry.Summary
	}
	return "Namespace: " + namespace
}

// toolListFromCatalog replaces the hand-written template schemas with schemas
// derived from the catalogue. The description and input contract a client
// reads come from the CLI's single declaration; only the tool name mapping
// stays declared.
func toolListFromCatalog(catalog cliops.Catalog) ([]tool, error) {
	templates := toolList()
	out := make([]tool, 0, len(templates))
	for _, template := range templates {
		schema, err := deriveToolInputSchema(template.Name, catalog)
		if err != nil {
			return nil, err
		}
		entry, found := cliops.LookupCommand(catalog, mcpToolCLICommand[template.Name])
		if !found {
			return nil, fmt.Errorf("tool %q maps to a command the catalogue does not list", template.Name)
		}
		template.InputSchema = schema
		template.Description = deriveToolDescription(template.Name, entry, catalog.Namespaces)
		out = append(out, template)
	}
	return out, nil
}

func stringSetContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
