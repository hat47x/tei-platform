package syntax

import (
	"os"
	"testing"
)

// An effect rule names three kinds of identity: the capability whose commit
// triggers it (`on capability <id>`), the Data its effect writes
// (`effect <kind> <data>`), and the capability it delegates to
// (`via capability <id>`). The value parser reads them into
// semantic.EffectRule.OnCapability/EffectKind/EffectData/ViaCapability; the
// anchor pass used to walk the body with skipSemanticPeriodBody, which
// discarded every token. Nothing else records where an effect rule names its
// trigger, its data effect, or the capability it delegates to, so a typed edit
// on any of them had no anchor to replace.
//
// The fixture is the real authored source shipped under
// examples/first-integration, so the expectation is written from the same
// declarations a user reads.
func TestSemanticAnchorsIncludeEffectRuleReferences(t *testing.T) {
	raw, err := os.ReadFile("../../examples/first-integration/semantic/warehouse/pick.tei")
	if err != nil {
		t.Fatalf("the shipped example is required for this test: %v", err)
	}
	src := string(raw)
	anchored, err := ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// The two rules share one trigger capability; the shared spelling is
	// counted per rule, so the total is four capability usages. The anchors
	// are usages of DECLARED subjects: a `on capability` / `via capability`
	// token indexes as a semantic-capability usage and an `effect <kind> <data>`
	// token as a semantic-data usage, the same way a validation body's
	// attribute indexes as a semantic-attribute usage. The declaration anchors
	// of the same subjects are not counted here — only the usage flag.
	want := map[string]int{
		"warehouse.pick.confirm":    2,
		"warehouse.stock.consume":   1,
		"warehouse.movement.record": 1,
	}
	capabilities := map[string]int{}
	datas := map[string]int{}
	for _, anchor := range anchored.Anchors {
		switch anchor.Kind {
		case "semantic-capability":
			if !anchor.Usage {
				continue
			}
			capabilities[anchor.ID]++
			if start, end := anchor.Anchor.Start.Offset, anchor.Anchor.End.Offset; start >= end || end > len(src) || src[start:end] != anchor.ID {
				t.Errorf("%s: range [%d,%d) holds %q", anchor.ID, start, end, src[start:end])
			}
		case "semantic-data":
			if !anchor.Usage {
				continue
			}
			datas[anchor.ID]++
			if start, end := anchor.Anchor.Start.Offset, anchor.Anchor.End.Offset; start >= end || end > len(src) || src[start:end] != anchor.ID {
				t.Errorf("%s: range [%d,%d) holds %q", anchor.ID, start, end, src[start:end])
			}
		}
	}
	for id, count := range want {
		if capabilities[id] != count {
			t.Errorf("capability %s anchored %d times, want %d; got %+v", id, capabilities[id], count, capabilities)
		}
	}
	if len(capabilities) != len(want) {
		t.Errorf("capability anchors = %+v, want %+v", capabilities, want)
	}
	// The two effects write the same Data (`warehouse.stock`), once per rule.
	if datas["warehouse.stock"] != 2 {
		t.Errorf("data warehouse.stock anchored %d times, want 2; got %+v", datas["warehouse.stock"], datas)
	}
}

// The effect rules themselves are declared where they are written; the
// identities they name are usages, not declarations. The usage flag separates
// the two on the same subject: the trigger capability is declared once and
// named twice.
func TestSemanticAnchorEffectRuleIsDeclaredNotItsReferences(t *testing.T) {
	raw, err := os.ReadFile("../../examples/first-integration/semantic/warehouse/pick.tei")
	if err != nil {
		t.Fatalf("the shipped example is required for this test: %v", err)
	}
	anchored, err := ParseSemanticFileAnchored(string(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	declarations := map[string]int{}
	usages := map[string]int{}
	for _, anchor := range anchored.Anchors {
		if anchor.Usage {
			usages[anchor.Kind+"|"+anchor.ID]++
		} else {
			declarations[anchor.Kind+"|"+anchor.ID]++
		}
	}
	if declarations["semantic-effect-rule|warehouse.pick.moves_stock"] != 1 {
		t.Fatalf("the first effect rule is not declared exactly once: %+v", declarations)
	}
	if declarations["semantic-effect-rule|warehouse.pick.records_movement"] != 1 {
		t.Fatalf("the second effect rule is not declared exactly once: %+v", declarations)
	}
	if declarations["semantic-capability|warehouse.pick.confirm"] != 1 {
		t.Fatalf("the trigger capability is not declared exactly once: %+v", declarations)
	}
	// The two effect rules name the trigger capability twice more; those are
	// usages, not extra declarations.
	if usages["semantic-capability|warehouse.pick.confirm"] != 2 {
		t.Fatalf("the trigger capability is not used exactly twice: %+v", usages)
	}
	if usages["semantic-data|warehouse.stock"] != 2 {
		t.Fatalf("the data effect is not used exactly twice: %+v", usages)
	}
}

// A run plan names its operations, keys and outputs. The anchor pass used to
// walk the body with skipSemanticPeriodBody, which discarded every token.
func TestSemanticAnchorsIncludeRunPlanReferences(t *testing.T) {
	src := `namespace warehouse

run-plan warehouse.pick.run {
    operation warehouse.pick.confirm
    key warehouse.pick.pick_id
    output warehouse.stock
    concurrency serial
    resume from-start
    autonomy guided
}
`
	anchored, err := ParseSemanticFileAnchored(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	refs := map[string]int{}
	for _, anchor := range anchored.Anchors {
		if anchor.Kind != "semantic-run-plan-reference" {
			continue
		}
		refs[anchor.ID]++
		start, end := anchor.Anchor.Start.Offset, anchor.Anchor.End.Offset
		if start >= end || end > len(src) || src[start:end] != anchor.ID {
			t.Errorf("%s: range [%d,%d) holds %q", anchor.ID, start, end, src[start:end])
		}
	}
	want := map[string]int{
		"warehouse.pick.confirm": 1,
		"warehouse.pick.pick_id": 1,
		"warehouse.stock":        1,
	}
	for id, count := range want {
		if refs[id] != count {
			t.Errorf("run-plan reference %s anchored %d times, want %d; got %+v", id, refs[id], count, refs)
		}
	}
	if len(refs) != len(want) {
		t.Errorf("run-plan references = %+v, want %+v", refs, want)
	}
}
