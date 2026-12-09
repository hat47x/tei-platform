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
			case strings.HasPrefix(implementation, "tei.number.every-"):
				plan, planFindings := deriveRowNumericEvery(facts, rule, data, implementation)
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
