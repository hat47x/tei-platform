package targetgen

import (
	"fmt"
	"net/url"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/workspace"
)

// CommandOperation is the one declared command Pattern the generated
// application exposes as an HTTP POST route in this draft. The route and
// method come from the interaction command's declared http-api binding.
type CommandOperation struct {
	Application core.CanonicalID
	Pattern     core.CanonicalID
	Capability  core.CanonicalID
	Route       string
	Method      string
}

// resolveCommandOperation selects exactly one declared command pattern and its
// single http-api interaction binding. It does not infer a route, a verb or a
// capability: all of them are read from the declaration.
func resolveCommandOperation(loaded workspace.Result, patternID string) (*CommandOperation, error) {
	if strings.TrimSpace(patternID) == "" {
		return nil, nil
	}
	wanted := core.CanonicalID(patternID)
	var operation *CommandOperation
	for _, app := range loaded.World.Applications {
		for _, pattern := range app.Patterns {
			if pattern.ID != wanted {
				continue
			}
			if operation != nil {
				return nil, fmt.Errorf("command pattern %s is declared more than once", patternID)
			}
			if pattern.Kind != application.PatternCommand {
				return nil, fmt.Errorf("pattern %s is not a command pattern", patternID)
			}
			if pattern.Capability == "" {
				return nil, fmt.Errorf("command pattern %s declares no capability", patternID)
			}
			if pattern.Interaction == nil {
				return nil, fmt.Errorf("command pattern %s declares no interaction", patternID)
			}
			var selected *application.InteractionBinding
			for _, command := range pattern.Interaction.Commands {
				if command.Capability != pattern.Capability {
					return nil, fmt.Errorf("command pattern %s interaction command %s does not match its capability %s", patternID, command.Capability, pattern.Capability)
				}
				for i := range command.Bindings {
					binding := &command.Bindings[i]
					if binding.Entry != "http-api" {
						continue
					}
					if selected != nil {
						return nil, fmt.Errorf("command pattern %s declares more than one http-api binding", patternID)
					}
					selected = binding
				}
			}
			if selected == nil {
				return nil, fmt.Errorf("command pattern %s declares no http-api interaction binding", patternID)
			}
			if !strings.EqualFold(selected.Method, "post") {
				return nil, fmt.Errorf("command pattern %s http-api binding must use POST", patternID)
			}
			if !strings.EqualFold(selected.BodyFormat, "json") {
				return nil, fmt.Errorf("command pattern %s http-api binding must declare body json", patternID)
			}
			if err := validateCommandRoute(selected.Route); err != nil {
				return nil, fmt.Errorf("command pattern %s http-api route: %w", patternID, err)
			}
			operation = &CommandOperation{
				Application: app.ID,
				Pattern:     pattern.ID,
				Capability:  pattern.Capability,
				Route:       selected.Route,
				Method:      "POST",
			}
		}
	}
	if operation == nil {
		return nil, fmt.Errorf("command pattern %s is not declared by an application", patternID)
	}
	return operation, nil
}

// validateCommandRoute rejects routes the generated ServeMux cannot register
// without changing meaning. It keeps the draft to static ASCII paths.
func validateCommandRoute(route string) error {
	if route == "" || route[0] != '/' {
		return fmt.Errorf("route must begin with /")
	}
	if strings.ContainsAny(route, "?#%\\ \t\r\n{}:") || strings.Contains(route, "//") {
		return fmt.Errorf("route must be a static printable ASCII path without query, fragment or parameters")
	}
	if (&url.URL{Path: route}).EscapedPath() != route {
		return fmt.Errorf("route must be written in canonical URL escaping")
	}
	for _, reserved := range []string{"/", "/read", "/relations", "/identity", "/detail", "/detail/identity", "/healthz", "/evaluate"} {
		if route == reserved {
			return fmt.Errorf("route %s is already used by the generated application", route)
		}
	}
	return nil
}
