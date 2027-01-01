// Package targetgen turns an accepted Workspace into a runnable application
// (#1121, #5774).
//
// It is the piece between the two halves that already existed:
//
//   - goemit lowers individual Rules to Go functions;
//   - publish writes a generation plus its input record and manifest.
//
// targetgen chooses which Rules a Workspace can realize, resolves the types and
// operator implementations they need, lowers them through goemit, writes a
// caller that reads a record of values and prints each Rule's answer, and
// hands the whole set to publish.
//
// A target application is therefore the Workspace's Rules plus a generated
// caller. Nothing in the emitted code imports TEI; the application builds and
// runs on its own, which is what makes it a target rather than a reference.
//
// verify.go asks a built executable the caller's records and compares the
// printed answers with the answers the caller expected. That comparison is the
// caller's own test of an executable this run built; it is not a second
// evaluator, and it does not decide that the Rule is correct.
//
// What it does not do: it does not accept meaning, grant execution authority,
// select a Provider, or decide that a Rule is correct. A generated answer is
// the Rule's answer evaluated by generated code, not an owner's approval.
package targetgen

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"tei/internal/codegen/checkout"
	"tei/internal/codegen/goemit"
	"tei/internal/codegen/inputrecord"
	"tei/internal/codegen/record"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// Generation names the target application this package produces.
const Generation = "tei.targetgen/go-application/v0"

// GenerationVersion identifies the built-in Go generator in input records.
const GenerationVersion = "1.0.0"

// GeneratorModule is the Go module that holds the generator. A generated
// application must not link it: an artifact that did could not run on a Host
// that does not have the TEI checkout. The build closure records that the
// question was asked and answers it, and the build refuses an artifact that
// links it.
const GeneratorModule = "tei"

// Options are the inputs of one generation.
type Options struct {
	// Root is the Workspace directory to load.
	Root string
	// Rules is the Rule IDs to lower. Empty selects every Rule the generator
	// can realize. A named Rule that cannot be realized is an error, not a
	// silently skipped one.
	Rules []string
	// PackageName is the package clause of the emitted Go. It is "main" for
	// a runnable application.
	PackageName string
	// Checkout describes the checkout the generation runs in, when the caller
	// knows it. It is passed through to the input record.
	Checkout Checkout
	// ObserveCheckout makes Generate observe the checkout itself, with
	// checkout.Observe. It fills Options.Checkout from the Workspace path,
	// so the input record names the commit and the uncommitted changes
	// without the caller having to read Git. A caller that already observed
	// the checkout leaves this false and passes Options.Checkout instead.
	ObserveCheckout bool
	// ReaderID names the declared reader the application should read rows
	// with. Without it a generation that finds exactly one fitting reader uses
	// it, and one that finds several is refused rather than guessing.
	ReaderID string
	// DetailReaderID names a second declared reader the generated application
	// can open by key after a list row is selected. It is read-only and carries
	// no Rules; its screen and identity route live under /detail.
	DetailReaderID string
	// DetailInputFromRow binds each detail reader input to an Attribute the
	// list reader fills. The binding is explicit: the generator does not infer
	// a detail key from equal input names or from a display position.
	DetailInputFromRow map[string]string
	// OperationID names a derived update or create operation (for example
	// order_entry.update.sales.order_line) whose declared http-api route the
	// application serves. The route, key and changeable inputs are derived;
	// empty means the application only reads.
	OperationID string
	// OperationIDs names several derived operations whose declared http-api
	// routes the same generated application serves. Each operation keeps its
	// own declared route, key, mutable inputs, fixed values and version. Empty
	// keeps the single OperationID behaviour unchanged.
	OperationIDs []string
	// Writer binds one update to environment/alias/mapping at generation time.
	Writer string
	// InitialFilterPattern explicitly binds a browse Application Pattern's
	// Filter initial values to the primary reader's screen inputs. It is the
	// explicit screen binding (#6070): a Filter.Parameter matches
	// ReaderInput.Input, and only Filter.Initial is taken from the pattern.
	// The reader's Query and its other consumers do not receive the initial.
	InitialFilterPattern string
}

// Checkout is what the caller observed about its checkout. It is optional: a
// generation outside a checkout leaves it zero and the input record then
// reports no commit.
type Checkout struct {
	Commit  string
	Changes []record.ChangedFile
}

// Rule is one Rule chosen for the target application.
type Rule struct {
	ID   string
	Kind semantic.ValidationKind
	// Attribute is the value the Rule constrains.
	Attribute string
	// AttributeType is the resolved numeric type of that Attribute: the
	// root type, not an alias of one. It tells the generated caller which
	// parser reads the value, so a value the type cannot carry is refused
	// instead of being rounded into the Rule.
	AttributeType string
	// HighAttribute is the upper bound of a within Rule.
	HighAttribute string
	// HighAttributeType is the resolved numeric type of that upper bound.
	// It may differ from AttributeType, so the generated caller reads each
	// with its own parser.
	HighAttributeType string
	// LimitAttribute and LimitAttributeType name the typed limit of an at-most Rule.
	LimitAttribute     string
	LimitAttributeType string
	// FloorAttribute and FloorAttributeType name the typed floor of an at-least Rule.
	FloorAttribute     string
	FloorAttributeType string
	// Presence states that this Rule's selected implementation is one of the
	// built-in presence rules (is-present / is-absent). The generated caller
	// reports whether the Attribute was read and holds a value.
	Presence bool
	// ComparedAttribute and ComparedAttributeType name the trigger Attribute of
	// a required-if Rule: the Attribute whose presence makes Attribute required.
	ComparedAttribute     string
	ComparedAttributeType string
	// RequiredIf states that this Rule has the required-if kind.
	RequiredIf bool
	// Relation and RelationKeyName the relation and key Attribute of a
	// relation-unique Rule. RelationUnique is true when this Rule reads the
	// relation as a whole instead of one record.
	Relation       string
	RelationKey    string
	RelationUnique bool
	// OverlapStart, OverlapEnd and OverlapGroup name the period and grouping
	// of a no-overlap Rule. NoOverlap is true when this Rule reads the periods
	// of the relation as a whole.
	OverlapStart string
	OverlapEnd   string
	OverlapGroup string
	OpenEnded    bool
	Grouped      bool
	NoOverlap    bool
	// RowComparison states that this Rule compares one numeric column of the
	// relation rows with a limit or floor column (or constant). RowKind names
	// the comparison and the other fields carry its resolved inputs.
	RowComparison bool
	RowKind       string
	ValueKind     string
	OtherKind     string
	LimitColumn   string
	LimitValue    string
	LowColumn     string
	LowValue      string
	HighColumn    string
	HighValue     string
	ValueAbsentAs string
	LimitAbsentAs string
	RowPolicy     string
	// File is the generated Go file, relative to the output directory.
	File string
}

// Application is one generated target application, before it is published.
type Application struct {
	// Files are the generated Go files plus the caller.
	Files []record.FileContent
	// Input is what the generation read.
	Input record.InputRecord
	// Rules lists the Rules that were lowered, sorted by ID.
	Rules []Rule
	// Skipped lists the Rules the generation did not lower because the caller
	// did not name rules: the selection then takes every rule the generator can
	// realize, and says which ones it could not. Naming a skipped rule is an
	// error instead of a skip.
	Skipped []SkippedRule
	// Emitted is the goemit output the generated files came from.
	Emitted goemit.Output
	// Reader is the declared way this application reads real rows, when the
	// caller named one or exactly one fits the selected Rules. A nil pointer
	// means the application reads a record through its input instead.
	Reader *Reader
	// DetailReader is the optional second reader the application exposes under
	// /detail. It is read-only and answers no Rules of its own.
	DetailReader *Reader
	// DetailBindings maps each detail reader input to a list-row Attribute.
	DetailBindings map[string]string
	// Operation is the declared update route, when the caller named one.
	Operation *Operation
	// Operations are the several declared update routes when the caller named
	// more than one operation. Operation stays nil in that case.
	Operations []Operation
	// Warnings are the Workspace diagnostics the product reports but still reads.
	// They are carried so a caller can report them; a warning is not a refusal.
	Warnings []string
	// StandardFunctions lists the standard business parts' functions the
	// Workspace declares, with what this generation does about each one. The
	// Go application target carries Rules, not injected standard functions,
	// so a Workspace that declares them is told that here rather than left to
	// infer their absence from silence. It is empty for a Workspace that
	// declares none.
	StandardFunctions []StandardFunctionReport
}

// SkippedRule is one Rule the default selection did not lower, with the reason
// the generator gave and a machine-readable Code for it. It is reported so a
// caller that omitted -rule can see which rules its application does not carry.
//
// The Code is what a caller branches on. The Reason is prose for a person: a
// caller that matched the sentence would break the day the wording is improved,
// and a rule that was skipped must stay visible as skipped rather than being
// read as a rule that was answered "undecided".
type SkippedRule struct {
	ID     string
	Reason string
	// Code names why the Rule was not lowered. It is one of the SkipCode
	// values below.
	Code string
}

// RuleNotLowerableError is the refusal a generation gives when the caller named
// a Rule this target does not lower. Naming a Rule and getting nothing for it is
// an error rather than a skip: a caller that asked for that Rule has to hear it.
//
// It carries the Rule, the reason and a Code so a caller can report which Rule
// to fix and what kind of fix it is, and the CLI maps it to
// TARGET_RULE_NOT_LOWERABLE, so the refusal is machine-readable on both sides.
type RuleNotLowerableError struct {
	ID     string
	Reason string
	// Code is one of the SkipCode values: the same vocabulary a SkippedRule
	// carries, so a caller has one set of words for why a Rule is not in the
	// application whether it was skipped or refused.
	Code string
}

func (e RuleNotLowerableError) Error() string {
	return fmt.Sprintf("Rule %s cannot be lowered to this target: %s", e.ID, e.Reason)
}

// The codes a SkippedRule can carry. They are the words a caller sees in the
// CLI's envelope, so a caller has one vocabulary to branch on.
const (
	// SkipRelationRuleNeedsReader means a relation rule was asked for without
	// a reader whose header-detail binding covers its relation. The rule is
	// lowerable; the read that answers it was not named.
	SkipRelationRuleNeedsReader = "RELATION_RULE_NEEDS_READER"
	// SkipReaderMissingAttribute means the named reader does not bring back
	// every Attribute the Rule reads, so the application would answer
	// "undecided" for every row it read.
	SkipReaderMissingAttribute = "READER_MISSING_ATTRIBUTE"
	// SkipRuleNotLowerable means the lowering refused this Rule for a reason
	// that is about the Rule's own declaration (an unresolved reference, a
	// shape no target realizes, a type it does not read). The Reason names it.
	SkipRuleNotLowerable = "RULE_NOT_LOWERABLE"
)

// Resources are the Workspace facts a generation needs resolved before it can
// lower anything: the Rules by ID, the type of every Attribute, and the
// selected operator implementation for each Operator.
type Resources struct {
	rules           map[core.CanonicalID]semantic.Validation
	types           map[core.CanonicalID]core.CanonicalID
	aliases         map[core.CanonicalID]core.CanonicalID
	implementations map[core.CanonicalID]string
	operators       map[core.CanonicalID]semantic.Operator
	// readers are the Workspace's declared Contract Query SQL realizations,
	// keyed by the attribute each result column maps to. A generated
	// application can name one and read real rows with it.
	readers map[core.CanonicalID][]Reader
}

// Resolve reads the loaded World into the maps a lowering needs. It refuses a
// World that names the same Rule, Attribute or Operator twice with different
// content, because a generator cannot tell which one was meant.
func Resolve(loaded workspace.Result) (Resources, error) {
	res := Resources{
		rules:           map[core.CanonicalID]semantic.Validation{},
		types:           map[core.CanonicalID]core.CanonicalID{},
		aliases:         map[core.CanonicalID]core.CanonicalID{},
		implementations: map[core.CanonicalID]string{},
		operators:       map[core.CanonicalID]semantic.Operator{},
		readers:         map[core.CanonicalID][]Reader{},
	}
	for _, ns := range loaded.World.Semantics {
		for _, typ := range ns.Types {
			if typ.Kind != semantic.TypeAlias {
				continue
			}
			if prior, ok := res.aliases[typ.ID]; ok && prior != typ.Underlying {
				return Resources{}, fmt.Errorf("Workspace gives type %s two underlying types: %s and %s", typ.ID, prior, typ.Underlying)
			}
			res.aliases[typ.ID] = typ.Underlying
		}
		for _, rule := range ns.Validations {
			if prior, ok := res.rules[rule.ID]; ok && !sameValidation(prior, rule) {
				return Resources{}, fmt.Errorf("Workspace declares Rule %s twice with different content", rule.ID)
			}
			res.rules[rule.ID] = rule
		}
		for _, data := range ns.Data {
			for _, attribute := range data.Attributes {
				if prior, ok := res.types[attribute.ID]; ok && prior != attribute.TypeRef {
					return Resources{}, fmt.Errorf("Workspace gives Attribute %s two types: %s and %s", attribute.ID, prior, attribute.TypeRef)
				}
				res.types[attribute.ID] = attribute.TypeRef
			}
		}
		for _, operator := range ns.Operators {
			res.operators[operator.ID] = operator
		}
	}
	for _, selection := range loaded.OperatorImplementations {
		id := core.MustCanonicalID(selection.Operator)
		if prior, ok := res.implementations[id]; ok && prior != selection.Implementation {
			return Resources{}, fmt.Errorf("Workspace selects two implementations of %s: %s and %s", id, prior, selection.Implementation)
		}
		res.implementations[id] = selection.Implementation
	}
	if len(res.rules) == 0 {
		return Resources{}, errors.New("Workspace declares no Rule for the target application to realize")
	}
	readers, err := resolveReaders(loaded)
	if err != nil {
		return Resources{}, err
	}
	// A reader's columns are recorded against every Attribute they fill. The
	// check that a reader helps a *selected* Rule happens when a reader is
	// chosen: a Workspace declares readers for its whole application, and a
	// generation that selects a subset of Rules legitimately ignores columns
	// no selected Rule reads.
	for _, reader := range readers {
		for _, attribute := range reader.Attributes() {
			res.readers[attribute] = append(res.readers[attribute], reader)
		}
	}
	return res, nil
}

// sameValidation compares the parts of a Rule a generator reads.
func sameValidation(a, b semantic.Validation) bool {
	return a.ID == b.ID && a.Kind == b.Kind && a.Attribute == b.Attribute &&
		a.Relation == b.Relation && a.Operator == b.Operator
}

// Select chooses the Rules to lower. When opts.Rules is empty every Rule the
// generator can realize is chosen and the rules it cannot are returned as
// skipped with their reasons; otherwise exactly the named Rules are chosen,
// and one that cannot be realized is an error.
func (r Resources) Select(opts Options) ([]Rule, []goemit.Rule, []SkippedRule, error) {
	var ids []string
	if len(opts.Rules) == 0 {
		for id := range r.rules {
			ids = append(ids, string(id))
		}
		sort.Strings(ids)
	} else {
		ids = append(ids, opts.Rules...)
		sort.Strings(ids)
	}
	var chosen []Rule
	var lowered []goemit.Rule
	var skipped []SkippedRule
	for _, id := range ids {
		canonical := core.MustCanonicalID(id)
		rule, ok := r.rules[canonical]
		if !ok {
			return nil, nil, nil, ruleNotDeclared(r, id)
		}
		loweredRule, err := r.lower(rule)
		if err != nil {
			if len(opts.Rules) != 0 {
				// The caller named this Rule, so it is not a skip: the
				// generation is refused, and the refusal carries the Rule and
				// the reason so a caller can report which Rule to fix. A
				// RuleNotLowerableError is also what the CLI maps to its own
				// code, so the refusal is machine-readable on both sides.
				return nil, nil, nil, RuleNotLowerableError{ID: string(rule.ID), Reason: err.Error(), Code: SkipRuleNotLowerable}
			}
			// Selecting every realizable Rule may skip the kinds this
			// generator does not lower. The skip is reported with its reason;
			// naming one is still an error above.
			skipped = append(skipped, SkippedRule{ID: string(rule.ID), Reason: err.Error(), Code: SkipRuleNotLowerable})
			continue
		}
		if (loweredRule.Relation != nil || loweredRule.Overlap != nil || loweredRule.RowComparison != nil) && len(opts.Rules) == 0 {
			// A relation rule is answered from every row of one relation, and
			// the reader that covers that relation is chosen after the
			// selection. The default selection therefore leaves it out and
			// says so; naming it with the reader is the supported path.
			skipped = append(skipped, SkippedRule{ID: string(rule.ID),
				Reason: "relation-unique, no-overlap and row-set comparison rules are lowered only when named with -rule, because the reader that covers the relation is chosen after the selection",
				Code:   SkipRelationRuleNeedsReader})
			continue
		}
		selected := newSelectedRule(rule, loweredRule)
		chosen = append(chosen, selected)
		lowered = append(lowered, loweredRule)
	}
	if len(chosen) == 0 {
		return nil, nil, nil, fmt.Errorf("none of the Workspace's Rules can be lowered to a go target")
	}
	return chosen, lowered, skipped, nil
}

// newSelectedRule records what a lowered Rule needs from the selected reader:
// the Attributes it reads, the kinds that make the caller choose a reading
// function, and the relation a relation-unique rule answers.
func newSelectedRule(rule semantic.Validation, loweredRule goemit.Rule) Rule {
	selected := Rule{
		ID:                string(rule.ID),
		Kind:              rule.Kind,
		Attribute:         string(rule.Attribute),
		AttributeType:     string(loweredRule.AttributeType),
		HighAttribute:     string(highAttributeOf(rule)),
		HighAttributeType: string(highTypeOf(loweredRule)),
		File:              "",
	}
	if binding := loweredRule.AtMost; binding != nil {
		selected.LimitAttribute = string(binding.LimitAttribute)
		selected.LimitAttributeType = string(binding.LimitAttributeType)
	}
	if binding := loweredRule.AtLeast; binding != nil {
		selected.FloorAttribute = string(binding.FloorAttribute)
		selected.FloorAttributeType = string(binding.FloorAttributeType)
	}
	selected.Presence = loweredRule.Presence != nil
	selected.RequiredIf = rule.Kind == semantic.ValidationRequiredIf
	selected.RelationUnique = rule.Kind == semantic.ValidationRelationUnique
	if selected.RelationUnique {
		selected.Relation = string(rule.Relation)
		selected.RelationKey = string(rule.Attribute)
	}
	selected.RowComparison = loweredRule.RowComparison != nil
	if loweredRule.RowComparison != nil {
		selected.Relation = string(rule.Relation)
	}
	if binding := loweredRule.RowComparison; binding != nil {
		selected.RowKind = binding.Kind
		selected.LimitColumn = string(binding.LimitAttribute)
		selected.LimitValue = binding.LimitConstant
		selected.ValueKind = binding.ValueKind
		selected.OtherKind = binding.OtherKind
		selected.LowColumn = string(binding.LowAttribute)
		selected.LowValue = binding.LowConstant
		selected.HighColumn = string(binding.HighAttribute)
		selected.HighValue = binding.HighConstant
		selected.ValueAbsentAs = binding.ValueAbsentAs
		selected.LimitAbsentAs = binding.LimitAbsentAs
		selected.RowPolicy = binding.PartialWrite
	}
	selected.NoOverlap = rule.Kind == semantic.ValidationNoOverlap
	if selected.NoOverlap {
		selected.Relation = string(rule.Relation)
		selected.OverlapStart = string(rule.Attribute)
		selected.OverlapEnd = string(rule.Compared)
		selected.OverlapGroup = string(rule.GroupBy)
		selected.OpenEnded = rule.OpenEnded
		selected.Grouped = rule.GroupBy != ""
	}
	if selected.RequiredIf {
		selected.ComparedAttribute = string(rule.Compared)
		selected.ComparedAttributeType = string(loweredRule.ComparedType)
	}
	return selected
}

// selectedAttributes are the Attributes a selected Rule reads.
func selectedAttributes(rule Rule) map[core.CanonicalID]bool {
	needed := map[core.CanonicalID]bool{}
	for _, attribute := range []string{rule.Attribute, rule.HighAttribute, rule.LimitAttribute, rule.FloorAttribute, rule.ComparedAttribute, rule.OverlapStart, rule.OverlapEnd, rule.OverlapGroup, rule.LimitColumn} {
		if attribute != "" {
			needed[core.MustCanonicalID(attribute)] = true
		}
	}
	return needed
}

// SelectForReader chooses the Rules a named reader can serve. It is the
// default selection used when the caller names the reader: a relation rule is
// answered from every row of one relation, so the reader has to cover that
// relation and fill its key, and every other rule needs the Attributes it reads.
// A rule the reader cannot serve is reported as skipped with the reason instead
// of failing the generation, because the caller did not name it.
func (r Resources) SelectForReader(reader Reader) ([]Rule, []goemit.Rule, []SkippedRule, error) {
	var ids []string
	for id := range r.rules {
		ids = append(ids, string(id))
	}
	sort.Strings(ids)
	var chosen []Rule
	var lowered []goemit.Rule
	var skipped []SkippedRule
	for _, id := range ids {
		rule, ok := r.rules[core.MustCanonicalID(id)]
		if !ok {
			continue
		}
		loweredRule, err := r.lower(rule)
		if err != nil {
			skipped = append(skipped, SkippedRule{ID: string(rule.ID), Reason: err.Error(), Code: SkipRuleNotLowerable})
			continue
		}
		selected := newSelectedRule(rule, loweredRule)
		if selected.RelationUnique || selected.NoOverlap || selected.RowComparison {
			if reader.Coverage == nil || string(reader.Coverage.Relation) != selected.Relation {
				skipped = append(skipped, SkippedRule{ID: selected.ID, Reason: fmt.Sprintf(
					"reader %s does not carry a header-detail coverage of %s, so it cannot answer the relation as a whole", reader.ID, selected.Relation),
					Code: SkipRelationRuleNeedsReader})
				continue
			}
		}
		needed := selectedAttributes(selected)
		if !reader.fillsAll(needed) {
			var missing []string
			filled := map[core.CanonicalID]bool{}
			for _, attribute := range reader.Attributes() {
				filled[attribute] = true
			}
			for attribute := range needed {
				if !filled[attribute] {
					missing = append(missing, string(attribute))
				}
			}
			sort.Strings(missing)
			skipped = append(skipped, SkippedRule{ID: selected.ID, Reason: fmt.Sprintf(
				"reader %s does not fill the Attribute(s) %s this rule reads", reader.ID, strings.Join(missing, ", ")),
				Code: SkipReaderMissingAttribute})
			continue
		}
		chosen = append(chosen, selected)
		lowered = append(lowered, loweredRule)
	}
	if len(chosen) == 0 {
		return nil, nil, nil, fmt.Errorf("none of the Workspace's Rules can be lowered with reader %s", reader.ID)
	}
	return chosen, lowered, skipped, nil
}

// ReaderByID returns the declared reader with the given identity.
func (r Resources) ReaderByID(id string) (Reader, error) {
	for _, readers := range r.readers {
		for _, reader := range readers {
			if reader.ID == id {
				return reader, nil
			}
		}
	}
	return Reader{}, fmt.Errorf("no declared reader is %s", id)
}

// highTypeOf returns the resolved type of a within Rule's upper bound, or the
// empty name when the Rule has no upper bound.
func highTypeOf(rule goemit.Rule) core.CanonicalID {
	if rule.Within == nil {
		return ""
	}
	return rule.Within.HighAttributeType
}

// rootType follows a type alias to the type it stands for. An alias of a
// numeric root is that root, so a Rule about an aliased integer is lowered
// as an integer rather than refused for naming an alias. A cycle or an
// unknown type is left as it is: the caller then sees a type the generator
// does not lower, and says so.
func (r Resources) rootType(id core.CanonicalID) core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		underlying, ok := r.aliases[id]
		if !ok {
			return id
		}
		id = underlying
	}
	return id
}

// rowComparisonBinding resolves the inputs of a row-scoped every-at-most or
// every-at-least rule: the first input is the subject Attribute the rule
// constrains, the second is the named limit/floor the rule assigns, either a
// numeric column of the same rows or one decimal constant. The absent mapping
// and the operator's partial-read statement travel with the binding, so the
// generated check reads rows the way the evaluator does.
func (r Resources) rowComparisonBinding(rule semantic.Validation, attributeType core.CanonicalID) (*goemit.RowComparisonBinding, error) {
	if rule.Relation == "" {
		return nil, fmt.Errorf("Rule %s reads rows but names no Relation", rule.ID)
	}
	operator, ok := r.operators[rule.Operator]
	if !ok {
		return nil, fmt.Errorf("Rule %s uses Operator %s, which the Workspace does not declare", rule.ID, rule.Operator)
	}
	implementation := r.implementations[rule.Operator]
	binding := &goemit.RowComparisonBinding{ValueAttribute: rule.Attribute}
	unary, day, presenceUnary, textUnary, textBinary, truthUnary, rangeRow, anyRow := false, false, false, false, false, false, false, false
	switch implementation {
	case "tei.number.every-at-most":
		binding.Kind, binding.LimitName = "every-at-most", "limit"
	case "tei.number.every-at-least":
		binding.Kind, binding.LimitName = "every-at-least", "floor"
	case "tei.number.some-above":
		binding.Kind, binding.LimitName = "some-above", "limit"
	case "tei.number.some-below":
		binding.Kind, binding.LimitName = "some-below", "floor"
	case "tei.number.every-non-negative":
		binding.Kind, unary = "every-non-negative", true
	case "tei.number.every-non-zero":
		binding.Kind, unary = "every-non-zero", true
	case "tei.number.some-zero":
		binding.Kind, unary = "some-zero", true
	case "tei.number.some-negative":
		binding.Kind, unary = "some-negative", true
	case "tei.presence.every-present":
		binding.Kind, presenceUnary = "every-present", true
	case "tei.presence.every-absent":
		binding.Kind, presenceUnary = "every-absent", true
	case "tei.presence.some-present":
		binding.Kind, presenceUnary = "some-present", true
	case "tei.presence.some-absent":
		binding.Kind, presenceUnary = "some-absent", true
	case "tei.text.every-non-empty":
		binding.Kind, textUnary = "every-non-empty", true
	case "tei.text.some-empty":
		binding.Kind, textUnary = "some-empty", true
	case "tei.text.every-same-as":
		binding.Kind, binding.LimitName, textBinary = "every-same-as", "other", true
	case "tei.text.some-different-from":
		binding.Kind, binding.LimitName, textBinary = "some-different-from", "other", true
	case "tei.truth.every-is-true":
		binding.Kind, truthUnary = "every-is-true", true
	case "tei.truth.every-is-false":
		binding.Kind, truthUnary = "every-is-false", true
	case "tei.truth.some-is-true":
		binding.Kind, truthUnary = "some-is-true", true
	case "tei.truth.some-is-false":
		binding.Kind, truthUnary = "some-is-false", true
	case "tei.number.every-within":
		binding.Kind, rangeRow = "every-within", true
	case "tei.number.some-outside":
		binding.Kind, rangeRow = "some-outside", true
	case "tei.any.every-same-as":
		binding.Kind, binding.LimitName, anyRow = "any-every-same-as", "other", true
	case "tei.any.every-different-from":
		binding.Kind, binding.LimitName, anyRow = "any-every-different-from", "other", true
	case "tei.any.some-same-as":
		binding.Kind, binding.LimitName, anyRow = "any-some-same-as", "other", true
	case "tei.any.some-different-from":
		binding.Kind, binding.LimitName, anyRow = "any-some-different-from", "other", true
	case "tei.day.every-not-before":
		binding.Kind, binding.LimitName, day = "every-not-before", "deadline", true
	case "tei.day.every-not-after":
		binding.Kind, binding.LimitName, day = "every-not-after", "cutoff", true
	case "tei.day.some-before":
		binding.Kind, binding.LimitName, day = "some-before", "deadline", true
	case "tei.day.some-after":
		binding.Kind, binding.LimitName, day = "some-after", "cutoff", true
	default:
		return nil, fmt.Errorf("Rule %s selects %s, which is not a row-scoped comparison", rule.ID, implementation)
	}
	if presenceUnary {
		return presenceRowBinding(rule, operator, binding)
	}
	if textUnary || textBinary {
		return r.textRowBinding(rule, operator, binding, textBinary)
	}
	if truthUnary {
		return truthRowBinding(rule, operator, binding, implementation)
	}
	if rangeRow {
		return r.rangeRowBinding(rule, operator, binding, attributeType)
	}
	if anyRow {
		return r.anyRowBinding(rule, operator, binding, attributeType)
	}
	if day {
		// A day comparison reads a day of each row and its deadline or cut-off.
		// The bound is a column of the same rows or one calendar day written in
		// the rule, and the day implementations read `open` for an absent day.
		if attributeType != "std.date" {
			return nil, fmt.Errorf("Rule %s has non-date Attribute type %s for a day comparison", rule.ID, attributeType)
		}
		if len(rule.Inputs) != 1 {
			return nil, fmt.Errorf("Rule %s must assign the %s input a day column or a calendar day", rule.ID, binding.LimitName)
		}
		if len(operator.Inputs) < 2 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputDate {
			return nil, fmt.Errorf("Operator %s does not declare a first date input over each row", operator.ID)
		}
		limit := operator.Inputs[1]
		if limit.Type != semantic.OperatorInputDate || limit.Name != binding.LimitName {
			return nil, fmt.Errorf("Operator %s does not declare a %s date input", operator.ID, binding.LimitName)
		}
		assignment := findOperatorInputAssignment(rule, limit.Name)
		if assignment == nil {
			return nil, fmt.Errorf("Rule %s does not assign Operator %s input %q", rule.ID, operator.ID, limit.Name)
		}
		if parsed, err := core.ParseCanonicalID(assignment.Value); err == nil {
			if _, declared := r.types[parsed]; !declared {
				return nil, fmt.Errorf("Rule %s assigns %s input %q the Attribute %s, which the Workspace does not declare", rule.ID, operator.ID, limit.Name, parsed)
			}
			if r.rootType(r.types[parsed]) != "std.date" {
				return nil, fmt.Errorf("Rule %s assigns %s input %q a non-date Attribute %s", rule.ID, operator.ID, limit.Name, parsed)
			}
			binding.LimitAttribute = parsed
		} else {
			if _, err := semantic.ParseCalendarDate(assignment.Value); err != nil {
				return nil, fmt.Errorf("Rule %s assigns %s input %q the value %q, which is neither a date Attribute nor a calendar day", rule.ID, operator.ID, limit.Name, assignment.Value)
			}
			binding.LimitConstant = assignment.Value
		}
		// The every-day implementations read `open` for an absent day. The
		// existential ones read no mapping: a witness cannot be a day the author
		// never wrote.
		valueAbsentAs := operator.Inputs[0].AbsentAs
		if valueAbsentAs == "" {
			valueAbsentAs = operator.AbsentAs
		}
		limitAbsentAs := limit.AbsentAs
		if assignment.AbsentAs != "" {
			limitAbsentAs = assignment.AbsentAs
		}
		if binding.Kind == "some-before" || binding.Kind == "some-after" {
			valueAbsentAs, limitAbsentAs = "", ""
		}
		for _, mapping := range []string{valueAbsentAs, limitAbsentAs} {
			if mapping == "" {
				continue
			}
			if mapping != "open" {
				return nil, fmt.Errorf("Rule %s names the absent mapping %q; a day comparison reads only `open`", rule.ID, mapping)
			}
		}
		binding.ValueAbsentAs, binding.LimitAbsentAs = valueAbsentAs, limitAbsentAs
		switch {
		case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
			return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
		case operator.RefutesOnSomeRows:
			binding.PartialWrite = "refutes on some rows"
		case operator.ConfirmsOnSomeRows:
			binding.PartialWrite = "confirms on some rows"
		}
		return binding, nil
	}
	if !isNumericRoot(attributeType) {
		return nil, fmt.Errorf("Rule %s has non-numeric Attribute type %s for a row-scoped comparison", rule.ID, attributeType)
	}
	if unary {
		// The unary operators read one column of each row and no bound, so the
		// rule assigns no named input and the declaration has exactly one input.
		if rule.Relation == "" || len(rule.Inputs) != 0 {
			return nil, fmt.Errorf("Rule %s is a unary row operator and must name one Relation and no input", rule.ID)
		}
		if len(operator.Inputs) != 1 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputNumber {
			return nil, fmt.Errorf("Operator %s does not declare one numeric input over each row", operator.ID)
		}
		input := operator.Inputs[0]
		if input.Name != "value" {
			return nil, fmt.Errorf("Operator %s names its only input %q; a unary row operator reads the input named value", operator.ID, input.Name)
		}
		// Only every-non-negative reads the `zero` mapping (its Absent function
		// states it). The others read no mapping: a value the author never wrote
		// cannot be the witness or the counterexample, so a stated mapping leaves
		// the row as it was.
		mapping := input.AbsentAs
		if implementation != "tei.number.every-non-negative" || mapping != "zero" {
			mapping = ""
		}
		binding.ValueAbsentAs = mapping
		switch {
		case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
			return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
		case operator.RefutesOnSomeRows:
			binding.PartialWrite = "refutes on some rows"
		case operator.ConfirmsOnSomeRows:
			binding.PartialWrite = "confirms on some rows"
		}
		return binding, nil
	}
	if len(operator.Inputs) < 2 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputNumber {
		return nil, fmt.Errorf("Operator %s does not declare a first numeric input over each row", operator.ID)
	}
	limit := operator.Inputs[1]
	if limit.Type != semantic.OperatorInputNumber || limit.Name != binding.LimitName {
		return nil, fmt.Errorf("Operator %s does not declare a numeric %s input over each row", operator.ID, binding.LimitName)
	}
	assignment := findOperatorInputAssignment(rule, limit.Name)
	if assignment == nil {
		return nil, fmt.Errorf("Rule %s does not assign Operator %s input %q", rule.ID, operator.ID, limit.Name)
	}
	if parsed, err := core.ParseCanonicalID(assignment.Value); err == nil {
		if _, declared := r.types[parsed]; !declared {
			return nil, fmt.Errorf("Rule %s assigns %s input %q the Attribute %s, which the Workspace does not declare", rule.ID, operator.ID, limit.Name, parsed)
		}
		if !isNumericRoot(r.rootType(r.types[parsed])) {
			return nil, fmt.Errorf("Rule %s assigns %s input %q a non-numeric Attribute %s", rule.ID, operator.ID, limit.Name, parsed)
		}
		binding.LimitAttribute = parsed
	} else {
		if _, ok := new(big.Rat).SetString(assignment.Value); !ok {
			return nil, fmt.Errorf("Rule %s assigns %s input %q the value %q, which is neither an attribute nor a decimal", rule.ID, operator.ID, limit.Name, assignment.Value)
		}
		binding.LimitConstant = assignment.Value
	}
	binding.ValueAbsentAs = operator.AbsentAs
	if len(operator.Inputs) > 0 && operator.Inputs[0].AbsentAs != "" {
		binding.ValueAbsentAs = operator.Inputs[0].AbsentAs
	}
	binding.LimitAbsentAs = limit.AbsentAs
	if assignment.AbsentAs != "" {
		binding.LimitAbsentAs = assignment.AbsentAs
	}
	// The existential implementations read no absent mapping: a value the
	// author never wrote cannot be the witness. Their own Absent functions
	// return false, so a stated mapping leaves the row as it was.
	if binding.Kind == "some-above" || binding.Kind == "some-below" {
		binding.ValueAbsentAs, binding.LimitAbsentAs = "", ""
	}
	for _, mapping := range []string{binding.ValueAbsentAs, binding.LimitAbsentAs} {
		if mapping == "" {
			continue
		}
		if mapping != "zero" {
			return nil, fmt.Errorf("Rule %s names the absent mapping %q; a row-scoped comparison reads only `zero`", rule.ID, mapping)
		}
	}
	switch {
	case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
		return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
	case operator.RefutesOnSomeRows:
		binding.PartialWrite = "refutes on some rows"
	case operator.ConfirmsOnSomeRows:
		binding.PartialWrite = "confirms on some rows"
	}
	return binding, nil
}

// findOperatorInputAssignment finds the assignment a rule makes to one named
// operator input.
func findOperatorInputAssignment(rule semantic.Validation, name string) *semantic.ValidationInputAssignment {
	for i := range rule.Inputs {
		if rule.Inputs[i].Name == name {
			return &rule.Inputs[i]
		}
	}
	return nil
}

// isNumericRoot reports whether a root type is one the comparisons read.
func isNumericRoot(id core.CanonicalID) bool {
	switch id {
	case "std.integer", "std.decimal", "std.money":
		return true
	default:
		return false
	}
}

// lower turns one Rule into a goemit Rule, resolving the type of its
// Attribute and any Attribute it reads as a bound.
func (r Resources) lower(rule semantic.Validation) (goemit.Rule, error) {
	declared, ok := r.types[rule.Attribute]
	if !ok {
		return goemit.Rule{}, fmt.Errorf("Rule %s constrains Attribute %s, which the Workspace does not declare", rule.ID, rule.Attribute)
	}
	attributeType := r.rootType(declared)
	switch rule.Kind {
	case semantic.ValidationPositive:
		return goemit.Rule{Validation: rule, AttributeType: attributeType}, nil
	case semantic.ValidationOperator:
		if implementation := r.implementations[rule.Operator]; implementation == "tei.number.every-at-most" || implementation == "tei.number.every-at-least" || implementation == "tei.number.some-above" || implementation == "tei.number.some-below" || implementation == "tei.number.every-non-negative" || implementation == "tei.number.every-non-zero" || implementation == "tei.number.some-zero" || implementation == "tei.number.some-negative" || implementation == "tei.day.every-not-before" || implementation == "tei.day.every-not-after" || implementation == "tei.day.some-before" || implementation == "tei.day.some-after" || implementation == "tei.presence.every-present" || implementation == "tei.presence.every-absent" || implementation == "tei.presence.some-present" || implementation == "tei.presence.some-absent" || implementation == "tei.text.every-non-empty" || implementation == "tei.text.some-empty" || implementation == "tei.text.every-same-as" || implementation == "tei.text.some-different-from" || implementation == "tei.truth.every-is-true" || implementation == "tei.truth.every-is-false" || implementation == "tei.truth.some-is-true" || implementation == "tei.truth.some-is-false" || implementation == "tei.number.every-within" || implementation == "tei.number.some-outside" || implementation == "tei.any.every-same-as" || implementation == "tei.any.every-different-from" || implementation == "tei.any.some-same-as" || implementation == "tei.any.some-different-from" {
			binding, err := r.rowComparisonBinding(rule, attributeType)
			if err != nil {
				return goemit.Rule{}, err
			}
			return goemit.Rule{Validation: rule, AttributeType: attributeType, RowComparison: binding}, nil
		}
		switch r.implementations[rule.Operator] {
		case goemit.PresenceIsPresent, goemit.PresenceIsAbsent:
			operator, ok := r.operators[rule.Operator]
			if !ok {
				return goemit.Rule{}, fmt.Errorf("Rule %s uses Operator %s, which the Workspace does not declare", rule.ID, rule.Operator)
			}
			return goemit.Rule{
				Validation:    rule,
				AttributeType: attributeType,
				Presence: &goemit.PresenceBinding{
					Operator:       operator,
					Implementation: r.implementations[rule.Operator],
				},
			}, nil
		case "tei.number.at-most":
			binding, err := r.atMostBinding(rule, attributeType)
			if err != nil {
				return goemit.Rule{}, err
			}
			return goemit.Rule{Validation: rule, AttributeType: attributeType, AtMost: binding}, nil
		case "tei.number.at-least":
			binding, err := r.atLeastBinding(rule, attributeType)
			if err != nil {
				return goemit.Rule{}, err
			}
			return goemit.Rule{Validation: rule, AttributeType: attributeType, AtLeast: binding}, nil
		case "tei.number.non-negative":
			operator, ok := r.operators[rule.Operator]
			if !ok {
				return goemit.Rule{}, fmt.Errorf("Rule %s uses Operator %s, which the Workspace does not declare", rule.ID, rule.Operator)
			}
			// The selected built-in reads just the rule's Attribute. Do not
			// erase explicit assignments or row/absence semantics.
			if operator.Input != semantic.OperatorInputNumber || operator.AbsentAs != "" ||
				len(operator.Inputs) > 1 || operator.RefutesOnSomeRows || operator.ConfirmsOnSomeRows ||
				rule.Relation != "" || len(rule.Inputs) != 0 {
				return goemit.Rule{}, fmt.Errorf("Rule %s requires a single numeric input without row or absence bindings for non-negative", rule.ID)
			}
			if len(operator.Inputs) == 1 {
				input := operator.Inputs[0]
				if input.Type != semantic.OperatorInputNumber || input.OfEachRow || input.AbsentAs != "" {
					return goemit.Rule{}, fmt.Errorf("Rule %s requires a single numeric input without row or absence bindings for non-negative", rule.ID)
				}
			}
			switch attributeType {
			case "std.integer", "std.decimal", "std.money":
				return goemit.Rule{Validation: rule, AttributeType: attributeType, NonNegative: true}, nil
			default:
				return goemit.Rule{}, fmt.Errorf("Rule %s has non-numeric Attribute type %s for non-negative", rule.ID, attributeType)
			}
		}
		binding, err := r.withinBinding(rule)
		if err != nil {
			return goemit.Rule{}, err
		}
		return goemit.Rule{Validation: rule, AttributeType: attributeType, Within: binding}, nil
	case semantic.ValidationNoOverlap:
		if rule.Relation == "" || rule.Attribute == "" || rule.Compared == "" || len(rule.Inputs) != 0 || rule.Operator != "" {
			return goemit.Rule{}, fmt.Errorf("Rule %s is a no-overlap rule without one Relation and the two dates of its period", rule.ID)
		}
		startType, startDeclared := r.types[rule.Attribute]
		endType, endDeclared := r.types[rule.Compared]
		if !startDeclared || !endDeclared {
			return goemit.Rule{}, fmt.Errorf("Rule %s names a period Attribute the Workspace does not declare", rule.ID)
		}
		if r.rootType(startType) != "std.date" || r.rootType(endType) != "std.date" {
			return goemit.Rule{}, fmt.Errorf("Rule %s requires resolved std.date attributes on both ends of the period", rule.ID)
		}
		if rule.GroupBy != "" {
			if _, declared := r.types[rule.GroupBy]; !declared {
				return goemit.Rule{}, fmt.Errorf("Rule %s groups by Attribute %s, which the Workspace does not declare", rule.ID, rule.GroupBy)
			}
		}
		return goemit.Rule{
			Validation:    rule,
			AttributeType: attributeType,
			Overlap: &goemit.OverlapBinding{
				Relation:  rule.Relation,
				Start:     rule.Attribute,
				End:       rule.Compared,
				GroupBy:   rule.GroupBy,
				OpenEnded: rule.OpenEnded,
			},
		}, nil
	case semantic.ValidationRelationUnique:
		if rule.Relation == "" || rule.Attribute == "" || rule.Compared != "" || len(rule.Inputs) != 0 {
			return goemit.Rule{}, fmt.Errorf("Rule %s is a relation-unique rule without one Relation and key Attribute", rule.ID)
		}
		return goemit.Rule{
			Validation:    rule,
			AttributeType: attributeType,
			Relation: &goemit.RelationBinding{
				Relation:     rule.Relation,
				KeyAttribute: rule.Attribute,
			},
		}, nil
	case semantic.ValidationRequiredIf:
		compared := rule.Compared
		declared, ok := r.types[compared]
		if !ok {
			return goemit.Rule{}, fmt.Errorf("Rule %s names trigger Attribute %s, which the Workspace does not declare", rule.ID, compared)
		}
		return goemit.Rule{
			Validation:    rule,
			AttributeType: attributeType,
			ComparedType:  r.rootType(declared),
		}, nil
	default:
		return goemit.Rule{}, fmt.Errorf("Rule %s has kind %q, which the Go application target does not lower", rule.ID, rule.Kind)
	}
}

func (r Resources) atMostBinding(rule semantic.Validation, attributeType core.CanonicalID) (*goemit.AtMostBinding, error) {
	operator, ok := r.operators[rule.Operator]
	if !ok {
		return nil, fmt.Errorf("Rule %s uses Operator %s, which the Workspace does not declare", rule.ID, rule.Operator)
	}
	limit := assignedAttribute(rule, "limit")
	if limit == "" {
		return nil, fmt.Errorf("Rule %s is an at-most rule without a named limit Attribute", rule.ID)
	}
	declared, ok := r.types[limit]
	if !ok {
		return nil, fmt.Errorf("Rule %s limit %s is not a declared Attribute", rule.ID, limit)
	}
	limitType := r.rootType(declared)
	for _, typ := range []core.CanonicalID{attributeType, limitType} {
		switch typ {
		case "std.integer", "std.decimal", "std.money":
		default:
			return nil, fmt.Errorf("Rule %s has non-numeric Attribute type %s for at-most", rule.ID, typ)
		}
	}
	return &goemit.AtMostBinding{
		Operator:           operator,
		Implementation:     r.implementations[rule.Operator],
		LimitAttribute:     limit,
		LimitAttributeType: limitType,
	}, nil
}

func (r Resources) atLeastBinding(rule semantic.Validation, attributeType core.CanonicalID) (*goemit.AtLeastBinding, error) {
	operator, ok := r.operators[rule.Operator]
	if !ok {
		return nil, fmt.Errorf("Rule %s uses Operator %s, which the Workspace does not declare", rule.ID, rule.Operator)
	}
	floor := assignedAttribute(rule, "floor")
	if floor == "" {
		return nil, fmt.Errorf("Rule %s is an at-least rule without a named floor Attribute", rule.ID)
	}
	declared, ok := r.types[floor]
	if !ok {
		return nil, fmt.Errorf("Rule %s floor %s is not a declared Attribute", rule.ID, floor)
	}
	floorType := r.rootType(declared)
	for _, typ := range []core.CanonicalID{attributeType, floorType} {
		switch typ {
		case "std.integer", "std.decimal", "std.money":
		default:
			return nil, fmt.Errorf("Rule %s has non-numeric Attribute type %s for at-least", rule.ID, typ)
		}
	}
	return &goemit.AtLeastBinding{
		Operator:           operator,
		Implementation:     r.implementations[rule.Operator],
		FloorAttribute:     floor,
		FloorAttributeType: floorType,
	}, nil
}

// withinBinding resolves the operator, implementation and upper bound of a
// within Rule. It is deliberately strict: it refuses an operator the
// Workspace gives no implementation, an implementation other than the built-in
// numeric within, and an upper bound that is not a declared decimal Attribute.
func (r Resources) withinBinding(rule semantic.Validation) (*goemit.WithinBinding, error) {
	operator, ok := r.operators[rule.Operator]
	if !ok {
		return nil, fmt.Errorf("Rule %s uses Operator %s, which the Workspace does not declare", rule.ID, rule.Operator)
	}
	implementation, ok := r.implementations[rule.Operator]
	if !ok {
		return nil, fmt.Errorf("Rule %s uses Operator %s, which the Workspace gives no implementation", rule.ID, rule.Operator)
	}
	high := highAttributeOf(rule)
	if high == "" {
		return nil, fmt.Errorf("Rule %s is an operator rule without a named upper bound", rule.ID)
	}
	highType, ok := r.types[high]
	if !ok {
		return nil, fmt.Errorf("Rule %s upper bound %s is not a declared Attribute", rule.ID, high)
	}
	return &goemit.WithinBinding{
		Operator:          operator,
		Implementation:    implementation,
		HighAttribute:     high,
		HighAttributeType: r.rootType(highType),
	}, nil
}

func highAttributeOf(rule semantic.Validation) core.CanonicalID {
	return assignedAttribute(rule, "high")
}

// assignedAttribute returns the Attribute bound to a named input, if any.
// A constant assignment does not name an Attribute.
func assignedAttribute(rule semantic.Validation, name string) core.CanonicalID {
	for _, assignment := range rule.Inputs {
		if assignment.Name != name || assignment.Value == "" {
			continue
		}
		if _, err := core.ParseCanonicalID(assignment.Value); err != nil {
			return ""
		}
		return core.CanonicalID(assignment.Value)
	}
	return ""
}

// Generate loads the Workspace, selects and lowers its Rules, and returns the
// application that implements them.
func Generate(opts Options) (Application, error) {
	if strings.TrimSpace(opts.Root) == "" {
		return Application{}, fmt.Errorf("target generation needs a Workspace root")
	}
	if opts.PackageName == "" {
		opts.PackageName = "main"
	}
	if opts.ObserveCheckout {
		observation, err := checkout.Observe(context.Background(), opts.Root)
		if err != nil {
			return Application{}, fmt.Errorf("observe the checkout: %w", err)
		}
		opts.Checkout = Checkout{Commit: observation.Commit, Changes: observation.Changes}
	}
	loaded, err := workspace.LoadForGeneration(opts.Root)
	if err != nil {
		return Application{}, fmt.Errorf("load the Workspace: %w", err)
	}
	// A Workspace the product refuses to read is not one to generate an
	// application from: the generated reader would fill an Attribute the
	// Workspace never declared, and the failure would surface at run time in
	// the generated program instead of here.
	warnings, err := refuseInvalidWorkspace(loaded)
	if err != nil {
		return Application{}, err
	}
	resources, err := Resolve(loaded)
	if err != nil {
		return Application{}, err
	}
	// A caller that names a reader and omits -rule asks for every Rule that
	// reader can serve. The reader is resolved first, because whether a
	// relation rule can be answered depends on the relation the reader's
	// declared binding covers.
	var chosen []Rule
	var lowered []goemit.Rule
	var skipped []SkippedRule
	var explicitReader *Reader
	if len(opts.Rules) == 0 && opts.ReaderID != "" {
		reader, err := resources.ReaderByID(opts.ReaderID)
		if err != nil {
			return Application{}, err
		}
		explicitReader = &reader
		chosen, lowered, skipped, err = resources.SelectForReader(reader)
		if err != nil {
			return Application{}, err
		}
	} else {
		chosen, lowered, skipped, err = resources.Select(opts)
		if err != nil {
			return Application{}, err
		}
	}
	out := goemit.Emit(goemit.Input{PackageName: opts.PackageName, Rules: lowered})
	if err := out.Err(); err != nil {
		return Application{}, fmt.Errorf("lower the selected Rules: %w", err)
	}
	for i := range chosen {
		for _, trace := range out.Trace {
			if string(trace.Element) == chosen[i].ID {
				chosen[i].File = trace.File
			}
		}
	}
	// The reader is chosen before anything is emitted, so a generation that
	// cannot read the values its Rules ask about is refused here rather than
	// producing an application that answers "undecided" for every row.
	var reader *Reader
	if explicitReader != nil {
		reader = explicitReader
	} else if opts.ReaderID != "" {
		// A caller that named a reader asked for one, so a reader that does
		// not fit is refused rather than silently dropped.
		selected, err := resources.ChooseNamedReader(chosen, opts.ReaderID)
		if err != nil {
			return Application{}, err
		}
		reader = &selected
	} else if selected, err := resources.ChooseReader(chosen); err == nil {
		// Exactly one declared reader fills these Rules, so the generation
		// uses it: the caller asked for an application, and one reader is the
		// only way to read the values its Rules need.
		reader = &selected
	}
	var detailReader *Reader
	var detailBindings map[string]string
	if opts.DetailReaderID != "" {
		if reader == nil {
			return Application{}, fmt.Errorf("detail reader %s needs a primary reader", opts.DetailReaderID)
		}
		selected, err := resources.ReaderByID(opts.DetailReaderID)
		if err != nil {
			return Application{}, err
		}
		detailReader = &selected
		detailBindings = map[string]string{}
		declared := map[string]ReaderInput{}
		for _, input := range selected.Inputs {
			declared[input.Parameter] = input
		}
		for parameter := range opts.DetailInputFromRow {
			if _, ok := declared[parameter]; !ok {
				return Application{}, fmt.Errorf("detail input binding %q is not an input of reader %s", parameter, selected.ID)
			}
		}
		filled := map[string]bool{}
		for _, column := range reader.Columns {
			filled[string(column.Attribute)] = true
		}
		for _, input := range selected.Inputs {
			source := opts.DetailInputFromRow[input.Parameter]
			if source == "" {
				if input.Nullable {
					continue
				}
				return Application{}, fmt.Errorf("detail reader %s requires input %q; give DetailInputFromRow a list-row Attribute for it",
					selected.ID, input.Parameter)
			}
			if !filled[source] {
				return Application{}, fmt.Errorf("detail input %q is bound to %q, which the list reader does not fill",
					input.Parameter, source)
			}
			detailBindings[input.Parameter] = source
		}
		if warning := detailLinkKeyWarning(*reader, selected, detailBindings); warning != "" {
			warnings = append(warnings, warning)
		}
	}
	// The Filter owns the initial value. A caller that wants the generated list
	// screen to use it names that Application Pattern explicitly; the reader's
	// Query SQL realization and every other consumer remain untouched.
	if err := bindReaderInputInitials(loaded, resources.rootType, reader, opts.InitialFilterPattern); err != nil {
		return Application{}, err
	}
	if err := validateReaderInputInitials(loaded, reader); err != nil {
		return Application{}, err
	}
	// No reader, or more than one: the application reads a record through its
	// input. Several fitting readers is a choice the caller has to make, not
	// an error in a generation that never asked for one.
	//
	// A relation rule is different: it is answered from every row of one
	// relation, so it needs a reader whose declared binding covers that very
	// relation. Without one the generated application could only answer
	// "undecided" and would not say why, so the generation stops instead.
	for _, rule := range chosen {
		if !rule.RelationUnique && !rule.NoOverlap && !rule.RowComparison {
			continue
		}
		if reader == nil {
			return Application{}, RuleNotLowerableError{ID: rule.ID, Code: SkipRelationRuleNeedsReader, Reason: fmt.Sprintf(
				"this generation has no reader whose header-detail binding covers %s", rule.Relation)}
		}
		if reader.Coverage == nil || string(reader.Coverage.Relation) != rule.Relation {
			return Application{}, RuleNotLowerableError{ID: rule.ID, Code: SkipRelationRuleNeedsReader, Reason: fmt.Sprintf(
				"reader %s does not declare a header-detail binding covering %s with a resolved coverage", reader.ID, rule.Relation)}
		}
	}
	// Report that the declaration does not establish full coverage. A partial
	// read can still carry a decisive witness, but cannot support an answer
	// that requires every row. Name the reader, rules and qualifier's reason.
	if reader != nil && reader.Coverage != nil && reader.Coverage.Status != "complete" {
		var incomplete []string
		for _, rule := range chosen {
			if rule.RelationUnique || rule.NoOverlap || rule.RowComparison {
				incomplete = append(incomplete, rule.ID)
			}
		}
		if len(incomplete) != 0 {
			sort.Strings(incomplete)
			warnings = append(warnings, fmt.Sprintf(
				"reader %s declares a read whose coverage is %q, so the relation rule(s) %s cannot report a relation-wide answer that requires every row: %s",
				reader.ID, reader.Coverage.Status, strings.Join(incomplete, ", "), reader.Coverage.Reason))
		}
	}
	// The standard business parts the Workspace declares are read through the
	// one standardcomponent.Resolve the view and the operation surface use; the
	// reading is about what this generation does with them, not a second
	// resolution. It is empty for a Workspace that declares none.
	loweredIDs := make(map[core.CanonicalID]bool, len(lowered))
	for _, rule := range chosen {
		loweredIDs[core.CanonicalID(rule.ID)] = true
	}
	components, bindings, err := workspace.ReadStandardDeclarations(loaded)
	if err != nil {
		return Application{}, err
	}
	standardFunctions, standardInputs, err := standardComponentReading(standardComponentLoad{
		world:      loaded.World,
		components: components,
		bindings:   bindings,
	}, loweredIDs)
	if err != nil {
		return Application{}, err
	}
	// A caller that named a Rule a standard function also names cannot get
	// that Rule as if the function had resolved: the Workspace states the
	// function reads an item or Context that is unbound or unresolved, so the
	// meaning the Rule belongs to is not settled. The refusal names the rule,
	// the function and the reason.
	if len(opts.Rules) != 0 {
		if refusal := standardFunctionRefusal(opts.Rules, standardFunctions); refusal != nil {
			return Application{}, *refusal
		}
	}
	// The input record comes from the same Load the Rules were lowered from.
	recordOptions := inputrecord.Options{
		ObserveSelectedAuthoring: true,
		Root:                     opts.Root,
		Generator: record.GeneratorPin{
			ID: Generation, Version: GenerationVersion,
		},
		Target:  record.TargetPin{Language: "go", Package: opts.PackageName},
		Commit:  opts.Checkout.Commit,
		Changes: opts.Checkout.Changes,
	}
	if reader != nil {
		recordOptions.Target.Reader = reader.ID
		if opts.Writer != "" {
			// Record the generation-time selection alongside the reader without
			// extending the input record schema or recording any deployment secrets.
			recordOptions.ExternalInputs = append(recordOptions.ExternalInputs, record.ExternalInput{
				ID: "tei.target.update-writer", Digest: sourceindex.Fingerprint([]byte(opts.Writer)),
			})
		}
	}
	recordOptions.ExternalInputs = append(recordOptions.ExternalInputs, standardInputs...)
	// The built-in path knows its identity, but has not observed its own
	// Source bytes. Use the record format that represents that distinction.
	recordOptions.Rules = make([]string, 0, len(chosen))
	for _, rule := range chosen {
		recordOptions.Rules = append(recordOptions.Rules, rule.ID)
	}
	input, err := inputrecord.FromLoad(loaded, recordOptions)
	if err != nil {
		return Application{}, fmt.Errorf("record the inputs of this generation: %w", err)
	}
	var operation *Operation
	var operations []Operation
	operationIDs := opts.OperationIDs
	if len(operationIDs) == 0 && opts.OperationID != "" {
		operationIDs = []string{opts.OperationID}
	}
	if opts.Writer != "" && (len(operationIDs) != 1 || reader == nil) {
		return Application{}, fmt.Errorf("an explicit writer requires one operation and a reader")
	}
	var operationFiles []record.FileContent
	if len(operationIDs) > 0 {
		seenIDs := map[string]bool{}
		seenRoutes := map[string]bool{}
		for _, operationID := range operationIDs {
			if seenIDs[operationID] {
				return Application{}, fmt.Errorf("operation %s is requested more than once", operationID)
			}
			seenIDs[operationID] = true
			derived, err := deriveOperation(opts.Root, loaded, operationID, opts.Writer, reader)
			if err != nil {
				return Application{}, fmt.Errorf("derive operation %s: %w", operationID, err)
			}
			if seenRoutes[derived.Route] {
				return Application{}, fmt.Errorf("operations %v share the declared route %s", operationIDs, derived.Route)
			}
			seenRoutes[derived.Route] = true
			operations = append(operations, derived)
		}
		switch len(operations) {
		case 1:
			operation = &operations[0]
			operationFiles = append(operationFiles, record.FileContent{Path: "operation.go", Content: operationSource(operations[0])})
		default:
			for i, derived := range operations {
				name := "operation.go"
				content := operationSource(derived)
				if i > 0 {
					suffix := fmt.Sprintf("_%d", i+1)
					name = fmt.Sprintf("operation_%d.go", i+1)
					content = suffixOperationSource(string(content), suffix)
				}
				operationFiles = append(operationFiles, record.FileContent{Path: name, Content: content})
			}
		}
	}
	if detailReader != nil {
		guard, err := resolveDetailGuard(loaded.World, *detailReader, offeredFrom(operations, detailReader))
		if err != nil {
			return Application{}, err
		}
		if guard != nil {
			guarded := *detailReader
			guarded.Guard = guard
			detailReader = &guarded
		}
	}
	files := make([]record.FileContent, 0, len(out.Files)+1+len(operationFiles))
	for _, file := range out.Files {
		files = append(files, record.FileContent{Path: file.Path, Content: file.Content})
	}
	caller, err := callerSource(out, chosen, reader, detailReader, detailBindings, operations)
	if err != nil {
		return Application{}, err
	}
	files = append(files, record.FileContent{Path: "app.go", Content: caller})
	if reader != nil {
		// The reader is a second generated file, not part of app.go: it is
		// the only file that talks to a database, so a reader of it can tell
		// which code depends on a connection.
		readerFile, err := readerSource(*reader, chosen)
		if err != nil {
			return Application{}, err
		}
		files = append(files, record.FileContent{Path: "reader.go", Content: readerFile})
	}
	if detailReader != nil {
		detailFile, err := detailReaderSource(*detailReader, nil)
		if err != nil {
			return Application{}, err
		}
		files = append(files, record.FileContent{Path: "detail_reader.go", Content: detailFile})
		if detailReader.Guard != nil {
			digestFile, err := detailDigestSource()
			if err != nil {
				return Application{}, err
			}
			files = append(files, record.FileContent{Path: "detail_digest.go", Content: digestFile})
		}
	}
	files = append(files, operationFiles...)
	return Application{Files: files, Input: input, Rules: chosen, Skipped: skipped, Emitted: out, Reader: reader, DetailReader: detailReader, DetailBindings: detailBindings, Operation: operation, Operations: operations, Warnings: warnings, StandardFunctions: standardFunctions}, nil
}

// presenceRowBinding resolves one presence row operator: one presence input over
// each row, no bound, no mapping and no named assignment.
func presenceRowBinding(rule semantic.Validation, operator semantic.Operator, binding *goemit.RowComparisonBinding) (*goemit.RowComparisonBinding, error) {
	if rule.Relation == "" || len(rule.Inputs) != 0 {
		return nil, fmt.Errorf("Rule %s is a presence row operator and must name one Relation and no input", rule.ID)
	}
	if len(operator.Inputs) != 1 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputPresence {
		return nil, fmt.Errorf("Operator %s does not declare one presence input over each row", operator.ID)
	}
	if operator.Inputs[0].Name != "value" {
		return nil, fmt.Errorf("Operator %s names its only input %q; a presence row operator reads the input named value", operator.ID, operator.Inputs[0].Name)
	}
	if operator.Inputs[0].AbsentAs != "" || operator.AbsentAs != "" {
		return nil, fmt.Errorf("Operator %s names an absent mapping; a presence row operator reads none", operator.ID)
	}
	switch {
	case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
		return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
	case operator.RefutesOnSomeRows:
		binding.PartialWrite = "refutes on some rows"
	case operator.ConfirmsOnSomeRows:
		binding.PartialWrite = "confirms on some rows"
	}
	return binding, nil
}

// textRowBinding resolves one text row operator: an emptiness over one column,
// or a comparison of each row's text with another text (a column of the same
// rows or one quoted text). Only every-same-as reads the `empty` mapping.
func (r Resources) textRowBinding(rule semantic.Validation, operator semantic.Operator, binding *goemit.RowComparisonBinding, binary bool) (*goemit.RowComparisonBinding, error) {
	if rule.Relation == "" {
		return nil, fmt.Errorf("Rule %s reads rows but names no Relation", rule.ID)
	}
	if !binary {
		if len(rule.Inputs) != 0 {
			return nil, fmt.Errorf("Rule %s is a unary text row operator and must assign no input", rule.ID)
		}
		if len(operator.Inputs) != 1 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputText {
			return nil, fmt.Errorf("Operator %s does not declare one text input over each row", operator.ID)
		}
		if operator.Inputs[0].Name != "value" {
			return nil, fmt.Errorf("Operator %s names its only input %q; a text row operator reads the input named value", operator.ID, operator.Inputs[0].Name)
		}
		if operator.Inputs[0].AbsentAs != "" || operator.AbsentAs != "" {
			return nil, fmt.Errorf("Operator %s names an absent mapping; an emptiness reads none", operator.ID)
		}
		return binding, nil
	}
	if len(rule.Inputs) != 1 {
		return nil, fmt.Errorf("Rule %s must assign the other input a text column or a quoted text", rule.ID)
	}
	if len(operator.Inputs) < 2 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputText {
		return nil, fmt.Errorf("Operator %s does not declare a first text input over each row", operator.ID)
	}
	other := operator.Inputs[1]
	if other.Name != "other" {
		return nil, fmt.Errorf("Operator %s does not declare an input named other", operator.ID)
	}
	if other.Type != semantic.OperatorInputText && other.Type != semantic.OperatorInputAny {
		return nil, fmt.Errorf("Operator %s declares other as %s; a text comparison reads a text", operator.ID, other.Type)
	}
	assignment := findOperatorInputAssignment(rule, other.Name)
	if assignment == nil {
		return nil, fmt.Errorf("Rule %s does not assign Operator %s input %q", rule.ID, operator.ID, other.Name)
	}
	if parsed, err := core.ParseCanonicalID(assignment.Value); err == nil {
		if _, declared := r.types[parsed]; !declared {
			return nil, fmt.Errorf("Rule %s assigns %s input %q the Attribute %s, which the Workspace does not declare", rule.ID, operator.ID, other.Name, parsed)
		}
		binding.LimitAttribute = parsed
	} else {
		unquoted, err := strconv.Unquote(assignment.Value)
		if err != nil {
			return nil, fmt.Errorf("Rule %s assigns %s input %q the value %q, which is neither an Attribute nor a quoted text", rule.ID, operator.ID, other.Name, assignment.Value)
		}
		binding.LimitConstant = unquoted
	}
	mapping := other.AbsentAs
	if assignment.AbsentAs != "" {
		mapping = assignment.AbsentAs
	}
	if operator.AbsentAs != "" && mapping == "" {
		mapping = operator.AbsentAs
	}
	if binding.Kind == "some-different-from" {
		mapping = ""
	}
	if mapping != "" && mapping != "empty" {
		return nil, fmt.Errorf("Rule %s names the absent mapping %q; a text comparison reads only `empty`", rule.ID, mapping)
	}
	binding.LimitAbsentAs = mapping
	switch {
	case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
		return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
	case operator.RefutesOnSomeRows:
		binding.PartialWrite = "refutes on some rows"
	case operator.ConfirmsOnSomeRows:
		binding.PartialWrite = "confirms on some rows"
	}
	return binding, nil
}

// truthRowBinding resolves one truth row operator: one truth input over each
// row. Only every-is-true reads the `false` mapping.
func truthRowBinding(rule semantic.Validation, operator semantic.Operator, binding *goemit.RowComparisonBinding, implementation string) (*goemit.RowComparisonBinding, error) {
	if rule.Relation == "" || len(rule.Inputs) != 0 {
		return nil, fmt.Errorf("Rule %s is a truth row operator and must name one Relation and no input", rule.ID)
	}
	if len(operator.Inputs) != 1 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputTruth {
		return nil, fmt.Errorf("Operator %s does not declare one truth input over each row", operator.ID)
	}
	if operator.Inputs[0].Name != "value" {
		return nil, fmt.Errorf("Operator %s names its only input %q; a truth row operator reads the input named value", operator.ID, operator.Inputs[0].Name)
	}
	mapping := operator.Inputs[0].AbsentAs
	if mapping == "" {
		mapping = operator.AbsentAs
	}
	if implementation != "tei.truth.every-is-true" {
		mapping = ""
	}
	if mapping != "" && mapping != "false" {
		return nil, fmt.Errorf("Rule %s names the absent mapping %q; a truth row operator reads only `false`", rule.ID, mapping)
	}
	binding.ValueAbsentAs = mapping
	switch {
	case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
		return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
	case operator.RefutesOnSomeRows:
		binding.PartialWrite = "refutes on some rows"
	case operator.ConfirmsOnSomeRows:
		binding.PartialWrite = "confirms on some rows"
	}
	return binding, nil
}

// rangeRowBinding resolves one range comparison: every row's value lies within
// its low and high, or some row's value lies outside them. The bounds are
// columns of the same rows or decimals written in the rule, and the evaluator
// reads no absent mapping.
func (r Resources) rangeRowBinding(rule semantic.Validation, operator semantic.Operator, binding *goemit.RowComparisonBinding, attributeType core.CanonicalID) (*goemit.RowComparisonBinding, error) {
	if rule.Relation == "" {
		return nil, fmt.Errorf("Rule %s reads rows but names no Relation", rule.ID)
	}
	if !isNumericRoot(attributeType) {
		return nil, fmt.Errorf("Rule %s has non-numeric Attribute type %s for a range comparison", rule.ID, attributeType)
	}
	if len(operator.Inputs) < 3 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputNumber {
		return nil, fmt.Errorf("Operator %s does not declare a first numeric input over each row", operator.ID)
	}
	if operator.Inputs[1].Name != "low" || operator.Inputs[1].Type != semantic.OperatorInputNumber {
		return nil, fmt.Errorf("Operator %s does not declare a numeric input named low", operator.ID)
	}
	if operator.Inputs[2].Name != "high" || operator.Inputs[2].Type != semantic.OperatorInputNumber {
		return nil, fmt.Errorf("Operator %s does not declare a numeric input named high", operator.ID)
	}
	bound := func(name string, input semantic.OperatorInputDeclaration, attribute *core.CanonicalID, constant *string) error {
		assignment := findOperatorInputAssignment(rule, name)
		if assignment == nil {
			return fmt.Errorf("Rule %s does not assign Operator %s input %q", rule.ID, operator.ID, name)
		}
		if assignment.AbsentAs != "" || input.AbsentAs != "" || operator.AbsentAs != "" {
			return fmt.Errorf("Rule %s names an absent mapping; a range comparison reads none", rule.ID)
		}
		if parsed, err := core.ParseCanonicalID(assignment.Value); err == nil {
			if _, declared := r.types[parsed]; !declared {
				return fmt.Errorf("Rule %s assigns %s input %q the Attribute %s, which the Workspace does not declare", rule.ID, operator.ID, name, parsed)
			}
			if !isNumericRoot(r.rootType(r.types[parsed])) {
				return fmt.Errorf("Rule %s assigns %s input %q a non-numeric Attribute %s", rule.ID, operator.ID, name, parsed)
			}
			*attribute = parsed
			return nil
		}
		if _, ok := new(big.Rat).SetString(assignment.Value); !ok {
			return fmt.Errorf("Rule %s assigns %s input %q the value %q, which is neither an Attribute nor a decimal", rule.ID, operator.ID, name, assignment.Value)
		}
		*constant = assignment.Value
		return nil
	}
	if err := bound("low", operator.Inputs[1], &binding.LowAttribute, &binding.LowConstant); err != nil {
		return nil, err
	}
	if err := bound("high", operator.Inputs[2], &binding.HighAttribute, &binding.HighConstant); err != nil {
		return nil, err
	}
	switch {
	case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
		return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
	case operator.RefutesOnSomeRows:
		binding.PartialWrite = "refutes on some rows"
	case operator.ConfirmsOnSomeRows:
		binding.PartialWrite = "confirms on some rows"
	}
	return binding, nil
}

// anyKindOf names the declared root type an any comparison reads.
func anyKindOf(root core.CanonicalID) (string, bool) {
	switch root {
	case "std.integer", "std.decimal", "std.money":
		return "number", true
	case "std.date":
		return "date", true
	case "std.boolean":
		return "truth", true
	case "std.text", "std.code", "std.identifier":
		return "text", true
	}
	return "", false
}

// anyRowBinding resolves one any comparison: each row's value and another value
// of any declared type. The comparison keeps the type each value was read as, so
// a number and a text that spell the same characters are different values.
func (r Resources) anyRowBinding(rule semantic.Validation, operator semantic.Operator, binding *goemit.RowComparisonBinding, attributeType core.CanonicalID) (*goemit.RowComparisonBinding, error) {
	if rule.Relation == "" || len(rule.Inputs) != 1 {
		return nil, fmt.Errorf("Rule %s is an any comparison and must name one Relation and assign the other input", rule.ID)
	}
	valueKind, ok := anyKindOf(attributeType)
	if !ok {
		return nil, fmt.Errorf("Rule %s has type %s, which an any comparison does not read", rule.ID, attributeType)
	}
	binding.ValueKind = valueKind
	if len(operator.Inputs) < 2 || !operator.Inputs[0].OfEachRow || operator.Inputs[0].Type != semantic.OperatorInputAny {
		return nil, fmt.Errorf("Operator %s does not declare a first any input over each row", operator.ID)
	}
	other := operator.Inputs[1]
	if other.Name != "other" || other.Type != semantic.OperatorInputAny {
		return nil, fmt.Errorf("Operator %s does not declare an any input named other", operator.ID)
	}
	assignment := findOperatorInputAssignment(rule, other.Name)
	if assignment == nil {
		return nil, fmt.Errorf("Rule %s does not assign Operator %s input %q", rule.ID, operator.ID, other.Name)
	}
	if assignment.AbsentAs != "" || other.AbsentAs != "" || operator.AbsentAs != "" {
		return nil, fmt.Errorf("Rule %s names an absent mapping; an any comparison reads none", rule.ID)
	}
	if parsed, err := core.ParseCanonicalID(assignment.Value); err == nil {
		declared, ok := r.types[parsed]
		if !ok {
			return nil, fmt.Errorf("Rule %s assigns %s input %q the Attribute %s, which the Workspace does not declare", rule.ID, operator.ID, other.Name, parsed)
		}
		otherKind, ok := anyKindOf(r.rootType(declared))
		if !ok {
			return nil, fmt.Errorf("Rule %s assigns %s input %q a type an any comparison does not read", rule.ID, operator.ID, other.Name)
		}
		binding.OtherKind = otherKind
		binding.LimitAttribute = parsed
	} else if unquoted, err := strconv.Unquote(assignment.Value); err == nil {
		binding.OtherKind, binding.LimitConstant = "text", unquoted
	} else if value, ok := new(big.Rat).SetString(assignment.Value); ok {
		binding.OtherKind, binding.LimitConstant = "number", value.RatString()
	} else if assignment.Value == "true" || assignment.Value == "false" {
		binding.OtherKind, binding.LimitConstant = "truth", assignment.Value
	} else {
		return nil, fmt.Errorf("Rule %s assigns %s input %q the value %q, which no declared type reads", rule.ID, operator.ID, other.Name, assignment.Value)
	}
	switch {
	case operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows:
		return nil, fmt.Errorf("Operator %s states both partial-read statements; a rule cannot be settled by both", operator.ID)
	case operator.RefutesOnSomeRows:
		binding.PartialWrite = "refutes on some rows"
	case operator.ConfirmsOnSomeRows:
		binding.PartialWrite = "confirms on some rows"
	}
	return binding, nil
}

// detailLinkKeyWarning reports a detail link that does not carry the list row's
// whole business key. Such a link is not refused: a detail about the row's
// parent or another related entity passes that entity's key instead. Without
// the warning, though, nothing says that several list rows can open the same
// detail and that the detail cannot tell which of them was chosen.
//
// It compares the bindings only. That the detail Query uses the values it is
// given to find the same row is not established here.
func detailLinkKeyWarning(list, detail Reader, bindings map[string]string) string {
	if len(list.KeyAttributes) == 0 {
		return fmt.Sprintf(
			"reader %s has no resolved business key, so for the detail reader %s whether the link identifies the list row is not established",
			list.ID, detail.ID)
	}
	carried := make(map[string]bool, len(bindings))
	for _, source := range bindings {
		carried[source] = true
	}
	var missing []string
	for _, key := range list.KeyAttributes {
		if !carried[string(key)] {
			missing = append(missing, string(key))
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"the link from reader %s to the detail reader %s does not carry the whole business key of the list row (not bound: %s), so different list rows can open the same detail and it cannot tell which row was chosen; bind them if the detail is about the chosen row",
		list.ID, detail.ID, strings.Join(missing, ", "))
}
