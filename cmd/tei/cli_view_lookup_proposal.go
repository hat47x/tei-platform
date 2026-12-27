package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"tei/internal/application"
	"tei/internal/applicationview"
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

// readLookupProposal reads the one row each given key selects, with the existing
// reference read, and answers only the declared outputs of those lookups. Only a
// page holds several selections; validation keeps two lookups off one item.
func readLookupProposal(world ir.World, appID, patternID, envID core.CanonicalID, inputs map[string]string, page bool) (lookupProposal, error) {
	order, outputs := lookupOutputs(world, appID, patternID)
	selected, err := selectedLookups(world, appID, order, inputs, page)
	if err != nil {
		return lookupProposal{}, err
	}
	var all lookupProposal
	for i, selection := range selected {
		read, err := readReferenceRows(world, appID, selection.lookup, envID, selection.key)
		if err != nil {
			return lookupProposal{}, err
		}
		proposal, err := proposeLookupOutputs(read, patternID, outputs[selection.lookup])
		if err != nil {
			return lookupProposal{}, err
		}
		if i == 0 {
			all = proposal
			continue
		}
		all.Items = append(all.Items, proposal.Items...)
		all.RowCount = min(all.RowCount, proposal.RowCount)
	}
	return all, nil
}

// lookupSelection is one lookup and the inputs that are its complete key.
type lookupSelection struct {
	lookup core.CanonicalID
	key    map[string]string
}

// selectedLookups picks the lookups whose complete key the inputs name. Of a key
// contained in another one only the larger is picked, and every input must belong
// to a picked key. One lookup needs no choice; its own read then reports a missing
// or unknown key.
func selectedLookups(world ir.World, appID core.CanonicalID, order []core.CanonicalID, inputs map[string]string, page bool) ([]lookupSelection, error) {
	if len(order) == 1 {
		return []lookupSelection{{order[0], inputs}}, nil
	}
	keys := relationSourceKeys(world)
	var named []lookupSelection
	var declared []string
	for _, app := range world.Applications {
		if app.ID != appID {
			continue
		}
		for _, pattern := range app.Patterns {
			if !slices.Contains(order, pattern.ID) {
				continue
			}
			names := keys[pattern.Relation]
			declared = append(declared, fmt.Sprintf("%s (%s)", pattern.ID, strings.Join(names, ", ")))
			key := map[string]string{}
			for _, name := range names {
				if value, given := inputs[name]; given {
					key[name] = value
				}
			}
			if len(key) > 0 && len(key) == len(names) {
				named = append(named, lookupSelection{pattern.ID, key})
			}
		}
	}
	var selected []lookupSelection
	used := map[string]string{}
	for _, one := range named {
		if slices.ContainsFunc(named, func(other lookupSelection) bool {
			joined := maps.Clone(other.key)
			maps.Copy(joined, one.key)
			return len(other.key) > len(one.key) && len(joined) == len(other.key)
		}) {
			continue
		}
		selected = append(selected, one)
		maps.Copy(used, one.key)
	}
	if len(selected) == 0 || len(used) != len(inputs) || len(selected) > 1 && !page {
		return nil, fmt.Errorf("%w: -input must give exactly the complete key of one lookup that declares outputs, or of several with -format html; the lookups and their keys are %s; %d match", errViewEnvironmentInput, strings.Join(declared, ", "), len(selected))
	}
	return selected, nil
}

// relationSourceKeys gives, per Relation, the attributes that hold its key on the page's side.
func relationSourceKeys(world ir.World) map[core.CanonicalID][]string {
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

// splitTypedItems separates the values typed into the page from the selection
// keys: an item is typed when a lookup may fill it, or when it is no part of the
// key of a lookup that declares outputs. Any other name stays with the keys, where
// the read refuses it.
func splitTypedItems(world ir.World, appID, patternID core.CanonicalID, inputs map[string]string) (keys, typed map[string]string) {
	keys, typed = map[string]string{}, map[string]string{}
	order, outputs := lookupOutputs(world, appID, patternID)
	relationKeys := relationSourceKeys(world)
	var selecting, onPage []string
	for _, app := range world.Applications {
		if app.ID != appID {
			continue
		}
		for _, pattern := range app.Patterns {
			if slices.Contains(order, pattern.ID) {
				selecting = append(selecting, relationKeys[pattern.Relation]...)
			}
			if pattern.ID == patternID && pattern.Interaction != nil {
				for _, item := range pattern.Interaction.Items {
					onPage = append(onPage, string(item.Attribute))
				}
			}
		}
	}
	for name, value := range inputs {
		target := keys
		if slices.Contains(onPage, name) && !slices.Contains(selecting, name) {
			target = typed
		}
		for _, declared := range outputs {
			if slices.ContainsFunc(declared, func(o application.InteractionLookupOutput) bool { return string(o.Item) == name }) {
				target = typed
			}
		}
		target[name] = value
	}
	return keys, typed
}

// initialEntryFills gives the declared initial values of the items that no lookup
// may fill. An item a lookup may fill stays empty when there is nothing to propose.
func initialEntryFills(world ir.World, view applicationview.View, outputs map[core.CanonicalID][]application.InteractionLookupOutput) map[core.CanonicalID]applicationview.Fill {
	proposable := map[core.CanonicalID]bool{}
	for _, declared := range outputs {
		for _, output := range declared {
			proposable[output.Item] = true
		}
	}
	fills := map[core.CanonicalID]applicationview.Fill{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				index := slices.IndexFunc(view.Items, func(i applicationview.Item) bool { return i.Attribute == attribute.ID })
				if index >= 0 && attribute.Value != nil && !proposable[attribute.ID] {
					fills[attribute.ID] = applicationview.InitialFill(view.Items[index], *attribute.Value)
				}
			}
		}
	}
	return fills
}

// writeLookupProposalHTML draws the proposal as a new-entry page. A typed value,
// even an emptied one, stays; then come the values of the selected row, and the
// declared initial values where no lookup may propose one. The page
// only holds input: it has no save, and what the user types is not sent anywhere.
func writeLookupProposalHTML(out io.Writer, world ir.World, proposal lookupProposal, inputs, typed map[string]string) (int, error) {
	view, err := applicationview.Build(world, proposal.Application, proposal.Pattern)
	if err != nil {
		return 1, err
	}
	_, outputs := lookupOutputs(world, proposal.Application, proposal.Pattern)
	fills := initialEntryFills(world, view, outputs)
	for name, value := range inputs {
		if !slices.ContainsFunc(view.Items, func(i applicationview.Item) bool { return string(i.Attribute) == name }) {
			return 1, fmt.Errorf("the key attribute %s is not an interaction item of %s, so the page cannot show which row is selected", name, proposal.Pattern)
		}
		fills[core.CanonicalID(name)] = applicationview.Fill{Value: value, Selected: true}
	}
	for _, proposed := range proposal.Items {
		source := string(proposed.SourceAttribute)
		switch proposed.State {
		case lookupNoValue:
			fills[proposed.Item] = applicationview.Fill{Note: "提案なし: " + source + " に値がありません"}
		case lookupNotLoaded:
			fills[proposed.Item] = applicationview.Fill{Note: "提案なし: 問合せが " + source + " を返していません"}
		default:
			index := slices.IndexFunc(view.Items, func(i applicationview.Item) bool { return i.Attribute == proposed.Item })
			if index < 0 {
				return 1, fmt.Errorf("the proposed item %s is not on the page of %s", proposed.Item, proposal.Pattern)
			}
			fills[proposed.Item] = applicationview.FillOf(view.Items[index], proposed.Value, source)
		}
	}
	for name, value := range typed {
		index := slices.IndexFunc(view.Items, func(i applicationview.Item) bool { return string(i.Attribute) == name })
		if index < 0 {
			return 1, fmt.Errorf("the typed item %s is not on the page of %s", name, proposal.Pattern)
		}
		fills[core.CanonicalID(name)] = applicationview.TypedFill(view.Items[index], value)
	}
	note := "新規入力の画面です。入っている値は提案で、直せます。まだ保存されていません。"
	if proposal.RowCount == 0 {
		note = "選んだキーの行がないため、提案はありません。まだ保存されていません。"
		if len(proposal.Items) > 0 {
			note = "選んだキーの行がない参照があります。その参照の提案はありません。まだ保存されていません。"
		}
	}
	page, err := applicationview.RenderEntryHTML(view, note, fills)
	if err != nil {
		return 1, err
	}
	if _, err := io.WriteString(out, page); err != nil {
		return 2, err
	}
	return 0, nil
}
