package syntax_test

import (
	"slices"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/syntax"
)

func TestParseRecordApplicationPatternInteraction(t *testing.T) {
	src := `pattern order_entry.order_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        item sales.order.customer_id lookup order_entry.customer_reference customer.customer.customer_id
        navigate from order_entry.recent_orders
    }
}`

	got, err := syntax.NewParser(src).ParseApplicationPattern()
	if err != nil {
		t.Fatalf("parse pattern: %v", err)
	}
	if got.Interaction == nil {
		t.Fatal("interactionが読み取られていません")
	}
	if len(got.Interaction.Items) != 2 {
		t.Fatalf("items=%#v", got.Interaction.Items)
	}
	if got.Interaction.Items[0].Attribute != core.CanonicalID("sales.order.order_id") || got.Interaction.Items[0].Lookup != nil {
		t.Fatalf("first item=%#v", got.Interaction.Items[0])
	}
	lookup := got.Interaction.Items[1].Lookup
	if lookup == nil || lookup.Pattern != core.CanonicalID("order_entry.customer_reference") || lookup.TargetAttribute != core.CanonicalID("customer.customer.customer_id") {
		t.Fatalf("lookup=%#v", lookup)
	}
	if len(got.Interaction.Navigations) != 1 || got.Interaction.Navigations[0].From != core.CanonicalID("order_entry.recent_orders") {
		t.Fatalf("navigations=%#v", got.Interaction.Navigations)
	}
}

func TestParseRecordApplicationPatternInteractionRejectsUnknownEntry(t *testing.T) {
	src := `pattern order_entry.order_record record {
    data sales.order
    interaction {
        column sales.order.order_id
    }
}`

	if _, err := syntax.NewParser(src).ParseApplicationPattern(); err == nil {
		t.Fatal("interaction内の未知の項目を拒否していません")
	}
}

func TestParseRecordApplicationPatternInteractionRejectsDuplicateBlock(t *testing.T) {
	src := `pattern order_entry.order_record record {
    data sales.order
    interaction {
        item sales.order.order_id
    }
    interaction {
        item sales.order.customer_id
    }
}`

	if _, err := syntax.NewParser(src).ParseApplicationPattern(); err == nil {
		t.Fatal("interactionの重複を拒否していません")
	}
}

func TestParseRecordApplicationPatternInteractionRejectsEmptyBlock(t *testing.T) {
	src := `pattern order_entry.order_record record {
    data sales.order
    interaction {
    }
}`

	if _, err := syntax.NewParser(src).ParseApplicationPattern(); err == nil {
		t.Fatal("空のinteractionを拒否していません")
	}
}

func TestParseRecordApplicationPatternInteractionRejectsLookupWithoutTarget(t *testing.T) {
	src := `pattern order_entry.order_record record {
    data sales.order
    interaction {
        item sales.order.customer_id lookup order_entry.customer_reference
    }
}`

	if _, err := syntax.NewParser(src).ParseApplicationPattern(); err == nil {
		t.Fatal("lookupのtarget attributeがない宣言を拒否していません")
	}
}

func TestParseRecordApplicationPatternInteractionCommand(t *testing.T) {
	src := `pattern order_entry.order_record record {
    data sales.order
    interaction {
        command sales.confirm_order
    }
}`
	got, err := syntax.NewParser(src).ParseApplicationPattern()
	if err != nil {
		t.Fatalf("parse pattern: %v", err)
	}
	if got.Interaction == nil || len(got.Interaction.Commands) != 1 {
		t.Fatalf("commands=%#v", got.Interaction)
	}
	if got.Interaction.Commands[0].Capability != core.CanonicalID("sales.confirm_order") {
		t.Fatalf("command=%#v", got.Interaction.Commands[0])
	}
}

func TestParseRecordApplicationPatternInteractionCommandInputs(t *testing.T) {
	src := `pattern order_entry.order_record record {
    data sales.order
    interaction {
        command sales.submit_order {
            input order sales.order.order_id
        }
    }
}`
	got, err := syntax.NewParser(src).ParseApplicationPattern()
	if err != nil {
		t.Fatal(err)
	}
	if got.Interaction == nil || len(got.Interaction.Commands) != 1 {
		t.Fatalf("commands=%#v", got.Interaction)
	}
	command := got.Interaction.Commands[0]
	if len(command.Inputs) != 1 || command.Inputs[0].Name != "order" || command.Inputs[0].Attribute != "sales.order.order_id" {
		t.Fatalf("command=%#v", command)
	}
}

func TestParseInteractionLookupOutputs(t *testing.T) {
	parse := func(body string) (application.Pattern, error) {
		return syntax.NewParser(`pattern a.order record {
    data s.order
    interaction {
        item s.order.customer_id lookup a.customer s.customer.customer_id ` + body + `
        item s.order.ship_postal
    }
}`).ParseApplicationPattern()
	}
	got, err := parse("{\n output s.customer.postal -> s.order.ship_postal\n output s.customer.phone -> s.order.ship_phone\n }")
	if err != nil {
		t.Fatal(err)
	}
	want := []application.InteractionLookupOutput{
		{SourceAttribute: "s.customer.postal", Item: "s.order.ship_postal"},
		{SourceAttribute: "s.customer.phone", Item: "s.order.ship_phone"},
	}
	if len(got.Interaction.Items) != 2 || !slices.Equal(got.Interaction.Items[0].Lookup.Outputs, want) {
		t.Fatalf("items=%#v", got.Interaction.Items)
	}
	for _, body := range []string{"{ }", "{ output s.customer.postal s.order.ship_postal }", "{ input s.customer.postal -> s.order.ship_postal }"} {
		if _, err := parse(body); err == nil {
			t.Errorf("%s was accepted", body)
		}
	}
}
