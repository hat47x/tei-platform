//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/semantic"
)

// DeclaredCreateHandler stores a new row from the values an entry page shows.
// It is the Action NewHost invokes after session, CSRF and authorization have
// passed.
//
// The body maps each page item to its value as a string (a checkbox as "true" or
// "false"). An item is named as in the operation's published request schema: by
// the last part of its attribute name. The values are saved as
// sent: nothing is read again and nothing is proposed here. Only a date-time
// without an offset is completed, with the time zone the application declares.
type DeclaredCreateHandler struct {
	Application, Pattern, Capability core.CanonicalID
	// Invoker must carry the durable executor and the current Authorizer.
	Invoker command.Invoker
}

func (h DeclaredCreateHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(status int, a DeclaredUpdateAnswer) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(a)
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		reply(http.StatusBadRequest, DeclaredUpdateAnswer{Status: "rejected", Code: "INVALID_REQUEST", Message: err.Error()})
		return
	}
	inputs, code, message := h.inputs(body)
	if code != "" {
		reply(http.StatusUnprocessableEntity, DeclaredUpdateAnswer{Status: "rejected", Code: code, Message: message})
		return
	}
	// The Invoker makes the same check, but names the operation's input, which the page does not show.
	plan, err := applicationview.BuildCommandPlan(h.Invoker.World, h.Application, h.Pattern, h.Capability, inputs)
	if err == nil && len(plan.Invalid) > 0 {
		refused := plan.Invalid[0]
		i := slices.IndexFunc(plan.Inputs, func(input applicationview.CommandPlanInput) bool { return input.Name == refused.Input })
		reply(http.StatusBadRequest, DeclaredUpdateAnswer{Status: "rejected", Code: "INVALID_COMMAND_INPUT", Message: itemName(plan.Inputs[i].Attribute) + ": " + refused.Message})
		return
	}
	_, err = h.Invoker.Invoke(r.Context(), command.Request{
		Application: h.Application, Pattern: h.Pattern, Capability: h.Capability, Inputs: inputs,
	})
	reply(invocationAnswer(err))
}

// inputs maps the page's items to the inputs of the declared create. A value it
// cannot place is refused, because the page showed it as part of the new row.
func (h DeclaredCreateHandler) inputs(body map[string]json.RawMessage) (inputs map[string]string, code, message string) {
	view, err := applicationview.Build(h.Invoker.World, h.Application, h.Pattern)
	if err != nil {
		return nil, "COMMAND_NOT_DECLARED", err.Error()
	}
	i := slices.IndexFunc(view.Commands, func(c applicationview.Command) bool { return c.Capability == h.Capability })
	if i < 0 || view.Commands[i].Effect == nil || view.Commands[i].Effect.Kind != string(semantic.DataEffectCreate) {
		return nil, "COMMAND_NOT_DECLARED", "the page declares no create named " + string(h.Capability)
	}
	inputs = map[string]string{}
	placed := map[string]bool{}
	for _, input := range view.Commands[i].Inputs {
		name := itemName(input.Attribute)
		var value *string
		if json.Unmarshal(body[name], &value) != nil || value == nil {
			return nil, "INVALID_REQUEST", "the page value of " + name + " is missing or is not a string"
		}
		if *value == "" && h.identifies(view.Commands[i].Effect.Data, input.Attribute) {
			return nil, "KEY_INCOMPLETE", name + " identifies the row and is empty"
		}
		// A browser does not hold a read-only item, such as a reference, to required.
		if *value == "" && slices.ContainsFunc(view.Items, func(item applicationview.Item) bool {
			return item.Attribute == input.Attribute && item.Required
		}) {
			return nil, "INVALID_REQUEST", name + " is required and is empty"
		}
		if zone := applicationview.MomentZone(h.Invoker.World, h.Application, input.Type); zone != "" {
			if *value, err = application.InstantIn(zone, *value); err != nil {
				return nil, "INVALID_COMMAND_INPUT", name + ": " + err.Error()
			}
		}
		inputs[input.Name], placed[name] = *value, true
	}
	for name := range body {
		if !placed[name] {
			return nil, "INVALID_REQUEST", name + " is not an input of this create, so its value would be lost"
		}
	}
	return inputs, "", ""
}

// itemName is the name a page item has in the request.
func itemName(attribute core.CanonicalID) string {
	return string(attribute[strings.LastIndexByte(string(attribute), '.')+1:])
}

// identifies reports whether an attribute is part of a key of the created Data.
func (h DeclaredCreateHandler) identifies(data, attribute core.CanonicalID) bool {
	for _, mapping := range h.Invoker.World.Persistence {
		if mapping.SemanticData == data && slices.Contains(mapping.PrimaryKey, attribute) {
			return true
		}
	}
	for _, namespace := range h.Invoker.World.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID != data {
				continue
			}
			for _, key := range candidate.CandidateKeys {
				if slices.Contains(key.Attributes, attribute) {
					return true
				}
			}
		}
	}
	return false
}
