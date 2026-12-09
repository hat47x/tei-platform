package modelcases

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

// buildCases emits the candidate records of one Data element: one normal
// record and, for each derived rule, its boundary, counterexample and
// undecided cases.
//
// The rules are walked in identity order, so two runs over the same
// declarations emit the same cases in the same order.
func buildCases(fields []field, plans []*rulePlan, base caseRow) ([]Case, []Finding) {
	var cases []Case
	if len(fields) == 0 && len(plans) == 0 {
		return cases, nil
	}
	dataID := dataIdentity(fields, plans)
	dataShort := shortName(core.CanonicalID(dataID))

	normal := Case{
		CaseID:       dataShort + ".normal",
		Class:        CaseNormal,
		DataID:       dataID,
		Cells:        cellsOf(fields, base),
		Expectations: expectationsFor(plans, nil, nil, ExpectSatisfied, ""),
		Note:         "every derived rule holds for this record by construction",
	}
	cases = append(cases, normal)

	for _, plan := range derivedPlans(plans) {
		ruleKey := strings.ReplaceAll(string(plan.rule.ID), ".", "-")
		for index, planned := range planCases(plan, fields) {
			rows := clone(base)
			planned.apply(&rows)
			class := planned.class
			if class == "" {
				class = CaseAbnormal
			}
			cases = append(cases, Case{
				CaseID:       fmt.Sprintf("%s.%s.%s-%d", dataShort, class, ruleKey, index+1),
				Class:        class,
				DataID:       dataID,
				Subject:      string(plan.rule.ID),
				Cells:        cellsOf(fields, rows),
				Expectations: expectationsFor(plans, plan, planned.modified, planned.expect, planned.note),
				Note:         planned.note,
			})
		}
	}
	return cases, nil
}

// dataIdentity reads the Data identity the cases belong to.
func dataIdentity(fields []field, plans []*rulePlan) string {
	if len(fields) > 0 {
		return string(fields[0].dataID)
	}
	return string(plans[0].dataID)
}

// derivedPlans returns the plans a case can be stated for, in identity order.
func derivedPlans(plans []*rulePlan) []*rulePlan {
	var out []*rulePlan
	for _, plan := range plans {
		if plan.derived {
			out = append(out, plan)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rule.ID < out[j].rule.ID })
	return out
}

// cellsOf renders one record as cells, one per declared attribute of the Data
// element, in identity order.
func cellsOf(fields []field, row caseRow) []Cell {
	out := make([]Cell, 0, len(fields))
	for _, f := range fields {
		id := f.attribute.ID
		if row.nulls[id] {
			out = append(out, Cell{State: CellNull})
			continue
		}
		if value, present := row.values[id]; present {
			out = append(out, Cell{State: CellPresent, Value: value})
			continue
		}
		out = append(out, Cell{State: CellNotGenerated})
	}
	return out
}

// expectationsFor states, for every rule of the Data element, the answer the
// declaration implies for one case.
//
// A rule that reads an attribute this case changes cannot be answered without
// deriving it again, so its answer is "not-derived" rather than a guess. Any
// other derived rule keeps the base record's inputs and is expected to hold.
func expectationsFor(plans []*rulePlan, target *rulePlan, modified []core.CanonicalID, expected, note string) []Expectation {
	ordered := append([]*rulePlan(nil), plans...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].rule.ID < ordered[j].rule.ID })

	out := make([]Expectation, 0, len(ordered))
	for _, plan := range ordered {
		expectation := Expectation{RuleID: string(plan.rule.ID)}
		switch {
		case plan == target:
			expectation.Expected = expected
			expectation.Basis = note
		case !plan.derived:
			expectation.Expected = ExpectNotDerived
			expectation.Basis = "the generator states no case for this rule: " + plan.reason
		case sharesAttribute(plan.readAttrs, modified):
			expectation.Expected = ExpectNotDerived
			expectation.Basis = "this case changes an attribute the rule reads, so the answer is not derived here"
		default:
			expectation.Expected = ExpectSatisfied
			expectation.Basis = "the case leaves every attribute this rule reads at the normal record's value"
		}
		out = append(out, expectation)
	}
	return out
}

// sharesAttribute reports whether two attribute sets intersect.
func sharesAttribute(read, changed []core.CanonicalID) bool {
	for _, changedID := range changed {
		for _, readID := range read {
			if readID == changedID {
				return true
			}
		}
	}
	return false
}

// planCases derives the cases one rule states. Each note is the operator's
// contract written out: inclusive bounds accept their limit, a day equal to its
// cut-off is inside a not-after rule, and a record without the value is
// undecided unless the declaration reads the absence as a value.
func planCases(plan *rulePlan, fields []field) []planCase {
	var out []planCase
	add := func(c planCase) { out = append(out, c) }
	step := plan.step
	if step == nil || step.Sign() == 0 {
		step = new(big.Rat).SetInt64(1)
	}

	switch {
	case plan.nonZero:
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectNotSatisfied,
			note:     "zero is refused by the non-zero contract",
			modified: []core.CanonicalID{plan.subject},
			apply: func(row *caseRow) {
				putNumber(row, plan.subject, plan.subjectKind, new(big.Rat))
			},
		})
		// The non-zero contract accepts every non-zero value, positive and
		// negative alike. No side is "the smallest"; each side is named so a
		// reader does not take one of them for the only accepted side.
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectSatisfied,
			note:     "a positive value satisfies the non-zero contract",
			modified: []core.CanonicalID{plan.subject},
			apply: func(row *caseRow) {
				putNumber(row, plan.subject, plan.subjectKind, step)
			},
		})
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectSatisfied,
			note:     "a negative value satisfies the non-zero contract",
			modified: []core.CanonicalID{plan.subject},
			apply: func(row *caseRow) {
				putNumber(row, plan.subject, plan.subjectKind, new(big.Rat).Neg(step))
			},
		})
	case plan.num != nil:
		if plan.num.hasLo {
			low := plan.num.lo
			if plan.num.loInc {
				add(planCase{
					class:    CaseBoundary,
					expect:   ExpectSatisfied,
					note:     "the inclusive lower bound itself satisfies the range",
					modified: []core.CanonicalID{plan.subject},
					apply:    func(row *caseRow) { putNumber(row, plan.subject, plan.subjectKind, low) },
				})
				add(planCase{
					class:    CaseAbnormal,
					expect:   ExpectNotSatisfied,
					note:     "one unit below the inclusive lower bound is outside the range",
					modified: []core.CanonicalID{plan.subject},
					apply: func(row *caseRow) {
						putNumber(row, plan.subject, plan.subjectKind, new(big.Rat).Sub(new(big.Rat).Set(low), step))
					},
				})
			} else {
				add(planCase{
					class:    CaseBoundary,
					expect:   ExpectNotSatisfied,
					note:     "the exclusive lower bound itself is refused",
					modified: []core.CanonicalID{plan.subject},
					apply:    func(row *caseRow) { putNumber(row, plan.subject, plan.subjectKind, low) },
				})
				add(planCase{
					class:    CaseBoundary,
					expect:   ExpectSatisfied,
					note:     "one unit above the exclusive lower bound is the smallest satisfying value",
					modified: []core.CanonicalID{plan.subject},
					apply: func(row *caseRow) {
						putNumber(row, plan.subject, plan.subjectKind, new(big.Rat).Add(new(big.Rat).Set(low), step))
					},
				})
			}
		}
		if plan.num.hasHi {
			high := plan.num.hi
			if plan.num.hiInc {
				add(planCase{
					class:    CaseBoundary,
					expect:   ExpectSatisfied,
					note:     "the inclusive upper bound itself satisfies the range",
					modified: []core.CanonicalID{plan.subject},
					apply:    func(row *caseRow) { putNumber(row, plan.subject, plan.subjectKind, high) },
				})
				add(planCase{
					class:    CaseAbnormal,
					expect:   ExpectNotSatisfied,
					note:     "one unit above the inclusive upper bound is outside the range",
					modified: []core.CanonicalID{plan.subject},
					apply: func(row *caseRow) {
						putNumber(row, plan.subject, plan.subjectKind, new(big.Rat).Add(new(big.Rat).Set(high), step))
					},
				})
			} else {
				add(planCase{
					class:    CaseBoundary,
					expect:   ExpectNotSatisfied,
					note:     "the exclusive upper bound itself is refused",
					modified: []core.CanonicalID{plan.subject},
					apply:    func(row *caseRow) { putNumber(row, plan.subject, plan.subjectKind, high) },
				})
				add(planCase{
					class:    CaseBoundary,
					expect:   ExpectSatisfied,
					note:     "one unit below the exclusive upper bound is the largest satisfying value",
					modified: []core.CanonicalID{plan.subject},
					apply: func(row *caseRow) {
						putNumber(row, plan.subject, plan.subjectKind, new(big.Rat).Sub(new(big.Rat).Set(high), step))
					},
				})
			}
		}
	case plan.date != nil:
		modified := []core.CanonicalID{plan.subject}
		if plan.date.cutoffAttr != "" {
			modified = append(modified, plan.date.cutoffAttr)
		}
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectSatisfied,
			note:     "the subject day equal to its cut-off satisfies the day contract",
			modified: modified,
			apply: func(row *caseRow) {
				if cutoff := cutoffOf(*row, plan.date); cutoff != "" {
					setValue(row, plan.subject, cutoff)
				}
			},
		})
		// A not-after rule is refuted by a day after its cut-off; a not-before
		// rule by a day before it.
		delta := 1
		if plan.date.op == "not-before" {
			delta = -1
		}
		add(planCase{
			class:    CaseAbnormal,
			expect:   ExpectNotSatisfied,
			note:     "one day past the cut-off in the refused direction",
			modified: modified,
			apply: func(row *caseRow) {
				cutoff := cutoffOf(*row, plan.date)
				if cutoff == "" {
					return
				}
				day, err := semantic.ParseCalendarDate(cutoff)
				if err != nil {
					return
				}
				setValue(row, plan.subject, addDays(day, delta).String())
			},
		})
	case plan.presence == "present":
		add(planCase{
			class:    CaseAbnormal,
			expect:   ExpectNotSatisfied,
			note:     "a record that holds no value for the attribute is refused by the presence contract",
			modified: []core.CanonicalID{plan.subject},
			apply:    func(row *caseRow) { setNull(row, plan.subject) },
		})
	case plan.presence == "absent":
		add(planCase{
			class:    CaseAbnormal,
			expect:   ExpectNotSatisfied,
			note:     "a record that holds a value is refused by the is-absent contract",
			modified: []core.CanonicalID{plan.subject},
			apply: func(row *caseRow) {
				setValue(row, plan.subject, presentValueFor(fieldOfID(fields, plan.subject)))
			},
		})
	case plan.presence == "required-if":
		trigger := fieldOfID(fields, plan.rule.Compared)
		modified := []core.CanonicalID{plan.subject, plan.rule.Compared}
		// The rule speaks only about records whose trigger holds a value. A
		// record without the trigger satisfies it whatever the subject holds.
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectSatisfied,
			note:     "the trigger holds no value, so the rule does not speak about this record",
			modified: modified,
			apply: func(row *caseRow) {
				setNull(row, plan.rule.Compared)
				setNull(row, plan.subject)
			},
		})
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectSatisfied,
			note:     "the trigger holds a value and the required attribute holds one too",
			modified: modified,
			apply: func(row *caseRow) {
				setValue(row, plan.rule.Compared, presentValueFor(trigger))
				if _, present := row.values[plan.subject]; !present {
					setValue(row, plan.subject, presentValueFor(fieldOfID(fields, plan.subject)))
				}
				delete(row.nulls, plan.subject)
			},
		})
		// A trigger nobody read leaves the rule undecided when the required
		// attribute holds nothing: reading the trigger could settle it.
		add(planCase{
			class:    CaseUndecided,
			expect:   ExpectUndecided,
			note:     "the trigger was not read and the required attribute holds no value, so either reading could settle the rule",
			modified: modified,
			apply: func(row *caseRow) {
				removeValue(row, plan.rule.Compared)
				setNull(row, plan.subject)
			},
		})
		add(planCase{
			class:    CaseAbnormal,
			expect:   ExpectNotSatisfied,
			note:     "the trigger holds a value while the required attribute holds none",
			modified: modified,
			apply: func(row *caseRow) {
				setValue(row, plan.rule.Compared, presentValueFor(trigger))
				setNull(row, plan.subject)
			},
		})
	case plan.nonEmpty:
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectNotSatisfied,
			note:     "the empty text is the first value the non-empty contract refuses",
			modified: []core.CanonicalID{plan.subject},
			apply:    func(row *caseRow) { setValue(row, plan.subject, "") },
		})
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectSatisfied,
			note:     "one character is the smallest text the non-empty contract accepts",
			modified: []core.CanonicalID{plan.subject},
			apply:    func(row *caseRow) { setValue(row, plan.subject, "x") },
		})
	case plan.textMaxLength != nil:
		limit := int(*plan.textMaxLength)
		// The boundary is the exact declared count, and the first count the
		// contract refuses is one character more. The empty text is the other
		// boundary: it holds zero characters.
		if limit > 0 {
			add(planCase{
				class:    CaseBoundary,
				expect:   ExpectSatisfied,
				note:     fmt.Sprintf("the text holds exactly the declared %d characters", limit),
				modified: []core.CanonicalID{plan.subject},
				apply:    func(row *caseRow) { setValue(row, plan.subject, strings.Repeat("x", limit)) },
			})
		}
		add(planCase{
			class:    CaseBoundary,
			expect:   ExpectSatisfied,
			note:     "the empty text holds zero characters",
			modified: []core.CanonicalID{plan.subject},
			apply:    func(row *caseRow) { setValue(row, plan.subject, "") },
		})
		add(planCase{
			class:    CaseAbnormal,
			expect:   ExpectNotSatisfied,
			note:     fmt.Sprintf("the text holds %d characters, one more than the declared %d", limit+1, limit),
			modified: []core.CanonicalID{plan.subject},
			apply:    func(row *caseRow) { setValue(row, plan.subject, strings.Repeat("x", limit+1)) },
		})
	case plan.truth != nil:
		add(planCase{
			class:    CaseAbnormal,
			expect:   ExpectNotSatisfied,
			note:     "the other truth value is refused",
			modified: []core.CanonicalID{plan.subject},
			apply: func(row *caseRow) {
				if *plan.truth {
					setValue(row, plan.subject, "false")
				} else {
					setValue(row, plan.subject, "true")
				}
			},
		})
	}

	// A rule that reads presence is settled by whether a value is there; a
	// record without one is a counterexample, not an undecided rule. Every
	// other one-record rule can be left undecided by not holding the value.
	if plan.subject != "" && plan.presence == "" && !plan.noUndecided {
		add(planCase{
			class:    CaseUndecided,
			expect:   ExpectUndecided,
			note:     "the record holds no value for the attribute the rule reads",
			modified: []core.CanonicalID{plan.subject},
			apply:    func(row *caseRow) { setNull(row, plan.subject) },
		})
	}
	return out
}

// cutoffOf reads the cut-off day of one case row.
func cutoffOf(row caseRow, constraint *dateConstraint) string {
	if constraint.cutoffText != "" {
		return constraint.cutoffText
	}
	return row.values[constraint.cutoffAttr]
}

// putNumber writes one numeric value into a case row, in the writing the
// declared type uses.
func putNumber(row *caseRow, id core.CanonicalID, kind fieldKind, value *big.Rat) {
	row.values[id] = formatNumber(field{kind: kind}, value)
	delete(row.nulls, id)
}

// setValue writes one value into a case row.
func setValue(row *caseRow, id core.CanonicalID, value string) {
	row.values[id] = value
	delete(row.nulls, id)
}

// setNull writes the one null state into a case row.
func setNull(row *caseRow, id core.CanonicalID) {
	delete(row.values, id)
	row.nulls[id] = true
}

// removeValue leaves an attribute out of the record altogether: the case says
// the value was not read, which is different from a value the record holds
// none of.
func removeValue(row *caseRow, id core.CanonicalID) {
	delete(row.values, id)
	delete(row.nulls, id)
}

// clone copies one case row.
func clone(row caseRow) caseRow {
	out := caseRow{values: map[core.CanonicalID]string{}, nulls: map[core.CanonicalID]bool{}}
	for key, value := range row.values {
		out.values[key] = value
	}
	for key, value := range row.nulls {
		out.nulls[key] = value
	}
	return out
}
