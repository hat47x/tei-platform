package studiohost

import (
	"sort"

	"tei/internal/cliops"
)

// CommandSurface is one read-only CLI command projected for a Studio surface.
// Surface is the Studio method name when the command is one of the four
// declared Wails entries; otherwise it is the canonical CLI command itself.
// Studio names its operations differently from the CLI, so the surface names
// stay declared; everything else (namespace and its catalogue summary, verb,
// typed output contract and accepted flags) comes from the command catalogue.
type CommandSurface struct {
	Surface          string   `json:"surface"`
	Command          string   `json:"command"`
	Namespace        string   `json:"namespace"`
	NamespaceSummary string   `json:"namespaceSummary,omitempty"`
	Object           string   `json:"object,omitempty"`
	Verb             string   `json:"verb,omitempty"`
	SchemaVersion    string   `json:"schemaVersion"`
	JSONContract     string   `json:"jsonContract"`
	RequiredFlags    []string `json:"requiredFlags,omitempty"`
	OptionalFlags    []string `json:"optionalFlags,omitempty"`
}

// ReadOnlyCommandSurfaces derives the Studio command surface from the CLI
// command catalogue (#1158, #3420): it lists every advertised read-only command
// with a typed output contract, including nested subcommands such as
// `model catalog`, and attaches the four declared Studio surface names where
// they exist. Studio does not keep a second list of commands.
func ReadOnlyCommandSurfaces(catalog cliops.Catalog) []CommandSurface {
	surfaceNames := map[string]string{}
	for command, surface := range studioCommandSurfaces {
		surfaceNames[command] = surface
	}
	// The one-line namespace summaries come from the catalogue's namespaces[]
	// (P0-2 §5.4/§6.3): a namespace the catalogue does not classify stays
	// empty rather than being guessed from the command word.
	namespaceSummaries := map[string]string{}
	for _, namespace := range catalog.Namespaces {
		namespaceSummaries[namespace.ID] = namespace.Summary
	}
	out := make([]CommandSurface, 0, len(catalog.Commands))
	add := func(command, namespace, object, verb, schemaVersion, jsonContract string, required, optional []string) {
		if schemaVersion == "" {
			// The Studio's surfaces are typed; a text-only command is not a
			// Studio command surface even when it is read-only.
			return
		}
		surface := surfaceNames[command]
		if surface == "" {
			surface = command
		}
		out = append(out, CommandSurface{
			Surface:          surface,
			Command:          command,
			Namespace:        namespace,
			NamespaceSummary: namespaceSummaries[namespace],
			Object:           object,
			Verb:             verb,
			SchemaVersion:    schemaVersion,
			JSONContract:     jsonContract,
			RequiredFlags:    append([]string(nil), required...),
			OptionalFlags:    append([]string(nil), optional...),
		})
	}
	for _, entry := range catalog.Commands {
		if entry.Advertised && entry.Effect == "read-only" {
			add(entry.Name, entry.Namespace, entry.Object, entry.Verb, entry.SchemaVersion, entry.JSONContract, entry.RequiredFlags, entry.OptionalFlags)
		}
		// A subcommand container such as `model` is not advertised itself, but
		// each typed subcommand is. They are the Studio surface's real entries.
		for _, sub := range entry.Subcommands {
			if sub.Effect != "read-only" {
				continue
			}
			add(entry.Name+" "+sub.Name, sub.Namespace, sub.Object, sub.Verb, sub.SchemaVersion, sub.JSONContract, sub.RequiredFlags, sub.OptionalFlags)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Command < out[j].Command })
	return out
}
