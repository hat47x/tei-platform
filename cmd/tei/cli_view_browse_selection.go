package main

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// browseSelection is what selecting one listed row gives to a new entry: the
// record Pattern whose lookup proposes values from such a row, and the complete
// key to pass to it as -input. Exactly one of Inputs and Reason is set. The
// display columns are never part of it: two rows may show the same name.
type browseSelection struct {
	Pattern core.CanonicalID  `json:"pattern"`
	Lookup  core.CanonicalID  `json:"lookup"`
	Inputs  map[string]string `json:"inputs,omitempty"`
	Reason  string            `json:"reason,omitempty"`
}

// selectionTarget is one lookup that selects a row of the listed Data.
type selectionTarget struct {
	pattern, lookup core.CanonicalID
	relation        semantic.Relation
	database        core.CanonicalID
}

// browseSelectionTargets finds the record Patterns of the Application whose
// lookup, through the Relation it already declares, reaches the listed Data.
// Nothing is matched by name or type.
func browseSelectionTargets(world ir.World, appID, dataID core.CanonicalID) []selectionTarget {
	relations := map[core.CanonicalID]semantic.Relation{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, relation := range data.Relations {
				relations[relation.ID] = relation
			}
		}
	}
	var targets []selectionTarget
	for _, app := range world.Applications {
		if app.ID != appID {
			continue
		}
		for _, pattern := range app.Patterns {
			order, _ := lookupOutputs(world, appID, pattern.ID)
			for _, lookup := range order {
				index := slices.IndexFunc(app.Patterns, func(p application.Pattern) bool { return p.ID == lookup })
				if index < 0 {
					continue
				}
				relation := relations[app.Patterns[index].Relation]
				if relation.Target != dataID || len(relation.Keys) == 0 {
					continue
				}
				resolved, err := driver.NewResolver(world).ResolveReferenceContractQuery(appID, lookup)
				if err != nil {
					continue // the reference read itself reports what is missing
				}
				targets = append(targets, selectionTarget{pattern.ID, lookup, relation, resolved.Database.ID})
			}
		}
	}
	return targets
}

// selectionOf gives the key of one listed row in the spelling the reference
// read accepts, or the reason why the row cannot be selected with it.
func selectionOf(world ir.World, target selectionTarget, fields map[string]destinationField) browseSelection {
	selection := browseSelection{Pattern: target.pattern, Lookup: target.lookup}
	inputs := map[string]string{}
	for _, key := range target.relation.Keys {
		field := fields[string(key.TargetAttribute)]
		if field.State != "present" {
			selection.Reason = fmt.Sprintf("the list does not hold the key attribute %s (%s)", key.TargetAttribute, field.State)
			return selection
		}
		storage := mappedColumn(world, target.database, target.relation.Target, key.TargetAttribute).Storage
		text, ok := selectionKeyText(storage, field.Value)
		if ok {
			_, err := environmentHeaderInputValue(world, target.database, target.relation.Target, key.TargetAttribute, text)
			ok = err == nil
		}
		if !ok {
			selection.Reason = fmt.Sprintf("the value of the key attribute %s cannot be passed as -input", key.TargetAttribute)
			return selection
		}
		inputs[string(key.SourceAttribute)] = text
	}
	selection.Inputs = inputs
	return selection
}

func selectionKeyText(storage persistence.StorageType, value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, v != "" // the reference read refuses an empty key
	case int64:
		return strconv.FormatInt(v, 10), true
	case bool:
		return strconv.FormatBool(v), true
	case time.Time:
		if storage == persistence.StorageDate {
			return v.Format(time.DateOnly), true
		}
		return v.Format(time.RFC3339Nano), true
	}
	return "", false
}
