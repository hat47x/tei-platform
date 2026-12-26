package validation

import (
	"sort"
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

type semanticValidationRelationRef struct {
	Target      core.CanonicalID
	Cardinality semantic.Cardinality
}

// declaredInputType reports the type a declared operator gives one named input.
//
// It returns the empty OperatorInput when the declaration has no input of that
// name, which is also the case for an unnamed single input (name ""). The
// empty value is not a type any check here acts on: a caller compares it
// against OperatorInputNumber, and a value that matches none of the declared
// inputs must not be typed as one of them. An assignment that names an input
// the declaration does not carry is reported by the check for undeclared
// input names, not by this helper.
func declaredInputType(operator semantic.Operator, name string) semantic.OperatorInput {
	for _, input := range operator.Inputs {
		if input.Name == name {
			return input.Type
		}
	}
	return ""
}

// operatorInputTypeDiagnostics checks the declaration before examples or rules
// use it. Input is the compatibility spelling of the first explicit type,
// not a second choice of type. A declaration with no Inputs is still the
// legacy one-input form and must name a known type in Input.
func operatorInputTypeDiagnostics(operator semantic.Operator, ref subject.Subject) []Diagnostic {
	const code = "INVALID_SEMANTIC_OPERATOR_INPUT"
	var diagnostics []Diagnostic
	legacyValid := operator.Input.Valid()
	if !legacyValid {
		diagnostics = append(diagnostics, errFor(ref, code,
			"semantic operator %s has invalid input %q", operator.ID, operator.Input))
	}
	for i, input := range operator.Inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		if !input.Type.Valid() {
			diagnostics = append(diagnostics, errFor(ref, code,
				"semantic operator %s input %q has unknown type %q", operator.ID, name, input.Type))
		} else if i == 0 && legacyValid && input.Type != operator.Input {
			diagnostics = append(diagnostics, errFor(ref, code,
				"semantic operator %s declares first input %q as %s but its compatibility input says %s",
				operator.ID, name, input.Type, operator.Input))
		}
	}
	return diagnostics
}

// isCanonicalReference reports whether an input assignment names an
// attribute. A decimal literal or a bare word is a constant or a mapping
// name, not a column, so it is not checked against the relation's rows.
func isCanonicalReference(value string) bool {
	if value == "" || !strings.Contains(value, ".") {
		return false
	}
	_, err := core.ParseCanonicalID(value)
	return err == nil
}

// subjectAttributeTypeIssue reports why an attribute of attrType is not a value
// the given input reads, or the empty text when it is one.
//
// A value input reads a value of its declared type, so a declaration that reads
// a truth, a date or a text is written over an attribute of that type. The
// number input keeps its own existing diagnostic, and presence asks whether a
// value is there rather than which value it is, so neither is checked here. An
// `any` input reads a value of any type and is never a mismatch.
//
// The check reads the declared type of the attribute, never the value the
// reader hands back: a column's type is what the Workspace states, and whether
// one row happens to look like the input's kind is not a declaration.
func subjectAttributeTypeIssue(input semantic.OperatorInput, attrType core.CanonicalID,
	types map[core.CanonicalID]semantic.Type,
	isDateType func(core.CanonicalID) bool) string {
	switch input {
	case semantic.OperatorInputDate:
		// The reader reads a day only from an attribute declared as a calendar
		// date; any other type is refused with "is not declared as a calendar
		// date".
		if isDateType(attrType) {
			return ""
		}
		return "declare the input as a number, a truth, a text or any, or write the rule over a calendar date"
	case semantic.OperatorInputTruth, semantic.OperatorInputText, semantic.OperatorInputAny:
		// The reader reads a truth, a text and a value of any type from any
		// attribute that is not a calendar date: a day is the one value those
		// readers refuse, because which day it is needs a time zone to say.
		if isDateType(attrType) {
			return "a calendar date is read as a day, not as this input; declare the input as a date, or write the rule over another attribute"
		}
		return ""
	}
	return ""
}

// semanticValidationSignature is the meaning a rule states, as a value two
// rules can be compared by. Two rules with the same signature check the same
// thing, so the second is redundant.
//
// The operator is part of the signature because an operator rule's meaning is
// the operator, and two different operators over the same attribute are two
// different checks. The relation and group-by are part of it because a rule
// over one relation's rows says nothing about another relation's.
//
// The rule's input assignments are part of it too, and this is not a detail:
// two rules may name the same operator over the same attribute and still check
// different things, because one may bind an input to an absent mapping and the
// other may not. The reference Workspace carries exactly that pair — a `within`
// rule whose `high` input reads an absent value as zero, and a `strict` one
// whose `high` input does not — and calling the second one redundant would be
// wrong.
//
// A rule whose kind or attribute is missing has no signature: it is already
// reported as malformed, and comparing it with another malformed rule would
// produce a second diagnostic about the same defect.
func semanticValidationSignature(rule semantic.Validation) string {
	if rule.Kind == "" || rule.Kind == semantic.ValidationRelationUnique && rule.Relation == "" {
		return ""
	}
	if rule.Attribute == "" && rule.Kind != semantic.ValidationNoOverlap {
		return ""
	}
	return strings.Join([]string{
		string(rule.Kind),
		string(rule.Attribute),
		string(rule.Compared),
		string(rule.Relation),
		string(rule.GroupBy),
		string(rule.Operator),
		strconv.FormatBool(rule.IfPresent),
		strconv.FormatBool(rule.OpenEnded),
		semanticValidationAssignmentsSignature(rule),
	}, "\x1f")
}

// semanticValidationAssignmentsSignature is the rule's input bindings, as a
// value two rules can be compared by. The bindings are sorted by name so the
// order the author wrote them in does not make two rules look different.
//
// Each binding contributes the attribute it names, the value it binds, and the
// absent mapping it asks for. The mapping is part of it because the mapping
// changes how an absent value is read, and therefore what the operator
// concludes.
func semanticValidationAssignmentsSignature(rule semantic.Validation) string {
	if len(rule.Inputs) == 0 {
		return ""
	}
	bindings := make([]string, 0, len(rule.Inputs))
	for _, input := range rule.Inputs {
		binding := strings.Join([]string{input.Name, input.Value, input.AbsentAs}, "\x1e")
		if input.IfPresent {
			binding += "\x1eif-present"
		}
		bindings = append(bindings, binding)
	}
	sort.Strings(bindings)
	return strings.Join(bindings, "\x1d")
}

// semanticValidationSignatureTail is the part of a signature a reader needs to
// see to tell two rules apart, written for the diagnostic message.
func semanticValidationSignatureTail(rule semantic.Validation) string {
	var parts []string
	if rule.Compared != "" {
		parts = append(parts, "compared with "+string(rule.Compared))
	}
	if rule.Relation != "" {
		parts = append(parts, "per "+string(rule.Relation))
	}
	if rule.GroupBy != "" {
		parts = append(parts, "grouped by "+string(rule.GroupBy))
	}
	if rule.Operator != "" {
		parts = append(parts, "operator "+string(rule.Operator))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// validateSemanticBusinessValidationsは、Semanticに置かれた業務Validationが
// 既存のData / Attribute / Relationと矛盾していないかを検査する。
// 業務ruleの評価そのものはここでは行わず、authoringされた意味の参照整合性だけを扱う。
func validateSemanticBusinessValidations(w ir.World) []Diagnostic {
	var out []Diagnostic

	attributes := map[core.CanonicalID]semantic.Attribute{}
	attributeOwners := map[core.CanonicalID]core.CanonicalID{}
	relations := map[core.CanonicalID]semanticValidationRelationRef{}
	types := map[core.CanonicalID]semantic.Type{}
	otherSemanticElements := map[core.CanonicalID]string{}

	for _, ns := range w.Semantics {
		for _, typ := range ns.Types {
			types[typ.ID] = typ
			otherSemanticElements[typ.ID] = "type"
		}
		for _, data := range ns.Data {
			otherSemanticElements[data.ID] = "data"
			for _, attribute := range data.Attributes {
				attributes[attribute.ID] = attribute
				attributeOwners[attribute.ID] = data.ID
				otherSemanticElements[attribute.ID] = "attribute"
			}
			for _, relation := range data.Relations {
				relations[relation.ID] = semanticValidationRelationRef{
					Target:      relation.Target,
					Cardinality: relation.Cardinality,
				}
				otherSemanticElements[relation.ID] = "relation"
			}
		}
		for _, capability := range ns.Capabilities {
			otherSemanticElements[capability.ID] = "capability"
		}
	}

	isNumericType := func(id core.CanonicalID) bool {
		seen := map[core.CanonicalID]struct{}{}
		for id != "" {
			if id == "std.integer" || id == "std.decimal" || id == "std.money" {
				return true
			}
			if _, cycle := seen[id]; cycle {
				return false
			}
			seen[id] = struct{}{}
			typ, ok := types[id]
			if !ok || typ.Kind != semantic.TypeAlias {
				return false
			}
			id = typ.Underlying
		}
		return false
	}

	// A calendar date is std.date or an alias of it. A moment in time
	// (std.datetime) is not: ordering moments needs a time zone.
	isDateType := func(id core.CanonicalID) bool {
		seen := map[core.CanonicalID]struct{}{}
		for id != "" {
			if id == "std.date" {
				return true
			}
			if _, cycle := seen[id]; cycle {
				return false
			}
			seen[id] = struct{}{}
			typ, ok := types[id]
			if !ok || typ.Kind != semantic.TypeAlias {
				return false
			}
			id = typ.Underlying
		}
		return false
	}

	// subjectInputType is the type of the input the rule subject fills: the
	// first declared input regardless of name, or its single Input otherwise.
	subjectInputType := func(operator semantic.Operator) semantic.OperatorInput {
		if len(operator.Inputs) > 0 {
			return operator.Inputs[0].Type
		}
		return operator.Input
	}

	// Operator contracts are data. A rule may refer only to a declared one, and
	// a declaration decides what the rule reads.
	operators := map[core.CanonicalID]semantic.Operator{}
	invalidOperatorInputs := map[core.CanonicalID]bool{}
	for _, ns := range w.Semantics {
		for _, operator := range ns.Operators {
			operatorSubject := subject.Subject{Kind: "semantic-operator", ID: string(operator.ID)}
			if _, exists := operators[operator.ID]; exists {
				out = append(out, errFor(
					operatorSubject,
					"DUPLICATE_SEMANTIC_OPERATOR",
					"semantic operator %s is declared more than once",
					operator.ID,
				))
				continue
			}
			operators[operator.ID] = operator
			if prior, exists := otherSemanticElements[operator.ID]; exists {
				// A rule writes an attribute before `is` and an operator after
				// it. One identity that is both would make a reordered rule
				// resolve instead of failing.
				out = append(out, errFor(
					operatorSubject,
					"DUPLICATE_SEMANTIC_ELEMENT",
					"semantic element %s is declared as both %s and operator",
					operator.ID,
					prior,
				))
			}
			if !strings.HasPrefix(string(operator.ID), string(ns.ID)+".") {
				out = append(out, errFor(
					operatorSubject,
					"SEMANTIC_OPERATOR_NAMESPACE_MISMATCH",
					"semantic operator %s is declared in semantic namespace %s",
					operator.ID,
					ns.ID,
				))
			}
			if diagnostics := operatorInputTypeDiagnostics(operator, operatorSubject); len(diagnostics) != 0 {
				out = append(out, diagnostics...)
				invalidOperatorInputs[operator.ID] = true
			}
			collisions := semantic.OperatorInputNameCollisions(operator.Inputs)
			for _, collision := range collisions {
				out = append(out, errFor(operatorSubject, "DUPLICATE_SEMANTIC_OPERATOR_INPUT_NAME",
					"semantic operator %s: %s", operator.ID, collision))
			}
			if len(collisions) != 0 {
				invalidOperatorInputs[operator.ID] = true
				// Examples and rules cannot choose between declarations with
				// the same name. Suppress dependent checks, but still check
				// the mappings each input independently declares below.
				operator.Cases = nil
				operator.RowCases = nil
			}
			inputTypes := map[string]semantic.OperatorInput{}
			for _, input := range operator.Inputs {
				name := input.Name
				if name == "" {
					name = "value"
				}
				inputTypes[name] = input.Type
			}
			if _, named := inputTypes["value"]; !named {
				// An operator that declares no input names its one input by the
				// fixed column name, so the single-value form's cell is read as
				// that input's type.
				inputTypes["value"] = operator.Input
			}
			for i, example := range operator.Cases {
				// An example states either one value or one value per declared
				// input. Each stated value is checked the same way: it must be a
				// decimal number, and no two examples may state the same values.
				//
				// Section 8.3's empty cell states that the record holds no value,
				// which is no value to read: there is nothing to hand to a type's
				// parser, and the example is not a decimal the author failed to
				// write. The state is compared by SameOperatorCaseStates below.
				if example.ValueNoValue {
					for _, prior := range operator.Cases[:i] {
						if semantic.SameOperatorCaseStates(prior, example) {
							out = append(out, errFor(
								operatorSubject,
								"DUPLICATE_SEMANTIC_OPERATOR_CASE",
								"semantic operator %s states the same example more than once (%s)",
								operator.ID,
								"no value",
							))
							break
						}
					}
					continue
				}
				// A multi-input example's empty cell is a stated input that
				// holds no value. It is not a missing input, so the comparison
				// below keeps it as the state it is rather than dropping it.
				if len(example.NoValueInputs) != 0 {
					for _, prior := range operator.Cases[:i] {
						if semantic.SameOperatorCaseStates(prior, example) {
							out = append(out, errFor(
								operatorSubject,
								"DUPLICATE_SEMANTIC_OPERATOR_CASE",
								"semantic operator %s states the same example more than once (%s)",
								operator.ID,
								operatorExampleStateText(example),
							))
							break
						}
					}
					continue
				}
				stated := []string{example.Value}
				if example.Inputs != nil {
					stated = stated[:0]
					for name, value := range example.Inputs {
						// Section 8.3: the writing for "not read" does not depend
						// on the input's type, so the word is a value of any type's
						// cell, including a presence input's. It is checked first
						// so a presence input does not refuse the one writing
						// every type shares.
						if semantic.IsOperatorCaseNotFetchedWord(value) {
							stated = append(stated, value)
							continue
						}
						// A presence input reads whether the attribute holds a
						// value, so its cell states one of two words instead of a
						// decimal. A word in a cell of another type is refused
						// here, where the signature is known, rather than read as
						// a decimal it never was.
						if inputTypes[name] == semantic.OperatorInputPresence {
							if !semantic.IsOperatorCasePresenceWord(value) {
								out = append(out, errFor(
									operatorSubject,
									"INVALID_SEMANTIC_OPERATOR_CASE",
									"semantic operator %s has an example whose value for the presence input %q, %q, is neither %s nor %s",
									operator.ID, name, value,
									semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent,
								))
								stated = nil
								break
							}
							stated = append(stated, value)
							continue
						}
						// Section 8.3 fixes how each type's cell is written, so the
						// cell is read in the type the input declares. Reading
						// every cell as a decimal refused `2026-04-01`, a quoted
						// text and `true` before this, which are the writings
						// sections 8.3 gives those types.
						if _, err := semantic.ParseOperatorInputValue(inputTypes[name], value); err != nil {
							out = append(out, errFor(
								operatorSubject,
								"INVALID_SEMANTIC_OPERATOR_CASE",
								"semantic operator %s has an example whose value for input %q, %q, is not a value of the %s type: %v",
								operator.ID, name, value, inputTypes[name], err,
							))
							stated = nil
							break
						}
						stated = append(stated, value)
					}
					if stated == nil {
						continue
					}
					sort.Strings(stated)
				} else if example.Value == "" && example.Inputs != nil {
					// The single-value form carries a presence cell under the
					// input's own name, so the cell was checked by the input's
					// type above and nothing is left to read here.
					continue
				} else if inputTypes["value"] == semantic.OperatorInputPresence {
					// Section 8.3: the writing for "not read" does not depend on
					// the input's type, so a single-value cell may state it even
					// when the one input reads presence. It is checked first for
					// the same reason as the multi-input form.
					if semantic.IsOperatorCaseNotFetchedWord(example.Value) {
						continue
					}
					// The operator's one input reads whether the attribute holds
					// a value, so its cell states one of two words. A decimal is
					// refused the way a word is in a number cell.
					if !semantic.IsOperatorCasePresenceWord(example.Value) {
						out = append(out, errFor(
							operatorSubject,
							"INVALID_SEMANTIC_OPERATOR_CASE",
							"semantic operator %s has an example whose value for the presence input %q, %q, is neither %s nor %s",
							operator.ID, "value", example.Value,
							semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent,
						))
						continue
					}
				} else if _, err := semantic.ParseOperatorInputValue(inputTypes["value"], example.Value); err != nil {
					out = append(out, errFor(
						operatorSubject,
						"INVALID_SEMANTIC_OPERATOR_CASE",
						"semantic operator %s has an example whose value %q is not a value of the %s type: %v",
						operator.ID,
						example.Value,
						inputTypes["value"],
						err,
					))
					continue
				}
				for _, prior := range operator.Cases[:i] {
					if semantic.SameOperatorCaseStates(prior, example) {
						out = append(out, errFor(
							operatorSubject,
							"DUPLICATE_SEMANTIC_OPERATOR_CASE",
							"semantic operator %s states the same example more than once (%s)",
							operator.ID,
							strings.Join(stated, ", "),
						))
						break
					}
				}
			}
			// Section 8 fixes one check for the examples: an example that states
			// it holds or does not hold while one of its inputs was not read must
			// agree with the example that fills that input in, when the table
			// states one. They state the same values, so they are the same
			// statement about the operator, and two different answers mean one of
			// them is wrong. The author can read the filled example and correct
			// the other.
			for i, example := range operator.Cases {
				stated, unfilled := operatorCaseExampleValues(example)
				if len(unfilled) == 0 || example.Answer() == semantic.OperatorExpectUndecided {
					continue
				}
				for j, other := range operator.Cases {
					if i == j {
						continue
					}
					otherStated, otherUnfilled := operatorCaseExampleValues(other)
					if len(otherUnfilled) != 0 || !operatorCaseMatchesWhenFilled(stated, unfilled, otherStated) {
						continue
					}
					if other.Answer() == example.Answer() {
						continue
					}
					out = append(out, errFor(
						operatorSubject,
						"SEMANTIC_OPERATOR_CASE_NOT_READ_DISAGREES",
						"semantic operator %s states that an example with %s not read is %s, but the example that fills %s in is %s; the same inputs cannot answer two ways",
						operator.ID,
						strings.Join(unfilled, ", "),
						example.Answer(),
						strings.Join(unfilled, ", "),
						other.Answer(),
					))
					break
				}
			}
			// Row examples are the operator's other statement form (section 8.1).
			// The table reader refuses a second example that states the same rows
			// and a row example beside a one-record one, but the meaning can also
			// arrive as JSON, where no table reader ran. The checks a statement
			// needs are here, where the declaration and every example are in hand:
			// an answer is stated, the rows agree with the signature, each cell is
			// written as its input's type, and no two examples state the same rows.
			rowScoped := operatorReadsEachRow(operator)
			for index, example := range operator.RowCases {
				if !example.Answer.Valid() {
					out = append(out, errFor(
						operatorSubject,
						"INVALID_SEMANTIC_OPERATOR_ROW_CASE",
						"semantic operator %s states a row example whose answer %q is not one of satisfied, not-satisfied or undecided",
						operator.ID, example.Answer,
					))
					continue
				}
				if !rowScoped {
					out = append(out, errFor(
						operatorSubject,
						"INVALID_SEMANTIC_OPERATOR_ROW_CASE",
						"semantic operator %s declares no input read over all rows, so it has no row example form",
						operator.ID,
					))
					break
				}
				if len(operator.Cases) > 0 {
					out = append(out, errFor(
						operatorSubject,
						"INVALID_SEMANTIC_OPERATOR_ROW_CASE",
						"semantic operator %s states a row example beside a one-record example; one operator states one form",
						operator.ID,
					))
					break
				}
				if len(example.Rows) == 0 {
					// Section 8.2: the empty relation is stated by the mark's
					// `over no rows` clause, which the table reader records as
					// an empty Rows. A row example that arrived without the
					// clause cannot be told apart from a table nobody wrote, so
					// the meaning alone cannot accept it; the reader is the
					// place that knows the clause was written.
					continue
				}
				for rowIndex, row := range example.Rows {
					for _, input := range operator.Inputs {
						name := input.Name
						if name == "" {
							name = "value"
						}
						text, stated := row[name]
						if !stated {
							out = append(out, errFor(
								operatorSubject,
								"INVALID_SEMANTIC_OPERATOR_ROW_CASE",
								"semantic operator %s states no value for input %q in row %d of a row example",
								operator.ID, name, rowIndex+1,
							))
							continue
						}
						if text == semantic.RowCellNoValue || semantic.IsOperatorCaseNotFetchedWord(text) {
							continue
						}
						if input.Type == semantic.OperatorInputPresence {
							if !semantic.IsOperatorCasePresenceWord(text) {
								out = append(out, errFor(
									operatorSubject,
									"INVALID_SEMANTIC_OPERATOR_ROW_CASE",
									"semantic operator %s reads input %q as presence, so its row %d cell %q must be %s or %s",
									operator.ID, name, rowIndex+1, text,
									semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent,
								))
							}
							continue
						}
						if _, err := semantic.ParseOperatorInputValue(input.Type, text); err != nil {
							out = append(out, errFor(
								operatorSubject,
								"INVALID_SEMANTIC_OPERATOR_ROW_CASE",
								"semantic operator %s reads input %q as %s, so its row %d cell %q is not a value of that type: %v",
								operator.ID, name, input.Type, rowIndex+1, text, err,
							))
						}
					}
				}
				for _, prior := range operator.RowCases[:index] {
					if semantic.SameOperatorRowCaseStates(prior, example) {
						out = append(out, errFor(
							operatorSubject,
							"DUPLICATE_SEMANTIC_OPERATOR_ROW_CASE",
							"semantic operator %s states the same row example more than once",
							operator.ID,
						))
						break
					}
				}
			}
			// Section 8 adds one check for the examples: an example that states
			// it holds or does not hold while a cell was not read must agree with
			// the example that fills that cell in, when the table states one.
			// The row form states a whole relation, so the comparison is of one
			// row example against another whose cells are all stated (section
			// 8.1's two forms carry the same contract).
			for index, example := range operator.RowCases {
				filled, unfilled := rowExampleUnfilledCells(example)
				if len(unfilled) == 0 || example.Answer == semantic.OperatorRowUndecided {
					continue
				}
				for otherIndex, other := range operator.RowCases {
					if index == otherIndex {
						continue
					}
					otherFilled, otherUnfilled := rowExampleUnfilledCells(other)
					if len(otherUnfilled) != 0 || !sameRowExampleWhenFilled(filled, unfilled, otherFilled) {
						continue
					}
					if other.Answer == example.Answer {
						continue
					}
					out = append(out, errFor(
						operatorSubject,
						"SEMANTIC_OPERATOR_ROW_CASE_NOT_READ_DISAGREES",
						"semantic operator %s states that a row example with %s not read is %s, but the example that fills that in is %s; the same rows cannot answer two ways",
						operator.ID, strings.Join(unfilled, ", "), example.Answer, other.Answer,
					))
					break
				}
			}
			// A value-absent mapping is read by an implementation that decides
			// the input's value, in the type the declaration gave (section 8.7).
			// The authoring surface refuses a mapping on an input that cannot
			// carry one, but the meaning can also arrive as JSON, where that
			// refusal did not run. The checks a statement needs are made here,
			// where every declaration is in hand:
			//
			//   - a presence input reads whether a value is there, so it has no
			//     absent value to read under a name (section 8.5);
			//   - an `any` input declares no type, so it has no type to read the
			//     mapped value as (section 8.7).
			//
			// A name that the input's type has no writer for is refused by the
			// evaluation, which asks the selected implementation and keeps the
			// absence undecided when it cannot read that name; that is a property
			// of the binary's implementations, not of the Source.
			for _, input := range operator.Inputs {
				if input.AbsentAs == "" {
					continue
				}
				name := input.Name
				if name == "" {
					name = "value"
				}
				switch input.Type {
				case semantic.OperatorInputPresence, semantic.OperatorInputAny:
					out = append(out, errFor(
						operatorSubject,
						"INVALID_SEMANTIC_OPERATOR_ABSENT_MAPPING",
						"semantic operator %s declares the value-absent mapping %q on input %q, whose type %s cannot read an absent value under a name",
						operator.ID, input.AbsentAs, name, input.Type,
					))
				}
			}
		}
	}

	seenValidationIDs := map[core.CanonicalID]core.CanonicalID{}
	// seenValidationSignatures maps the meaning a rule states to the first rule
	// that stated it, so a second statement of the same thing is reported.
	seenValidationSignatures := map[string]core.CanonicalID{}
	for _, ns := range w.Semantics {
		for _, rule := range ns.Validations {
			ruleSubject := subject.Subject{Kind: "semantic-validation", ID: string(rule.ID)}

			if owner, exists := seenValidationIDs[rule.ID]; exists {
				out = append(out, errFor(
					ruleSubject,
					"DUPLICATE_SEMANTIC_VALIDATION",
					"semantic validation %s is declared more than once, in namespaces %s and %s",
					rule.ID,
					owner,
					ns.ID,
				))
			} else {
				seenValidationIDs[rule.ID] = ns.ID
			}

			if prior, exists := otherSemanticElements[rule.ID]; exists {
				out = append(out, errFor(
					ruleSubject,
					"DUPLICATE_SEMANTIC_ELEMENT",
					"semantic element %s is declared as both %s and validation",
					rule.ID,
					prior,
				))
			}

			// Two rules with different IDs can state the same thing: the same
			// kind over the same attribute, the same compared attribute, and the
			// same input bindings. The second one adds nothing to the meaning,
			// and a reader cannot tell which of the two a later change is meant
			// to edit.
			//
			// It is a warning, not an error. A redundant rule is still a valid
			// declaration: the World says what it says, and refusing it would
			// stop a Workspace that is merely repetitive from being read at
			// all. It also has to be a warning because a Workspace may
			// deliberately carry many rules of the same shape — the shared
			// acceptance policy exercises exactly that when it builds a delta
			// larger than the policy allows, and the rules it builds are the
			// same positive rule over the same attribute under different IDs.
			// That is a size the policy must judge, not a defect in the rules.
			//
			// The signature is the kind plus the attributes the kind reads. It
			// is not the rule's ID (that is the check above) and not the
			// operator alone (two operators with the same ID cannot exist). The
			// relation, group-by and the input bindings are included because a
			// unique rule over one relation says nothing about another
			// relation's rows, and two rules naming the same operator may still
			// bind its inputs differently.
			signature := semanticValidationSignature(rule)
			if signature != "" {
				if prior, exists := seenValidationSignatures[signature]; exists && prior != rule.ID {
					out = append(out, warnFor(
						ruleSubject,
						"REDUNDANT_SEMANTIC_VALIDATION",
						"semantic validation %s states the same thing as %s: kind %q over attribute %s%s; "+
							"review their uses before consolidating the declarations",
						rule.ID,
						prior,
						rule.Kind,
						rule.Attribute,
						semanticValidationSignatureTail(rule),
					))
				} else if !exists {
					seenValidationSignatures[signature] = rule.ID
				}
			}

			if !strings.HasPrefix(string(rule.ID), string(ns.ID)+".") {
				out = append(out, errFor(
					ruleSubject,
					"SEMANTIC_VALIDATION_NAMESPACE_MISMATCH",
					"semantic validation %s is declared in semantic namespace %s",
					rule.ID,
					ns.ID,
				))
			}
			if !rule.Kind.Valid() {
				out = append(out, errFor(
					ruleSubject,
					"INVALID_SEMANTIC_VALIDATION_KIND",
					"semantic validation %s has invalid kind %q",
					rule.ID,
					rule.Kind,
				))
				continue
			}

			attribute, attributeExists := attributes[rule.Attribute]
			if rule.Attribute == "" {
				out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_ATTRIBUTE_REQUIRED", "semantic validation %s requires an attribute", rule.ID))
			} else if !attributeExists {
				out = append(out, errFor(
					ruleSubject,
					"UNKNOWN_SEMANTIC_VALIDATION_ATTRIBUTE",
					"semantic validation %s refers to unknown semantic attribute %s",
					rule.ID,
					rule.Attribute,
				))
			}

			if rule.Kind != semantic.ValidationNoOverlap && (rule.GroupBy != "" || rule.OpenEnded) {
				out = append(out, errFor(
					ruleSubject,
					"SEMANTIC_VALIDATION_PERIOD_GROUPING_NOT_ALLOWED",
					"%s semantic validation %s is not about periods and accepts no grouping and no open end",
					rule.Kind,
					rule.ID,
				))
			}
			if rule.Kind == semantic.ValidationNoOverlap && rule.IfPresent {
				out = append(out, errFor(
					ruleSubject,
					"SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_NOT_ALLOWED",
					"no-overlap semantic validation %s states an open end with openEnded, not with ifPresent",
					rule.ID,
				))
			}
			if rule.Kind != semantic.ValidationNotAfter && rule.Kind != semantic.ValidationNoOverlap && rule.Kind != semantic.ValidationRequiredIf && rule.Compared != "" {
				out = append(out, errFor(
					ruleSubject,
					"SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_NOT_ALLOWED",
					"%s semantic validation %s does not compare its attribute with another one",
					rule.Kind,
					rule.ID,
				))
			}
			// no-overlap has its own message for ifPresent, above.
			if rule.Kind != semantic.ValidationNotAfter && rule.Kind != semantic.ValidationNoOverlap && rule.IfPresent {
				out = append(out, errFor(
					ruleSubject,
					"SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_NOT_ALLOWED",
					"%s semantic validation %s does not accept ifPresent",
					rule.Kind,
					rule.ID,
				))
			}
			if rule.Kind != semantic.ValidationOperator && rule.Operator != "" {
				out = append(out, errFor(
					ruleSubject,
					"SEMANTIC_VALIDATION_OPERATOR_NOT_ALLOWED",
					"%s semantic validation %s does not accept an operator",
					rule.Kind,
					rule.ID,
				))
			}

			switch rule.Kind {
			case semantic.ValidationOperator:
				operator, declared := operators[rule.Operator]
				if invalidOperatorInputs[rule.Operator] {
					// Its inputs already have a declaration diagnostic. Do not
					// infer the types a rule could read from that declaration.
					continue
				}
				// An operator whose declaration reads a column of the rows is
				// asked of a relation, so that rule names one; an operator that
				// reads one record's values is not, and a relation written for it
				// would ask a question the declaration cannot answer (decision
				// section 15.4).
				if declared && operatorReadsEachRow(operator) {
					if rule.Relation == "" {
						out = append(out, errFor(
							ruleSubject,
							"SEMANTIC_VALIDATION_OPERATOR_RELATION_REQUIRED",
							"operator semantic validation %s uses operator %s, which reads every row of a relation, but names no relation; write \"per <relation>\"",
							rule.ID, rule.Operator,
						))
					} else if relation, known := relations[rule.Relation]; !known {
						// A relation that no Data declares cannot be read, and
						// the read is the only place this used to be found. A
						// reader who mistyped it would see "semantic validation
						// cannot read ... over relation <typo>" only when they
						// happened to open a screen; validate said ok.
						out = append(out, errFor(
							ruleSubject,
							"SEMANTIC_VALIDATION_OPERATOR_RELATION_UNKNOWN",
							"operator semantic validation %s names relation %s, which no Data declares",
							rule.ID, rule.Relation,
						))
					} else if attributeExists && attributeOwners[rule.Attribute] != relation.Target {
						// The rule is read over the rows of one relation, and the
						// subject attribute has to be a column of those rows. A
						// relation to another Data gives rows of that Data, so
						// the read refuses with "these are the rows of relation
						// ..., not of ..." — but only when someone opens a
						// screen. Validate refuses it for the same reason
						// relation-unique already does.
						out = append(out, errFor(
							ruleSubject,
							"SEMANTIC_VALIDATION_OPERATOR_ATTRIBUTE_OUTSIDE_RELATION_TARGET",
							"operator semantic validation %s reads attribute %s over relation %s, whose rows belong to %s",
							rule.ID, rule.Attribute, rule.Relation, relation.Target,
						))
					}
				} else if rule.Relation != "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_RELATION_NOT_ALLOWED", "operator semantic validation %s does not accept a relation", rule.ID))
				}
				if !declared {
					out = append(out, errFor(
						ruleSubject,
						"UNKNOWN_SEMANTIC_VALIDATION_OPERATOR",
						"semantic validation %s refers to undeclared semantic operator %q",
						rule.ID,
						rule.Operator,
					))
					continue
				}
				singleRecord := attributeExists && rule.Relation == "" && !operatorReadsEachRow(operator)
				if err := semantic.CheckConditionalInput(rule, operator); err != nil {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_OPERATOR_INPUT_CONDITION_UNSUPPORTED", "%v", err))
				}
				inputType := subjectInputType(operator)
				if inputType == semantic.OperatorInputNumber && attributeExists && !isNumericType(attribute.TypeRef) {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_OPERATOR_REQUIRES_NUMERIC_ATTRIBUTE",
						"semantic validation %s uses operator %s, which takes a number, but %s has type %s",
						rule.ID,
						rule.Operator,
						rule.Attribute,
						attribute.TypeRef,
					))
				}
				// The assignment of operator inputs is checked against the
				// declaration here rather than where the rule is read: the rule
				// and the operator may be written in different sources, and the
				// authoring surface sees one source at a time. This is the first
				// place that holds both, so it is where an assignment naming an
				// input the operator does not take, a declared input left
				// unassigned, and a second binding of any input are refused.
				if len(operator.Inputs) > 0 {
					declaredInputNames := make(map[string]bool, len(operator.Inputs))
					for _, input := range operator.Inputs {
						name := input.Name
						if name == "" {
							name = "value"
						}
						declaredInputNames[name] = true
					}
					firstAssignment := make(map[string]int, len(rule.Inputs))
					for index, assignment := range rule.Inputs {
						if !declaredInputNames[assignment.Name] {
							out = append(out, errFor(
								ruleSubject,
								"SEMANTIC_VALIDATION_OPERATOR_INPUT_UNDECLARED",
								"operator semantic validation %s assigns input %q, which operator %s does not take",
								rule.ID, assignment.Name, rule.Operator,
							))
							continue
						}
						if assignment.Name == ruleSubjectInputName(operator) {
							out = append(out, errFor(
								ruleSubject,
								"SEMANTIC_VALIDATION_OPERATOR_INPUT_DOUBLE_BOUND",
								"operator semantic validation %s assigns operator %s input %q, which the rule subject already supplies",
								rule.ID, rule.Operator, assignment.Name,
							))
							continue
						}
						// A received World may bypass the authoring parser. Point
						// to both entries, without choosing either value or hiding
						// an independent type or column error on the other one.
						if first, duplicate := firstAssignment[assignment.Name]; duplicate {
							out = append(out, errFor(
								ruleSubject,
								"SEMANTIC_VALIDATION_OPERATOR_INPUT_DOUBLE_BOUND",
								"operator semantic validation %s assigns operator %s input %q at both inputs[%d] and inputs[%d]; assign it only once",
								rule.ID, rule.Operator, assignment.Name, first, index,
							))
						} else {
							firstAssignment[assignment.Name] = index
						}
						// The value an assignment states is read in the type its
						// declaration gives (section 8.3). The authoring surface
						// checks this when the operator is declared in the same
						// source; here the declaration is in hand whichever
						// source wrote it, so a constant of the wrong type is
						// refused rather than read as one it never was. An
						// attribute reference names a column, and the column's
						// type is the read's business outside the rule (#4359).
						declared := operatorInputByName(operator, assignment.Name)
						if declared != nil && !isCanonicalReference(assignment.Value) {
							if !isWrittenInTheDeclaredType(*declared, assignment.Value) {
								out = append(out, errFor(
									ruleSubject,
									"SEMANTIC_VALIDATION_OPERATOR_INPUT_VALUE_TYPE",
									"operator semantic validation %s assigns operator %s input %q the value %q, which is not written as %s",
									rule.ID, rule.Operator, assignment.Name, assignment.Value, declared.Type,
								))
							}
						}
						// For one record, check ownership before typing the column
						// below. Otherwise an unavailable column with a different
						// type would also be reported as a type error.
						if !singleRecord && declared != nil && isCanonicalReference(assignment.Value) {
							if column, err := core.ParseCanonicalID(assignment.Value); err == nil {
								if columnAttribute, present := attributes[column]; present {
									if refusal := subjectAttributeTypeIssue(declared.Type, columnAttribute.TypeRef,
										types, isDateType); refusal != "" {
										out = append(out, errFor(
											ruleSubject,
											"SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH",
											"operator semantic validation %s reads operator %s input %q, declared as %s, from %s of type %s: %s",
											rule.ID, rule.Operator, assignment.Name, declared.Type,
											column, columnAttribute.TypeRef, refusal,
										))
									}
								}
							}
						}
						// A rule may read an absent value only the way the
						// declaration stated for that input. A mapping the
						// declaration never gave for this input is refused here
						// rather than silently unused (#4359).
						if declared != nil && assignment.AbsentAs != "" && assignment.AbsentAs != declared.AbsentAs {
							out = append(out, errFor(
								ruleSubject,
								"SEMANTIC_VALIDATION_OPERATOR_INPUT_MAPPING_UNDECLARED",
								"operator semantic validation %s reads the absent value of operator %s input %q as %q, which that input does not declare",
								rule.ID, rule.Operator, assignment.Name, assignment.AbsentAs,
							))
						}
					}
					// Every declared input except the first, which the subject
					// supplies, has to be assigned: an input nobody assigned is
					// an input the rule would read from nowhere.
					for index, input := range operator.Inputs {
						if index == 0 {
							continue
						}
						name := input.Name
						if name == "" {
							name = "value"
						}
						if _, assigned := firstAssignment[name]; !assigned {
							out = append(out, errFor(
								ruleSubject,
								"SEMANTIC_VALIDATION_OPERATOR_INPUT_UNASSIGNED",
								"operator semantic validation %s leaves operator %s input %q unassigned; every input except the first must be assigned",
								rule.ID, rule.Operator, name,
							))
						}
					}
				}
				// The subject supplies the operator's first input, so the
				// attribute it names has to be a value that input reads. The
				// number case keeps its own diagnostic above; the other kinds had
				// no check at all. Measured: a `truth` operator written over a
				// decimal attribute passed validate and then failed the whole
				// read with VIEW_EXECUTION_FAILED (`"2.00" is not written true or
				// false`), which sends the author looking at the read instead of
				// at the declaration (#4359).
				if attributeExists {
					if refusal := subjectAttributeTypeIssue(inputType, attribute.TypeRef,
						types, isDateType); refusal != "" {
						out = append(out, errFor(
							ruleSubject,
							"SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH",
							"semantic validation %s uses operator %s, whose first input reads %s, but %s has type %s: %s",
							rule.ID,
							rule.Operator,
							inputType,
							rule.Attribute,
							attribute.TypeRef,
							refusal,
						))

					}
				}
				// A rule that reads the rows of a relation reads the columns of
				// those rows. Every assigned input must be a column of the
				// relation's target Data; a column of another Data is not there
				// to read, and the read refuses it with "is not an item of ...".
				// Validate refuses it first so the same Workspace does not pass
				// here and fail at the first screen.
				if declared && operatorReadsEachRow(operator) && rule.Relation != "" {
					if relation, known := relations[rule.Relation]; known {
						for _, assignment := range rule.Inputs {
							inputType := declaredInputType(operator, assignment.Name)
							if !isCanonicalReference(assignment.Value) {
								continue
							}
							column, err := core.ParseCanonicalID(assignment.Value)
							if err != nil {
								continue
							}
							// Two shapes reach here: a column no Data declares,
							// and a column of another Data. Either way it is not
							// a column of the rows this rule reads, and the read
							// refuses it with "is not an item of ...".
							if attributeOwners[column] != relation.Target {
								out = append(out, errFor(
									ruleSubject,
									"SEMANTIC_VALIDATION_OPERATOR_INPUT_OUTSIDE_RELATION_TARGET",
									"operator semantic validation %s reads input %q from %s, which is not a column of relation %s's rows (%s)",
									rule.ID, assignment.Name, column, rule.Relation, relation.Target,
								))
								continue
							}
							// A numeric input reads a number. A column declared as
							// text is not that, and the read refuses it with
							// "is not declared as a number". Validate refuses it
							// first, for the same reason the subject's own type
							// is checked above.
							//
							// Only a number input is typed here. A presence input
							// asks whether a column holds a value, which any type
							// can answer, so no column type refuses it. Keep that
							// distinction explicit: a later type check must not
							// start demanding a number of a presence input.
							if inputType == semantic.OperatorInputNumber {
								if columnAttribute, present := attributes[column]; present &&
									!isNumericType(columnAttribute.TypeRef) {
									out = append(out, errFor(
										ruleSubject,
										"SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_NUMERIC_ATTRIBUTE",
										"operator semantic validation %s reads input %q from %s, which takes a number, but has type %s",
										rule.ID, assignment.Name, column, columnAttribute.TypeRef,
									))
								}
							}
						}
					}
				}

				// The same question for a rule about one record. Its named inputs
				// read columns of the record, and an input of a kind the column
				// cannot supply fails the whole read the same way. Measured: a
				// `truth` input assigned a `std.date` column, and a `number` input
				// assigned a `std.code` column, both passed validate and then
				// failed the read with VIEW_EXECUTION_FAILED (#4359).
				//
				// This block is the one place a named input's assigned column is
				// refused: the row-scoped case above checks only a number input,
				// so a date or a text input over the wrong column is refused
				// here whichever shape the rule has, and one assignment is
				// reported once.
				//
				// The refusal names the operator and the declared input, because
				// the author has to change the declaration or the assignment, not
				// guess which of the rule's inputs the message is about.
				//
				// The row-scoped block above already refuses a number input over
				// a non-numeric column of the relation's rows, so that one
				// assignment keeps its existing diagnostic and is not reported
				// twice here.
				rowScopedNumericsAreChecked := rule.Relation != "" && operatorReadsEachRow(operator)
				if len(rule.Inputs) > 0 {
					for _, assignment := range rule.Inputs {
						if !isCanonicalReference(assignment.Value) {
							continue
						}
						column, err := core.ParseCanonicalID(assignment.Value)
						if err != nil {
							continue
						}
						var inputType semantic.OperatorInput
						if singleRecord {
							// Resolve the same implicit "value" name as the signature check.
							input := operatorInputByName(operator, assignment.Name)
							if input == nil || assignment.Name == ruleSubjectInputName(operator) {
								continue // the signature check already refused this assignment
							}
							inputType = input.Type
						} else {
							inputType = declaredInputType(operator, assignment.Name)
						}
						// A record supplies only its own columns. Check ownership
						// before the type: another record's column is unavailable
						// even when its type and local name match (#4359).
						columnAttribute, present := attributes[column]
						if !present {
							if singleRecord {
								out = append(out, errFor(
									ruleSubject,
									"UNKNOWN_SEMANTIC_VALIDATION_OPERATOR_INPUT_ATTRIBUTE",
									"operator semantic validation %s reads operator %s input %q from unknown attribute %s; use a column of the same record or a constant",
									rule.ID, rule.Operator, assignment.Name, column,
								))
							}
							continue
						}
						if singleRecord && attributeOwners[column] != attributeOwners[rule.Attribute] {
							out = append(out, errFor(
								ruleSubject,
								"SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_SAME_DATA",
								"operator semantic validation %s reads operator %s input %q from %s, which belongs to %s; use a column of %s or a constant",
								rule.ID, rule.Operator, assignment.Name, column, attributeOwners[column], attributeOwners[rule.Attribute],
							))
							continue
						}
						if inputType == semantic.OperatorInputNumber && !isNumericType(columnAttribute.TypeRef) {
							if !rowScopedNumericsAreChecked {
								out = append(out, errFor(
									ruleSubject,
									"SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_NUMERIC_ATTRIBUTE",
									"operator semantic validation %s reads operator %s input %q from %s, which takes a number, but has type %s",
									rule.ID, rule.Operator, assignment.Name, column, columnAttribute.TypeRef,
								))
							}
							continue
						}
						if refusal := subjectAttributeTypeIssue(inputType, columnAttribute.TypeRef,
							types, isDateType); refusal != "" {
							out = append(out, errFor(
								ruleSubject,
								"SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH",
								"operator semantic validation %s reads operator %s input %q, declared as %s, from %s of type %s: %s",
								rule.ID, rule.Operator, assignment.Name, inputType,
								column, columnAttribute.TypeRef, refusal,
							))
						}
					}
				}

			case semantic.ValidationPositive:
				if rule.Relation != "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_RELATION_NOT_ALLOWED", "positive semantic validation %s does not accept a relation", rule.ID))
				}
				if attributeExists && !isNumericType(attribute.TypeRef) {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_POSITIVE_REQUIRES_NUMERIC_ATTRIBUTE",
						"positive semantic validation %s requires a numeric attribute but %s has type %s",
						rule.ID,
						rule.Attribute,
						attribute.TypeRef,
					))
				}

			case semantic.ValidationNotAfter:
				if rule.Relation != "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_RELATION_NOT_ALLOWED", "not-after semantic validation %s does not accept a relation", rule.ID))
				}
				if rule.Compared == "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_REQUIRED", "not-after semantic validation %s requires an attribute to compare with", rule.ID))
					continue
				}
				compared, comparedExists := attributes[rule.Compared]
				if !comparedExists {
					out = append(out, errFor(
						ruleSubject,
						"UNKNOWN_SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE",
						"semantic validation %s compares with unknown semantic attribute %s",
						rule.ID,
						rule.Compared,
					))
					continue
				}
				if !attributeExists {
					continue
				}
				if rule.Compared == rule.Attribute {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_NOT_AFTER_SAME_ATTRIBUTE",
						"not-after semantic validation %s compares attribute %s with itself",
						rule.ID,
						rule.Attribute,
					))
					continue
				}
				if attributeOwners[rule.Attribute] != attributeOwners[rule.Compared] {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_SAME_DATA",
						"not-after semantic validation %s compares %s with %s, which belongs to another data",
						rule.ID,
						rule.Attribute,
						rule.Compared,
					))
				}
				if !isDateType(attribute.TypeRef) || !isDateType(compared.TypeRef) {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES",
						"not-after semantic validation %s requires two calendar dates but %s has type %s and %s has type %s",
						rule.ID,
						rule.Attribute,
						attribute.TypeRef,
						rule.Compared,
						compared.TypeRef,
					))
				}

			case semantic.ValidationNoOverlap:
				if rule.Relation == "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_RELATION_REQUIRED", "no-overlap semantic validation %s requires a relation", rule.ID))
					continue
				}
				relation, relationExists := relations[rule.Relation]
				if !relationExists {
					out = append(out, errFor(
						ruleSubject,
						"UNKNOWN_SEMANTIC_VALIDATION_RELATION",
						"semantic validation %s refers to unknown semantic relation %s",
						rule.ID,
						rule.Relation,
					))
					continue
				}
				if relation.Cardinality != semantic.CardinalityMany {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_RELATION_NOT_MANY",
						"no-overlap semantic validation %s requires a many relation but %s has cardinality %s",
						rule.ID,
						rule.Relation,
						relation.Cardinality,
					))
				}
				if rule.Compared == "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_REQUIRED", "no-overlap semantic validation %s requires the attribute that ends the period", rule.ID))
					continue
				}
				end, endExists := attributes[rule.Compared]
				if !endExists {
					out = append(out, errFor(
						ruleSubject,
						"UNKNOWN_SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE",
						"semantic validation %s ends its period with unknown semantic attribute %s",
						rule.ID,
						rule.Compared,
					))
					continue
				}
				if rule.GroupBy != "" {
					if _, groupExists := attributes[rule.GroupBy]; !groupExists {
						out = append(out, errFor(
							ruleSubject,
							"UNKNOWN_SEMANTIC_VALIDATION_GROUP_ATTRIBUTE",
							"semantic validation %s groups rows by unknown semantic attribute %s",
							rule.ID,
							rule.GroupBy,
						))
						continue
					}
				}
				if !attributeExists {
					continue
				}
				if rule.Compared == rule.Attribute {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_NO_OVERLAP_SAME_ATTRIBUTE",
						"no-overlap semantic validation %s starts and ends its period with the same attribute %s",
						rule.ID,
						rule.Attribute,
					))
					continue
				}
				for _, read := range []core.CanonicalID{rule.Attribute, rule.Compared, rule.GroupBy} {
					if read != "" && attributeOwners[read] != relation.Target {
						out = append(out, errFor(
							ruleSubject,
							"SEMANTIC_VALIDATION_ATTRIBUTE_OUTSIDE_RELATION_TARGET",
							"no-overlap semantic validation %s uses attribute %s outside relation target %s",
							rule.ID,
							read,
							relation.Target,
						))
					}
				}
				if !isDateType(attribute.TypeRef) || !isDateType(end.TypeRef) {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_NO_OVERLAP_REQUIRES_DATE_ATTRIBUTES",
						"no-overlap semantic validation %s requires a period of two calendar dates but %s has type %s and %s has type %s",
						rule.ID,
						rule.Attribute,
						attribute.TypeRef,
						rule.Compared,
						end.TypeRef,
					))
				}

			case semantic.ValidationRelationUnique:
				if rule.Relation == "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_RELATION_REQUIRED", "relation-unique semantic validation %s requires a relation", rule.ID))
					continue
				}
				relation, relationExists := relations[rule.Relation]
				if !relationExists {
					out = append(out, errFor(
						ruleSubject,
						"UNKNOWN_SEMANTIC_VALIDATION_RELATION",
						"semantic validation %s refers to unknown semantic relation %s",
						rule.ID,
						rule.Relation,
					))
					continue
				}
				if relation.Cardinality != semantic.CardinalityMany {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_RELATION_NOT_MANY",
						"relation-unique semantic validation %s requires a many relation but %s has cardinality %s",
						rule.ID,
						rule.Relation,
						relation.Cardinality,
					))
				}
				if attributeExists && attributeOwners[rule.Attribute] != relation.Target {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_ATTRIBUTE_OUTSIDE_RELATION_TARGET",
						"relation-unique semantic validation %s uses attribute %s outside relation target %s",
						rule.ID,
						rule.Attribute,
						relation.Target,
					))
				}

			case semantic.ValidationRequiredIf:
				if rule.Relation != "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_RELATION_NOT_ALLOWED", "required-if semantic validation %s does not accept a relation", rule.ID))
				}
				if rule.Compared == "" {
					out = append(out, errFor(ruleSubject, "SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE_REQUIRED", "required-if semantic validation %s requires an attribute whose value makes %s required", rule.ID, rule.Attribute))
					continue
				}
				if _, triggerExists := attributes[rule.Compared]; !triggerExists {
					out = append(out, errFor(
						ruleSubject,
						"UNKNOWN_SEMANTIC_VALIDATION_COMPARED_ATTRIBUTE",
						"semantic validation %s makes %s required when unknown semantic attribute %s has a value",
						rule.ID,
						rule.Attribute,
						rule.Compared,
					))
					continue
				}
				if !attributeExists {
					continue
				}
				if rule.Compared == rule.Attribute {
					// "A is required when A has a value" is always satisfied and
					// says nothing; writing it hides that the author meant
					// another attribute.
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_REQUIRED_IF_SAME_ATTRIBUTE",
						"required-if semantic validation %s makes attribute %s required when it has a value",
						rule.ID,
						rule.Attribute,
					))
					continue
				}
				if attributeOwners[rule.Attribute] != attributeOwners[rule.Compared] {
					out = append(out, errFor(
						ruleSubject,
						"SEMANTIC_VALIDATION_REQUIRED_IF_REQUIRES_SAME_DATA",
						"required-if semantic validation %s makes %s required by %s, which belongs to another data",
						rule.ID,
						rule.Attribute,
						rule.Compared,
					))
				}
				// A rule about presence reads only whether a value is there,
				// so any attribute type is expressible. That is why no type
				// check exists here: refusing a type would state a constraint
				// the rule does not have.
			}
		}
	}

	return out
}

// operatorReadsEachRow reports whether the operator declares an input read over
// every row of a relation.
func operatorReadsEachRow(operator semantic.Operator) bool {
	if len(operator.Inputs) == 0 {
		return false
	}
	for _, input := range operator.Inputs {
		if input.OfEachRow {
			return true
		}
	}
	return false
}

// ruleSubjectInputName returns the name of the input the rule subject supplies:
// the first declared input, under the fixed column name when it has none. It
// mirrors contractInputs' first entry, which the evaluator reads as the subject.
func ruleSubjectInputName(operator semantic.Operator) string {
	if len(operator.Inputs) == 0 {
		return "value"
	}
	if operator.Inputs[0].Name == "" {
		return "value"
	}
	return operator.Inputs[0].Name
}

// operatorInputByName returns the declaration of one named input, or nil when the
// operator declares no input of that name. An unnamed single input answers to
// "value", which is the name a rule writes for it.
func operatorInputByName(operator semantic.Operator, name string) *semantic.OperatorInputDeclaration {
	for index := range operator.Inputs {
		input := &operator.Inputs[index]
		declaredName := input.Name
		if declaredName == "" {
			declaredName = "value"
		}
		if declaredName == name {
			return input
		}
	}
	if len(operator.Inputs) == 0 && name == "value" {
		return &semantic.OperatorInputDeclaration{Name: "value", Type: operator.Input}
	}
	return nil
}

// isWrittenInTheDeclaredType reports whether the constant an assignment states is
// written the way section 8.3 fixes for the input's type.
//
// The word for "not read" is a cell of every type, so a value assignment that
// states it is accepted rather than read as a value of that type. A presence
// input's constant is one of its two words (section 8.3); a presence input reads
// whether a value is there, so a decimal is not one of them.
func isWrittenInTheDeclaredType(declared semantic.OperatorInputDeclaration, value string) bool {
	if semantic.IsOperatorCaseNotFetchedWord(value) {
		return true
	}
	if declared.Type == semantic.OperatorInputPresence {
		return semantic.IsOperatorCasePresenceWord(value)
	}
	_, err := semantic.ParseOperatorInputValue(declared.Type, value)
	return err == nil
}

// operatorCaseExampleValues returns the values an example states, keyed by input
// name, and the names whose cell states that the value was not read.
//
// The single-value form states its one cell under the fixed name "value", so
// both forms are read the same way here.
func operatorCaseExampleValues(example semantic.OperatorCase) (map[string]string, []string) {
	stated := make(map[string]string, len(example.Inputs)+1)
	var unfilled []string
	if len(example.Inputs) == 0 {
		if example.Value != "" {
			stated["value"] = example.Value
		}
		return stated, nil
	}
	for name, value := range example.Inputs {
		if semantic.IsOperatorCaseNotFetchedWord(value) {
			unfilled = append(unfilled, name)
			continue
		}
		stated[name] = value
	}
	sort.Strings(unfilled)
	return stated, unfilled
}

// operatorCaseMatchesWhenFilled reports whether the values one example states,
// apart from its not-read cells, are exactly the values another example states.
func operatorCaseMatchesWhenFilled(stated map[string]string, unfilled []string, other map[string]string) bool {
	if len(other) != len(stated)+len(unfilled) {
		return false
	}
	for name, value := range stated {
		if other[name] != value {
			return false
		}
	}
	for _, name := range unfilled {
		if _, present := other[name]; !present {
			return false
		}
	}
	return true
}

// rowExampleUnfilledCells returns every stated cell of a row example, keyed by
// row index and input name, and the input names whose cells state that the value
// was not read. A cell that holds no value is a stated state, not an unread one,
// so it is not returned as unfilled.
func rowExampleUnfilledCells(example semantic.OperatorRowCase) (map[int]map[string]string, []string) {
	filled := make(map[int]map[string]string, len(example.Rows))
	var unfilled []string
	for rowIndex, row := range example.Rows {
		values := make(map[string]string, len(row))
		for name, text := range row {
			if semantic.IsOperatorCaseNotFetchedWord(text) {
				unfilled = append(unfilled, name)
				continue
			}
			values[name] = text
		}
		filled[rowIndex] = values
	}
	sort.Strings(unfilled)
	return filled, unfilled
}

// sameRowExampleWhenFilled reports whether one row example's stated cells are
// exactly another's, row by row.
func sameRowExampleWhenFilled(filled map[int]map[string]string, unfilled []string, other map[int]map[string]string) bool {
	if len(other) != len(filled) {
		return false
	}
	for rowIndex, values := range filled {
		otherValues, present := other[rowIndex]
		if !present || len(otherValues) != len(values)+len(unfilled) {
			return false
		}
		for name, text := range values {
			if otherValues[name] != text {
				return false
			}
		}
		for _, name := range unfilled {
			if _, present := otherValues[name]; !present {
				return false
			}
		}
	}
	return true
}

// operatorExampleStateText names a multi-input example's inputs that hold no
// value, in a stable order, so a duplicate diagnostic says which example it
// found twice.
func operatorExampleStateText(example semantic.OperatorCase) string {
	var names []string
	for name := range example.NoValueInputs {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+" = no value")
	}
	return strings.Join(parts, ", ")
}
