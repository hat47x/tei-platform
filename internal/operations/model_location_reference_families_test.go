package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// These tests fix the reference families `model locate` walks. The expectations
// are written from the declaration fields of the World 遯ｶ繝ｻnot from the projection
// 遯ｶ繝ｻso a family that stops being walked, or is walked in one direction only,
// fails here rather than quietly returning a shorter list.
//
// The defect this covers: until 2026-12-02 the walk covered six families, all of
// them written from a data/pattern side. A rule constraining an attribute
// produced a link from the rule and none into the attribute, so
// `model locate -subject-kind semantic-attribute` answered "nothing references
// this" for a field three rules constrain, while `trace` on the same subject
// answered rows. An empty Incoming list must mean "nothing declares a reference
// to this", never "the family was not walked".

// linkWorld is a small World with one subject of every kind the link families
// name, including a rule that constrains an attribute and a relation, a
// capability with input/output, a derived type and an application that uses a
// namespace and a rule.
//
// LIMIT: this World is a fixture for the reference projection, not a World
// `tei validate` accepts. It leaves out declarations the product requires but
// that the projection does not read: the std.* types the attributes name, the
// query a browse pattern needs, and the relation a no-overlap rule needs. Making
// the fixture validate-clean is a separate piece of work, and coupling it here
// would make these tests fail whenever validation's requirements change — the
// dependency would run the wrong way. What these tests do assert is that a
// declaration present in the fields the projection reads produces the edge it
// names; whether the whole World is well formed is validation's question.
//
// The fixture also declares a capability with both a plain output and named
// outcomes, which the product refuses (SEMANTIC_CAPABILITY_OUTPUT_OUTCOME_CONFLICT).
// That is part of the same limit: the projection walks each field separately and
// is not the validator that forbids the combination.
func linkWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Types: []semantic.Type{
				{ID: "sales.order_id", Symbol: "orderId", Kind: semantic.TypeAlias, Underlying: "std.identifier"},
				{ID: "sales.dead_type", Symbol: "deadType", Kind: semantic.TypeAlias, Underlying: "sales.nowhere"},
			},
			Data: []semantic.Data{{
				ID: "sales.order", Symbol: "order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.quantity", Symbol: "quantity", TypeRef: "std.decimal"},
					{ID: "sales.order.shipped_on", Symbol: "shippedOn", TypeRef: "std.date"},
					{ID: "sales.order.deadline_on", Symbol: "deadlineOn", TypeRef: "std.date"},
					{ID: "sales.order.lot", Symbol: "lot", TypeRef: "std.code"},
					{ID: "sales.order.line_no", Symbol: "lineNo", TypeRef: "std.integer"},
				},
				Relations: []semantic.Relation{{
					ID: "sales.order.lines", Symbol: "lines", Target: "sales.order_line",
					Cardinality: semantic.CardinalityMany,
					Keys: []semantic.RelationKey{{
						SourceAttribute: "sales.order.line_no",
						TargetAttribute: "sales.order_line.line_no",
					}},
				}},
			}, {
				ID: "sales.order_line", Symbol: "orderLine",
				Attributes: []semantic.Attribute{
					{ID: "sales.order_line.line_no", Symbol: "lineNo", TypeRef: "std.integer"},
				},
			}},
			Validations: []semantic.Validation{
				{
					ID: "sales.order.quantity_positive", Symbol: "quantityPositive",
					Kind:      semantic.ValidationPositive,
					Attribute: "sales.order.quantity",
				},
				{
					ID: "sales.order.lines.line_no_unique", Symbol: "lineNoUnique",
					Kind:      semantic.ValidationRelationUnique,
					Attribute: "sales.order_line.line_no",
					Relation:  "sales.order.lines",
				},
				{
					ID: "sales.order.shipped_not_after_deadline", Symbol: "shippedNotAfterDeadline",
					Kind:      semantic.ValidationNotAfter,
					Attribute: "sales.order.shipped_on",
					Compared:  "sales.order.deadline_on",
				},
				{
					ID: "sales.order.lot_no_overlap", Symbol: "lotNoOverlap",
					Kind:      semantic.ValidationNoOverlap,
					Attribute: "sales.order.deadline_on",
					GroupBy:   "sales.order.lot",
				},
			},
			Capabilities: []semantic.Capability{{
				ID: "sales.order.submit", Symbol: "submit",
				Inputs:   []semantic.Parameter{{Name: "order", Type: "sales.order"}},
				Output:   "sales.order",
				Outcomes: []semantic.Outcome{{Name: "accepted", Payload: "sales.order_line"}},
			}},
		}},
		Applications: []application.Application{{
			ID:           "order_entry",
			SemanticUses: []core.CanonicalID{"sales"},
			Validations:  []core.CanonicalID{"sales.order.quantity_positive"},
			Patterns: []application.Pattern{{
				ID: "order_entry.order_record", Kind: application.PatternBrowse,
				Data: "sales.order",
			}},
		}},
	}
}

// linksOf picks the links of one role touching one subject, in either direction.
// It returns what the projection produced, so the expectation below can compare
// the whole family rather than a sampled member.
func linksOf(location ModelLocation, role string) (outgoing, incoming []ModelLocationLink) {
	for _, link := range location.Outgoing {
		if link.Role == role {
			outgoing = append(outgoing, link)
		}
	}
	for _, link := range location.Incoming {
		if link.Role == role {
			incoming = append(incoming, link)
		}
	}
	return outgoing, incoming
}

// A rule that constrains an attribute must be reachable from the attribute. This
// is the case the projection missed: `sales.order.quantity` was constrained by a
// rule and answered an empty Incoming list.
func TestLocateFindsTheRulesThatConstrainAnAttribute(t *testing.T) {
	got := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"}, 50)
	outgoing, incoming := linksOf(got, LinkRoleValidationAttribute)
	if len(outgoing) != 0 {
		t.Fatalf("an attribute declares no rule; outgoing=%+v", outgoing)
	}
	if len(incoming) != 1 {
		t.Fatalf("rules constraining sales.order.quantity: %+v", got.Incoming)
	}
	link := incoming[0]
	if link.From != (sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"}) {
		t.Fatalf("rule=%v", link.From)
	}
	if !link.Resolved {
		t.Fatalf("a declared rule target must resolve: %+v", link)
	}
}

// The same edge read from the rule side: the rule's own subject must list the
// attribute it constrains as outgoing, so the pair is walkable both ways and the
// two answers agree about the declaration.
func TestLocateReportsBothSidesOfARuleAttributeReference(t *testing.T) {
	rule := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"}, 50)
	outgoing, incoming := linksOf(rule, LinkRoleValidationAttribute)
	if len(incoming) != 0 {
		t.Fatalf("a rule is constrained by nothing; incoming=%+v", incoming)
	}
	if len(outgoing) != 1 ||
		outgoing[0].To != (sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"}) {
		t.Fatalf("rule outgoing=%+v", rule.Outgoing)
	}

	attr := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"}, 50)
	_, back := linksOf(attr, LinkRoleValidationAttribute)
	if len(back) != 1 || back[0].From != rule.Subject.Subject {
		t.Fatalf("the attribute and the rule disagree about the same edge: %+v", attr.Incoming)
	}
}

// A relation-unique rule names a relation as well as an attribute; both links
// exist and are separate, because they are different declarations (the relation
// is what the uniqueness is over, the attribute is what is unique within it).
func TestLocateSeparatesARulesRelationFromItsAttribute(t *testing.T) {
	rule := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.lines.line_no_unique"}, 50)
	attrOut, _ := linksOf(rule, LinkRoleValidationAttribute)
	relOut, _ := linksOf(rule, LinkRoleValidationRelation)
	if len(attrOut) != 1 || attrOut[0].To != (sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.line_no"}) {
		t.Fatalf("attribute side: %+v", rule.Outgoing)
	}
	if len(relOut) != 1 || relOut[0].To != (sourceindex.Subject{Kind: "semantic-relation", ID: "sales.order.lines"}) {
		t.Fatalf("relation side: %+v", rule.Outgoing)
	}

	rel := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-relation", ID: "sales.order.lines"}, 50)
	_, fromRule := linksOf(rel, LinkRoleValidationRelation)
	if len(fromRule) != 1 || fromRule[0].From != rule.Subject.Subject {
		t.Fatalf("the relation does not name the rule that constrains it: %+v", rel.Incoming)
	}
}

// not-after names a second attribute, and no-overlap names a grouping attribute.
// Both are declared references and both must be walkable from the attribute that
// receives them, or a reader cannot find the rule by the field it depends on.
func TestLocateWalksComparedAndGroupByAttributes(t *testing.T) {
	// sales.order.shipped_on is the attribute the rule constrains;
	// sales.order.deadline_on is the second attribute it compares against. The
	// two must be different links, because "this field is checked" and "this
	// field is the bound it is checked against" are different facts.
	shipped := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.shipped_on"}, 50)
	_, constrained := linksOf(shipped, LinkRoleValidationAttribute)
	if len(constrained) != 1 || constrained[0].From.ID != "sales.order.shipped_not_after_deadline" {
		t.Fatalf("the constrained attribute does not name its rule: %+v", shipped.Incoming)
	}
	_, comparedOnConstrained := linksOf(shipped, LinkRoleValidationCompared)
	if len(comparedOnConstrained) != 0 {
		t.Fatalf("the constrained attribute was also reported as the compared one: %+v", shipped.Incoming)
	}

	deadline := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.deadline_on"}, 50)
	_, compared := linksOf(deadline, LinkRoleValidationCompared)
	if len(compared) != 1 || compared[0].From.ID != "sales.order.shipped_not_after_deadline" {
		t.Fatalf("compared: %+v", deadline.Incoming)
	}

	// no-overlap groups rows by sales.order.lot; that attribute receives the
	// grouping reference, and sales.order.deadline_on only receives the
	// constrained-attribute one from the same rule.
	lot := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.lot"}, 50)
	_, fromGroup := linksOf(lot, LinkRoleValidationGroupBy)
	if len(fromGroup) != 1 || fromGroup[0].From.ID != "sales.order.lot_no_overlap" {
		t.Fatalf("the group-by attribute does not name its rule: %+v", lot.Incoming)
	}
}

// A relation key mapping names two attributes. The two roles are kept apart
// because "this attribute is the source of the join" and "this attribute is the
// target" are different facts; folding them into one role would let a reader
// take a target for a source.
func TestLocateSeparatesTheTwoSidesOfARelationKey(t *testing.T) {
	relation := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-relation", ID: "sales.order.lines"}, 50)
	sources, _ := linksOf(relation, LinkRoleRelationKeySource)
	targets, _ := linksOf(relation, LinkRoleRelationKeyTarget)
	if len(sources) != 1 || sources[0].To != (sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.line_no"}) {
		t.Fatalf("source side: %+v", relation.Outgoing)
	}
	if len(targets) != 1 || targets[0].To != (sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.line_no"}) {
		t.Fatalf("target side: %+v", relation.Outgoing)
	}

	// Both attributes belong to different Data elements with the same symbol;
	// the ID, not the symbol, is what the link carries.
	source := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.line_no"}, 50)
	_, fromSource := linksOf(source, LinkRoleRelationKeySource)
	if len(fromSource) != 1 || fromSource[0].From.ID != "sales.order.lines" {
		t.Fatalf("the source attribute does not name its relation: %+v", source.Incoming)
	}
	target := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.line_no"}, 50)
	_, fromTarget := linksOf(target, LinkRoleRelationKeyTarget)
	if len(fromTarget) != 1 || fromTarget[0].From.ID != "sales.order.lines" {
		t.Fatalf("the target attribute does not name its relation: %+v", target.Incoming)
	}
}

// A capability names its input, output and outcome payloads. The payload of an
// outcome is a data element here, not a type, so the projection must resolve the
// kind from the World instead of assuming every payload is a type.
func TestLocateResolvesCapabilityPayloadKinds(t *testing.T) {
	capability := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-capability", ID: "sales.order.submit"}, 50)
	inputs, _ := linksOf(capability, LinkRoleCapabilityInput)
	outputs, _ := linksOf(capability, LinkRoleCapabilityOutput)
	outcomes, _ := linksOf(capability, LinkRoleCapabilityOutcome)
	if len(inputs) != 1 || inputs[0].To != (sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}) {
		t.Fatalf("input: %+v", capability.Outgoing)
	}
	if len(outputs) != 1 || outputs[0].To != (sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}) {
		t.Fatalf("output: %+v", capability.Outgoing)
	}
	if len(outcomes) != 1 || outcomes[0].To != (sourceindex.Subject{Kind: "semantic-data", ID: "sales.order_line"}) {
		t.Fatalf("outcome: %+v", capability.Outgoing)
	}
	for _, link := range append(append(inputs, outputs...), outcomes...) {
		if !link.Resolved {
			t.Fatalf("a payload of a declared kind must resolve: %+v", link)
		}
	}

	data := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, 50)
	_, fromCapability := linksOf(data, LinkRoleCapabilityInput)
	if len(fromCapability) != 1 || fromCapability[0].From.ID != "sales.order.submit" {
		t.Fatalf("the payload does not name the capability that reads it: %+v", data.Incoming)
	}
}

// A payload ID that names both a type and a data element in the same World is
// ambiguous, and the link must say so. Picking the kind the scan met first would
// silently retarget a declared payload to a subject the author may not have
// meant, which is the failure mode the whole TypeRef/ID split exists to avoid.
func TestLocateRefusesToGuessAnAmbiguousPayloadKind(t *testing.T) {
	world := linkWorld()
	// The fixture already declares a data element named sales.order. Add a type
	// with the same canonical ID; the two are different catalog kinds and the
	// payload alone does not say which one was meant.
	world.Semantics[0].Types = append(world.Semantics[0].Types, semantic.Type{
		ID: "sales.order", Symbol: "orderAsType", Kind: semantic.TypeAlias, Underlying: "std.text",
	})
	capability := locate(t, world, sourceindex.Subject{Kind: "semantic-capability", ID: "sales.order.submit"}, 50)
	inputs, _ := linksOf(capability, LinkRoleCapabilityInput)
	if len(inputs) != 1 {
		t.Fatalf("a declared input was dropped: %+v", capability.Outgoing)
	}
	if inputs[0].Resolved {
		t.Fatalf("a payload that names two kinds must not resolve: %+v", inputs[0])
	}
	if inputs[0].To.ID != "sales.order" {
		t.Fatalf("the ambiguous payload was retargeted: %+v", inputs[0])
	}
}

// A derived type names its base type. An unresolvable base is reported with
// Resolved=false instead of being dropped, so "no base" and "a base this World
// does not declare" stay apart.
func TestLocateKeepsAnUnresolvableTypeBase(t *testing.T) {
	live := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-type", ID: "sales.order_id"}, 50)
	outgoing, _ := linksOf(live, LinkRoleTypeUnderlying)
	if len(outgoing) != 1 || outgoing[0].To != (sourceindex.Subject{Kind: "semantic-type", ID: "std.identifier"}) {
		t.Fatalf("base type: %+v", live.Outgoing)
	}
	if !outgoing[0].Resolved {
		// std.identifier is not declared in this synthetic World; the link is
		// kept and marked unresolved rather than silently dropped.
		t.Logf("base type reported unresolved because the fixture omits the prelude: %+v", outgoing[0])
	}

	dead := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-type", ID: "sales.dead_type"}, 50)
	deadOut, _ := linksOf(dead, LinkRoleTypeUnderlying)
	if len(deadOut) != 1 {
		t.Fatalf("an unresolvable base was dropped: %+v", dead.Outgoing)
	}
	if deadOut[0].Resolved {
		t.Fatalf("a base this World does not declare must not resolve: %+v", deadOut[0])
	}
	if deadOut[0].To != (sourceindex.Subject{Kind: "semantic-type", ID: "sales.nowhere"}) {
		t.Fatalf("the unresolved base was retargeted: %+v", deadOut[0])
	}
}

// An application names the namespaces and rules it uses. Without these links the
// application answered an empty outgoing list while the index held two declared
// dependencies for it.
func TestLocateWalksAnApplicationsDeclaredUses(t *testing.T) {
	app := locate(t, linkWorld(), sourceindex.Subject{Kind: "application", ID: "order_entry"}, 50)
	uses, _ := linksOf(app, LinkRoleApplicationSemantic)
	rules, _ := linksOf(app, LinkRoleApplicationValidation)
	if len(uses) != 1 || uses[0].To != (sourceindex.Subject{Kind: "semantic", ID: "sales"}) {
		t.Fatalf("uses semantic: %+v", app.Outgoing)
	}
	if len(rules) != 1 || rules[0].To != (sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"}) {
		t.Fatalf("uses validation: %+v", app.Outgoing)
	}

	rule := locate(t, linkWorld(), sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"}, 50)
	_, fromApp := linksOf(rule, LinkRoleApplicationValidation)
	if len(fromApp) != 1 || fromApp[0].From != (sourceindex.Subject{Kind: "application", ID: "order_entry"}) {
		t.Fatalf("the rule does not name the application that uses it: %+v", rule.Incoming)
	}
}

// A declared link to an ID this World does not declare is kept as unresolved.
// The rule-attribute family used to be walked in one direction only, so this
// guard is repeated for the added families rather than assumed from the six
// original ones.
func TestLocateKeepsUnresolvedLinksInTheAddedFamilies(t *testing.T) {
	world := linkWorld()
	world.Semantics[0].Validations = append(world.Semantics[0].Validations, semantic.Validation{
		ID: "sales.order.missing_subject", Symbol: "missingSubject",
		Kind: semantic.ValidationPositive, Attribute: "sales.order.not_there",
	})
	rule := locate(t, world, sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.missing_subject"}, 50)
	outgoing, _ := linksOf(rule, LinkRoleValidationAttribute)
	if len(outgoing) != 1 {
		t.Fatalf("an unresolved constrained attribute was dropped: %+v", rule.Outgoing)
	}
	if outgoing[0].Resolved {
		t.Fatalf("an attribute this World does not declare must not resolve: %+v", outgoing[0])
	}
	if outgoing[0].To != (sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.not_there"}) {
		t.Fatalf("the unresolved attribute was retargeted: %+v", outgoing[0])
	}
}
