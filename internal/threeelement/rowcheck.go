package threeelement

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Row checking: evaluate a candidate row set against the obligations that a row
// can actually settle.
//
// #4134's モデル駆動テスト loop is: the model states obligations, a dataset is
// produced, and the dataset is judged against them. GenerateTestData and
// DiscoverObligations supply the first two; this closes the loop for the only
// obligations a row can settle — the declared key is present, and the declared
// key is unique.
//
// Why only those two: every other obligation is about the MODEL's declarations
// resolving (a relation has a target, an operation names a Data element, an
// activity names a Function, a CRUD definition names both). A row cannot violate
// them and cannot satisfy them; they hold or fail before any data exists. Reporting
// them here would be inventing a verdict with no subject.
//
// What must not be read as evidence: checking a set GenerateTestData produced is
// vacuous for uniqueness, because the generator makes key values distinct by
// construction. That is a property of this generator, not of the business, and the
// report says so rather than letting a passing run look like a proof. To get real
// evidence a developer must check data they wrote.

// RowVerdict is the closed vocabulary of a check result.
const (
	// RowVerdictSatisfied: every row of this Data element satisfies the obligation.
	RowVerdictSatisfied = "satisfied"
	// RowVerdictViolated: at least one row does not, and Rows names them.
	RowVerdictViolated = "violated"
	// RowVerdictNotEvaluable: the model states no key for this Data element, so no
	// obligation about row keys exists to check.
	RowVerdictNotEvaluable = "not-evaluable"
)

var rowVerdictList = []string{RowVerdictSatisfied, RowVerdictViolated, RowVerdictNotEvaluable}

// RowVerdicts returns the closed set of verdicts.
func RowVerdicts() []string {
	return append([]string(nil), rowVerdictList...)
}

// RowFinding is one obligation's verdict for one Data element.
type RowFinding struct {
	DataID     string `json:"dataId"`
	Obligation string `json:"obligation"` // one of ObligationKinds()
	Verdict    string `json:"verdict"`    // one of RowVerdicts()
	// Rows names the row indices that violate the obligation. It is empty for a
	// satisfied or not-evaluable verdict, so a caller never reads an empty list as
	// "checked and clean" when nothing was checked.
	Rows []int `json:"rows"`
	// KeyValue is the declared key tuple that the named rows share, or the attribute
	// whose value is absent. Without it a developer who reads "rows [0, 1] violated
	// uniqueness" still has to open the data to learn which value duplicated, which
	// is the one fact they need to fix it.
	KeyValue string `json:"keyValue,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// RowCheckReport is the read-only judgement of one row set.
type RowCheckReport struct {
	SchemaVersion    string       `json:"schemaVersion"`
	ModelID          string       `json:"modelId"`
	ModelFingerprint string       `json:"modelFingerprint"`
	Findings         []RowFinding `json:"findings"`
	// Violated counts the findings with verdict violated, so a caller can tell
	// "all satisfied" from "nothing evaluated".
	Violated     int `json:"violated"`
	Satisfied    int `json:"satisfied"`
	NotEvaluable int `json:"notEvaluable"`
	// GeneratorOutput is true when the set carries the generator's own schema
	// version. The report then states that a satisfied uniqueness verdict is
	// vacuous, because the generator made the keys distinct.
	GeneratorOutput bool `json:"generatorOutput"`
	// InspectedNoKey names the Data elements the rows cover that declare no key.
	// They state no key obligation, so nothing was checked for them; naming them
	// here keeps an empty finding list from reading as "all keys fine" when some
	// element was simply not subject to a key obligation.
	InspectedNoKey []string `json:"inspectedNoKey,omitempty"`
	// UndeclaredData names the Data elements the set carries rows for that the model
	// does not declare. They state no obligation either.
	UndeclaredData []string `json:"undeclaredData,omitempty"`
	// UndeclaredAttributes names row cells whose attribute is not declared on the Data
	// element the row belongs to, rendered as "dataId.attribute". A misspelled key
	// column otherwise reaches the report as "a key value is missing", which is true of
	// the value and wrong about the cause.
	UndeclaredAttributes []string `json:"undeclaredAttributes,omitempty"`
	// TypeMismatches names row cells whose value cannot be read as the attribute's
	// declared type, rendered as "dataId.attribute=value (want type)". The model states
	// the type, so this is a fact about the set and the model rather than a judgement
	// about the business.
	TypeMismatches []string `json:"typeMismatches,omitempty"`
	// NullsInNonNullable names row cells that carry no value for an attribute the model
	// declares non-nullable, rendered as "dataId.attribute". Nullable is stated by the
	// model (the field's presence), so "this column has no value" is checkable. It was
	// not checked: a JSON null decoded to the empty string and was read as mere absence.
	NullsInNonNullable []string `json:"nullsInNonNullable,omitempty"`
	NotCovered         []string `json:"notCovered"`
	AuthorityLimits    []string `json:"authorityLimits"`
}

// Row check schema version, distinct from the model's own version.
const rowCheckSchemaVersion = "tei.three-element.row-check/v0"

// What checking rows does not judge. They are values, not prose.
const (
	// RowCheckNotCoveredNonKeyObligations: every obligation that is about the
	// model's declarations rather than about a row.
	RowCheckNotCoveredNonKeyObligations = "declaration-obligations-relations-operations-crud-activities"
	// RowCheckNotCoveredRuntime: no database or provider is read.
	RowCheckNotCoveredRuntime = "runtime-state"
	// RowCheckNotCoveredSemantics: a passing set is not accepted business data.
	RowCheckNotCoveredSemantics = "meaning-acceptance"
	// RowCheckNotCoveredValueRules: the model declares no value range or format, so no
	// row can be judged against one. It DOES declare a type, and a value that cannot be
	// read as its declared type is judged (see RowFinding.TypeMismatch).
	RowCheckNotCoveredValueRules = "attribute-value-ranges-and-formats"
)

// What a passing check is not. They are values, not prose.
const (
	// RowCheckAuthorityVacuousOnGeneratedSet: checking the generator's own output
	// proves nothing about uniqueness.
	RowCheckAuthorityVacuousOnGeneratedSet = "a-satisfied-uniqueness-verdict-on-a-generated-set-is-vacuous-because-the-generator-made-keys-distinct"
	// RowCheckAuthorityRowsOnly: the check reads values, not intent.
	RowCheckAuthorityRowsOnly = "the-check-reads-row-values-and-cannot-tell-whether-they-mean-what-the-business-means"
)

// RowCheckNotCoveredValues returns the closed list of what checking does not judge.
func RowCheckNotCoveredValues() []string {
	return []string{
		RowCheckNotCoveredNonKeyObligations,
		RowCheckNotCoveredRuntime,
		RowCheckNotCoveredSemantics,
		RowCheckNotCoveredValueRules,
	}
}

// CheckRows evaluates one generated set against the obligations a row can settle.
//
// The dataset's own schema version decides whether the report must say the
// uniqueness verdict is vacuous: a set the generator produced satisfies it by
// construction, and a report that stayed silent would let that pass as evidence.
func CheckRows(model ThreeElementModel, dataset GeneratedDataset) RowCheckReport {
	out := RowCheckReport{
		SchemaVersion:        rowCheckSchemaVersion,
		ModelID:              model.ModelID,
		ModelFingerprint:     ModelFingerprint(model),
		Findings:             []RowFinding{},
		InspectedNoKey:       []string{},
		UndeclaredData:       []string{},
		UndeclaredAttributes: []string{},
		TypeMismatches:       []string{},
		NullsInNonNullable:   []string{},
		GeneratorOutput:      dataset.SchemaVersion == testDataSchemaVersion,
		NotCovered:           RowCheckNotCoveredValues(),
		AuthorityLimits: []string{
			RowCheckAuthorityRowsOnly,
			"only-the-key-obligations-can-be-settled-by-a-row",
			"an-empty-row-list-settles-nothing",
		},
	}
	if out.GeneratorOutput {
		out.AuthorityLimits = append(out.AuthorityLimits, RowCheckAuthorityVacuousOnGeneratedSet)
	}

	// Group the rows by Data element. A row for a Data element the model does not
	// declare is not checked: there is no declaration to check it against, and
	// inventing one would hide the mismatch.
	rowsByData := map[string][]GeneratedRow{}
	for _, row := range dataset.Rows {
		rowsByData[row.DataID] = append(rowsByData[row.DataID], row)
	}

	// A row cell whose attribute the Data element does not declare is a mismatch between
	// the set and the model, not a missing value. It is collected before the per-element
	// checks so the answer names every one rather than letting a misspelled key column
	// appear only as a presence violation.
	declaredAttributes := map[string]map[string]bool{}
	for _, element := range model.DataElements {
		declared := map[string]bool{}
		for _, attribute := range element.Attributes {
			declared[attribute.ID] = true
		}
		declaredAttributes[element.ID] = declared
	}
	undeclaredAttributeCells := map[string]bool{}
	for _, row := range dataset.Rows {
		declared, ok := declaredAttributes[row.DataID]
		if !ok {
			// The Data element itself is undeclared; UndeclaredData reports that.
			continue
		}
		for _, value := range row.Values {
			if !declared[value.Attribute] {
				undeclaredAttributeCells[row.DataID+"."+value.Attribute] = true
			}
		}
	}
	for key := range undeclaredAttributeCells {
		out.UndeclaredAttributes = append(out.UndeclaredAttributes, key)
	}
	sort.Strings(out.UndeclaredAttributes)

	// A value that cannot be read as its declared type is a mismatch the model settles:
	// it states the type. Only declared attributes are checked, because an undeclared
	// cell has no type to check against and is reported separately.
	typeByAttribute := map[string]map[string]string{}
	nullableByAttribute := map[string]map[string]bool{}
	for _, element := range model.DataElements {
		types := map[string]string{}
		nullable := map[string]bool{}
		for _, attribute := range element.Attributes {
			types[attribute.ID] = attribute.Type
			nullable[attribute.ID] = attribute.Nullable
		}
		typeByAttribute[element.ID] = types
		nullableByAttribute[element.ID] = nullable
	}
	mismatches := map[string]bool{}
	nulls := map[string]bool{}
	for _, row := range dataset.Rows {
		types, ok := typeByAttribute[row.DataID]
		if !ok {
			continue
		}
		nullable := nullableByAttribute[row.DataID]
		for _, value := range row.Values {
			declaredType, declared := types[value.Attribute]
			if !declared {
				// An undeclared cell has no type and no nullability to judge against.
				continue
			}
			if value.Value == "" {
				// A cell carrying no value in a NON-nullable column violates what the model
				// states. In a nullable column it is absence by design. A JSON null decoded
				// to the empty string and was read as mere absence, so a null in a
				// non-nullable number column passed unremarked.
				if !nullable[value.Attribute] {
					nulls[row.DataID+"."+value.Attribute] = true
				}
				continue
			}
			if !valueReadsAsType(value.Value, declaredType) {
				mismatches[row.DataID+"."+value.Attribute+"="+value.Value+" (want "+declaredType+")"] = true
			}
		}
	}
	for key := range mismatches {
		out.TypeMismatches = append(out.TypeMismatches, key)
	}
	sort.Strings(out.TypeMismatches)
	for key := range nulls {
		out.NullsInNonNullable = append(out.NullsInNonNullable, key)
	}
	sort.Strings(out.NullsInNonNullable)

	// A relation's own rows, when the set carries them. Each value a relation row stores
	// must exist in the source element's rows for that attribute. Without the source rows
	// the finding is not-evaluable, because an absent source set settles nothing.
	if len(dataset.RelationRows) > 0 {
		sourceRows := map[string][]GeneratedRow{}
		for _, row := range dataset.Rows {
			sourceRows[row.DataID] = append(sourceRows[row.DataID], row)
		}
		known := map[string]map[string]map[string]bool{}
		for dataID, rows := range sourceRows {
			perAttribute := map[string]map[string]bool{}
			for _, row := range rows {
				for _, value := range row.Values {
					if perAttribute[value.Attribute] == nil {
						perAttribute[value.Attribute] = map[string]bool{}
					}
					perAttribute[value.Attribute][value.Value] = true
				}
			}
			known[dataID] = perAttribute
		}

		groups := map[string][]RelationRow{}
		order := []string{}
		for _, row := range dataset.RelationRows {
			key := row.DataID + "|" + row.RelationID
			if _, seen := groups[key]; !seen {
				order = append(order, key)
			}
			groups[key] = append(groups[key], row)
		}

		for _, key := range order {
			group := groups[key]
			first := group[0]
			missing := []int{}
			missingValue := ""
			for _, row := range group {
				for _, value := range row.Values {
					values, present := known[first.DataID][value.Attribute]
					if !present || len(values) == 0 {
						continue
					}
					if values[value.Value] {
						continue
					}
					missing = append(missing, row.Index)
					if missingValue == "" {
						missingValue = value.Attribute + "=" + value.Value
					}
					break
				}
			}

			verdict := RowVerdictSatisfied
			switch {
			case len(known[first.DataID]) == 0:
				// The set carries no rows for the source element, so no value could be
				// resolved. Saying satisfied would claim the relation resolves without
				// having looked.
				verdict = RowVerdictNotEvaluable
				missing = nil
				missingValue = ""
			case len(missing) > 0:
				verdict = RowVerdictViolated
			}
			out.Findings = append(out.Findings, RowFinding{
				DataID:     first.DataID,
				Obligation: ObligationRelationStorageResolves,
				Verdict:    verdict,
				Rows:       missing,
				KeyValue:   missingValue,
				Detail:     "every value a relation row stores must exist in the source element's rows",
			})
		}
	}

	data, _, _ := model.Index()
	ids := make([]string, 0, len(data))
	for id := range data {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		element := data[id]
		keys := declaredKeys(element)
		rows := rowsByData[id]
		if len(keys) == 0 {
			// The obligation list states no key obligation for this element, so this
			// check must not report one. What it can say is that it inspected the
			// element and found nothing to settle. Naming that as a finding against a
			// key obligation the model does not state would be inventing a verdict
			// with no subject — the fault the obligation walk was fixed for.
			//
			// "Inspected" has to be true, though. An element the set carries no rows for
			// was not inspected at all, and listing it said otherwise: a model with one
			// attribute-bearing element and one bare element put both in this list,
			// although only the first had rows. The bare one belongs in
			// UndeclaredData-style silence, not in a claim of inspection.
			if len(rows) == 0 {
				continue
			}
			out.InspectedNoKey = append(out.InspectedNoKey, id)
			continue
		}

		// Present: every declared key attribute of every row has a non-empty value.
		absent := []int{}
		absentAttribute := ""
		for _, row := range rows {
			for _, key := range keys {
				if rowValue(row, key) == "" {
					absent = append(absent, row.Index)
					if absentAttribute == "" {
						absentAttribute = key
					}
					break
				}
			}
		}
		// Unique: no two rows share the same key tuple.
		duplicates := []int{}
		seen := map[string]int{}
		// duplicateValue is the first tuple two rows shared. Naming it is what turns
		// "rows 0 and 1 collide" into "both say customerId c-1".
		duplicateValue := ""
		for _, row := range rows {
			tuple := keyTuple(row, keys)
			if first, ok := seen[tuple]; ok {
				// Both rows are named: the later one repeats an earlier key, and the
				// earlier one is what it repeats.
				duplicates = append(duplicates, first, row.Index)
				if duplicateValue == "" {
					duplicateValue = keyTupleDisplay(row, keys)
				}
				continue
			}
			seen[tuple] = row.Index
		}
		duplicates = dedupeInts(duplicates)

		out.Findings = append(out.Findings,
			findingFor(id, ObligationKeyPresent, rows, absent, absentAttribute,
				"every declared key attribute must be present in every row"),
			findingFor(id, ObligationKeyUnique, rows, duplicates, duplicateValue,
				"no two rows may share the declared key"),
		)

		// The constraints the model declares unique besides the key. Each is judged on its
		// own attribute set, because a source can require uniqueness on a column that is
		// not the primary key and the key check would never look at it.
		for _, constraint := range element.UniqueConstraints {
			attributes := constraint.Attributes
			if len(attributes) == 0 {
				continue
			}
			constraintDuplicates := []int{}
			constraintSeen := map[string]int{}
			constraintValue := ""
			for _, row := range rows {
				tuple := tupleOf(row, attributes)
				if first, ok := constraintSeen[tuple]; ok {
					constraintDuplicates = append(constraintDuplicates, first, row.Index)
					if constraintValue == "" {
						constraintValue = tupleDisplayOf(row, attributes)
					}
					continue
				}
				constraintSeen[tuple] = row.Index
			}
			out.Findings = append(out.Findings,
				findingFor(id, ObligationUniqueConstraint, rows,
					dedupeInts(constraintDuplicates), constraintValue,
					"no two rows may share the declared unique attributes"))
		}

		// The declared references. A reference is resolved against the target element's
		// rows, so it can only be judged when this set carries rows for the target. When it
		// does not, the finding is not-evaluable rather than satisfied: an absent parent set
		// settles nothing, and reporting it as satisfied would claim the references resolve
		// without having looked.
		for _, reference := range element.ForeignKeys {
			if len(reference.Attributes) == 0 || len(reference.TargetAttributes) == 0 {
				continue
			}
			parentRows := rowsByData[reference.TargetDataID]
			if len(parentRows) == 0 {
				out.Findings = append(out.Findings, RowFinding{
					DataID: id, Obligation: ObligationForeignKeyResolves,
					Verdict: RowVerdictNotEvaluable,
					Detail: fmt.Sprintf("the set carries no row for %s, so the reference cannot be resolved",
						reference.TargetDataID),
				})
				continue
			}
			parents := map[string]bool{}
			for _, parent := range parentRows {
				parents[tupleOf(parent, reference.TargetAttributes)] = true
			}
			missing := []int{}
			missingValue := ""
			for _, row := range rows {
				tuple := tupleOf(row, reference.Attributes)
				if parents[tuple] {
					continue
				}
				missing = append(missing, row.Index)
				if missingValue == "" {
					missingValue = tupleDisplayOf(row, reference.Attributes)
				}
			}
			out.Findings = append(out.Findings,
				findingFor(id, ObligationForeignKeyResolves, rows, missing, missingValue,
					fmt.Sprintf("every declared reference must exist in %s", reference.TargetDataID)))
		}
		// An empty row list settles nothing: neither obligation is satisfied by
		// having no rows to check.
		if len(rows) == 0 {
			for i := range out.Findings {
				if out.Findings[i].DataID == id {
					out.Findings[i].Verdict = RowVerdictNotEvaluable
					out.Findings[i].Rows = nil
					out.Findings[i].Detail = "the set carries no row for this Data element, so nothing was checked"
				}
			}
		}
	}

	// A row for an undeclared Data element is reported rather than dropped.
	declared := map[string]bool{}
	for id := range data {
		declared[id] = true
	}
	undeclared := make([]string, 0)
	for id := range rowsByData {
		if !declared[id] {
			undeclared = append(undeclared, id)
		}
	}
	sort.Strings(undeclared)
	for _, id := range undeclared {
		// The model declares nothing for these rows, so there is no obligation to
		// name. They are recorded separately, for the same reason as the unkeyed
		// elements above.
		out.UndeclaredData = append(out.UndeclaredData, id)
	}

	for _, finding := range out.Findings {
		switch finding.Verdict {
		case RowVerdictViolated:
			out.Violated++
		case RowVerdictSatisfied:
			out.Satisfied++
		case RowVerdictNotEvaluable:
			out.NotEvaluable++
		}
	}
	// An element with no key states no obligation: it is not in Findings and not in
	// the counts above. It is counted here so a reader can tell "every key was
	// checked and clean" from "some element had no key to check". Rows for an
	// undeclared element are the same case.
	out.NotEvaluable += len(out.InspectedNoKey) + len(out.UndeclaredData)
	return out
}

// findingFor builds one verdict, keeping the violated-row list short and sorted.
func findingFor(dataID, obligation string, rows []GeneratedRow, bad []int, keyValue, detail string) RowFinding {
	finding := RowFinding{DataID: dataID, Obligation: obligation, Detail: detail}
	switch {
	case len(rows) == 0:
		finding.Verdict = RowVerdictNotEvaluable
	case len(bad) > 0:
		finding.Verdict = RowVerdictViolated
		finding.Rows = bad
		finding.KeyValue = keyValue
	default:
		finding.Verdict = RowVerdictSatisfied
	}
	return finding
}

// rowValue returns the generated value for one attribute.
func rowValue(row GeneratedRow, attribute string) string {
	for _, value := range row.Values {
		if value.Attribute == attribute {
			return value.Value
		}
	}
	return ""
}

// keyTuple joins the declared key attributes' values, so two rows are compared on
// the whole key rather than on one attribute.
func keyTuple(row GeneratedRow, keys []string) string {
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+rowValue(row, key))
	}
	return strings.Join(parts, "\x00")
}

// keyTupleDisplay renders the declared keys as a reader sees them, so a violation
// can say "customerId=c-1" rather than only "rows 0 and 1".
func keyTupleDisplay(row GeneratedRow, keys []string) string {
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+rowValue(row, key))
	}
	return strings.Join(parts, ",")
}

// dedupeInts removes repeated row indices so one row is not named twice.
func dedupeInts(values []int) []int {
	sort.Ints(values)
	out := values[:0]
	for i, value := range values {
		if i > 0 && value == values[i-1] {
			continue
		}
		out = append(out, value)
	}
	return out
}

// describeRowFinding renders one finding for a human reader.
func DescribeRowFinding(finding RowFinding) string {
	switch finding.Verdict {
	case RowVerdictViolated:
		if finding.KeyValue != "" {
			return fmt.Sprintf("%s %s: violated at row(s) %v on %s",
				finding.DataID, finding.Obligation, finding.Rows, finding.KeyValue)
		}
		return fmt.Sprintf("%s %s: violated at row(s) %v", finding.DataID, finding.Obligation, finding.Rows)
	case RowVerdictSatisfied:
		return fmt.Sprintf("%s %s: satisfied", finding.DataID, finding.Obligation)
	case RowVerdictNotEvaluable:
		return fmt.Sprintf("%s %s: not evaluable (%s)", finding.DataID, finding.Obligation, finding.Detail)
	}
	return ""
}

// valueReadsAsType reports whether a row cell can be read as the declared attribute
// type. The model states the type, not a range or a format, so this is the narrowest
// check the model supports: it says "not a number" and never "out of range".
//
// An empty value is not a mismatch: absence is the presence obligation's business.
func valueReadsAsType(value, declaredType string) bool {
	if declaredType == "" {
		// No declared type: there is nothing to read the value as.
		return true
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	switch declaredType {
	case "number", "identifier":
		// A number must parse; an identifier may be any non-empty token, so only a
		// numeric type is checkable this way.
		if declaredType == "identifier" {
			return true
		}
		_, err := strconv.ParseFloat(trimmed, 64)
		return err == nil
	case "decimal":
		_, err := strconv.ParseFloat(trimmed, 64)
		return err == nil
	case "boolean":
		return trimmed == "true" || trimmed == "false"
	case "date":
		// The generator writes YYYY-MM-DD; a real source may write a timestamp. A date
		// must at least parse as one of those, so a plainly non-date value is refused.
		if _, err := time.Parse("2006-01-02", trimmed); err == nil {
			return true
		}
		_, err := time.Parse(time.RFC3339, trimmed)
		return err == nil
	case "list":
		var list []any
		return json.Unmarshal([]byte(trimmed), &list) == nil
	case "object":
		var object map[string]any
		return json.Unmarshal([]byte(trimmed), &object) == nil
	case "text":
		// Any string is text.
		return true
	}
	// A type the vocabulary does not publish has no shape to check against, so the
	// value is not called a mismatch on a guess.
	return true
}

// tupleOf builds the comparison tuple for one row over the given attributes, so a declared
// unique constraint can be judged without reusing the key's tuple.
func tupleOf(row GeneratedRow, attributes []string) string {
	var builder strings.Builder
	for _, attribute := range attributes {
		builder.WriteString(rowValue(row, attribute))
		builder.WriteString("\x00")
	}
	return builder.String()
}

// tupleDisplayOf renders the tuple for a reader, naming each attribute, so "rows 0 and 1
// collide" also says on what.
func tupleDisplayOf(row GeneratedRow, attributes []string) string {
	parts := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		parts = append(parts, attribute+"="+rowValue(row, attribute))
	}
	return strings.Join(parts, ",")
}
