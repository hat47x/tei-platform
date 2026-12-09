package modelcases

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	// workspace is not imported here; the facts type carries the loaded data.
)

// Relation cases: rules that read every row of a relation.
//
// A single record cannot answer these rules, so they get their own dataset
// shape: one case is a set of rows plus the read coverage the source reports.
// The expected answer is derived from the rule's contract, and the evaluator is
// asked with a source that reports those rows and that coverage.

// RelationRow is one row of a relation case, its cells in the target Data
// element's attribute order.
type RelationRow struct {
	Cells []Cell `json:"cells"`
}

// RelationCase is one candidate set of rows for one relation-scoped rule.
type RelationCase struct {
	CaseID   string        `json:"caseId"`
	Class    string        `json:"class"`
	Subject  string        `json:"subject"`
	Coverage string        `json:"coverage"`
	Rows     []RelationRow `json:"rows"`
	// Expectations is stated for the rule only: one row set answers one rule.
	Expectations []Expectation `json:"expectations"`
	Note         string        `json:"note,omitempty"`
}

// RelationDataset is the cases of one relation-scoped rule.
type RelationDataset struct {
	DataID     string `json:"dataId"`
	RelationID string `json:"relationId"`
	Subject    string `json:"subject"`
	// Attributes is the target Data element's attribute order the rows' cells
	// follow.
	Attributes []string       `json:"attributes"`
	Cases      []RelationCase `json:"cases"`
}

// relRow is one generated row: a present value or an explicit null per
// attribute; an attribute absent from both is not read.
type relRow struct {
	values map[core.CanonicalID]string
	nulls  map[core.CanonicalID]bool
}

// relationCasePlan is one planned row set before cells are rendered.
type relationCasePlan struct {
	class    string
	expect   string
	note     string
	coverage validationeval.Coverage
	rows     []relRow
}

// relationRulePlan is what the generator derived for one relation-scoped rule.
type relationRulePlan struct {
	rule       semantic.Validation
	relation   semantic.Relation
	targetData semantic.Data
	fields     []field
	derived    bool
	reason     string
	cases      []relationCasePlan
}

// relationSource answers a row-scoped rule from generated rows.
type relationSource struct {
	relation core.CanonicalID
	coverage validationeval.Coverage
	fields   map[core.CanonicalID]field
	rows     []relRow
}

func (s relationSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, fmt.Errorf("a relation case has no single record; attribute %s was not read", attribute)
}

func (s relationSource) ReadDate(attribute core.CanonicalID) (validationeval.DateReading, error) {
	return validationeval.DateReading{}, fmt.Errorf("a relation case has no single record; attribute %s was not read", attribute)
}

func (s relationSource) ReadText(attribute core.CanonicalID) (validationeval.TextReading, error) {
	return validationeval.TextReading{}, fmt.Errorf("a relation case has no single record; attribute %s was not read", attribute)
}

func (s relationSource) ReadTruth(attribute core.CanonicalID) (validationeval.TruthReading, error) {
	return validationeval.TruthReading{}, fmt.Errorf("a relation case has no single record; attribute %s was not read", attribute)
}

func (s relationSource) ReadPresence(attribute core.CanonicalID) (validationeval.PresenceReading, error) {
	return validationeval.PresenceReading{}, fmt.Errorf("a relation case has no single record; attribute %s was not read", attribute)
}

func (s relationSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	reading := validationeval.RelationReading{Coverage: s.coverage}
	values := new(big.Rat)
	_ = values
	for _, row := range s.rows {
		switch {
		case row.nulls[attribute]:
			reading.Keys = append(reading.Keys, validationeval.KeyReading{State: validationeval.ValueNull})
		default:
			value, present := row.values[attribute]
			if !present {
				reading.Keys = append(reading.Keys, validationeval.KeyReading{State: validationeval.ValueNotFetched})
				continue
			}
			key, err := relationKey(s.fields[attribute], value)
			if err != nil {
				return validationeval.RelationReading{}, err
			}
			reading.Keys = append(reading.Keys, validationeval.KeyReading{State: validationeval.ValuePresent, Key: key})
		}
	}
	return reading, nil
}

// relationKey is the comparison key of one value: numbers by their exact decimal
// value, dates and everything else as written.
func relationKey(f field, value string) (string, error) {
	switch f.kind {
	case kindInteger, kindNumber:
		rat, ok := new(big.Rat).SetString(value)
		if !ok {
			return "", fmt.Errorf("relation row writes %q for numeric attribute %s", value, f.attribute.ID)
		}
		return "number:" + rat.RatString(), nil
	case kindDate:
		if _, err := semantic.ParseCalendarDate(value); err != nil {
			return "", fmt.Errorf("relation row writes %q for date attribute %s: %w", value, f.attribute.ID, err)
		}
		return "date:" + value, nil
	default:
		return "text:" + value, nil
	}
}

// deriveRelationRules derives the relation-scoped rules whose subject belongs to
// this Data element: the target-side rules (relation-unique, no-overlap) read the
// relation's rows even though the rule is declared against the target element.
func deriveRelationRules(facts workspaceFacts, data semantic.Data, fields []field, operators validationeval.Operators) ([]*relationRulePlan, []Finding) {
	var plans []*relationRulePlan
	var findings []Finding
	for _, rule := range facts.rules {
		subjectData, known := facts.dataByAttr[rule.Attribute]
		if !known || subjectData.ID != data.ID {
			continue
		}
		switch rule.Kind {
		case semantic.ValidationRelationUnique:
			plan, planFindings := deriveRelationUnique(facts, rule, data)
			plans = append(plans, plan)
			findings = append(findings, planFindings...)
		case semantic.ValidationNoOverlap:
			plan, planFindings := deriveNoOverlap(facts, rule, data)
			plans = append(plans, plan)
			findings = append(findings, planFindings...)
		case semantic.ValidationOperator:
			if rule.Relation == "" {
				continue
			}
			implementation := facts.implementationByOperator[rule.Operator]
			switch {
			case strings.HasPrefix(implementation, "tei.number.some-"):
				plan, planFindings := deriveRowNumericSome(facts, rule, data, implementation)
				plans = append(plans, plan)
				findings = append(findings, planFindings...)
			case strings.HasPrefix(implementation, "tei.number.every-"):
				plan, planFindings := deriveRowNumericEvery(facts, rule, data, implementation)
				plans = append(plans, plan)
				findings = append(findings, planFindings...)
			case strings.HasPrefix(implementation, "tei.day.every-"),
				implementation == "tei.text.every-non-empty",
				strings.HasPrefix(implementation, "tei.truth.every-"):
				plan, planFindings := deriveRowTypedEvery(facts, rule, data, implementation)
				plans = append(plans, plan)
				findings = append(findings, planFindings...)
			case strings.HasPrefix(implementation, "tei.any.every-"), strings.HasPrefix(implementation, "tei.any.some-"):
				plan, planFindings := deriveRowAnyOperator(facts, rule, data, implementation)
				plans = append(plans, plan)
				findings = append(findings, planFindings...)
			case strings.HasPrefix(implementation, "tei.day.some-"),
				implementation == "tei.text.some-empty",
				implementation == "tei.text.some-different-from",
				strings.HasPrefix(implementation, "tei.truth.some-"):
				plan, planFindings := deriveRowTypedSome(facts, rule, data, implementation)
				plans = append(plans, plan)
				findings = append(findings, planFindings...)
			case strings.HasPrefix(implementation, "tei.presence.some-"):
				plan, planFindings := deriveRowPresenceSome(facts, rule, data, implementation)
				plans = append(plans, plan)
				findings = append(findings, planFindings...)
			case strings.HasPrefix(implementation, "tei.presence.every-"):
				plan, planFindings := deriveRowPresenceEvery(facts, rule, data, implementation)
				plans = append(plans, plan)
				findings = append(findings, planFindings...)
			default:
				// The remaining row operators (date/text/truth/presence, the
				// some-* family and any-typed inputs) are not derived yet; the
				// gap is named rather than dropped.
				findings = append(findings, Finding{
					Code:     FindingRuleRowScoped,
					Severity: SeverityInfo,
					Subject:  string(rule.ID),
					Message:  fmt.Sprintf("rule %s reads every row of a relation through an operator this generator does not derive yet (%s)", rule.ID, implementation),
				})
			}
		}
	}
	return plans, findings
}

// deriveRelationUnique derives the cases of one relation-unique rule.
func deriveRelationUnique(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	attribute := fieldOfID(plan.fields, rule.Attribute)
	if attribute.attribute.ID == "" {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not declared by the relation's target Data %s", rule.Attribute, target.ID)
		return plan, rowRuleFinding(plan)
	}
	if attribute.kind == kindUnsupported {
		plan.reason = fmt.Sprintf("the rule's attribute %s has type %s, which this generator does not fill", rule.Attribute, attribute.attribute.TypeRef)
		_ = ownerData
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	setUnique := func(rows []relRow, index int, value string) {
		if index >= len(rows) {
			return
		}
		rows[index].values[rule.Attribute] = value
		delete(rows[index].nulls, rule.Attribute)
	}
	setNull := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		rows[index].nulls[rule.Attribute] = true
	}
	distinct := func(rows []relRow) {
		for index := range rows {
			setUnique(rows, index, distinctValue(attribute, index))
		}
	}

	// normal: every row holds a different value for the rule's attribute.
	normal := base(3)
	distinct(normal)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "every row holds a different value for the constrained attribute",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	// boundary: an empty relation has no duplicate, so the rule holds.
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectSatisfied,
		note:     "an empty relation holds no duplicate",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	// abnormal: two rows share the value; the evaluator sees the duplicate
	// whatever else is unread.
	duplicate := base(2)
	setUnique(duplicate, 0, distinctValue(attribute, 0))
	setUnique(duplicate, 1, distinctValue(attribute, 0))
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "two rows share the constrained attribute's value",
		coverage: validationeval.CoverageComplete, rows: duplicate,
	})
	// undecided: two rows hold no value for the attribute; the rule does not
	// state whether rows without a value share a key.
	nullRows := base(2)
	setNull(nullRows, 0)
	setNull(nullRows, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "two rows hold no value for the constrained attribute; the rule does not state whether that shares a key",
		coverage: validationeval.CoverageComplete, rows: nullRows,
	})
	// undecided: every row that was read is distinct, but the relation was
	// only partly read.
	partial := base(3)
	distinct(partial)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "the rows that were read are distinct, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partial,
	})
	// abnormal: a duplicate was seen among the rows that were read, which
	// settles the rule even when the relation was only partly read.
	partialDuplicate := base(2)
	setUnique(partialDuplicate, 0, distinctValue(attribute, 0))
	setUnique(partialDuplicate, 1, distinctValue(attribute, 0))
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "a duplicate was seen among the rows that were read, so the partial read does not leave it unknown",
		coverage: validationeval.CoveragePartial, rows: partialDuplicate,
	})
	return plan, nil
}

// rowRuleFinding reports a relation-scoped rule the generator could not derive.
func rowRuleFinding(plan *relationRulePlan) []Finding {
	return []Finding{{
		Code:     FindingRuleNotDerived,
		Severity: SeverityInfo,
		Subject:  string(plan.rule.ID),
		Message:  fmt.Sprintf("rule %s reads a relation: %s", plan.rule.ID, plan.reason),
	}}
}

// distinctValue renders a value that differs from every other index for the
// attribute's declared type.
func distinctValue(f field, index int) string {
	switch f.kind {
	case kindInteger:
		return fmt.Sprintf("%d", index+1)
	case kindNumber:
		return formatNumber(f, new(big.Rat).SetInt64(int64(index+1)))
	case kindDate:
		day, err := semantic.ParseCalendarDate(defaultValue(f, index))
		if err != nil {
			return defaultValue(f, index)
		}
		return addDays(day, index).String()
	case kindTruth:
		if index%2 == 0 {
			return "false"
		}
		return "true"
	default:
		return fmt.Sprintf("%s-%03d", shortName(f.dataID), index+1)
	}
}

// relationDataset renders one plan into the answer's relation dataset.
func relationDataset(plan *relationRulePlan) RelationDataset {
	attributes := make([]string, 0, len(plan.fields))
	for _, f := range plan.fields {
		attributes = append(attributes, string(f.attribute.ID))
	}
	out := RelationDataset{
		DataID:     string(plan.targetData.ID),
		RelationID: string(plan.relation.ID),
		Subject:    string(plan.rule.ID),
		Attributes: attributes,
		Cases:      []RelationCase{},
	}
	dataShort := shortName(plan.targetData.ID)
	for index, planned := range plan.cases {
		cells := make([]RelationRow, 0, len(planned.rows))
		for _, row := range planned.rows {
			cells = append(cells, RelationRow{Cells: cellsOf(plan.fields, row.caseRow())})
		}
		out.Cases = append(out.Cases, RelationCase{
			CaseID:       fmt.Sprintf("%s.%s.%s-%d", dataShort, planned.class, ruleKey(plan.rule.ID), index+1),
			Class:        planned.class,
			Subject:      string(plan.rule.ID),
			Coverage:     string(planned.coverage),
			Rows:         cells,
			Expectations: []Expectation{{RuleID: string(plan.rule.ID), Expected: planned.expect, Basis: planned.note}},
			Note:         planned.note,
		})
	}
	return out
}

// ruleKey renders a rule identity for a case id: dots become dashes so the id
// reads as one segment.
func ruleKey(id core.CanonicalID) string {
	out := string(id)
	for _, replace := range []struct{ from, to string }{{".", "-"}} {
		out = replaceAll(out, replace.from, replace.to)
	}
	return out
}

// replaceAll is strings.ReplaceAll without importing strings for one call in
// this file's helpers.
func replaceAll(value, from, to string) string {
	out := value
	for {
		index := indexOf(out, from)
		if index < 0 {
			return out
		}
		out = out[:index] + to + out[index+len(from):]
	}
}

func indexOf(value, part string) int {
	for i := 0; i+len(part) <= len(value); i++ {
		if value[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}

// caseRow adapts one relation row to the single-record cell renderer.
func (row relRow) caseRow() caseRow {
	return caseRow{values: row.values, nulls: row.nulls}
}

// verifyRelationDataset asks the evaluator about every relation case and
// compares its answer with the derived expectation.
func verifyRelationDataset(facts workspaceFacts, dataset RelationDataset, operators validationeval.Operators) ([]Check, []Finding) {
	var checks []Check
	var findings []Finding
	rule, known := facts.ruleByID[core.CanonicalID(dataset.Subject)]
	if !known {
		return checks, findings
	}
	fields := map[core.CanonicalID]field{}
	if target, ok := facts.dataByID[core.CanonicalID(dataset.DataID)]; ok {
		for _, f := range fieldsOf(facts, target) {
			fields[f.attribute.ID] = f
		}
	}
	for _, relationCase := range dataset.Cases {
		expectation := ExpectNotDerived
		if len(relationCase.Expectations) == 1 {
			expectation = relationCase.Expectations[0].Expected
		}
		check := Check{CaseID: relationCase.CaseID, RuleID: dataset.Subject, Expected: expectation}
		if expectation == ExpectNotDerived {
			checks = append(checks, check)
			continue
		}
		source := relationSource{
			relation: core.CanonicalID(dataset.RelationID),
			coverage: validationeval.Coverage(relationCase.Coverage),
			fields:   fields,
			rows:     renderRelationRows(dataset.Attributes, relationCase.Rows, fields),
		}
		decision, err := validationeval.Decide(rule, source, operators)
		if err != nil {
			check.Detail = "the rule could not be asked: " + err.Error()
			checks = append(checks, check)
			continue
		}
		if decision.Undecided != nil {
			check.Got = ExpectUndecided
			check.Detail = decision.Undecided.String()
		} else {
			check.Got = string(decision.Result)
		}
		check.Agrees = check.Got == expectation
		checks = append(checks, check)
	}
	return checks, findings
}

// renderRelationRows turns rendered cells back into role rows for the source.
func renderRelationRows(attributes []string, rows []RelationRow, fields map[core.CanonicalID]field) []relRow {
	out := make([]relRow, 0, len(rows))
	for _, row := range rows {
		internal := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
		for index, cell := range row.Cells {
			if index >= len(attributes) {
				break
			}
			id := core.CanonicalID(attributes[index])
			switch cell.State {
			case CellPresent:
				internal.values[id] = cell.Value
			case CellNull:
				internal.nulls[id] = true
			}
		}
		out = append(out, internal)
	}
	return out
}

// sortRelationDatasets orders relation datasets by target Data, relation and
// rule so two runs agree.
func sortRelationDatasets(datasets []RelationDataset) {
	sort.SliceStable(datasets, func(i, j int) bool {
		if datasets[i].DataID != datasets[j].DataID {
			return datasets[i].DataID < datasets[j].DataID
		}
		if datasets[i].RelationID != datasets[j].RelationID {
			return datasets[i].RelationID < datasets[j].RelationID
		}
		return datasets[i].Subject < datasets[j].Subject
	})
}

// deriveNoOverlap derives the cases of one no-overlap rule.
//
// The cases follow the rule's declarations: a shared day is an overlap, a row
// without a last day is unknown unless the rule calls it open, a group only
// compares rows that hold the same value, and a partial read is undecided unless
// an overlap was actually seen.
func deriveNoOverlap(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	start := fieldOfID(plan.fields, rule.Attribute)
	end := fieldOfID(plan.fields, rule.Compared)
	if start.attribute.ID == "" || end.attribute.ID == "" {
		plan.reason = fmt.Sprintf("the rule's dates %s / %s are not declared by the relation's target Data %s",
			rule.Attribute, rule.Compared, target.ID)
		return plan, rowRuleFinding(plan)
	}
	if start.kind != kindDate || end.kind != kindDate {
		plan.reason = fmt.Sprintf("the rule compares periods but %s is a %s and %s is a %s", rule.Attribute, start.kind, rule.Compared, end.kind)
		return plan, rowRuleFinding(plan)
	}
	var group field
	if rule.GroupBy != "" {
		group = fieldOfID(plan.fields, rule.GroupBy)
		if group.attribute.ID == "" {
			plan.reason = fmt.Sprintf("the rule groups by %s, which the relation's target Data %s does not declare", rule.GroupBy, target.ID)
			return plan, rowRuleFinding(plan)
		}
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	setDate := func(rows []relRow, index int, attribute core.CanonicalID, day string) {
		if index >= len(rows) {
			return
		}
		rows[index].values[attribute] = day
		delete(rows[index].nulls, attribute)
	}
	setGroup := func(rows []relRow, index int, value string) {
		if index >= len(rows) || rule.GroupBy == "" {
			return
		}
		rows[index].values[rule.GroupBy] = value
		delete(rows[index].nulls, rule.GroupBy)
	}
	// period writes one row's first and last day.
	period := func(rows []relRow, index int, startDay string, endDay string) {
		setDate(rows, index, rule.Attribute, startDay)
		if endDay == "" {
			delete(rows[index].values, rule.Compared)
			rows[index].nulls[rule.Compared] = true
			return
		}
		setDate(rows, index, rule.Compared, endDay)
	}
	// sameGroup puts the first two rows in one group, so a pair case is
	// actually compared when the rule groups rows.
	sameGroup := func(rows []relRow) {
		if rule.GroupBy == "" {
			return
		}
		setGroup(rows, 0, "g-1")
		setGroup(rows, 1, "g-1")
	}

	// normal: two adjacent periods do not overlap, and the day both periods
	// share is not shared at all.
	normal := base(2)
	period(normal, 0, "2026-01-01", "2026-01-05")
	period(normal, 1, "2026-01-06", "2026-01-10")
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "two adjacent periods share no day",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	// boundary: the last day of one period is the first day of the other, and
	// both ends are included, so the periods share a day.
	boundaryShared := base(2)
	period(boundaryShared, 0, "2026-01-01", "2026-01-05")
	period(boundaryShared, 1, "2026-01-05", "2026-01-10")
	sameGroup(boundaryShared)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectNotSatisfied,
		note:     "the last day of one period is the first day of the other; both days are included, so they share one",
		coverage: validationeval.CoverageComplete, rows: boundaryShared,
	})
	// abnormal: the periods overlap over several days.
	overlap := base(2)
	period(overlap, 0, "2026-01-01", "2026-01-10")
	period(overlap, 1, "2026-01-05", "2026-01-15")
	sameGroup(overlap)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "two periods share days",
		coverage: validationeval.CoverageComplete, rows: overlap,
	})
	// boundary: an empty relation has no pair to compare.
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectSatisfied,
		note:     "an empty relation holds no pair of periods",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	// undecided: a row without a first day states no period, and the rule does
	// not decide it.
	silentStart := base(2)
	period(silentStart, 0, "", "2026-01-05")
	period(silentStart, 1, "2026-01-10", "2026-01-15")
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "a row holds no first day, so the rule cannot decide it",
		coverage: validationeval.CoverageComplete, rows: silentStart,
	})
	if !rule.OpenEnded {
		// undecided: the rule does not call a period without a last day open,
		// so the row is not decided.
		openUnknown := base(2)
		period(openUnknown, 0, "2026-01-01", "")
		period(openUnknown, 1, "2026-01-10", "2026-01-15")
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseUndecided, expect: ExpectUndecided,
			note:     "a row holds no last day and the rule does not call that open, so the row is not decided",
			coverage: validationeval.CoverageComplete, rows: openUnknown,
		})
	} else {
		// abnormal: the rule calls a period without a last day open, so a later
		// period starts inside it.
		openOverlap := base(2)
		period(openOverlap, 0, "2026-01-01", "")
		period(openOverlap, 1, "2026-01-03", "2026-01-05")
		sameGroup(openOverlap)
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseAbnormal, expect: ExpectNotSatisfied,
			note:     "the rule calls the period open, so a later period starts inside it",
			coverage: validationeval.CoverageComplete, rows: openOverlap,
		})
	}
	// undecided: every pair that was read does not overlap, but the relation was
	// read only in part.
	partial := base(2)
	period(partial, 0, "2026-01-01", "2026-01-05")
	period(partial, 1, "2026-01-06", "2026-01-10")
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "the pairs that were read do not overlap, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partial,
	})
	// abnormal: an overlap was seen among the rows that were read, so the
	// partial read does not leave it unknown.
	partialOverlap := base(2)
	period(partialOverlap, 0, "2026-01-01", "2026-01-10")
	period(partialOverlap, 1, "2026-01-05", "2026-01-15")
	sameGroup(partialOverlap)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "an overlap was seen among the rows that were read, so the partial read does not leave it unknown",
		coverage: validationeval.CoveragePartial, rows: partialOverlap,
	})
	if rule.GroupBy != "" {
		// normal: rows in different groups are not compared, so an overlap
		// across groups does not refute the rule.
		differentGroups := base(2)
		period(differentGroups, 0, "2026-01-01", "2026-01-10")
		period(differentGroups, 1, "2026-01-05", "2026-01-15")
		setGroup(differentGroups, 0, "g-1")
		setGroup(differentGroups, 1, "g-2")
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseNormal, expect: ExpectSatisfied,
			note:     "the overlapping periods belong to different groups, so they are not compared",
			coverage: validationeval.CoverageComplete, rows: differentGroups,
		})
		// abnormal: an overlap inside one group is a counterexample.
		sameGroup := base(2)
		period(sameGroup, 0, "2026-01-01", "2026-01-10")
		period(sameGroup, 1, "2026-01-05", "2026-01-15")
		setGroup(sameGroup, 0, "g-1")
		setGroup(sameGroup, 1, "g-1")
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseAbnormal, expect: ExpectNotSatisfied,
			note:     "the overlapping periods belong to the same group",
			coverage: validationeval.CoverageComplete, rows: sameGroup,
		})
		// undecided: two rows without a group value are not stated to be one
		// group, so the rule cannot decide the pair.
		nullGroup := base(2)
		period(nullGroup, 0, "2026-01-01", "2026-01-10")
		period(nullGroup, 1, "2026-01-05", "2026-01-15")
		for _, index := range []int{0, 1} {
			delete(nullGroup[index].values, rule.GroupBy)
			nullGroup[index].nulls[rule.GroupBy] = true
		}
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseUndecided, expect: ExpectUndecided,
			note:     "two rows hold no value for the group attribute; whether they are one group is not stated, so the pair is not decided",
			coverage: validationeval.CoverageComplete, rows: nullGroup,
		})
	}
	return plan, nil
}

// ReadRelationPeriods answers the periods of the generated rows.
func (s relationSource) ReadRelationPeriods(relation, start, end, group core.CanonicalID) (validationeval.PeriodRowsReading, error) {
	reading := validationeval.PeriodRowsReading{Coverage: s.coverage}
	for _, row := range s.rows {
		period := validationeval.PeriodRow{
			Start: relationDateReading(s.fields[start], row, start),
			End:   relationDateReading(s.fields[end], row, end),
		}
		if group != "" {
			period.Group = relationKeyReading(s.fields[group], row, group)
		}
		reading.Rows = append(reading.Rows, period)
	}
	return reading, nil
}

// relationDateReading reads one row's date for an attribute.
func relationDateReading(f field, row relRow, attribute core.CanonicalID) validationeval.DateReading {
	switch {
	case row.nulls[attribute]:
		return validationeval.DateReading{State: validationeval.ValueNull}
	default:
		value, present := row.values[attribute]
		if !present {
			return validationeval.DateReading{State: validationeval.ValueNotFetched}
		}
		day, err := semantic.ParseCalendarDate(value)
		if err != nil {
			return validationeval.DateReading{State: validationeval.ValueNotFetched}
		}
		return validationeval.DateReading{State: validationeval.ValuePresent, Value: day}
	}
}

// relationKeyReading reads one row's group value.
func relationKeyReading(f field, row relRow, attribute core.CanonicalID) validationeval.KeyReading {
	switch {
	case row.nulls[attribute]:
		return validationeval.KeyReading{State: validationeval.ValueNull}
	default:
		value, present := row.values[attribute]
		if !present {
			return validationeval.KeyReading{State: validationeval.ValueNotFetched}
		}
		key, err := relationKey(f, value)
		if err != nil {
			return validationeval.KeyReading{State: validationeval.ValueNotFetched}
		}
		return validationeval.KeyReading{State: validationeval.ValuePresent, Key: key}
	}
}

// deriveRowNumericEvery derives the cases of a numeric every-* operator rule:
// every row of the relation must satisfy the comparison the declaration states.
//
// The expected answer is composed from the contract's own partial-read policy
// (refutes/confirms on some rows), not from the evaluator's implementation.
func deriveRowNumericEvery(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data, implementation string) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	subject := fieldOfID(plan.fields, rule.Attribute)
	if subject.attribute.ID == "" {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not declared by the relation's target Data %s", rule.Attribute, target.ID)
		return plan, rowRuleFinding(plan)
	}
	if subject.kind != kindNumber && subject.kind != kindInteger {
		plan.reason = fmt.Sprintf("the subject type %s is not a number", subject.kind)
		return plan, rowRuleFinding(plan)
	}
	constraint, ok := readNumericRowConstraint(rule, implementation, subject)
	if !ok {
		plan.reason = fmt.Sprintf("operator %s (implemented by %s) states no constant bound this generator derives", rule.Operator, implementation)
		return plan, rowRuleFinding(plan)
	}
	contract, declared := declaredOperator(facts, rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	setSubject := func(rows []relRow, index int, value *big.Rat) {
		if index >= len(rows) {
			return
		}
		rows[index].values[rule.Attribute] = formatNumber(subject, value)
		delete(rows[index].nulls, rule.Attribute)
	}
	nullSubject := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		rows[index].nulls[rule.Attribute] = true
	}
	satisfying := constraint.satisfying
	violating := constraint.violating
	boundaries := constraint.boundaries

	// normal: every row satisfies the comparison.
	normal := base(3)
	for index := range normal {
		setSubject(normal, index, satisfying)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "every row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	// boundary: rows sit on the declared limits (all inside).
	if len(boundaries) > 0 {
		boundaryRows := base(len(boundaries))
		for index, value := range boundaries {
			setSubject(boundaryRows, index, value)
		}
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseBoundary, expect: ExpectSatisfied,
			note:     "every row sits on the declared limits, which are inside",
			coverage: validationeval.CoverageComplete, rows: boundaryRows,
		})
	}
	// abnormal: one counterexample row refutes the row set.
	abnormal := base(2)
	setSubject(abnormal, 0, satisfying)
	setSubject(abnormal, 1, violating)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "one row is outside the comparison",
		coverage: validationeval.CoverageComplete, rows: abnormal,
	})
	// boundary: an empty relation satisfies "every row holds".
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectSatisfied,
		note:     "an empty relation satisfies every-row rule",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	// undecided: one row holds no value, so the rows that were read do not
	// settle the rule.
	nullRows := base(2)
	setSubject(nullRows, 0, satisfying)
	nullSubject(nullRows, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "one row holds no value, so the rows that were read cannot settle the rule",
		coverage: validationeval.CoverageComplete, rows: nullRows,
	})
	// partial read: the rows that were read satisfy the comparison, but the
	// relation was not fully read. The contract's partial-read policy decides.
	partialSatisfying := base(2)
	for index := range partialSatisfying {
		setSubject(partialSatisfying, index, satisfying)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: partialExpectation(contract.PartialWrite(), false),
		note:     "the rows that were read satisfy the comparison, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialSatisfying,
	})
	// partial read with a counterexample: a refutation settles only when the
	// declaration states it.
	partialCounter := base(2)
	setSubject(partialCounter, 0, satisfying)
	setSubject(partialCounter, 1, violating)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: partialExpectation(contract.PartialWrite(), true),
		note:     "a counterexample was seen among the rows that were read",
		coverage: validationeval.CoveragePartial, rows: partialCounter,
	})
	return plan, nil
}

// numericRowConstraint is the per-row bound a numeric every-* operator states.
type numericRowConstraint struct {
	// satisfying is one value every row may hold; violating is a counterexample.
	satisfying *big.Rat
	violating  *big.Rat
	// boundaries are the declared limits (all satisfying for an inclusive
	// comparison).
	boundaries []*big.Rat
}

// numericRowConstraint reads the row constraint from the rule's constants.
func readNumericRowConstraint(rule semantic.Validation, implementation string, subject field) (*numericRowConstraint, bool) {
	step := stepOf(subject)
	value := func(name string) (*big.Rat, bool) {
		assignment := findAssignment(rule, name)
		if assignment == nil || isAttributeReference(assignment.Value) {
			return nil, false
		}
		parsed, ok := new(big.Rat).SetString(strings.TrimSpace(assignment.Value))
		return parsed, ok
	}
	switch implementation {
	case "tei.number.every-within":
		low, lowOK := value("low")
		high, highOK := value("high")
		if !lowOK || !highOK {
			return nil, false
		}
		middle := new(big.Rat).Add(low, high)
		middle.Quo(middle, new(big.Rat).SetInt64(2))
		return &numericRowConstraint{
			satisfying: middle,
			violating:  new(big.Rat).Sub(new(big.Rat).Set(low), step),
			boundaries: []*big.Rat{new(big.Rat).Set(low), new(big.Rat).Set(high)},
		}, true
	case "tei.number.every-at-most":
		limit, ok := value("limit")
		if !ok {
			return nil, false
		}
		return &numericRowConstraint{
			satisfying: new(big.Rat).Set(limit),
			violating:  new(big.Rat).Add(new(big.Rat).Set(limit), step),
			boundaries: []*big.Rat{new(big.Rat).Set(limit)},
		}, true
	case "tei.number.every-at-least":
		// The shipped implementation names its limit input "floor".
		floor, ok := value("floor")
		if !ok {
			return nil, false
		}
		return &numericRowConstraint{
			satisfying: new(big.Rat).Set(floor),
			violating:  new(big.Rat).Sub(new(big.Rat).Set(floor), step),
			boundaries: []*big.Rat{new(big.Rat).Set(floor)},
		}, true
	case "tei.number.every-non-negative":
		return &numericRowConstraint{
			satisfying: new(big.Rat),
			violating:  new(big.Rat).Neg(step),
			boundaries: []*big.Rat{new(big.Rat)},
		}, true
	case "tei.number.every-non-zero":
		return &numericRowConstraint{
			satisfying: step,
			violating:  new(big.Rat),
			boundaries: []*big.Rat{step, new(big.Rat).Neg(step)},
		}, true
	default:
		return nil, false
	}
}

// partialExpectation composes the contract's partial-read policy with a
// partial read: a refutation seen among the rows read settles the rule only
// when the declaration says so, and the same for a witness.
func partialExpectation(policy string, counterexampleSeen bool) string {
	switch {
	case counterexampleSeen && policy == semantic.PartialWriteRefutation:
		return ExpectNotSatisfied
	case !counterexampleSeen && policy == semantic.PartialWriteWitness:
		return ExpectSatisfied
	default:
		return ExpectUndecided
	}
}

// ReadRelationNumbers answers the numeric column of the generated rows.
func (s relationSource) ReadRelationNumbers(relation, attribute core.CanonicalID) (validationeval.NumberRowsReading, error) {
	reading := validationeval.NumberRowsReading{Coverage: s.coverage}
	for _, row := range s.rows {
		switch {
		case row.nulls[attribute]:
			reading.Rows = append(reading.Rows, validationeval.NumberReading{State: validationeval.ValueNull})
		default:
			value, present := row.values[attribute]
			if !present {
				reading.Rows = append(reading.Rows, validationeval.NumberReading{State: validationeval.ValueNotFetched})
				continue
			}
			rat, ok := new(big.Rat).SetString(value)
			if !ok {
				return validationeval.NumberRowsReading{}, fmt.Errorf("relation row writes %q for numeric attribute %s", value, attribute)
			}
			reading.Rows = append(reading.Rows, validationeval.NumberReading{State: validationeval.ValuePresent, Value: rat})
		}
	}
	return reading, nil
}

// rowTypedKind is the value kind a row operator reads.
type rowTypedKind string

const (
	rowTypedDate  rowTypedKind = "date"
	rowTypedText  rowTypedKind = "text"
	rowTypedTruth rowTypedKind = "truth"
)

// deriveRowTypedEvery derives the cases of a date/text/truth/presence every-*
// operator rule. The expected answer follows the contract's partial-read
// policy; the satisfiable and violating row values follow the operator's
// meaning as its declaration and the shipped contract state it.
func deriveRowTypedEvery(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data, implementation string) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	subject := fieldOfID(plan.fields, rule.Attribute)
	if subject.attribute.ID == "" {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not declared by the relation's target Data %s", rule.Attribute, target.ID)
		return plan, rowRuleFinding(plan)
	}
	contract, declared := declaredOperator(facts, rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return plan, rowRuleFinding(plan)
	}
	kind, ok := rowTypedKindFor(implementation, subject)
	if !ok {
		plan.reason = fmt.Sprintf("operator %s (implemented by %s) has no row-case derivation for the subject type %s", rule.Operator, implementation, subject.kind)
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	set := func(rows []relRow, index int, attribute core.CanonicalID, value string, present bool) {
		if index >= len(rows) {
			return
		}
		if !present {
			delete(rows[index].values, attribute)
			rows[index].nulls[attribute] = true
			return
		}
		rows[index].values[attribute] = value
		delete(rows[index].nulls, attribute)
	}
	setNotFetched := func(rows []relRow, index int, attribute core.CanonicalID) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, attribute)
		delete(rows[index].nulls, attribute)
	}

	satisfyingValue := func(index int) string { return "" }
	violatingValue := func(index int) string { return "" }
	boundaryValues := []string{}
	switch kind {
	case rowTypedDate:
		// The cut-off is a constant first; an attribute reference uses the
		// target row's own date, so the pair is still one record.
		cutoff := fieldOfID(plan.fields, "")
		cutoffConstant := ""
		assignment := findAssignment(rule, "cutoff")
		if implementation == "tei.day.every-not-before" {
			assignment = findAssignment(rule, "deadline")
		}
		if assignment == nil {
			plan.reason = "the day operator's cut-off is not assigned in this rule"
			return plan, rowRuleFinding(plan)
		}
		if isAttributeReference(assignment.Value) {
			id, err := core.ParseCanonicalID(strings.TrimSpace(assignment.Value))
			if err != nil || fieldOfID(plan.fields, id).kind != kindDate {
				plan.reason = "the day operator's cut-off is not a declared calendar day of the relation's target Data"
				return plan, rowRuleFinding(plan)
			}
			cutoff = fieldOfID(plan.fields, id)
			cutoffConstant = defaultValue(cutoff, 0)
		} else {
			if _, err := semantic.ParseCalendarDate(strings.TrimSpace(assignment.Value)); err != nil {
				plan.reason = "the day operator's cut-off is neither a calendar day nor an attribute"
				return plan, rowRuleFinding(plan)
			}
			cutoffConstant = strings.TrimSpace(assignment.Value)
		}
		baseDay, err := semantic.ParseCalendarDate(cutoffConstant)
		if err != nil {
			plan.reason = "the day operator's cut-off is not a calendar day"
			return plan, rowRuleFinding(plan)
		}
		after := implementation == "tei.day.every-not-after"
		satisfyingValue = func(index int) string {
			day := baseDay
			if after {
				day = addDays(day, -1-index)
			} else {
				day = addDays(day, 1+index)
			}
			return day.String()
		}
		violatingValue = func(index int) string {
			day := baseDay
			if after {
				day = addDays(day, 1)
			} else {
				day = addDays(day, -1)
			}
			return day.String()
		}
		boundaryValues = []string{baseDay.String()}
		if cutoff.attribute.ID != "" {
			cutoffAttr := cutoff.attribute.ID
			setCutoff := func(rows []relRow, index int) {
				set(rows, index, cutoffAttr, cutoffConstant, true)
			}
			set = func(rows []relRow, index int, attribute core.CanonicalID, value string, present bool) {
				if index >= len(rows) {
					return
				}
				if !present {
					delete(rows[index].values, attribute)
					rows[index].nulls[attribute] = true
					return
				}
				rows[index].values[attribute] = value
				delete(rows[index].nulls, attribute)
			}
			_ = setCutoff
		}
	case rowTypedText:
		satisfyingValue = func(index int) string { return fmt.Sprintf("%s-%d", shortName(target.ID), index+1) }
		violatingValue = func(int) string { return "" }
	case rowTypedTruth:
		truth := implementation == "tei.truth.every-is-true"
		satisfyingValue = func(int) string { return truthText(truth) }
		violatingValue = func(int) string { return truthText(!truth) }
	}
	_ = contract

	// The pairs of satisfying and violating values below are shared by every,
	// date, text and truth and by every-present.
	normal := base(3)
	for index := range normal {
		set(normal, index, rule.Attribute, satisfyingValue(index), true)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "every row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	if len(boundaryValues) > 0 {
		boundaryRows := base(len(boundaryValues))
		for index, value := range boundaryValues {
			set(boundaryRows, index, rule.Attribute, value, true)
		}
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseBoundary, expect: ExpectSatisfied,
			note:     "every row sits on the declared limit, which is inside",
			coverage: validationeval.CoverageComplete, rows: boundaryRows,
		})
	}
	abnormal := base(2)
	set(abnormal, 0, rule.Attribute, satisfyingValue(0), true)
	set(abnormal, 1, rule.Attribute, violatingValue(1), true)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "one row is outside the comparison",
		coverage: validationeval.CoverageComplete, rows: abnormal,
	})
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectSatisfied,
		note:     "an empty relation satisfies every-row rule",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	unknown := base(2)
	set(unknown, 0, rule.Attribute, satisfyingValue(0), true)
	set(unknown, 1, rule.Attribute, "", false)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "one row holds no value, so the rows that were read cannot settle the rule",
		coverage: validationeval.CoverageComplete, rows: unknown,
	})
	notRead := base(2)
	set(notRead, 0, rule.Attribute, satisfyingValue(0), true)
	setNotFetched(notRead, 1, rule.Attribute)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "one row was not read for the attribute",
		coverage: validationeval.CoverageComplete, rows: notRead,
	})
	partialSatisfying := base(2)
	for index := range partialSatisfying {
		set(partialSatisfying, index, rule.Attribute, satisfyingValue(index), true)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: partialExpectation(contract.PartialWrite(), false),
		note:     "the rows that were read satisfy the comparison, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialSatisfying,
	})
	partialCounter := base(2)
	set(partialCounter, 0, rule.Attribute, satisfyingValue(0), true)
	set(partialCounter, 1, rule.Attribute, violatingValue(1), true)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: partialExpectation(contract.PartialWrite(), true),
		note:     "a counterexample was seen among the rows that were read",
		coverage: validationeval.CoveragePartial, rows: partialCounter,
	})
	return plan, nil
}

// rowTypedKindFor maps the shipped row implementation and the subject's declared
// type to the reading kind.
func rowTypedKindFor(implementation string, subject field) (rowTypedKind, bool) {
	switch {
	case strings.HasPrefix(implementation, "tei.day.every-"):
		return rowTypedDate, true
	case implementation == "tei.text.every-non-empty":
		return rowTypedText, true
	case strings.HasPrefix(implementation, "tei.truth.every-"):
		return rowTypedTruth, true
	default:
		return "", false
	}
}

// ReadTypedRows answers one typed column of the generated rows.
func (s relationSource) ReadTypedRows(input semantic.OperatorInputDeclaration, relation, attribute core.CanonicalID) (validationeval.TypedRowReading, error) {
	reading := validationeval.TypedRowReading{Coverage: s.coverage, State: validationeval.ValuePresent}
	for _, row := range s.rows {
		value, err := typedRowValue(input.Type, row, attribute, s.fields[attribute])
		if err != nil {
			return validationeval.TypedRowReading{}, err
		}
		reading.Values = append(reading.Values, value)
	}
	return reading, nil
}

// typedRowValue reads one row's value in the declared input type.
func typedRowValue(inputType semantic.OperatorInput, row relRow, attribute core.CanonicalID, f field) (validationeval.RowValueReading, error) {
	switch {
	case row.nulls[attribute]:
		return validationeval.RowValueReading{State: validationeval.ValueNull}, nil
	}
	value, present := row.values[attribute]
	if !present {
		return validationeval.RowValueReading{State: validationeval.ValueNotFetched}, nil
	}
	switch inputType {
	case semantic.OperatorInputNumber:
		rat, ok := new(big.Rat).SetString(value)
		if !ok {
			return validationeval.RowValueReading{}, fmt.Errorf("relation row writes %q for numeric attribute %s", value, attribute)
		}
		return validationeval.RowValueReading{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Number: rat}}, nil
	case semantic.OperatorInputDate:
		day, err := semantic.ParseCalendarDate(value)
		if err != nil {
			return validationeval.RowValueReading{}, fmt.Errorf("relation row writes %q for date attribute %s: %w", value, attribute, err)
		}
		return validationeval.RowValueReading{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Date: &day}}, nil
	case semantic.OperatorInputText:
		text := value
		return validationeval.RowValueReading{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Text: &text}}, nil
	case semantic.OperatorInputTruth:
		truth := value == "true"
		if value != "true" && value != "false" {
			return validationeval.RowValueReading{}, fmt.Errorf("relation row writes %q for truth attribute %s", value, attribute)
		}
		return validationeval.RowValueReading{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Truth: &truth}}, nil
	case semantic.OperatorInputAny:
		anyValue, err := anyRowValue(f, value)
		if err != nil {
			return validationeval.RowValueReading{}, err
		}
		return validationeval.RowValueReading{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Any: anyValue}}, nil
	default:
		return validationeval.RowValueReading{}, fmt.Errorf("relation row reading does not support input type %q", inputType)
	}
}

// anyRowValue reads one row value as the `any` type, keeping the type the
// declared attribute gives it.
func anyRowValue(f field, value string) (*semantic.AnyValue, error) {
	switch f.kind {
	case kindNumber, kindInteger:
		rat, ok := new(big.Rat).SetString(value)
		if !ok {
			return nil, fmt.Errorf("relation row writes %q for numeric attribute %s", value, f.attribute.ID)
		}
		return &semantic.AnyValue{Type: semantic.OperatorInputNumber, Number: rat}, nil
	case kindDate:
		day, err := semantic.ParseCalendarDate(value)
		if err != nil {
			return nil, fmt.Errorf("relation row writes %q for date attribute %s: %w", value, f.attribute.ID, err)
		}
		return &semantic.AnyValue{Type: semantic.OperatorInputDate, Date: &day}, nil
	case kindTruth:
		truth := value == "true"
		return &semantic.AnyValue{Type: semantic.OperatorInputTruth, Truth: &truth}, nil
	default:
		text := value
		return &semantic.AnyValue{Type: semantic.OperatorInputText, Text: &text}, nil
	}
}

// ReadRelationPresence answers whether every generated row holds a value.
func (s relationSource) ReadRelationPresence(relation, attribute core.CanonicalID) (validationeval.PresenceRowsReading, error) {
	reading := validationeval.PresenceRowsReading{Coverage: s.coverage}
	for _, row := range s.rows {
		switch {
		case row.nulls[attribute]:
			reading.Rows = append(reading.Rows, validationeval.PresenceReading{State: validationeval.ValueNull})
		default:
			if _, present := row.values[attribute]; !present {
				reading.Rows = append(reading.Rows, validationeval.PresenceReading{State: validationeval.ValueNotFetched})
				continue
			}
			reading.Rows = append(reading.Rows, validationeval.PresenceReading{State: validationeval.ValuePresent})
		}
	}
	return reading, nil
}

// deriveRowPresenceEvery derives the cases of a presence every-* row operator:
// every-present refuses a row without a value, and every-absent refuses a row
// that holds one. A row nobody read is not a row without a value, so it leaves
// the rule undecided.
func deriveRowPresenceEvery(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data, implementation string) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	subject := fieldOfID(plan.fields, rule.Attribute)
	if subject.attribute.ID == "" || subject.kind == kindUnsupported {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not a value this generator holds", rule.Attribute)
		return plan, rowRuleFinding(plan)
	}
	contract, declared := declaredOperator(facts, rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	hold := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		value := "present"
		if subject.kind == kindNumber || subject.kind == kindInteger {
			value = "1"
		}
		if subject.kind == kindDate {
			value = "2026-01-15"
		}
		if subject.kind == kindTruth {
			value = "true"
		}
		rows[index].values[rule.Attribute] = value
		delete(rows[index].nulls, rule.Attribute)
	}
	holdNothing := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		rows[index].nulls[rule.Attribute] = true
	}
	notRead := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		delete(rows[index].nulls, rule.Attribute)
	}
	everyPresent := implementation == "tei.presence.every-present"
	satisfying := hold
	refuting := holdNothing
	if !everyPresent {
		satisfying = holdNothing
		refuting = hold
	}

	normal := base(2)
	for index := range normal {
		satisfying(normal, index)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "every row has the presence the rule requires",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	abnormal := base(2)
	satisfying(abnormal, 0)
	refuting(abnormal, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "one row has the presence the rule refuses",
		coverage: validationeval.CoverageComplete, rows: abnormal,
	})
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectSatisfied,
		note:     "an empty relation satisfies every-row rule",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	unknown := base(2)
	satisfying(unknown, 0)
	notRead(unknown, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "one row was not read, so the rows that were read cannot settle the rule",
		coverage: validationeval.CoverageComplete, rows: unknown,
	})
	partialSatisfying := base(2)
	for index := range partialSatisfying {
		satisfying(partialSatisfying, index)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: partialExpectation(contract.PartialWrite(), false),
		note:     "the rows that were read have the required presence, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialSatisfying,
	})
	partialCounter := base(2)
	satisfying(partialCounter, 0)
	refuting(partialCounter, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: partialExpectation(contract.PartialWrite(), true),
		note:     "a row the rule refuses was seen among the rows that were read",
		coverage: validationeval.CoveragePartial, rows: partialCounter,
	})
	return plan, nil
}

// deriveRowNumericSome derives the cases of a numeric some-* operator rule:
// at least one row of the relation must satisfy the comparison.
//
// The expected answer is composed from the contract's own partial-read policy:
// a witness seen among the rows read settles the rule only when the declaration
// says so, and a partly read relation without a witness stays undecided unless
// the declaration states that a refutation settles it.
func deriveRowNumericSome(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data, implementation string) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	subject := fieldOfID(plan.fields, rule.Attribute)
	if subject.attribute.ID == "" {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not declared by the relation's target Data %s", rule.Attribute, target.ID)
		return plan, rowRuleFinding(plan)
	}
	if subject.kind != kindNumber && subject.kind != kindInteger {
		plan.reason = fmt.Sprintf("the subject type %s is not a number", subject.kind)
		return plan, rowRuleFinding(plan)
	}
	witness, violating, ok := numericSomeValues(rule, implementation, subject)
	if !ok {
		plan.reason = fmt.Sprintf("operator %s (implemented by %s) states no constant limit this generator derives", rule.Operator, implementation)
		return plan, rowRuleFinding(plan)
	}
	contract, declared := declaredOperator(facts, rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	setSubject := func(rows []relRow, index int, value *big.Rat) {
		if index >= len(rows) {
			return
		}
		rows[index].values[rule.Attribute] = formatNumber(subject, value)
		delete(rows[index].nulls, rule.Attribute)
	}
	notRead := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		delete(rows[index].nulls, rule.Attribute)
	}
	policy := contract.PartialWrite()

	normal := base(2)
	for index := range normal {
		setSubject(normal, index, witness)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "a row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	abnormal := base(2)
	for index := range abnormal {
		setSubject(abnormal, index, violating)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "no row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: abnormal,
	})
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectNotSatisfied,
		note:     "an empty relation holds no witness",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	// undecided: a row nobody read could hold the witness.
	unread := base(2)
	setSubject(unread, 0, violating)
	notRead(unread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "a row was not read and no row that was read satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: unread,
	})
	// A witness among the rows read settles the rule only when the declaration
	// states that a witness settles a partial read.
	witnessWithUnread := base(2)
	setSubject(witnessWithUnread, 0, witness)
	notRead(witnessWithUnread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen and another row was not read",
		coverage: validationeval.CoverageComplete, rows: witnessWithUnread,
	})
	partialWitness := base(2)
	setSubject(partialWitness, 0, witness)
	setSubject(partialWitness, 1, violating)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen among the rows that were read, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialWitness,
	})
	partialNoWitness := base(2)
	for index := range partialNoWitness {
		setSubject(partialNoWitness, index, violating)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, false),
		note:     "no row that was read satisfies the comparison, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialNoWitness,
	})
	return plan, nil
}

// numericSomeValues reads the witness and a non-witness value from the rule's
// constants.
func numericSomeValues(rule semantic.Validation, implementation string, subject field) (*big.Rat, *big.Rat, bool) {
	step := stepOf(subject)
	value := func(name string) (*big.Rat, bool) {
		assignment := findAssignment(rule, name)
		if assignment == nil || isAttributeReference(assignment.Value) {
			return nil, false
		}
		parsed, ok := new(big.Rat).SetString(strings.TrimSpace(assignment.Value))
		return parsed, ok
	}
	switch implementation {
	case "tei.number.some-above":
		limit, ok := value("limit")
		if !ok {
			return nil, nil, false
		}
		return new(big.Rat).Add(new(big.Rat).Set(limit), step), new(big.Rat).Set(limit), true
	case "tei.number.some-below":
		floor, ok := value("floor")
		if !ok {
			return nil, nil, false
		}
		return new(big.Rat).Sub(new(big.Rat).Set(floor), step), new(big.Rat).Set(floor), true
	case "tei.number.some-negative":
		return new(big.Rat).Neg(step), new(big.Rat), true
	case "tei.number.some-zero":
		return new(big.Rat), new(big.Rat).Set(step), true
	case "tei.number.some-outside":
		low, lowOK := value("low")
		high, highOK := value("high")
		if !lowOK || !highOK {
			return nil, nil, false
		}
		middle := new(big.Rat).Add(low, high)
		middle.Quo(middle, new(big.Rat).SetInt64(2))
		return new(big.Rat).Sub(new(big.Rat).Set(low), step), middle, true
	default:
		return nil, nil, false
	}
}

// someExpectation composes the contract's partial-read policy with a seen
// witness (or none): `confirms on some rows` settles on a witness,
// `refutes on some rows` settles on a row that is not one.
func someExpectation(policy string, witnessSeen bool) string {
	switch {
	case witnessSeen && policy == semantic.PartialWriteWitness:
		return ExpectSatisfied
	case !witnessSeen && policy == semantic.PartialWriteRefutation:
		return ExpectNotSatisfied
	default:
		return ExpectUndecided
	}
}

// deriveRowTypedSome derives the cases of a date/text/truth some-* operator
// rule: at least one row must satisfy the comparison.
func deriveRowTypedSome(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data, implementation string) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	subject := fieldOfID(plan.fields, rule.Attribute)
	if subject.attribute.ID == "" {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not declared by the relation's target Data %s", rule.Attribute, target.ID)
		return plan, rowRuleFinding(plan)
	}
	contract, declared := declaredOperator(facts, rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return plan, rowRuleFinding(plan)
	}
	witness, violating, ok := typedSomeValues(rule, implementation, subject, plan.fields)
	if !ok {
		plan.reason = fmt.Sprintf("operator %s (implemented by %s) has no row-case derivation for the subject type %s", rule.Operator, implementation, subject.kind)
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	set := func(rows []relRow, index int, value string) {
		if index >= len(rows) {
			return
		}
		rows[index].values[rule.Attribute] = value
		delete(rows[index].nulls, rule.Attribute)
	}
	notRead := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		delete(rows[index].nulls, rule.Attribute)
	}
	policy := contract.PartialWrite()

	normal := base(2)
	for index := range normal {
		set(normal, index, witness)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "a row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	abnormal := base(2)
	for index := range abnormal {
		set(abnormal, index, violating)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "no row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: abnormal,
	})
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectNotSatisfied,
		note:     "an empty relation holds no witness",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	unread := base(2)
	set(unread, 0, violating)
	notRead(unread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "a row was not read and no row that was read satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: unread,
	})
	witnessWithUnread := base(2)
	set(witnessWithUnread, 0, witness)
	notRead(witnessWithUnread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen and another row was not read",
		coverage: validationeval.CoverageComplete, rows: witnessWithUnread,
	})
	partialWitness := base(2)
	set(partialWitness, 0, witness)
	set(partialWitness, 1, violating)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen among the rows that were read, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialWitness,
	})
	partialNoWitness := base(2)
	for index := range partialNoWitness {
		set(partialNoWitness, index, violating)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, false),
		note:     "no row that was read satisfies the comparison, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialNoWitness,
	})
	return plan, nil
}

// typedSomeValues reads the witness and a non-witness value for a typed some-*
// operator.
func typedSomeValues(rule semantic.Validation, implementation string, subject field, fields []field) (string, string, bool) {
	switch implementation {
	case "tei.day.some-after", "tei.day.some-before":
		if subject.kind != kindDate {
			return "", "", false
		}
		name := "cutoff"
		if implementation == "tei.day.some-before" {
			name = "deadline"
		}
		assignment := findAssignment(rule, name)
		if assignment == nil {
			return "", "", false
		}
		cutoffText := strings.TrimSpace(assignment.Value)
		if isAttributeReference(assignment.Value) {
			id, err := core.ParseCanonicalID(cutoffText)
			if err != nil {
				return "", "", false
			}
			f := fieldOfID(fields, id)
			if f.kind != kindDate {
				return "", "", false
			}
			cutoffText = defaultValue(f, 0)
		}
		cutoff, err := semantic.ParseCalendarDate(cutoffText)
		if err != nil {
			return "", "", false
		}
		if implementation == "tei.day.some-after" {
			return addDays(cutoff, 1).String(), cutoff.String(), true
		}
		return addDays(cutoff, -1).String(), cutoff.String(), true
	case "tei.text.some-empty":
		if subject.kind != kindText {
			return "", "", false
		}
		return "", "x", true
	case "tei.text.some-different-from":
		if subject.kind != kindText {
			return "", "", false
		}
		assignment := findAssignment(rule, "other")
		if assignment == nil {
			return "", "", false
		}
		written := strings.TrimSpace(assignment.Value)
		// A single segment can parse as a canonical identity, so the attribute
		// reading is decided by whether the model declares that attribute.
		if id, err := core.ParseCanonicalID(written); err == nil {
			if f := fieldOfID(fields, id); f.attribute.ID != "" {
				return "", "", false
			}
		}
		return written + "-witness", written, true
	case "tei.truth.some-is-true", "tei.truth.some-is-false":
		if subject.kind != kindTruth {
			return "", "", false
		}
		want := implementation == "tei.truth.some-is-true"
		return truthText(want), truthText(!want), true
	default:
		return "", "", false
	}
}

// deriveRowPresenceSome derives the cases of a presence some-* operator rule.
func deriveRowPresenceSome(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data, implementation string) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	subject := fieldOfID(plan.fields, rule.Attribute)
	if subject.attribute.ID == "" || subject.kind == kindUnsupported {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not a value this generator holds", rule.Attribute)
		return plan, rowRuleFinding(plan)
	}
	contract, declared := declaredOperator(facts, rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	hold := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		value := "present"
		switch subject.kind {
		case kindNumber, kindInteger:
			value = "1"
		case kindDate:
			value = "2026-01-15"
		case kindTruth:
			value = "true"
		}
		rows[index].values[rule.Attribute] = value
		delete(rows[index].nulls, rule.Attribute)
	}
	holdNothing := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		rows[index].nulls[rule.Attribute] = true
	}
	notRead := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		delete(rows[index].nulls, rule.Attribute)
	}
	somePresent := implementation == "tei.presence.some-present"
	witness := hold
	nonWitness := holdNothing
	if !somePresent {
		witness = holdNothing
		nonWitness = hold
	}
	policy := contract.PartialWrite()

	normal := base(2)
	for index := range normal {
		witness(normal, index)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "a row has the presence the rule asks for",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	abnormal := base(2)
	for index := range abnormal {
		nonWitness(abnormal, index)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "no row has the presence the rule asks for",
		coverage: validationeval.CoverageComplete, rows: abnormal,
	})
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectNotSatisfied,
		note:     "an empty relation holds no witness",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	unread := base(2)
	nonWitness(unread, 0)
	notRead(unread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "a row was not read and no row that was read has the presence",
		coverage: validationeval.CoverageComplete, rows: unread,
	})
	witnessWithUnread := base(2)
	witness(witnessWithUnread, 0)
	notRead(witnessWithUnread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen and another row was not read",
		coverage: validationeval.CoverageComplete, rows: witnessWithUnread,
	})
	partialWitness := base(2)
	witness(partialWitness, 0)
	nonWitness(partialWitness, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen among the rows that were read, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialWitness,
	})
	partialNoWitness := base(2)
	for index := range partialNoWitness {
		nonWitness(partialNoWitness, index)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, false),
		note:     "no row that was read has the presence, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialNoWitness,
	})
	return plan, nil
}

// anyRowPredicate is how a row of an any-typed operator is judged.
type anyRowPredicate string

const (
	anyPredicateSame      anyRowPredicate = "same-as"
	anyPredicateDifferent anyRowPredicate = "different-from"
)

// deriveRowAnyOperator derives the cases of an any-typed row operator:
// same-as or different-from, read every row or some rows.
//
// The other input is a constant in this slice: a value is generated for the
// subject's declared type, equal to (or different from) that constant, so the
// expected answer follows from the operator's meaning and the contract's
// partial-read policy rather than from the evaluator's output.
func deriveRowAnyOperator(facts workspaceFacts, rule semantic.Validation, ownerData semantic.Data, implementation string) (*relationRulePlan, []Finding) {
	plan := &relationRulePlan{rule: rule}
	relation, known := facts.relationByID[rule.Relation]
	if !known {
		plan.reason = fmt.Sprintf("the rule names relation %s, which the loaded model does not declare", rule.Relation)
		return plan, rowRuleFinding(plan)
	}
	plan.relation = relation
	target, known := facts.dataByID[relation.Target]
	if !known {
		plan.reason = fmt.Sprintf("relation %s names target Data %s, which the loaded model does not declare", relation.ID, relation.Target)
		return plan, rowRuleFinding(plan)
	}
	plan.targetData = target
	plan.fields = fieldsOf(facts, target)
	subject := fieldOfID(plan.fields, rule.Attribute)
	if subject.attribute.ID == "" || subject.kind == kindUnsupported {
		plan.reason = fmt.Sprintf("the rule's attribute %s is not a value this generator holds", rule.Attribute)
		return plan, rowRuleFinding(plan)
	}
	contract, declared := declaredOperator(facts, rule.Operator)
	if !declared {
		plan.reason = "the rule names an operator the loaded model does not declare"
		return plan, rowRuleFinding(plan)
	}
	predicate := anyPredicateSame
	if strings.Contains(implementation, "different-from") {
		predicate = anyPredicateDifferent
	}
	quantifierEvery := strings.Contains(implementation, "every-")
	witness, violating, ok := anyRowValues(rule, subject, predicate)
	if !ok {
		plan.reason = fmt.Sprintf("operator %s (implemented by %s) has no constant 'other' value this generator can generate for the subject type %s",
			rule.Operator, implementation, subject.kind)
		return plan, rowRuleFinding(plan)
	}
	plan.derived = true
	_ = ownerData

	base := func(count int) []relRow {
		rows := make([]relRow, 0, count)
		for index := 0; index < count; index++ {
			row := relRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
			for fieldIndex, f := range plan.fields {
				row.values[f.attribute.ID] = defaultValue(f, fieldIndex+index)
			}
			rows = append(rows, row)
		}
		return rows
	}
	set := func(rows []relRow, index int, value string) {
		if index >= len(rows) {
			return
		}
		rows[index].values[rule.Attribute] = value
		delete(rows[index].nulls, rule.Attribute)
	}
	notRead := func(rows []relRow, index int) {
		if index >= len(rows) {
			return
		}
		delete(rows[index].values, rule.Attribute)
		delete(rows[index].nulls, rule.Attribute)
	}
	policy := contract.PartialWrite()

	if quantifierEvery {
		normal := base(2)
		for index := range normal {
			set(normal, index, witness)
		}
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseNormal, expect: ExpectSatisfied,
			note:     "every row satisfies the comparison",
			coverage: validationeval.CoverageComplete, rows: normal,
		})
		abnormal := base(2)
		for index := range abnormal {
			set(abnormal, index, violating)
		}
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseAbnormal, expect: ExpectNotSatisfied,
			note:     "no row satisfies the comparison",
			coverage: validationeval.CoverageComplete, rows: abnormal,
		})
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseBoundary, expect: ExpectSatisfied,
			note:     "an empty relation satisfies every-row rule",
			coverage: validationeval.CoverageComplete, rows: []relRow{},
		})
		unknown := base(2)
		set(unknown, 0, witness)
		notRead(unknown, 1)
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseUndecided, expect: ExpectUndecided,
			note:     "one row was not read, so the rows that were read cannot settle the rule",
			coverage: validationeval.CoverageComplete, rows: unknown,
		})
		partialSatisfying := base(2)
		for index := range partialSatisfying {
			set(partialSatisfying, index, witness)
		}
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseUndecided, expect: partialExpectation(policy, false),
			note:     "the rows that were read satisfy the comparison, but the relation was read only in part",
			coverage: validationeval.CoveragePartial, rows: partialSatisfying,
		})
		partialCounter := base(2)
		set(partialCounter, 0, witness)
		set(partialCounter, 1, violating)
		plan.cases = append(plan.cases, relationCasePlan{
			class: CaseAbnormal, expect: partialExpectation(policy, true),
			note:     "a counterexample was seen among the rows that were read",
			coverage: validationeval.CoveragePartial, rows: partialCounter,
		})
		return plan, nil
	}

	// some-*: at least one row must satisfy.
	normal := base(2)
	for index := range normal {
		set(normal, index, witness)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseNormal, expect: ExpectSatisfied,
		note:     "a row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: normal,
	})
	abnormal := base(2)
	for index := range abnormal {
		set(abnormal, index, violating)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseAbnormal, expect: ExpectNotSatisfied,
		note:     "no row satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: abnormal,
	})
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseBoundary, expect: ExpectNotSatisfied,
		note:     "an empty relation holds no witness",
		coverage: validationeval.CoverageComplete, rows: []relRow{},
	})
	unread := base(2)
	set(unread, 0, violating)
	notRead(unread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: ExpectUndecided,
		note:     "a row was not read and no row that was read satisfies the comparison",
		coverage: validationeval.CoverageComplete, rows: unread,
	})
	witnessWithUnread := base(2)
	set(witnessWithUnread, 0, witness)
	notRead(witnessWithUnread, 1)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen and another row was not read",
		coverage: validationeval.CoverageComplete, rows: witnessWithUnread,
	})
	partialWitness := base(2)
	set(partialWitness, 0, witness)
	set(partialWitness, 1, violating)
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, true),
		note:     "a witness was seen among the rows that were read, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialWitness,
	})
	partialNoWitness := base(2)
	for index := range partialNoWitness {
		set(partialNoWitness, index, violating)
	}
	plan.cases = append(plan.cases, relationCasePlan{
		class: CaseUndecided, expect: someExpectation(policy, false),
		note:     "no row that was read satisfies the comparison, but the relation was read only in part",
		coverage: validationeval.CoveragePartial, rows: partialNoWitness,
	})
	return plan, nil
}

// anyRowValues builds a satisfying and a non-satisfying value for the subject's
// declared type from the operator's constant `other` value.
func anyRowValues(rule semantic.Validation, subject field, predicate anyRowPredicate) (string, string, bool) {
	assignment := findAssignment(rule, "other")
	if assignment == nil {
		return "", "", false
	}
	written := strings.TrimSpace(assignment.Value)
	if id, err := core.ParseCanonicalID(written); err == nil && id != "" {
		// A canonical identity would be an attribute reference; a model
		// declaration is required for that and this slice only reads constants.
		if strings.Contains(written, ".") || startsWithAttrNamespace(written, string(subject.attribute.ID)) {
			return "", "", false
		}
	}
	other, err := semantic.ParseOperatorInputValue(semantic.OperatorInputAny, written)
	if err != nil || other.Any == nil {
		return "", "", false
	}
	same, different, ok := anyValuePair(subject, other.Any)
	if !ok {
		return "", "", false
	}
	if predicate == anyPredicateSame {
		return same, different, true
	}
	return different, same, true
}

// startsWithAttrNamespace reports whether a single-segment value should be read
// as an attribute reference of the namespace that owns the subject; single
// segment values are ambiguous, so this slice treats them as data.
func startsWithAttrNamespace(value, attribute string) bool {
	index := strings.Index(attribute, ".")
	if index < 0 {
		return false
	}
	return strings.HasPrefix(value, attribute[:index]+".")
}

// anyValuePair renders the equal and a different value of the subject's type.
func anyValuePair(subject field, other *semantic.AnyValue) (string, string, bool) {
	switch other.Type {
	case semantic.OperatorInputText:
		if other.Text == nil {
			return "", "", false
		}
		switch subject.kind {
		case kindText, kindIdentifier:
			return *other.Text, *other.Text + "-x", true
		default:
			return "", "", false
		}
	case semantic.OperatorInputNumber:
		if other.Number == nil {
			return "", "", false
		}
		if subject.kind != kindNumber && subject.kind != kindInteger {
			return "", "", false
		}
		step := stepOf(subject)
		return formatNumber(subject, other.Number),
			formatNumber(subject, new(big.Rat).Add(new(big.Rat).Set(other.Number), step)), true
	case semantic.OperatorInputDate:
		if other.Date == nil || subject.kind != kindDate {
			return "", "", false
		}
		return other.Date.String(), addDays(*other.Date, 1).String(), true
	case semantic.OperatorInputTruth:
		if other.Truth == nil || subject.kind != kindTruth {
			return "", "", false
		}
		return truthText(*other.Truth), truthText(!*other.Truth), true
	default:
		return "", "", false
	}
}
