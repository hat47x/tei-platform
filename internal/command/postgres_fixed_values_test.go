package command

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// A server-bound value goes through the same limits as a written one: a
// declared domain, a stored attribute that is neither key nor row version, an
// update effect, and no disagreement with what the inputs resolved to.
func TestMergeFixedValuesRefusesWhatCannotBeWritten(t *testing.T) {
	const (
		data  = core.CanonicalID("demo.label")
		code  = core.CanonicalID("demo.label.code")
		state = core.CanonicalID("demo.label.state")
		memo  = core.CanonicalID("demo.label.memo")
		rev   = core.CanonicalID("demo.label.rev")
		kind  = core.CanonicalID("demo.state")
	)
	world := ir.World{
		Semantics: []semantic.Namespace{{
			Types: []semantic.Type{{ID: kind, Values: []string{"open", "closed"}}},
			Data: []semantic.Data{{ID: data, Attributes: []semantic.Attribute{
				{ID: code}, {ID: state, TypeRef: kind}, {ID: memo}, {ID: rev},
			}}},
		}},
		Persistence: []persistence.Mapping{{
			SemanticData: data, PrimaryKey: []core.CanonicalID{code}, VersionAttribute: rev,
			Columns: []persistence.ColumnMapping{{Attribute: code}, {Attribute: state}, {Attribute: rev}},
		}},
	}
	update := &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: data}
	create := &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: data}
	merge := func(effect *semantic.DataEffect, attribute core.CanonicalID, value string) (map[core.CanonicalID]string, error) {
		values := map[core.CanonicalID]string{code: "A", state: "closed"}
		return values, mergeFixedValues(world, effect, values, map[core.CanonicalID]string{attribute: value})
	}
	if values, err := merge(update, state, "closed"); err != nil || values[state] != "closed" {
		t.Fatalf("control: values=%v err=%v", values, err)
	}
	for name, refused := range map[string]struct {
		effect    *semantic.DataEffect
		attribute core.CanonicalID
		value     string
	}{
		"disagrees with the input": {update, state, "open"},
		"outside the domain":       {update, state, "lost"},
		"key":                      {update, code, "A"},
		"row version":              {update, rev, "9"},
		"not stored":               {update, memo, "x"},
		"not an attribute":         {update, "demo.label.other", "x"},
		"not an update":            {create, state, "closed"},
	} {
		if _, err := merge(refused.effect, refused.attribute, refused.value); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	values := map[core.CanonicalID]string{code: "A"}
	if err := mergeFixedValues(world, update, values, map[core.CanonicalID]string{state: "lost"}); err == nil {
		t.Error("a value outside the domain that no input states was accepted")
	}
}
