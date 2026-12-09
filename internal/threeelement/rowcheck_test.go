package threeelement

import (
	"encoding/json"
	"testing"
)

// Checking rows judges them against the obligations a row can settle. These
// expectations are written from what a row can prove — a key present, a key
// unique — and from what a passing check must NOT be read as.

// A row set whose keys are present and distinct satisfies both key obligations.
func TestRowCheckSatisfiesPresentAndUniqueKeys(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset, err := GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	report := CheckRows(model, dataset)
	if report.Violated != 0 {
		t.Fatalf("a valid set reported %d violation(s): %+v", report.Violated, report.Findings)
	}
	if report.Satisfied != 2 {
		t.Fatalf("satisfied = %d, want 2 (present and unique)", report.Satisfied)
	}
	for _, finding := range report.Findings {
		if finding.DataID != "customer" {
			t.Fatalf("finding for %q, want customer", finding.DataID)
		}
		if finding.Verdict != RowVerdictSatisfied {
			t.Fatalf("%s verdict = %q", finding.Obligation, finding.Verdict)
		}
		if len(finding.Rows) != 0 {
			t.Fatalf("a satisfied finding names rows: %v", finding.Rows)
		}
	}
}

// A row with an absent key violates the presence obligation, and the row index is
// named so a developer can find it.
func TestRowCheckDetectsAnAbsentKey(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: testDataSchemaVersion,
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customerId", Type: "text", Value: "c-1"}}},
			// The second row's key is present in the declaration but empty here.
			{DataID: "customer", Index: 1, Values: []GeneratedValue{
				{Attribute: "customerId", Type: "text", Value: ""}}},
		},
	}

	report := CheckRows(model, dataset)
	if report.Violated == 0 {
		t.Fatalf("an absent key was not detected: %+v", report.Findings)
	}
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyPresent {
			continue
		}
		if finding.Verdict != RowVerdictViolated {
			t.Fatalf("presence verdict = %q", finding.Verdict)
		}
		if len(finding.Rows) != 1 || finding.Rows[0] != 1 {
			t.Fatalf("violated rows = %v, want [1]", finding.Rows)
		}
		return
	}
	t.Fatalf("no presence finding in %+v", report.Findings)
}

// Two rows sharing a key violate the uniqueness obligation, and both rows are
// named: the later one and the earlier one it repeats.
func TestRowCheckDetectsADuplicateKeyAndNamesBothRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: testDataSchemaVersion,
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customerId", Type: "text", Value: "same"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{
				{Attribute: "customerId", Type: "text", Value: "same"}}},
		},
	}

	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyUnique {
			continue
		}
		if finding.Verdict != RowVerdictViolated {
			t.Fatalf("uniqueness verdict = %q", finding.Verdict)
		}
		if len(finding.Rows) != 2 || finding.Rows[0] != 0 || finding.Rows[1] != 1 {
			t.Fatalf("violated rows = %v, want [0 1]", finding.Rows)
		}
		return
	}
	t.Fatalf("no uniqueness finding in %+v", report.Findings)
}

// A composite key is compared as a tuple, so two rows with the same first
// attribute but different second attributes are not duplicates.
func TestRowCheckComparesACompositeKeyAsATuple(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
		},
		CompositeKey: []string{"orderId", "customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: testDataSchemaVersion,
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Type: "text", Value: "o-1"},
				{Attribute: "customerId", Type: "text", Value: "c-1"}}},
			{DataID: "order", Index: 1, Values: []GeneratedValue{
				{Attribute: "orderId", Type: "text", Value: "o-1"},
				{Attribute: "customerId", Type: "text", Value: "c-2"}}},
		},
	}

	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyUnique {
			continue
		}
		// The tuples differ, so no duplicate.
		if finding.Verdict != RowVerdictSatisfied {
			t.Fatalf("a distinct composite tuple was reported as %q with rows %v",
				finding.Verdict, finding.Rows)
		}
		return
	}
	t.Fatalf("no uniqueness finding")
}

// A Data element with no declared key has no key obligation, and the verdict says
// so rather than "satisfied".
// A Data element with no declared key states no key obligation, so the row check
// reports no finding for it — inventing one against an obligation the model does not
// state was the fault this check was fixed for. What it must do is record that it
// looked and found nothing to settle, so an empty finding list is not read as "all
// keys fine".
//
// The earlier version of this test asserted a not-evaluable finding for the unkeyed
// element; after the fix that finding no longer exists, and the loop over the findings
// had become a no-op that passed without checking anything.
func TestRowCheckRecordsAnUnkeyedElementWithoutInventingAFinding(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "memo", Name: "Memo",
		Attributes: []DataAttribute{{ID: "text", Name: "Text", Type: "text"}},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	report := CheckRows(model, dataset)
	// No finding may name the unkeyed element: the model states no obligation for it.
	if len(report.Findings) != 0 {
		t.Fatalf("an unkeyed element produced finding(s): %+v", report.Findings)
	}
	// It is recorded as inspected, which is what keeps the empty list from reading as
	// "every key checked and clean".
	if len(report.InspectedNoKey) != 1 || report.InspectedNoKey[0] != "memo" {
		t.Fatalf("inspectedNoKey = %v, want [memo]", report.InspectedNoKey)
	}
	// And it is counted, so the count is not zero for a run that inspected something.
	if report.NotEvaluable != 1 {
		t.Fatalf("notEvaluable = %d, want 1 (memo was inspected and settled nothing)",
			report.NotEvaluable)
	}
}

// An empty row set settles nothing: neither obligation is satisfied by having no
// rows to check.
func TestRowCheckOfAnEmptyRowSetSettlesNothing(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{SchemaVersion: testDataSchemaVersion, Rows: []GeneratedRow{}}

	report := CheckRows(model, dataset)
	if report.Satisfied != 0 {
		t.Fatalf("an empty set reported %d satisfied obligation(s)", report.Satisfied)
	}
	if report.NotEvaluable != 2 {
		t.Fatalf("notEvaluable = %d, want 2", report.NotEvaluable)
	}
}

// Checking the generator's own output makes the uniqueness verdict vacuous, and the
// report says so instead of letting a pass look like evidence.
func TestRowCheckSaysAGeneratedSetIsVacuous(t *testing.T) {
	dataset, err := GenerateTestData(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	generated, err := GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	_ = dataset

	report := CheckRows(model, generated)
	if !report.GeneratorOutput {
		t.Fatalf("a generated set is not marked as generator output")
	}
	found := false
	for _, limit := range report.AuthorityLimits {
		if limit == RowCheckAuthorityVacuousOnGeneratedSet {
			found = true
		}
	}
	if !found {
		t.Fatalf("the report does not say the uniqueness verdict is vacuous: %v", report.AuthorityLimits)
	}
}

// A set a developer wrote is not generator output, so the vacuity note is absent:
// its uniqueness verdict is real evidence.
func TestRowCheckOfAHandWrittenSetIsNotVacuous(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-2"}}},
		},
	}

	report := CheckRows(model, dataset)
	if report.GeneratorOutput {
		t.Fatalf("a hand-written set is marked as generator output")
	}
	for _, limit := range report.AuthorityLimits {
		if limit == RowCheckAuthorityVacuousOnGeneratedSet {
			t.Fatalf("the vacuity note is present for a hand-written set")
		}
	}
}

// The counts are derived from the findings, so they cannot disagree with the list.
// The counts describe the finding list plus what was inspected without a finding.
// The earlier version of this test computed a "listFindings" total and then compared
// it against a recomputation of itself, so it could not fail whatever the code did.
func TestRowCheckCountsAreDerivedFromTheFindings(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "customer", Name: "Customer",
			Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
			CompositeKey: []string{"customerId"}},
		{ID: "memo", Name: "Memo",
			Attributes: []DataAttribute{{ID: "text", Name: "Text", Type: "text"}}},
	}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "memo", Index: 0, Values: []GeneratedValue{{Attribute: "text", Value: "hello"}}},
		},
	}

	report := CheckRows(model, dataset)

	// Count the findings by verdict, from the list itself.
	byVerdict := map[string]int{}
	for _, finding := range report.Findings {
		byVerdict[finding.Verdict]++
	}
	if report.Violated != byVerdict[RowVerdictViolated] {
		t.Errorf("violated %d, list has %d", report.Violated, byVerdict[RowVerdictViolated])
	}
	if report.Satisfied != byVerdict[RowVerdictSatisfied] {
		t.Errorf("satisfied %d, list has %d", report.Satisfied, byVerdict[RowVerdictSatisfied])
	}
	// notEvaluable covers list findings with that verdict PLUS the elements that were
	// inspected without stating an obligation. That difference is the whole reason
	// InspectedNoKey exists, so it is stated as an equality rather than a bound.
	wantNotEvaluable := byVerdict[RowVerdictNotEvaluable] + len(report.InspectedNoKey) + len(report.UndeclaredData)
	if report.NotEvaluable != wantNotEvaluable {
		t.Errorf("notEvaluable %d, want %d (list %d + inspected %d + undeclared %d)",
			report.NotEvaluable, wantNotEvaluable, byVerdict[RowVerdictNotEvaluable],
			len(report.InspectedNoKey), len(report.UndeclaredData))
	}
	// In this fixture memo has no key, so it is inspected and produces no finding.
	if len(report.InspectedNoKey) != 1 || report.InspectedNoKey[0] != "memo" {
		t.Fatalf("inspectedNoKey = %v, want [memo]", report.InspectedNoKey)
	}
	if byVerdict[RowVerdictNotEvaluable] != 0 {
		t.Fatalf("the fixture produced %d not-evaluable finding(s); memo should have none",
			byVerdict[RowVerdictNotEvaluable])
	}
}

// The report states what it does not judge.
func TestRowCheckStatesItsLimits(t *testing.T) {
	report := CheckRows(NewThreeElementModel("a", "A"), GeneratedDataset{})
	if len(report.NotCovered) != 4 {
		t.Fatalf("notCovered = %v, want 4", report.NotCovered)
	}
	published := RowCheckNotCoveredValues()
	for _, value := range published {
		found := false
		for _, stated := range report.NotCovered {
			if stated == value {
				found = true
			}
		}
		if !found {
			t.Errorf("notCovered does not name %q", value)
		}
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatalf("the report states no authority limit")
	}
	// Presenting a declaration obligation as checked would be inventing a verdict
	// with no subject, so the report names that it does not.
	if RowCheckNotCoveredNonKeyObligations != "declaration-obligations-relations-operations-crud-activities" {
		t.Fatalf("unexpected non-key limit %q", RowCheckNotCoveredNonKeyObligations)
	}
}

// The projection's own document version is pinned by its literal.
func TestRowCheckDocumentVersionIsPinned(t *testing.T) {
	report := CheckRows(NewThreeElementModel("a", "A"), GeneratedDataset{})
	if report.SchemaVersion != "tei.three-element.row-check/v0" {
		t.Fatalf("schemaVersion = %q", report.SchemaVersion)
	}
}

// The findings are an array on the wire even when empty.
func TestRowCheckFindingsAreAlwaysAnArray(t *testing.T) {
	report := CheckRows(NewThreeElementModel("a", "A"), GeneratedDataset{})
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	list, ok := decoded["findings"].([]any)
	if !ok {
		t.Fatalf("findings is %v, want an array", decoded["findings"])
	}
	_ = list
}

// Rows for a Data element the model does not declare are reported, not dropped.
func TestRowCheckReportsRowsForAnUndeclaredElement(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "ghost", Index: 0, Values: []GeneratedValue{{Attribute: "x", Value: "1"}}},
		},
	}
	report := CheckRows(model, dataset)
	// The model declares nothing for this element, so no obligation can be named
	// against it. It is recorded in UndeclaredData instead, and no finding is
	// invented.
	found := false
	for _, id := range report.UndeclaredData {
		if id == "ghost" {
			found = true
		}
	}
	if !found {
		t.Fatalf("rows for an undeclared element are not recorded: %+v", report.UndeclaredData)
	}
	for _, finding := range report.Findings {
		if finding.DataID == "ghost" {
			t.Fatalf("a finding was invented for an undeclared element: %+v", finding)
		}
	}
}

// The verdict vocabulary is closed and every value is emitted.
func TestRowVerdictsAreClosedAndEmitted(t *testing.T) {
	published := map[string]bool{}
	for _, verdict := range RowVerdicts() {
		published[verdict] = true
	}
	if len(published) != 3 {
		t.Fatalf("RowVerdicts has %d values, want 3", len(published))
	}

	// A not-evaluable verdict now comes only from a declared key with no row to
	// check, because an element with no key states no obligation and is reported in
	// InspectedNoKey instead. So the fixture states a key and supplies no row for it.
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "customer", Name: "Customer",
			Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
			CompositeKey: []string{"customerId"}},
		{ID: "order", Name: "Order",
			Attributes:   []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
			CompositeKey: []string{"orderId"}},
	}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
		},
	}

	report := CheckRows(model, dataset)
	seen := map[string]bool{}
	for _, finding := range report.Findings {
		if !published[finding.Verdict] {
			t.Errorf("emitted verdict %q is not in RowVerdicts()", finding.Verdict)
		}
		seen[finding.Verdict] = true
	}
	for _, verdict := range RowVerdicts() {
		if !seen[verdict] {
			t.Errorf("published verdict %q is never emitted: %+v", verdict, report.Findings)
		}
	}
}

// Every limit and authority the report states is named here, so a consumer that
// reads only the list learns the same facts the report claims.
func TestRowCheckNamesEveryLimitAndAuthority(t *testing.T) {
	// The four limits, each named by its literal.
	if RowCheckNotCoveredRuntime != "runtime-state" {
		t.Fatalf("RowCheckNotCoveredRuntime = %q", RowCheckNotCoveredRuntime)
	}
	if RowCheckNotCoveredSemantics != "meaning-acceptance" {
		t.Fatalf("RowCheckNotCoveredSemantics = %q", RowCheckNotCoveredSemantics)
	}
	if RowCheckNotCoveredValueRules != "attribute-value-ranges-and-formats" {
		t.Fatalf("RowCheckNotCoveredValueRules = %q", RowCheckNotCoveredValueRules)
	}
	// The authority that says the check reads values, not intent.
	if RowCheckAuthorityRowsOnly !=
		"the-check-reads-row-values-and-cannot-tell-whether-they-mean-what-the-business-means" {
		t.Fatalf("RowCheckAuthorityRowsOnly = %q", RowCheckAuthorityRowsOnly)
	}

	report := CheckRows(NewThreeElementModel("a", "A"), GeneratedDataset{})
	for _, want := range []string{
		RowCheckNotCoveredNonKeyObligations,
		RowCheckNotCoveredRuntime,
		RowCheckNotCoveredSemantics,
		RowCheckNotCoveredValueRules,
	} {
		found := false
		for _, stated := range report.NotCovered {
			if stated == want {
				found = true
			}
		}
		if !found {
			t.Errorf("notCovered does not name %q", want)
		}
	}
	// And the rows-only authority is stated in the answer.
	joined := ""
	for _, limit := range report.AuthorityLimits {
		joined += limit + " "
	}
	if !contains(joined, RowCheckAuthorityRowsOnly) {
		t.Fatalf("authorityLimits does not state RowCheckAuthorityRowsOnly: %v", report.AuthorityLimits)
	}
}

// A violation names the key value that caused it. Without this a developer reading
// "rows [0, 1] violated uniqueness" still has to open the data to learn which value
// duplicated, which is the one fact they need to fix it.
func TestRowCheckNamesTheDuplicatedKeyValue(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
		},
	}

	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyUnique || finding.Verdict != RowVerdictViolated {
			continue
		}
		if finding.KeyValue != "customerId=c-1" {
			t.Fatalf("the violation names %q, want customerId=c-1", finding.KeyValue)
		}
		return
	}
	t.Fatalf("no violated uniqueness finding: %+v", report.Findings)
}

// A composite key is named as the whole tuple, so a developer sees both parts that
// collided rather than only the first.
func TestRowCheckNamesTheDuplicatedCompositeTuple(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
		},
		CompositeKey: []string{"orderId", "customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"}, {Attribute: "customerId", Value: "c-1"}}},
			{DataID: "order", Index: 1, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"}, {Attribute: "customerId", Value: "c-1"}}},
		},
	}

	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyUnique || finding.Verdict != RowVerdictViolated {
			continue
		}
		if finding.KeyValue != "orderId=o-1,customerId=c-1" {
			t.Fatalf("the violation names %q, want orderId=o-1,customerId=c-1", finding.KeyValue)
		}
		return
	}
	t.Fatalf("no violated uniqueness finding")
}

// An absent key names the attribute that is missing, so a developer knows which
// column to fill rather than only which row.
func TestRowCheckNamesTheAbsentKeyAttribute(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes: []DataAttribute{
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
			{ID: "regionId", Name: "Region ID", Type: "text", Key: true},
		},
		CompositeKey: []string{"customerId", "regionId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customerId", Value: "c-1"}, {Attribute: "regionId", Value: "r-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{
				{Attribute: "customerId", Value: "c-2"}, {Attribute: "regionId", Value: ""}}},
		},
	}

	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyPresent || finding.Verdict != RowVerdictViolated {
			continue
		}
		if finding.KeyValue != "regionId" {
			t.Fatalf("the violation names %q, want regionId", finding.KeyValue)
		}
		return
	}
	t.Fatalf("no violated presence finding")
}

// A satisfied or not-evaluable finding names no key value: there is no offending
// value to name, and inventing one would read as a finding.
func TestRowCheckNamesNoKeyValueWhenNothingViolated(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-1"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "customerId", Value: "c-2"}}},
		},
	}

	report := CheckRows(model, dataset)
	// The loop below skips violated findings, so it must have at least one non-violated
	// finding to inspect. Without this guard an empty finding list would pass.
	if len(report.Findings) == 0 {
		t.Fatalf("the fixture produced no finding, so this test inspects nothing")
	}
	inspected := 0
	for _, finding := range report.Findings {
		if finding.Verdict == RowVerdictViolated {
			continue
		}
		inspected++
		if finding.KeyValue != "" {
			t.Fatalf("%s has a %q verdict but names key value %q",
				finding.Obligation, finding.Verdict, finding.KeyValue)
		}
	}
	if inspected == 0 {
		t.Fatalf("every finding is violated, so nothing was inspected for a key value")
	}
}

// A supplied row cell whose attribute the Data element does not declare is a MISMATCH
// between the set and the model, not a missing value. Before this was reported, a
// misspelled key column reached the answer as "the key value is missing", which is true
// of the value and wrong about the cause — a developer would go looking for a null
// rather than a typo.
func TestRowCheckNamesAnAttributeTheModelDoesNotDeclare(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			// The key column is misspelled.
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customerIdentifier", Value: "c-1"}}},
		},
	}

	report := CheckRows(model, dataset)
	if len(report.UndeclaredAttributes) != 1 {
		t.Fatalf("undeclaredAttributes = %v, want [customer.customerIdentifier]",
			report.UndeclaredAttributes)
	}
	if report.UndeclaredAttributes[0] != "customer.customerIdentifier" {
		t.Fatalf("undeclaredAttributes[0] = %q", report.UndeclaredAttributes[0])
	}
}

// A row that also carries a declared attribute alongside an undeclared one still
// reports only the undeclared cell, so the answer is not noisy.
func TestRowCheckReportsOnlyTheUndeclaredCells(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes: []DataAttribute{
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
			{ID: "name", Name: "Name", Type: "text"},
		},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customerId", Value: "c-1"},
				{Attribute: "name", Value: "Ada"},
				{Attribute: "nickname", Value: "A"}, // not declared
			}},
		},
	}

	report := CheckRows(model, dataset)
	if len(report.UndeclaredAttributes) != 1 {
		t.Fatalf("undeclaredAttributes = %v, want exactly the one undeclared cell",
			report.UndeclaredAttributes)
	}
	if report.UndeclaredAttributes[0] != "customer.nickname" {
		t.Fatalf("undeclaredAttributes[0] = %q", report.UndeclaredAttributes[0])
	}
}

// A row whose every attribute is declared reports none.
func TestRowCheckReportsNoUndeclaredAttributeForValidRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := CheckRows(model, dataset)
	if len(report.UndeclaredAttributes) != 0 {
		t.Fatalf("generated rows report undeclared attributes: %v", report.UndeclaredAttributes)
	}
}

// The list is deterministic and deduplicated: one entry per (Data element, attribute)
// pair however many rows carry it.
func TestRowCheckDeduplicatesUndeclaredAttributes(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{{Attribute: "extra", Value: "a"}}},
			{DataID: "customer", Index: 1, Values: []GeneratedValue{{Attribute: "extra", Value: "b"}}},
			{DataID: "customer", Index: 2, Values: []GeneratedValue{{Attribute: "extra", Value: "c"}}},
		},
	}
	report := CheckRows(model, dataset)
	if len(report.UndeclaredAttributes) != 1 {
		t.Fatalf("undeclaredAttributes = %v, want one entry for three rows carrying it",
			report.UndeclaredAttributes)
	}
}

// The stated limit says the model declares no value RANGE or FORMAT. It does declare a
// TYPE, and a value that cannot be read as its type is a mismatch the model settles.
// Leaving that out while saying "no range or format" overstated the limit: a range is
// not needed to know that "not-a-number" is not a number.
func TestRowCheckNamesAValueThatCannotBeItsDeclaredType(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"orderId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"},
				{Attribute: "amount", Value: "not-a-number"},
			}},
		},
	}

	report := CheckRows(model, dataset)
	if len(report.TypeMismatches) != 1 {
		t.Fatalf("typeMismatches = %v, want one for the number attribute",
			report.TypeMismatches)
	}
	if !containsStr(report.TypeMismatches[0], "amount") {
		t.Fatalf("the mismatch does not name the attribute: %q", report.TypeMismatches[0])
	}
	if !containsStr(report.TypeMismatches[0], "number") {
		t.Fatalf("the mismatch does not name the declared type: %q", report.TypeMismatches[0])
	}
}

// Every declared type rejects a value that cannot be read as it, so the check is not
// limited to numbers.
func TestRowCheckChecksEveryDeclaredType(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		Attributes: []DataAttribute{
			{ID: "id", Name: "ID", Type: "identifier", Key: true},
			{ID: "n", Name: "N", Type: "number"},
			{ID: "d", Name: "D", Type: "decimal"},
			{ID: "b", Name: "B", Type: "boolean"},
			{ID: "dt", Name: "DT", Type: "date"},
			{ID: "l", Name: "L", Type: "list"},
			{ID: "o", Name: "O", Type: "object"},
		},
		CompositeKey: []string{"id"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "row", Index: 0, Values: []GeneratedValue{
				{Attribute: "id", Value: "r-1"},
				{Attribute: "n", Value: "abc"},
				{Attribute: "d", Value: "xyz"},
				{Attribute: "b", Value: "yes"},
				{Attribute: "dt", Value: "not-a-date"},
				{Attribute: "l", Value: "not-json"},
				{Attribute: "o", Value: "not-json"},
			}},
		},
	}

	report := CheckRows(model, dataset)
	named := map[string]bool{}
	for _, mismatch := range report.TypeMismatches {
		for _, attribute := range []string{"n", "d", "b", "dt", "l", "o"} {
			if containsStr(mismatch, "."+attribute+"=") {
				named[attribute] = true
			}
		}
	}
	for _, attribute := range []string{"n", "d", "b", "dt", "l", "o"} {
		if !named[attribute] {
			t.Errorf("attribute %q with an unreadable value is not reported: %v",
				attribute, report.TypeMismatches)
		}
	}
	// `id` is an identifier and any token reads as one, so it must not be reported.
	for _, mismatch := range report.TypeMismatches {
		if containsStr(mismatch, ".id=") {
			t.Fatalf("an identifier is reported as a type mismatch: %q", mismatch)
		}
	}
}

// The generator's own values read as their declared types, so checking them yields no
// mismatch. This is what caught the generator emitting `[row-1]` for a list and
// `{row-1}` for an object, which are not JSON.
func TestGeneratedValuesReadAsTheirDeclaredTypes(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		Attributes: []DataAttribute{
			{ID: "id", Name: "ID", Type: "identifier", Key: true},
			{ID: "n", Name: "N", Type: "number"},
			{ID: "b", Name: "B", Type: "boolean"},
			{ID: "dt", Name: "DT", Type: "date"},
			{ID: "l", Name: "L", Type: "list"},
			{ID: "o", Name: "O", Type: "object"},
		},
		CompositeKey: []string{"id"},
	}}
	dataset, err := GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := CheckRows(model, dataset)
	if len(report.TypeMismatches) != 0 {
		t.Fatalf("the generator emitted values that do not read as their types: %v",
			report.TypeMismatches)
	}
	// The list and object values must be parseable JSON, which is the specific defect
	// this check found.
	for _, row := range dataset.Rows {
		for _, value := range row.Values {
			if value.Attribute != "l" && value.Attribute != "o" {
				continue
			}
			var anything any
			if err := json.Unmarshal([]byte(value.Value), &anything); err != nil {
				t.Fatalf("%s value %q is not JSON: %v", value.Attribute, value.Value, err)
			}
		}
	}
}

// An empty value is the presence obligation's business, not a type mismatch: a null
// column is absent, not wrongly typed.
func TestRowCheckDoesNotCallAnEmptyValueATypeMismatch(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"orderId"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"},
				{Attribute: "amount", Value: ""},
			}},
		},
	}
	report := CheckRows(model, dataset)
	for _, mismatch := range report.TypeMismatches {
		t.Fatalf("an empty value is reported as a type mismatch: %q", mismatch)
	}
}

// Nullable is stated by the model (the field's presence), so "this column has no value"
// is checkable. Nothing was checking it: a JSON null decoded to the empty string and was
// read as mere absence, so a null in a NON-nullable number column passed unremarked.
func TestRowCheckNamesANullInANonNullableColumn(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		Attributes: []DataAttribute{
			{ID: "id", Name: "ID", Type: "text", Key: true},
			// No Nullable field means non-nullable: the model states it by omission.
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"id"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "row", Index: 0, Values: []GeneratedValue{
				{Attribute: "id", Value: "r-1"},
				{Attribute: "amount", Value: ""}, // a JSON null decoded here
			}},
		},
	}

	report := CheckRows(model, dataset)
	if len(report.NullsInNonNullable) != 1 {
		t.Fatalf("nullsInNonNullable = %v, want [row.amount]", report.NullsInNonNullable)
	}
	if report.NullsInNonNullable[0] != "row.amount" {
		t.Fatalf("nullsInNonNullable[0] = %q", report.NullsInNonNullable[0])
	}
}

// The same absence in a NULLABLE column is by design and must not be reported.
func TestRowCheckDoesNotCallANullInANullableColumnAViolation(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		Attributes: []DataAttribute{
			{ID: "id", Name: "ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number", Nullable: true},
		},
		CompositeKey: []string{"id"},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "row", Index: 0, Values: []GeneratedValue{
				{Attribute: "id", Value: "r-1"},
				{Attribute: "amount", Value: ""},
			}},
		},
	}

	report := CheckRows(model, dataset)
	if len(report.NullsInNonNullable) != 0 {
		t.Fatalf("a nullable column's absence is reported: %v", report.NullsInNonNullable)
	}
}

// Generated values fill every declared column, so the generator's own sets never carry a
// null in a non-nullable column.
func TestGeneratedRowsHaveNoNullsInNonNullableColumns(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		Attributes: []DataAttribute{
			{ID: "id", Name: "ID", Type: "identifier", Key: true},
			{ID: "n", Name: "N", Type: "number"},
			{ID: "b", Name: "B", Type: "boolean"},
			{ID: "opt", Name: "Opt", Type: "text", Nullable: true},
		},
		CompositeKey: []string{"id"},
	}}
	dataset, err := GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := CheckRows(model, dataset)
	if len(report.NullsInNonNullable) != 0 {
		t.Fatalf("the generator's own set carries nulls in non-nullable columns: %v",
			report.NullsInNonNullable)
	}
}

// One entry per (Data element, attribute) however many rows carry the null.
func TestRowCheckDeduplicatesNullsInNonNullable(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		Attributes: []DataAttribute{
			{ID: "id", Name: "ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
		},
		CompositeKey: []string{"id"},
	}}
	rows := []GeneratedRow{
		{DataID: "row", Index: 0, Values: []GeneratedValue{{Attribute: "id", Value: "r-1"}, {Attribute: "amount", Value: ""}}},
		{DataID: "row", Index: 1, Values: []GeneratedValue{{Attribute: "id", Value: "r-2"}, {Attribute: "amount", Value: ""}}},
		{DataID: "row", Index: 2, Values: []GeneratedValue{{Attribute: "id", Value: "r-3"}, {Attribute: "amount", Value: ""}}},
	}
	report := CheckRows(model, GeneratedDataset{SchemaVersion: "hand-written", Rows: rows})
	if len(report.NullsInNonNullable) != 1 {
		t.Fatalf("nullsInNonNullable = %v, want one entry for three rows",
			report.NullsInNonNullable)
	}
}

// "Inspected" has to be true. An element the set carries no rows for was not inspected
// at all, and listing it under InspectedNoKey said otherwise: a model with one
// attribute-bearing element and one bare element put both in this list, although only
// the first had rows. A bare element cannot carry rows at all, so the claim was simply
// false.
func TestRowCheckDoesNotCallAnElementWithNoRowsInspected(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		// Carries a value, so it gets rows and no key.
		{ID: "note", Name: "Note",
			Attributes: []DataAttribute{{ID: "body", Name: "Body", Type: "text"}}},
		// Declares nothing, so the set can carry no rows for it.
		{ID: "tag", Name: "Tag"},
	}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// The generator produced rows for `note` only.
	covered := map[string]bool{}
	for _, row := range dataset.Rows {
		covered[row.DataID] = true
	}
	if !covered["note"] {
		t.Fatalf("the generator produced no rows for `note`, so this fixture cannot exercise the case")
	}
	if covered["tag"] {
		t.Fatalf("the generator produced rows for a bare element, so this fixture is wrong")
	}

	report := CheckRows(model, dataset)
	if len(report.InspectedNoKey) != 1 {
		t.Fatalf("inspectedNoKey = %v, want [note] only", report.InspectedNoKey)
	}
	if report.InspectedNoKey[0] != "note" {
		t.Fatalf("inspectedNoKey[0] = %q, want note", report.InspectedNoKey[0])
	}
}

// An element with no key AND no rows contributes to no count either: it was not inspected
// and states no obligation, so claiming a not-evaluable slot for it would inflate the
// number a reader uses to tell "clean" from "nothing judged".
func TestRowCheckCountsNoNotEvaluableForAnElementWithNoRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "tag", Name: "Tag"}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Rows) != 0 {
		t.Fatalf("the generator produced rows for a bare element")
	}
	report := CheckRows(model, dataset)
	if report.NotEvaluable != 0 {
		t.Fatalf("notEvaluable = %d for a set with no rows at all", report.NotEvaluable)
	}
	if len(report.InspectedNoKey) != 0 {
		t.Fatalf("inspectedNoKey = %v for a set with no rows", report.InspectedNoKey)
	}
}

// The behaviour the fix must preserve: an element WITH rows and no key is still named,
// because it really was inspected and really states no key obligation.
func TestRowCheckStillNamesAnUnkeyedElementThatHasRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "note", Name: "Note",
		Attributes: []DataAttribute{{ID: "body", Name: "Body", Type: "text"}},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := CheckRows(model, dataset)
	if len(report.InspectedNoKey) != 1 || report.InspectedNoKey[0] != "note" {
		t.Fatalf("an unkeyed element with rows is not named: %v", report.InspectedNoKey)
	}
}

// A source can require uniqueness on a column that is not the primary key. Before the
// model could state it, the row check only ever tested the key, so such a constraint was
// unobservable even when the data violated it.
func TestRowCheckJudgesADeclaredUniqueConstraint(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		CompositeKey: []string{"orderId"},
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			// Not the key, but declared unique.
			{ID: "reference", Name: "Reference", Type: "text"},
		},
		UniqueConstraints: []UniqueConstraint{{Attributes: []string{"reference"}}},
	}}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-1"}, {Attribute: "reference", Value: "r-1"}}},
			{DataID: "order", Index: 1, Values: []GeneratedValue{
				{Attribute: "orderId", Value: "o-2"}, {Attribute: "reference", Value: "r-1"}}},
		},
	}

	report := CheckRows(model, dataset)
	// The key is unique, so the key obligation is satisfied...
	for _, finding := range report.Findings {
		if finding.Obligation == ObligationKeyUnique && finding.Verdict != RowVerdictSatisfied {
			t.Fatalf("the key obligation is %q although the keys differ", finding.Verdict)
		}
	}
	// ...but the declared unique constraint is violated, and that has to be reported.
	violated := false
	for _, finding := range report.Findings {
		if finding.Obligation == ObligationUniqueConstraint {
			if finding.Verdict != RowVerdictViolated {
				t.Fatalf("the declared unique constraint is %q, want violated", finding.Verdict)
			}
			violated = true
			if finding.KeyValue == "" {
				t.Fatalf("the violated constraint does not name the repeated value")
			}
		}
	}
	if !violated {
		t.Fatalf("no finding is stated for the declared unique constraint: %+v", report.Findings)
	}
}

// A declared unique constraint the data honours is satisfied, so the check is not
// always-on.
func TestRowCheckSatisfiesAHonouredUniqueConstraint(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		CompositeKey: []string{"orderId"},
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "reference", Name: "Reference", Type: "text"},
		},
		UniqueConstraints: []UniqueConstraint{{Attributes: []string{"reference"}}},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation == ObligationUniqueConstraint &&
			finding.Verdict == RowVerdictViolated {
			t.Fatalf("an honoured unique constraint is reported as violated")
		}
	}
}

// A constraint naming no attribute states nothing to be unique about, so it yields neither
// an obligation nor a finding.
func TestRowCheckIgnoresAUniqueConstraintWithNoAttributes(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		CompositeKey:      []string{"orderId"},
		Attributes:        []DataAttribute{{ID: "orderId", Name: "Order ID", Type: "text", Key: true}},
		UniqueConstraints: []UniqueConstraint{{}},
	}}

	obligations := DiscoverObligations(model)
	for _, obligation := range obligations.Obligations {
		if obligation.Kind == ObligationUniqueConstraint {
			t.Fatalf("an empty constraint yielded an obligation")
		}
	}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation == ObligationUniqueConstraint {
			t.Fatalf("an empty constraint yielded a finding")
		}
	}
}

// A declared reference can only be resolved against the target element's rows. When this
// set carries no parent row, the finding must be not-evaluable rather than satisfied: an
// absent parent set settles nothing, and calling it satisfied would claim the references
// resolve without having looked.
func TestRowCheckCannotJudgeAReferenceWithoutParentRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order", CompositeKey: []string{"order_id"},
			Attributes: []DataAttribute{{ID: "order_id", Name: "Order ID", Type: "text", Key: true}},
			ForeignKeys: []ForeignKeyConstraint{{
				Attributes:       []string{"order_id"},
				TargetDataID:     "customer",
				TargetAttributes: []string{"customer_id"},
			}}},
		{ID: "customer", Name: "Customer", CompositeKey: []string{"customer_id"},
			Attributes: []DataAttribute{{ID: "customer_id", Name: "Customer ID", Type: "text", Key: true}}},
	}
	// Rows for `order` only.
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "order_id", Value: "o-1"}}},
		},
	}

	report := CheckRows(model, dataset)
	seen := false
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationForeignKeyResolves {
			continue
		}
		seen = true
		if finding.Verdict != RowVerdictNotEvaluable {
			t.Fatalf("the reference is %q without parent rows, want not-evaluable", finding.Verdict)
		}
	}
	if !seen {
		t.Fatalf("no finding is stated for the declared reference")
	}
}

// With parent rows present, a child value that has no parent is a violation, and the row
// that carries it is named.
func TestRowCheckFindsADanglingReference(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order", CompositeKey: []string{"order_id"},
			Attributes: []DataAttribute{
				{ID: "order_id", Name: "Order ID", Type: "text", Key: true},
				{ID: "customer_id", Name: "Customer ID", Type: "text"},
			},
			ForeignKeys: []ForeignKeyConstraint{{
				Attributes:       []string{"customer_id"},
				TargetDataID:     "customer",
				TargetAttributes: []string{"customer_id"},
			}}},
		{ID: "customer", Name: "Customer", CompositeKey: []string{"customer_id"},
			Attributes: []DataAttribute{{ID: "customer_id", Name: "Customer ID", Type: "text", Key: true}}},
	}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customer_id", Value: "c-1"}}},
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "order_id", Value: "o-1"},
				{Attribute: "customer_id", Value: "c-1"}}},
			// No customer c-9 exists.
			{DataID: "order", Index: 1, Values: []GeneratedValue{
				{Attribute: "order_id", Value: "o-2"},
				{Attribute: "customer_id", Value: "c-9"}}},
		},
	}

	report := CheckRows(model, dataset)
	seen := false
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationForeignKeyResolves {
			continue
		}
		seen = true
		if finding.Verdict != RowVerdictViolated {
			t.Fatalf("the dangling reference is %q, want violated", finding.Verdict)
		}
		if len(finding.Rows) != 1 || finding.Rows[0] != 1 {
			t.Fatalf("the violated rows are %v, want [1]", finding.Rows)
		}
		if finding.KeyValue == "" {
			t.Fatalf("the violation does not name the unresolved value")
		}
	}
	if !seen {
		t.Fatalf("no finding is stated for the declared reference")
	}
}

// A reference every row satisfies is satisfied, so the check is not always-on.
func TestRowCheckSatisfiesAResolvedReference(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "order", Name: "Order", CompositeKey: []string{"order_id"},
			Attributes: []DataAttribute{
				{ID: "order_id", Name: "Order ID", Type: "text", Key: true},
				{ID: "customer_id", Name: "Customer ID", Type: "text"},
			},
			ForeignKeys: []ForeignKeyConstraint{{
				Attributes:       []string{"customer_id"},
				TargetDataID:     "customer",
				TargetAttributes: []string{"customer_id"},
			}}},
		{ID: "customer", Name: "Customer", CompositeKey: []string{"customer_id"},
			Attributes: []DataAttribute{{ID: "customer_id", Name: "Customer ID", Type: "text", Key: true}}},
	}
	dataset := GeneratedDataset{
		SchemaVersion: "hand-written",
		Rows: []GeneratedRow{
			{DataID: "customer", Index: 0, Values: []GeneratedValue{
				{Attribute: "customer_id", Value: "c-1"}}},
			{DataID: "order", Index: 0, Values: []GeneratedValue{
				{Attribute: "order_id", Value: "o-1"},
				{Attribute: "customer_id", Value: "c-1"}}},
		},
	}
	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation == ObligationForeignKeyResolves &&
			finding.Verdict != RowVerdictSatisfied {
			t.Fatalf("a resolved reference is %q, want satisfied", finding.Verdict)
		}
	}
}
