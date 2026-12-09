package modelcases

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Cell states. They say what a synthesized record holds for one attribute.
const (
	CellPresent      = "present"
	CellNull         = "null"
	CellNotGenerated = "not-generated"
)

// fieldKind is what the generator can make a value of.
type fieldKind string

const (
	kindNumber      fieldKind = "number"
	kindInteger     fieldKind = "integer"
	kindDate        fieldKind = "date"
	kindText        fieldKind = "text"
	kindTruth       fieldKind = "truth"
	kindIdentifier  fieldKind = "identifier"
	kindUnsupported fieldKind = "unsupported"
)

// field is one attribute of one Data element, with what the generator knows
// about it.
type field struct {
	attribute semantic.Attribute
	dataID    core.CanonicalID
	kind      fieldKind
	// unit is the smallest step this declared type can move by: 1 for an
	// integer, 1/100 for a decimal or a money, one day for a date.
	unit *big.Rat
}

// bound is one numeric constraint on one attribute.
type bound struct {
	lo, hi       *big.Rat
	loInc, hiInc bool
	hasLo, hasHi bool
}

// dateConstraint says the subject day is not after (or not before) a cut-off.
type dateConstraint struct {
	op         string // "not-after" | "not-before"
	cutoffAttr core.CanonicalID
	cutoffText string
}

// rulePlan is what the generator derived for one rule.
// maxMaterializedTextLength bounds the text length this generator writes into
// one case. A declared limit larger than this is named as not derived rather
// than materialized as a megabyte of characters.
const maxMaterializedTextLength = 4096

type rulePlan struct {
	rule    semantic.Validation
	dataID  core.CanonicalID
	subject core.CanonicalID
	// readAttrs are the attributes the rule reads. A case that changes one of
	// them cannot state an answer for this rule without deriving it again.
	readAttrs []core.CanonicalID
	// implementation is the shipped implementation the Workspace selected for
	// this rule's operator, when there is one.
	implementation string
	// subjectKind is the declared type of the rule's subject; step is the
	// smallest move of that type.
	subjectKind fieldKind
	step        *big.Rat

	derived bool
	reason  string

	num      *bound
	date     *dateConstraint
	presence string // "present", "absent", or "required-if"
	truth    *bool
	nonEmpty bool
	nonZero  bool
	// textMaxLength is the count of characters an at-most-length rule
	// declares; nil means the rule did not state one.
	textMaxLength *int64
	// noUndecided says the rule reads the subject through an absence mapping,
	// so a record without the value is not simply undecided.
	noUndecided bool
}

// caseRow is the cells one case writes.
type caseRow struct {
	values map[core.CanonicalID]string
	nulls  map[core.CanonicalID]bool
}

// planCase is one case the generator emits for one rule.
type planCase struct {
	class    string
	expect   string
	note     string
	modified []core.CanonicalID
	apply    func(row *caseRow)
}

// generateDataset derives the cases of one Data element.
func generateDataset(facts workspaceFacts, data semantic.Data, operators validationeval.Operators) (Dataset, []*relationRulePlan, []Finding, error) {
	dataset := Dataset{DataID: string(data.ID), Symbol: data.Symbol, Cases: []Case{}}
	var findings []Finding

	fields := fieldsOf(facts, data)
	plans, planFindings := derivePlans(facts, data, fields, operators)
	findings = append(findings, planFindings...)
	rowPlans, relationFindings := deriveRelationRules(facts, data, fields, operators)
	findings = append(findings, relationFindings...)

	dataset.Attributes = len(fields)
	for _, f := range fields {
		if f.kind == kindUnsupported {
			dataset.AttributesNotGenerated++
			findings = append(findings, Finding{
				Code:     FindingAttributeNotGenerated,
				Severity: SeverityInfo,
				Subject:  string(f.attribute.ID),
				Message: fmt.Sprintf("attribute %s is declared type %s, which this generator does not fill; no case can ask a rule about it",
					f.attribute.ID, f.attribute.TypeRef),
			})
			continue
		}
		dataset.AttributesGenerated++
		if f.attribute.Required && !presenceRuleOn(plans, f.attribute.ID) {
			findings = append(findings, Finding{
				Code:     FindingRequiredWithoutRule,
				Severity: SeverityInfo,
				Subject:  string(f.attribute.ID),
				Message: fmt.Sprintf("attribute %s is declared required but no rule reads its presence; the requirement is not verified by a rule",
					f.attribute.ID),
			})
		}
		if f.attribute.MaxLength != nil {
			findings = append(findings, Finding{
				Code:     FindingMaxLengthWithoutRule,
				Severity: SeverityInfo,
				Subject:  string(f.attribute.ID),
				Message: fmt.Sprintf("attribute %s declares max-length %d; the value is generated inside the limit, but no rule evaluates the limit. A rule can now state it with the shipped operator tei.text.at-most-length, so the declaration is listed in notCovered as %s until one does",
					f.attribute.ID, *f.attribute.MaxLength, NotCoveredFormatRules),
			})
		}
	}

	base := buildBase(fields, plans)
	findings = append(findings, base.findings...)
	cases, caseFindings := buildCases(fields, plans, base.row)
	findings = append(findings, caseFindings...)
	dataset.Cases = cases

	dataset.Rules = len(plans)
	for _, plan := range plans {
		if plan.derived {
			dataset.RulesDerived++
			continue
		}
		dataset.RulesNotDerived++
		findings = append(findings, Finding{
			Code:     FindingRuleNotDerived,
			Severity: SeverityInfo,
			Subject:  string(plan.rule.ID),
			Message:  fmt.Sprintf("rule %s: %s", plan.rule.ID, plan.reason),
		})
	}
	return dataset, rowPlans, findings, nil
}

// fieldsOf reads one Data element's attributes in identity order.
func fieldsOf(facts workspaceFacts, data semantic.Data) []field {
	ids := facts.attributesByData[data.ID]
	out := make([]field, 0, len(ids))
	for _, id := range ids {
		for _, attribute := range data.Attributes {
			if attribute.ID != id {
				continue
			}
			out = append(out, fieldOf(facts, data.ID, attribute))
			break
		}
	}
	return out
}

// fieldOf classifies one declared attribute by the type it names.
func fieldOf(facts workspaceFacts, dataID core.CanonicalID, attribute semantic.Attribute) field {
	out := field{attribute: attribute, dataID: dataID, kind: kindUnsupported}
	underlying := underlyingType(facts.types, attribute.TypeRef)
	switch {
	case semantic.IsNumberType(facts.types, attribute.TypeRef):
		out.kind = kindNumber
		out.unit = new(big.Rat).SetFrac64(1, 100)
		if underlying == "std.integer" {
			out.kind = kindInteger
			out.unit = new(big.Rat).SetInt64(1)
		}
	case semantic.IsCalendarDateType(facts.types, attribute.TypeRef):
		out.kind = kindDate
		out.unit = new(big.Rat).SetInt64(1)
	case semantic.IsTextType(facts.types, attribute.TypeRef):
		out.kind = kindText
	case semantic.IsTruthType(facts.types, attribute.TypeRef):
		out.kind = kindTruth
	case underlying == "std.identifier", underlying == "std.code":
		out.kind = kindIdentifier
	}
	return out
}

// underlyingType follows the aliases of one type to the root it names.
func underlyingType(types map[core.CanonicalID]semantic.Type, id core.CanonicalID) core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		typ, known := types[id]
		if !known || typ.Kind != semantic.TypeAlias {
			return id
		}
		id = typ.Underlying
	}
	return id
}

// derivePlans reads every rule whose subject is an attribute of this Data.
func derivePlans(facts workspaceFacts, data semantic.Data, fields []field, operators validationeval.Operators) ([]*rulePlan, []Finding) {
	byAttribute := map[core.CanonicalID]field{}
	for _, f := range fields {
		byAttribute[f.attribute.ID] = f
	}
	var plans []*rulePlan
	var findings []Finding

	rules := append([]semantic.Validation(nil), facts.rules...)
	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	for _, rule := range rules {
		subjectData, known := facts.dataByAttr[rule.Attribute]
		if !known || subjectData.ID != data.ID {
			continue
		}
		plan := &rulePlan{
			rule:      rule,
			dataID:    data.ID,
			subject:   rule.Attribute,
			readAttrs: []core.CanonicalID{rule.Attribute},
		}
		if f, ok := byAttribute[rule.Attribute]; ok {
			plan.subjectKind = f.kind
			plan.step = stepOf(f)
		}
		switch rule.Kind {
		case semantic.ValidationPositive:
			derivePositive(plan, byAttribute, facts, &findings)
		case semantic.ValidationNotAfter:
			deriveNotAfter(plan, byAttribute)
		case semantic.ValidationRequiredIf:
			deriveRequiredIf(plan, byAttribute)
		case semantic.ValidationRelationUnique, semantic.ValidationNoOverlap:
			// Relation-scoped rules get their own row-set datasets; a single
			// record cannot state their answer.
			continue
		case semantic.ValidationOperator:
			if rule.Relation != "" {
				// A row-scoped operator rule is generated as a relation case;
				// the single-record phase must not also count it.
				continue
			}
			deriveOperator(plan, byAttribute, facts, &findings)
		default:
			plan.reason = fmt.Sprintf("the rule kind %q has no derivation in this generator", rule.Kind)
		}
		plans = append(plans, plan)
	}
	return plans, findings
}

// derivePositive derives a `positive` rule: the value must be greater than
// zero. Zero and every negative value are counterexamples.
func derivePositive(plan *rulePlan, byAttribute map[core.CanonicalID]field, facts workspaceFacts, findings *[]Finding) {
	if plan.subjectKind != kindNumber && plan.subjectKind != kindInteger {
		plan.reason = fmt.Sprintf("the rule constrains a %s value as positive, which this generator does not derive", plan.subjectKind)
		return
	}
	plan.num = &bound{lo: new(big.Rat), loInc: false, hasLo: true}
	plan.derived = true
	// Name what the model does and does not state. A model may state other
	// rules for this attribute, so the message counts them rather than
	// claiming the rule is the only constraint.
	otherRules := 0
	for _, rule := range facts.rules {
		if rule.ID != plan.rule.ID && rule.Attribute == plan.subject {
			otherRules++
		}
	}
	basis := "no other rule is stated for this attribute"
	if otherRules > 0 {
		basis = fmt.Sprintf("%d other rule(s) are stated for this attribute, but none of them supplies a declared range", otherRules)
	}
	*findings = append(*findings, Finding{
		Code: FindingValueRangeNotDeclared, Severity: SeverityInfo, Subject: string(plan.subject),
		Message: fmt.Sprintf("attribute %s: rule %s refuses zero, so the generated boundary is zero; %s, so zero is not a business-selected limit",
			plan.subject, plan.rule.ID, basis),
	})
}

// deriveNotAfter derives the built-in `not-after` rule: the subject day is not
// after the compared attribute's day. Equality is the boundary both share.
func deriveNotAfter(plan *rulePlan, byAttribute map[core.CanonicalID]field) {
	if plan.subjectKind != kindDate {
		plan.reason = fmt.Sprintf("the rule compares the subject as a calendar day but its type is %s", plan.subjectKind)
		return
	}
	cutoff, known := byAttribute[plan.rule.Compared]
	if !known {
		plan.reason = "the rule compares against an attribute of another Data element, so the pair cannot be written into one record"
		return
	}
	if cutoff.kind != kindDate {
		plan.reason = fmt.Sprintf("the rule compares against attribute %s, which is not a calendar day", plan.rule.Compared)
		return
	}
	plan.readAttrs = []core.CanonicalID{plan.subject, plan.rule.Compared}
	plan.date = &dateConstraint{op: "not-after", cutoffAttr: plan.rule.Compared}
	plan.derived = true
}

// deriveRequiredIf derives `required-if`: the subject holds a value whenever
// the trigger attribute holds one.
func deriveRequiredIf(plan *rulePlan, byAttribute map[core.CanonicalID]field) {
	trigger, known := byAttribute[plan.rule.Compared]
	if !known {
		plan.reason = "the trigger attribute belongs to another Data element, so the pair cannot be written into one record"
		return
	}
	if plan.subjectKind == kindUnsupported || trigger.kind == kindUnsupported {
		plan.reason = "one of the attributes the rule reads has a type this generator does not fill"
		return
	}
	plan.readAttrs = []core.CanonicalID{plan.subject, trigger.attribute.ID}
	plan.presence = "required-if"
	plan.derived = true
}

// deriveOperator derives the operator rules this generator knows how to turn
// into cases. An operator whose meaning is not one of the shipped comparisons
// is reported, not guessed.
func deriveOperator(plan *rulePlan, byAttribute map[core.CanonicalID]field, facts workspaceFacts, findings *[]Finding) {
	implementation := facts.implementationByOperator[plan.rule.Operator]
	if implementation == "" {
		plan.reason = fmt.Sprintf("the Workspace selects no implementation this tei carries for operator %s", plan.rule.Operator)
		*findings = append(*findings, Finding{
			Code: FindingOperatorUnselected, Severity: SeverityWarning, Subject: string(plan.rule.ID),
			Message: fmt.Sprintf("rule %s names operator %s, which has no selected implementation; the rule cannot be asked and no case verifies it",
				plan.rule.ID, plan.rule.Operator),
		})
		return
	}
	plan.implementation = implementation
	contract, declared := declaredOperator(facts, plan.rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return
	}
	inputs := contractInputs(contract)
	if len(inputs) == 0 || inputs[0].AbsentAs != "" {
		plan.noUndecided = true
	}

	switch implementation {
	case "tei.number.within":
		low, lowOK := constantNumber(plan, "low")
		high, highOK := constantNumber(plan, "high")
		if !lowOK || !highOK {
			plan.reason = "the operator's bounds are not constants in this rule, so this generator cannot state a declared boundary"
			*findings = append(*findings, Finding{
				Code: FindingRuleBoundsFromAttributes, Severity: SeverityInfo, Subject: string(plan.rule.ID),
				Message: fmt.Sprintf("rule %s derives its bounds from other attributes; a constant boundary is not stated by the model and is listed in notCovered as %s",
					plan.rule.ID, NotCoveredAttributeRanges),
			})
			return
		}
		if plan.subjectKind != kindNumber && plan.subjectKind != kindInteger {
			plan.reason = fmt.Sprintf("the subject type %s is not a number", plan.subjectKind)
			return
		}
		plan.num = &bound{lo: low, hi: high, loInc: true, hiInc: true, hasLo: true, hasHi: true}
	case "tei.number.at-most":
		limit, ok := constantNumber(plan, "limit")
		if !ok {
			plan.reason = "the operator's limit is not a constant in this rule"
			*findings = append(*findings, Finding{
				Code: FindingRuleBoundsFromAttributes, Severity: SeverityInfo, Subject: string(plan.rule.ID),
				Message: fmt.Sprintf("rule %s states its limit by another attribute; a constant boundary is not stated by the model and is listed in notCovered as %s",
					plan.rule.ID, NotCoveredAttributeRanges),
			})
			return
		}
		if plan.subjectKind != kindNumber && plan.subjectKind != kindInteger {
			plan.reason = fmt.Sprintf("the subject type %s is not a number", plan.subjectKind)
			return
		}
		plan.num = &bound{hi: limit, hiInc: true, hasHi: true}
	case "tei.number.at-least":
		// The shipped at-least implementation names its limit input "floor";
		// at-most names its limit "limit". The name is read from the
		// implementation's contract, not invented here.
		limit, ok := constantNumber(plan, "floor")
		if !ok {
			plan.reason = "the operator's limit is not a constant in this rule"
			return
		}
		if plan.subjectKind != kindNumber && plan.subjectKind != kindInteger {
			plan.reason = fmt.Sprintf("the subject type %s is not a number", plan.subjectKind)
			return
		}
		plan.num = &bound{lo: limit, loInc: true, hasLo: true}
	case "tei.number.non-negative":
		if plan.subjectKind != kindNumber && plan.subjectKind != kindInteger {
			plan.reason = fmt.Sprintf("the subject type %s is not a number", plan.subjectKind)
			return
		}
		plan.num = &bound{lo: new(big.Rat), loInc: true, hasLo: true}
	case "tei.number.non-zero":
		if plan.subjectKind != kindNumber && plan.subjectKind != kindInteger {
			plan.reason = fmt.Sprintf("the subject type %s is not a number", plan.subjectKind)
			return
		}
		plan.nonZero = true
	case "tei.day.not-after", "tei.day.not-before":
		if plan.subjectKind != kindDate {
			plan.reason = fmt.Sprintf("the subject type %s is not a calendar day", plan.subjectKind)
			return
		}
		constraint, ok := dateCutoff(plan, byAttribute, implementation)
		if !ok {
			plan.reason = "the operator's cut-off is not a constant or an attribute of the same Data element, so this generator cannot state a case"
			*findings = append(*findings, Finding{
				Code: FindingRuleBoundsFromAttributes, Severity: SeverityInfo, Subject: string(plan.rule.ID),
				Message: fmt.Sprintf("rule %s states its cut-off by an attribute this generator cannot pair with one record; it is listed in notCovered as %s",
					plan.rule.ID, NotCoveredAttributeRanges),
			})
			return
		}
		constraint.op = "not-after"
		if implementation == "tei.day.not-before" {
			constraint.op = "not-before"
		}
		plan.date = constraint
	case "tei.text.non-empty":
		if plan.subjectKind != kindText {
			plan.reason = fmt.Sprintf("the subject type %s is not a text", plan.subjectKind)
			return
		}
		plan.nonEmpty = true
	case "tei.text.at-most-length":
		if plan.subjectKind != kindText {
			plan.reason = fmt.Sprintf("the subject type %s is not a text", plan.subjectKind)
			return
		}
		assignment := findAssignment(plan.rule, "limit")
		if assignment == nil || isAttributeReference(assignment.Value) {
			plan.reason = "the at-most-length rule states no constant limit"
			return
		}
		limit, ok := new(big.Rat).SetString(strings.TrimSpace(assignment.Value))
		if !ok || !limit.IsInt() {
			plan.reason = "the at-most-length limit is not an integer count of characters"
			return
		}
		count := limit.Num().Int64()
		if count < 0 {
			plan.reason = "the at-most-length limit is a negative count of characters"
			return
		}
		if count > maxMaterializedTextLength {
			plan.reason = fmt.Sprintf("the at-most-length limit %d is larger than the count this generator materializes", count)
			return
		}
		plan.textMaxLength = &count
	case "tei.truth.is-true", "tei.truth.is-false":
		if plan.subjectKind != kindTruth {
			plan.reason = fmt.Sprintf("the subject type %s is not a truth value", plan.subjectKind)
			return
		}
		want := implementation == "tei.truth.is-true"
		plan.truth = &want
	case "tei.presence.is-present", "tei.presence.is-absent":
		if implementation == "tei.presence.is-present" {
			plan.presence = "present"
		} else {
			plan.presence = "absent"
		}
	default:
		plan.reason = fmt.Sprintf("operator %s (implemented by %s) has no derivation in this generator", plan.rule.Operator, implementation)
		if strings.HasPrefix(implementation, "tei.number.every-") || strings.HasPrefix(implementation, "tei.day.every-") ||
			strings.HasPrefix(implementation, "tei.presence.every-") || strings.HasPrefix(implementation, "tei.text.every-") ||
			strings.HasPrefix(implementation, "tei.truth.every-") || strings.Contains(implementation, "some-") {
			*findings = append(*findings, Finding{
				Code: FindingRuleRowScoped, Severity: SeverityInfo, Subject: string(plan.rule.ID),
				Message: fmt.Sprintf("rule %s uses operator %s, which reads every row of a relation; a single-record case cannot state its answer",
					plan.rule.ID, plan.rule.Operator),
			})
		}
		return
	}
	plan.readAttrs = operatorReadAttrs(plan, inputs, plan.subject)
	plan.derived = true
}

// declaredOperator finds the declared contract of one operator.
func declaredOperator(facts workspaceFacts, operator core.CanonicalID) (semantic.Operator, bool) {
	for _, contract := range facts.operators {
		if contract.ID == operator {
			return contract, true
		}
	}
	return semantic.Operator{}, false
}

// contractInputs returns the declared signature in order. A contract that
// states no signature is the single-input operator the surface has always had.
func contractInputs(contract semantic.Operator) []semantic.OperatorInputDeclaration {
	if len(contract.Inputs) == 0 {
		return []semantic.OperatorInputDeclaration{{Name: "value", Type: contract.Input}}
	}
	return contract.Inputs
}

// findAssignment finds the rule's assignment to one named input.
func findAssignment(rule semantic.Validation, name string) *semantic.ValidationInputAssignment {
	for index := range rule.Inputs {
		if rule.Inputs[index].Name == name {
			return &rule.Inputs[index]
		}
	}
	return nil
}

// constantNumber reads one named input's constant assignment.
func constantNumber(plan *rulePlan, name string) (*big.Rat, bool) {
	assignment := findAssignment(plan.rule, name)
	if assignment == nil || isAttributeReference(assignment.Value) {
		return nil, false
	}
	value, ok := new(big.Rat).SetString(strings.TrimSpace(assignment.Value))
	if !ok {
		return nil, false
	}
	return value, true
}

// isAttributeReference reports whether the written value names an attribute
// rather than a literal. A literal cannot be read as a canonical identity.
func isAttributeReference(value string) bool {
	_, err := core.ParseCanonicalID(strings.TrimSpace(value))
	return err == nil
}

// dateCutoff reads the cut-off day of a day operator: a constant or an
// attribute of the same Data element.
//
// The shipped implementations name the cut-off input differently: not-after
// reads "cutoff", not-before reads "deadline". The name is taken from the
// implementation, not guessed.
func dateCutoff(plan *rulePlan, byAttribute map[core.CanonicalID]field, implementation string) (*dateConstraint, bool) {
	inputName := "cutoff"
	if implementation == "tei.day.not-before" {
		inputName = "deadline"
	}
	assignment := findAssignment(plan.rule, inputName)
	if assignment == nil {
		return nil, false
	}
	if isAttributeReference(assignment.Value) {
		id, err := core.ParseCanonicalID(strings.TrimSpace(assignment.Value))
		if err != nil {
			return nil, false
		}
		// A cut-off must be a calendar day; a moment in time is not one and
		// the generator would write no value for it, so the pair cannot be
		// stated.
		cutoff, known := byAttribute[id]
		if !known || cutoff.kind != kindDate {
			return nil, false
		}
		return &dateConstraint{cutoffAttr: id}, true
	}
	if _, err := semantic.ParseCalendarDate(strings.TrimSpace(assignment.Value)); err != nil {
		return nil, false
	}
	return &dateConstraint{cutoffText: strings.TrimSpace(assignment.Value)}, true
}

// operatorReadAttrs lists the attributes a single-record operator rule reads.
func operatorReadAttrs(plan *rulePlan, inputs []semantic.OperatorInputDeclaration, subject core.CanonicalID) []core.CanonicalID {
	out := []core.CanonicalID{subject}
	for _, assignment := range plan.rule.Inputs {
		if !isAttributeReference(assignment.Value) {
			continue
		}
		if id, err := core.ParseCanonicalID(strings.TrimSpace(assignment.Value)); err == nil {
			out = append(out, id)
		}
	}
	return out
}

// baseRow is the record every case starts from, plus the findings that shaped
// it.
type baseRow struct {
	row      caseRow
	findings []Finding
}

// buildBase fills one record in which every derived rule holds. The values are
// deterministic: the same declarations always produce the same row.
func buildBase(fields []field, plans []*rulePlan) baseRow {
	out := baseRow{
		row: caseRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}},
	}
	for index, f := range fields {
		if f.kind == kindUnsupported {
			continue
		}
		out.row.values[f.attribute.ID] = defaultValue(f, index)
	}

	// Combine the numeric intervals of every rule on one attribute. An empty
	// intersection is a contradiction in the declarations.
	type merged struct {
		bound *bound
		rule  string
	}
	intervals := map[core.CanonicalID]merged{}
	for _, plan := range plans {
		if !plan.derived || plan.num == nil {
			continue
		}
		existing, seen := intervals[plan.subject]
		if !seen {
			intervals[plan.subject] = merged{bound: plan.num, rule: string(plan.rule.ID)}
			continue
		}
		combined, ok := intersectBounds(existing.bound, plan.num)
		if !ok {
			out.findings = append(out.findings, Finding{
				Code:     FindingDomainConflict,
				Severity: SeverityError,
				Subject:  string(plan.subject),
				Message: fmt.Sprintf("rules %s and %s leave no value of attribute %s that satisfies both; the declarations are contradictory",
					existing.rule, plan.rule.ID, plan.subject),
			})
			continue
		}
		intervals[plan.subject] = merged{bound: combined, rule: existing.rule + " and " + string(plan.rule.ID)}
	}
	for _, f := range fields {
		interval, ok := intervals[f.attribute.ID]
		if !ok {
			continue
		}
		if value, ok := valueInBound(f, interval.bound); ok {
			out.row.values[f.attribute.ID] = value
		}
	}

	// A text at-most-length rule needs a base text inside its declared count.
	// The exact count is used rather than the type's default, so the normal
	// record demonstrably meets the limit.
	for _, plan := range plans {
		if !plan.derived || plan.textMaxLength == nil {
			continue
		}
		out.row.values[plan.subject] = strings.Repeat("x", int(*plan.textMaxLength))
	}

	// Date pairs need the cut-off's own base value.
	for _, plan := range plans {
		if !plan.derived || plan.date == nil {
			continue
		}
		cutoff := plan.date.cutoffText
		if plan.date.cutoffAttr != "" {
			cutoff = out.row.values[plan.date.cutoffAttr]
		}
		if cutoff == "" {
			continue
		}
		if value, ok := satisfyingDay(plan.date, cutoff); ok {
			out.row.values[plan.subject] = value
		}
	}

	// Presence and truth requirements.
	for _, plan := range plans {
		if !plan.derived {
			continue
		}
		switch plan.presence {
		case "present":
			if _, generated := out.row.values[plan.subject]; !generated {
				out.row.values[plan.subject] = presentValueFor(fieldOfID(fields, plan.subject))
			}
			delete(out.row.nulls, plan.subject)
		case "absent":
			delete(out.row.values, plan.subject)
			out.row.nulls[plan.subject] = true
		case "required-if":
			delete(out.row.values, plan.rule.Compared)
			out.row.nulls[plan.rule.Compared] = true
		}
		if plan.truth != nil {
			out.row.values[plan.subject] = truthText(*plan.truth)
		}
	}
	return out
}

// intersectBounds returns the overlapping range, or ok=false when none exists.
func intersectBounds(a, b *bound) (*bound, bool) {
	out := &bound{}
	if a.hasLo {
		out.lo, out.loInc, out.hasLo = a.lo, a.loInc, true
	}
	if b.hasLo && (!out.hasLo || b.lo.Cmp(out.lo) > 0 || (b.lo.Cmp(out.lo) == 0 && !b.loInc)) {
		out.lo, out.loInc, out.hasLo = b.lo, b.loInc, true
	}
	if a.hasHi {
		out.hi, out.hiInc, out.hasHi = a.hi, a.hiInc, true
	}
	if b.hasHi && (!out.hasHi || b.hi.Cmp(out.hi) < 0 || (b.hi.Cmp(out.hi) == 0 && !b.hiInc)) {
		out.hi, out.hiInc, out.hasHi = b.hi, b.hiInc, true
	}
	if out.hasLo && out.hasHi {
		cmp := out.lo.Cmp(out.hi)
		if cmp > 0 || (cmp == 0 && (!out.loInc || !out.hiInc)) {
			return nil, false
		}
	}
	return out, true
}

// valueInBound picks a deterministic value inside one declared range.
func valueInBound(f field, b *bound) (string, bool) {
	step := stepOf(f)
	var candidate *big.Rat
	switch {
	case b.hasLo && b.hasHi:
		candidate = new(big.Rat).Add(b.lo, b.hi)
		candidate.Quo(candidate, new(big.Rat).SetInt64(2))
		if !b.loInc && candidate.Cmp(b.lo) <= 0 {
			candidate = new(big.Rat).Add(b.lo, step)
		}
	case b.hasLo:
		candidate = new(big.Rat).Add(b.lo, new(big.Rat).Mul(step, new(big.Rat).SetInt64(6)))
		tmp := new(big.Rat).Set(candidate)
		if b.loInc {
			_ = tmp
		}
	case b.hasHi:
		candidate = new(big.Rat).Sub(b.hi, new(big.Rat).Mul(step, new(big.Rat).SetInt64(5)))
		if !b.hiInc {
			candidate = new(big.Rat).Sub(b.hi, new(big.Rat).Mul(step, new(big.Rat).SetInt64(6)))
		}
	default:
		candidate = new(big.Rat).SetInt64(5)
	}
	if b.hasLo && candidate.Cmp(b.lo) < 0 {
		candidate = new(big.Rat).Set(b.lo)
		if !b.loInc {
			candidate.Add(candidate, step)
		}
	}
	if b.hasHi && candidate.Cmp(b.hi) > 0 {
		candidate = new(big.Rat).Set(b.hi)
		if !b.hiInc {
			candidate.Sub(candidate, step)
		}
	}
	return formatNumber(f, candidate), true
}

// satisfyingDay returns a day that satisfies one day constraint.
func satisfyingDay(constraint *dateConstraint, cutoffText string) (string, bool) {
	day, err := semantic.ParseCalendarDate(cutoffText)
	if err != nil {
		return "", false
	}
	delta := -1
	if constraint.op == "not-before" {
		delta = 1
	}
	return addDays(day, delta).String(), true
}

// presentValueFor returns one value of the attribute's declared type, used
// where a rule requires the record to hold a value.
func presentValueFor(f field) string {
	return defaultValue(f, 1)
}

// defaultValue is the declared-type default a record starts from. The values
// are deliberately plain: the model states no format, so nothing here claims
// one.
func defaultValue(f field, ordinal int) string {
	suffix := fmt.Sprintf("%04d", ordinal+1)
	switch f.kind {
	case kindInteger:
		return "5"
	case kindNumber:
		return "100.00"
	case kindDate:
		return "2026-01-15"
	case kindText:
		text := "sample-" + suffix
		if f.attribute.MaxLength != nil && *f.attribute.MaxLength >= 0 && len(text) > *f.attribute.MaxLength {
			width := *f.attribute.MaxLength
			if width == 0 {
				text = ""
			} else {
				text = strings.Repeat("x", width)
			}
		}
		return text
	case kindTruth:
		return "false"
	case kindIdentifier:
		base := shortName(f.dataID)
		if base == "" {
			base = "row"
		}
		return strings.ToUpper(strings.ReplaceAll(base, "_", "-")) + "-" + suffix
	}
	return ""
}

// formatNumber renders a rational in the declared type's writing: an integer
// has no fraction, a decimal and a money have hundredths.
func formatNumber(f field, value *big.Rat) string {
	if f.kind == kindInteger {
		quotient := new(big.Int).Quo(new(big.Int).Set(value.Num()), new(big.Int).Set(value.Denom()))
		return quotient.String()
	}
	scaled := new(big.Rat).Mul(value, new(big.Rat).SetInt64(100))
	num := new(big.Int).Set(scaled.Num())
	den := new(big.Int).Set(scaled.Denom())
	quotient := new(big.Int).Quo(num, den)
	negative := quotient.Sign() < 0
	if negative {
		quotient.Neg(quotient)
	}
	text := quotient.String()
	for len(text) < 3 {
		text = "0" + text
	}
	whole, fraction := text[:len(text)-2], text[len(text)-2:]
	if negative {
		whole = "-" + whole
	}
	return whole + "." + fraction
}

// addDays moves one calendar day by a whole number of days.
func addDays(day semantic.CalendarDate, delta int) semantic.CalendarDate {
	t := time.Date(day.Year, time.Month(day.Month), day.Day, 12, 0, 0, 0, time.UTC).AddDate(0, 0, delta)
	return semantic.CalendarDate{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}
}

// truthText renders one truth value.
func truthText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// stepOf returns the smallest move of the declared type, defaulting to one.
func stepOf(f field) *big.Rat {
	if f.unit == nil || f.unit.Sign() == 0 {
		return new(big.Rat).SetInt64(1)
	}
	return new(big.Rat).Set(f.unit)
}

// fieldOfID finds one field of the Data element being generated.
func fieldOfID(fields []field, id core.CanonicalID) field {
	for _, f := range fields {
		if f.attribute.ID == id {
			return f
		}
	}
	return field{}
}

// presenceRuleOn reports whether some derived rule reads this attribute's
// presence.
func presenceRuleOn(plans []*rulePlan, id core.CanonicalID) bool {
	for _, plan := range plans {
		if !plan.derived {
			continue
		}
		if plan.rule.Kind == semantic.ValidationRequiredIf && plan.rule.Compared == id {
			return true
		}
		if plan.presence != "" && plan.subject == id {
			return true
		}
	}
	return false
}
