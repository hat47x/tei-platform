package validation

import (
	"slices"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
	"tei/internal/semantic"
)

func applicationPatternInteractionWorld() ir.World {
	w := validApplicationPatternWorld()
	w.Semantics[0].Data[0].Attributes = []semantic.Attribute{
		{ID: "sales.order.order_id", TypeRef: "std.identifier"},
		{ID: "sales.order.customer_id", TypeRef: "customer.customer_id"},
	}
	w.Semantics[1].Data[0].Attributes = []semantic.Attribute{
		{ID: "customer.customer.customer_id", TypeRef: "customer.customer_id"},
		{ID: "customer.customer.name", TypeRef: "std.text"},
	}
	w.Applications[0].Patterns = append(w.Applications[0].Patterns,
		application.Pattern{
			ID:         "order_entry.customer_reference",
			Kind:       application.PatternReference,
			Relation:   "sales.order.customer",
			Datasource: "master",
		},
		application.Pattern{
			ID:   "order_entry.order_record",
			Kind: application.PatternRecord,
			Data: "sales.order",
			Interaction: &application.Interaction{
				Items: []application.InteractionItem{
					{Attribute: "sales.order.order_id"},
					{
						Attribute: "sales.order.customer_id",
						Lookup: &application.InteractionLookup{
							Pattern:         "order_entry.customer_reference",
							TargetAttribute: "customer.customer.customer_id",
						},
					},
				},
				Navigations: []application.InteractionNavigation{{From: "order_entry.recent_orders"}},
			},
		},
	)
	return w
}

func interactionItem(t *testing.T, w *ir.World, attribute core.CanonicalID) *application.InteractionItem {
	t.Helper()
	for i := range w.Applications[0].Patterns {
		pattern := &w.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.order_record" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Items {
			if pattern.Interaction.Items[j].Attribute == attribute {
				return &pattern.Interaction.Items[j]
			}
		}
	}
	t.Fatalf("interaction item %s not found", attribute)
	return nil
}

func TestValidateApplicationPatternsAcceptsRecordInteraction(t *testing.T) {
	w := applicationPatternInteractionWorld()

	if ds := validateApplicationPatterns(w); len(ds) != 0 {
		t.Fatalf("valid record interaction diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsUnknownInteractionItem(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications[0].Patterns[2].Interaction.Items = append(
		w.Applications[0].Patterns[2].Interaction.Items,
		application.InteractionItem{Attribute: "sales.order.missing"},
	)

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "UNKNOWN_APPLICATION_PATTERN_INTERACTION_ITEM") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsDuplicateInteractionItem(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications[0].Patterns[2].Interaction.Items = append(
		w.Applications[0].Patterns[2].Interaction.Items,
		application.InteractionItem{Attribute: "sales.order.order_id"},
	)

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_ITEM_DUPLICATE") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsLookupTypeMismatch(t *testing.T) {
	w := applicationPatternInteractionWorld()
	interactionItem(t, &w, "sales.order.customer_id").Lookup.TargetAttribute = "customer.customer.name"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_LOOKUP_TYPE_MISMATCH") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsLookupNotReference(t *testing.T) {
	w := applicationPatternInteractionWorld()
	interactionItem(t, &w, "sales.order.customer_id").Lookup.Pattern = "order_entry.recent_orders"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_LOOKUP_NOT_REFERENCE") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsNavigationNotBrowse(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications[0].Patterns[2].Interaction.Navigations[0].From = "order_entry.order_record"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_NAVIGATION_NOT_BROWSE") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsInteractionOnBrowse(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications[0].Patterns[0].Interaction = &application.Interaction{
		Items: []application.InteractionItem{{Attribute: "sales.order.order_id"}},
	}

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_NOT_ALLOWED") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsUnknownLookupPattern(t *testing.T) {
	w := applicationPatternInteractionWorld()
	interactionItem(t, &w, "sales.order.customer_id").Lookup.Pattern = "order_entry.missing"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "UNKNOWN_APPLICATION_PATTERN_INTERACTION_LOOKUP_PATTERN") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsLookupApplicationMismatch(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications = append(w.Applications, application.Application{
		ID:        "other_app",
		Databases: []application.DatabaseRequirement{{Alias: "master", Access: database.AccessRead}},
		Patterns: []application.Pattern{{
			ID:         "other_app.customer_reference",
			Kind:       application.PatternReference,
			Relation:   "sales.order.customer",
			Datasource: "master",
		}},
	})
	interactionItem(t, &w, "sales.order.customer_id").Lookup.Pattern = "other_app.customer_reference"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_LOOKUP_APPLICATION_MISMATCH") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsUnknownLookupTargetAttribute(t *testing.T) {
	w := applicationPatternInteractionWorld()
	interactionItem(t, &w, "sales.order.customer_id").Lookup.TargetAttribute = "customer.customer.missing"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "UNKNOWN_APPLICATION_PATTERN_INTERACTION_LOOKUP_ATTRIBUTE") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsNavigationApplicationMismatch(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications = append(w.Applications, application.Application{
		ID:        "other_app",
		Databases: []application.DatabaseRequirement{{Alias: "sales", Access: database.AccessRead}},
		Patterns: []application.Pattern{{
			ID:    "other_app.recent_orders",
			Kind:  application.PatternBrowse,
			Data:  "sales.order",
			Query: "order_entry.recent_orders",
		}},
	})
	w.Applications[0].Patterns[2].Interaction.Navigations[0].From = "other_app.recent_orders"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_NAVIGATION_APPLICATION_MISMATCH") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsNavigationDataMismatch(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications[0].Patterns[0].Data = "customer.customer"

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_NAVIGATION_DATA_MISMATCH") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

func TestValidateApplicationPatternsReportsLookupSemanticNotUsed(t *testing.T) {
	w := applicationPatternInteractionWorld()
	w.Applications[0].SemanticUses = []core.CanonicalID{"sales"}

	ds := validateApplicationPatterns(w)
	if diagnosticByCode(ds, "APPLICATION_PATTERN_INTERACTION_LOOKUP_SEMANTIC_NOT_USED") == nil {
		t.Fatalf("diagnostics=%#v", ds)
	}
}

// lookupKeyWorldは、Relationがkey対応を明示し、同型の別属性が両側にある世界を返す。
// customer_codeは同型だがRelationが参照していない（代替キーとして宣言するかは各試験が決める）。
func lookupKeyWorld() ir.World {
	w := applicationPatternInteractionWorld()
	w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.order.customer_code", TypeRef: "customer.customer_id"})
	w.Semantics[1].Data[0].Attributes = append(w.Semantics[1].Data[0].Attributes,
		semantic.Attribute{ID: "customer.customer.customer_code", TypeRef: "customer.customer_id"})
	w.Semantics[0].Data[0].Relations[0].Keys = []semantic.RelationKey{
		{SourceAttribute: "sales.order.customer_id", TargetAttribute: "customer.customer.customer_id"},
	}
	return w
}

const lookupNotKey = "APPLICATION_PATTERN_INTERACTION_LOOKUP_NOT_RELATION_KEY"

func TestLookupAcceptsDeclaredRelationKey(t *testing.T) {
	if ds := validateApplicationPatterns(lookupKeyWorld()); diagnosticByCode(ds, lookupNotKey) != nil {
		t.Fatalf("declared key pair rejected: %#v", ds)
	}
}

func TestLookupRejectsSameTypedAttributeTheRelationDoesNotReference(t *testing.T) {
	w := lookupKeyWorld()
	interactionItem(t, &w, "sales.order.customer_id").Lookup.TargetAttribute = "customer.customer.customer_code"
	if ds := validateApplicationPatterns(w); diagnosticByCode(ds, lookupNotKey) == nil {
		t.Fatalf("a same-typed target outside the relation keys was accepted: %#v", ds)
	}
}

func TestLookupRejectsSameTypedItemOutsideTheKeyPair(t *testing.T) {
	w := lookupKeyWorld()
	item := interactionItem(t, &w, "sales.order.customer_id")
	item.Attribute = "sales.order.customer_code"
	if ds := validateApplicationPatterns(w); diagnosticByCode(ds, lookupNotKey) == nil {
		t.Fatalf("a same-typed item outside the key pair was accepted: %#v", ds)
	}
}

// 代替キー: Relationが別のkey対応も宣言していれば、その対応を選ぶlookupは通る。
// 主キーだけには制限しない。
func TestLookupKeepsAnAlternateKeyTheRelationDeclares(t *testing.T) {
	w := lookupKeyWorld()
	w.Semantics[0].Data[0].Relations[0].Keys = append(w.Semantics[0].Data[0].Relations[0].Keys,
		semantic.RelationKey{SourceAttribute: "sales.order.customer_code", TargetAttribute: "customer.customer.customer_code"})
	item := interactionItem(t, &w, "sales.order.customer_id")
	item.Attribute = "sales.order.customer_code"
	item.Lookup.TargetAttribute = "customer.customer.customer_code"
	if ds := validateApplicationPatterns(w); diagnosticByCode(ds, lookupNotKey) != nil {
		t.Fatalf("a declared alternate key was rejected: %#v", ds)
	}
}

// keylessなRelationはkey対応を宣言していない。根拠がないので制限しない（決める点は未決）。
func TestLookupThroughAKeylessRelationIsNotRestricted(t *testing.T) {
	w := lookupKeyWorld()
	w.Semantics[0].Data[0].Relations[0].Keys = nil
	interactionItem(t, &w, "sales.order.customer_id").Lookup.TargetAttribute = "customer.customer.customer_code"
	if ds := validateApplicationPatterns(w); diagnosticByCode(ds, lookupNotKey) != nil {
		t.Fatalf("a keyless relation was restricted without a contract basis: %#v", ds)
	}
}

func TestLookupOutputs(t *testing.T) {
	const prefix = "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_"
	name := application.InteractionLookupOutput{SourceAttribute: "customer.customer.name", Item: "sales.order.ship_name"}
	for label, c := range map[string]struct {
		outputs []application.InteractionLookupOutput
		change  func(*ir.World)
		want    string
	}{
		"declared":       {outputs: []application.InteractionLookupOutput{name}},
		"unknown source": {outputs: []application.InteractionLookupOutput{{SourceAttribute: "customer.customer.missing", Item: name.Item}}, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_SOURCE_UNKNOWN"},
		"not an item":    {outputs: []application.InteractionLookupOutput{{SourceAttribute: name.SourceAttribute, Item: "sales.order.customer_code"}}, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_ITEM_UNKNOWN"},
		"other type":     {outputs: []application.InteractionLookupOutput{{SourceAttribute: "customer.customer.customer_id", Item: name.Item}}, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_TYPE_MISMATCH"},
		"two sources":    {outputs: []application.InteractionLookupOutput{name, name}, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_ITEM_DUPLICATE"},
		"two lookups": {outputs: []application.InteractionLookupOutput{name},
			change: func(w *ir.World) {
				// Another item selects its own row and fills the same item.
				for i := range w.Applications[0].Patterns {
					if p := &w.Applications[0].Patterns[i]; p.ID == "order_entry.order_record" {
						second := *interactionItem(t, w, "sales.order.customer_id")
						second.Attribute = "sales.order.customer_code"
						p.Interaction.Items = append(p.Interaction.Items, second)
					}
				}
			}, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_ITEM_DUPLICATE"},
		"the key itself": {outputs: []application.InteractionLookupOutput{{SourceAttribute: "customer.customer.customer_id", Item: "sales.order.customer_id"}}, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_ITEM_IS_SELECTION"},
		"another lookup's key": {outputs: []application.InteractionLookupOutput{name},
			change: func(w *ir.World) {
				// A second lookup selects through (customer_code, ship_name); only customer_code is its item.
				relations := &w.Semantics[0].Data[0].Relations
				second := (*relations)[0]
				second.ID = "sales.order.second"
				second.Keys = []semantic.RelationKey{
					{SourceAttribute: "sales.order.customer_code", TargetAttribute: "customer.customer.customer_code"},
					{SourceAttribute: name.Item, TargetAttribute: "customer.customer.name"},
				}
				*relations = append(*relations, second)
				for i := range w.Applications[0].Patterns {
					if p := w.Applications[0].Patterns[i]; p.Kind == application.PatternReference && p.Relation == (*relations)[0].ID {
						p.ID, p.Relation = "order_entry.second_reference", second.ID
						w.Applications[0].Patterns = append(w.Applications[0].Patterns, p)
						break
					}
				}
				for i := range w.Applications[0].Patterns {
					if p := &w.Applications[0].Patterns[i]; p.ID == "order_entry.order_record" {
						p.Interaction.Items = append(p.Interaction.Items, application.InteractionItem{
							Attribute: "sales.order.customer_code",
							Lookup:    &application.InteractionLookup{Pattern: "order_entry.second_reference", TargetAttribute: "customer.customer.customer_code"},
						})
					}
				}
			}, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_ITEM_IS_SELECTION"},
		"keyless relation": {outputs: []application.InteractionLookupOutput{name},
			change: func(w *ir.World) { w.Semantics[0].Data[0].Relations[0].Keys = nil }, want: "APPLICATION_PATTERN_INTERACTION_LOOKUP_OUTPUT_KEYLESS"},
	} {
		w := lookupKeyWorld()
		w.Semantics[0].Data[0].Attributes = append(w.Semantics[0].Data[0].Attributes, semantic.Attribute{ID: name.Item, TypeRef: "std.text"})
		interactionItem(t, &w, "sales.order.customer_id").Lookup.Outputs = c.outputs
		for i := range w.Applications[0].Patterns {
			if p := &w.Applications[0].Patterns[i]; p.ID == "order_entry.order_record" {
				p.Interaction.Items = append(p.Interaction.Items, application.InteractionItem{Attribute: name.Item})
			}
		}
		if c.change != nil {
			c.change(&w)
		}
		var got []string
		for _, d := range validateApplicationPatterns(w) {
			if strings.HasPrefix(d.Code, prefix) {
				got = append(got, d.Code)
			}
		}
		if c.want == "" && len(got) != 0 || c.want != "" && !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: codes=%v, want %q", label, got, c.want)
		}
	}
}
