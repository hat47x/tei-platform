package modelcases

import (
	"fmt"
	"math/big"
	"sort"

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
			// Generated in a later slice; reported rather than dropped silently.
			findings = append(findings, Finding{
				Code:     FindingRuleRowScoped,
				Severity: SeverityInfo,
				Subject:  string(rule.ID),
				Message:  fmt.Sprintf("rule %s reads the periods of a relation; this generator states no relation case for it yet", rule.ID),
			})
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
