package main

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

// The three answers a proposal can give for one item. A value the database holds
// as NULL is not the same answer as an attribute the Query left out.
const (
	lookupValue     = "value"
	lookupNoValue   = "no-value"
	lookupNotLoaded = "not-returned"
)

// lookupProposalItem is the value one lookup output proposes for one item.
// Value is present, even when it is an empty string, only in the state "value".
type lookupProposalItem struct {
	Item            core.CanonicalID `json:"item"`
	SourceAttribute core.CanonicalID `json:"sourceAttribute"`
	State           string           `json:"state"`
	Value           any              `json:"value,omitempty"`
}

// lookupProposal is the read-only result of `tei view -environment` on a record
// Pattern whose lookup declares outputs. Items is empty when the selection
// reached no row; a failed read is an error and never an empty proposal.
type lookupProposal struct {
	Application core.CanonicalID     `json:"application"`
	Pattern     core.CanonicalID     `json:"pattern"`
	Environment core.CanonicalID     `json:"environment"`
	Lookup      core.CanonicalID     `json:"lookup"`
	Keys        []referenceKeyRead   `json:"keys"`
	RowCount    int                  `json:"rowCount"`
	Items       []lookupProposalItem `json:"items"`
	Note        string               `json:"note"`
}

const lookupProposalNote = "these are input proposals the user may change; nothing was written, and saving them is a separate explicit command"

// lookupOutputs collects the declared outputs of a record Pattern by the
// reference Pattern that selects the row, in declaration order.
func lookupOutputs(world ir.World, appID, patternID core.CanonicalID) (order []core.CanonicalID, outputs map[core.CanonicalID][]application.InteractionLookupOutput) {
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

// readLookupProposal reads the one row the given key selects, with the existing
// reference read, and answers only the declared outputs of that lookup.
func readLookupProposal(world ir.World, appID, patternID, envID core.CanonicalID, inputs map[string]string) (lookupProposal, error) {
	order, outputs := lookupOutputs(world, appID, patternID)
	lookup, err := selectedLookup(world, appID, order, inputs)
	if err != nil {
		return lookupProposal{}, err
	}
	read, err := readReferenceRows(world, appID, lookup, envID, inputs)
	if err != nil {
		return lookupProposal{}, err
	}
	return proposeLookupOutputs(read, patternID, outputs[lookup])
}

// selectedLookup picks the lookup whose complete key is exactly what the inputs
// name, so a key contained in another one stays selectable. One lookup needs no
// choice; its own read then reports a missing or unknown key.
func selectedLookup(world ir.World, appID core.CanonicalID, order []core.CanonicalID, inputs map[string]string) (core.CanonicalID, error) {
	if len(order) == 1 {
		return order[0], nil
	}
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
	var named []core.CanonicalID
	var declared []string
	for _, app := range world.Applications {
		if app.ID != appID {
			continue
		}
		for _, pattern := range app.Patterns {
			if !slices.Contains(order, pattern.ID) {
				continue
			}
			key := keys[pattern.Relation]
			declared = append(declared, fmt.Sprintf("%s (%s)", pattern.ID, strings.Join(key, ", ")))
			if len(key) == len(inputs) && !slices.ContainsFunc(key, func(k string) bool { _, given := inputs[k]; return !given }) {
				named = append(named, pattern.ID)
			}
		}
	}
	if len(named) != 1 {
		return "", fmt.Errorf("%w: -input must give exactly the complete key of one lookup that declares outputs; the lookups and their keys are %s; %d match", errViewEnvironmentInput, strings.Join(declared, ", "), len(named))
	}
	return named[0], nil
}

// proposeLookupOutputs refuses a row that does not show the selected key: its
// values could belong to another row, and a wrong proposal looks like a right one.
func proposeLookupOutputs(read referenceRead, patternID core.CanonicalID, outputs []application.InteractionLookupOutput) (lookupProposal, error) {
	proposal := lookupProposal{
		Application: read.Application, Pattern: patternID, Environment: read.Environment, Lookup: read.Pattern,
		Keys: read.Keys, RowCount: read.RowCount, Items: []lookupProposalItem{}, Note: lookupProposalNote,
	}
	if read.RowCount == 0 {
		return proposal, nil
	}
	for _, key := range read.Keys {
		if !key.MatchedInRow {
			return lookupProposal{}, fmt.Errorf("Query %s does not return the key attribute %s, so the row cannot be shown to be the selected one; no value is proposed", read.Query, key.TargetAttribute)
		}
	}
	for _, output := range outputs {
		item := lookupProposalItem{Item: output.Item, SourceAttribute: output.SourceAttribute, State: lookupNotLoaded}
		if value, returned := read.Rows[0][string(output.SourceAttribute)]; returned {
			item.State, item.Value = lookupValue, value
			if value == nil {
				item.State = lookupNoValue
			}
		}
		proposal.Items = append(proposal.Items, item)
	}
	return proposal, nil
}

func writeLookupProposalText(out io.Writer, proposal lookupProposal) (int, error) {
	var text strings.Builder
	fmt.Fprintf(&text, "proposal for %s from lookup %s (%s)\nrows: %d\n", proposal.Pattern, proposal.Lookup, proposal.Environment, proposal.RowCount)
	for _, item := range proposal.Items {
		fmt.Fprintf(&text, "  %s <- %s: %s", item.Item, item.SourceAttribute, item.State)
		if item.State == lookupValue {
			value := item.Value
			// Quoted, so a line break inside a value cannot look like an output line.
			switch v := value.(type) {
			case string:
				value = strconv.Quote(v)
			case time.Time:
				value = v.Format(time.RFC3339Nano) // as in the JSON
			}
			fmt.Fprintf(&text, " %v", value)
		}
		text.WriteByte('\n')
	}
	fmt.Fprintln(&text, proposal.Note)
	if _, err := io.WriteString(out, text.String()); err != nil {
		return 2, err
	}
	return 0, nil
}
