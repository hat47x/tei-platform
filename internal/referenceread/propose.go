package referenceread

import (
	"fmt"
	"slices"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

const (
	LookupValue       = "value"
	LookupNoValue     = "no-value"
	LookupNotReturned = "not-returned"
)

// ProposalItem is the value one lookup output proposes for one item.
// Value is present, even when it is an empty string, only in the state "value".
type ProposalItem struct {
	Item            core.CanonicalID `json:"item"`
	SourceAttribute core.CanonicalID `json:"sourceAttribute"`
	State           string           `json:"state"`
	Value           any              `json:"value,omitempty"`
}

// Proposal is the read-only result of `tei view -environment` on a record
// Pattern whose lookup declares outputs. Items is empty when the selection
// reached no row; a failed read is an error and never an empty proposal.
type Proposal struct {
	Application core.CanonicalID `json:"application"`
	Pattern     core.CanonicalID `json:"pattern"`
	Environment core.CanonicalID `json:"environment"`
	Lookup      core.CanonicalID `json:"lookup"`
	Keys        []Key            `json:"keys"`
	RowCount    int              `json:"rowCount"`
	Items       []ProposalItem   `json:"items"`
	Note        string           `json:"note"`
}

const ProposalNote = "these are input proposals the user may change; nothing was written, and saving them is a separate explicit command"

// LookupOutputs collects the declared outputs of a record Pattern by the
// reference Pattern that selects the row, in declaration order.
func LookupOutputs(world ir.World, appID, patternID core.CanonicalID) (order []core.CanonicalID, outputs map[core.CanonicalID][]application.InteractionLookupOutput) {
	outputs = map[core.CanonicalID][]application.InteractionLookupOutput{}
	for _, app := range world.Applications {
		if app.ID != appID {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.ID != patternID || pattern.Interaction == nil {
				continue
			}
			for _, item := range pattern.Interaction.Items {
				if item.Lookup == nil || len(item.Lookup.Outputs) == 0 {
					continue
				}
				if !slices.Contains(order, item.Lookup.Pattern) {
					order = append(order, item.Lookup.Pattern)
				}
				outputs[item.Lookup.Pattern] = append(outputs[item.Lookup.Pattern], item.Lookup.Outputs...)
			}
		}
	}
	return order, outputs
}

// RelationSourceKeys gives, per Relation, the attributes that hold its key on the page's side.
func RelationSourceKeys(world ir.World) map[core.CanonicalID][]string {
	keys := map[core.CanonicalID][]string{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, relation := range data.Relations {
				for _, key := range relation.Keys {
					keys[relation.ID] = append(keys[relation.ID], string(key.SourceAttribute))
				}
			}
		}
	}
	return keys
}

// Propose refuses a row that does not show the selected key: its
// values could belong to another row, and a wrong proposal looks like a right one.
func Propose(read Result, patternID core.CanonicalID, outputs []application.InteractionLookupOutput) (Proposal, error) {
	proposal := Proposal{
		Application: read.Application, Pattern: patternID, Environment: read.Environment, Lookup: read.Pattern,
		Keys: read.Keys, RowCount: read.RowCount, Items: []ProposalItem{}, Note: ProposalNote,
	}
	if read.RowCount == 0 {
		return proposal, nil
	}
	for _, key := range read.Keys {
		if !key.MatchedInRow {
			return Proposal{}, fmt.Errorf("Query %s does not return the key attribute %s, so the row cannot be shown to be the selected one; no value is proposed", read.Query, key.TargetAttribute)
		}
	}
	for _, output := range outputs {
		item := ProposalItem{Item: output.Item, SourceAttribute: output.SourceAttribute, State: LookupNotReturned}
		if value, returned := read.Rows[0][string(output.SourceAttribute)]; returned {
			item.State, item.Value = LookupValue, value
			if value == nil {
				item.State = LookupNoValue
			}
		}
		proposal.Items = append(proposal.Items, item)
	}
	return proposal, nil
}
