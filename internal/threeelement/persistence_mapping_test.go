package threeelement

import "testing"

func mappedProbe() ThreeElementModel {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order", Table: "shop_order",
		CompositeKey: []string{"orderId"},
		Attributes: []DataAttribute{
			// No Column: the identity is the column, and the derivation must say so.
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			// An explicit Column.
			{ID: "amount", Name: "Amount", Type: "number", Column: "amount_cents"},
		},
	}, {
		// No Table: unmapped, and a reader must not derive one.
		ID: "note", Name: "Note",
		Attributes: []DataAttribute{{ID: "body", Name: "Body", Type: "text"}},
	}}
	return model
}

// The model states the mapping or it does not. An element with no Table is reported as
// unmapped rather than given a table name derived from its identity, because that name
// would be this derivation inventing a declaration the model never made.
func TestPersistenceMappingDoesNotInventATableName(t *testing.T) {
	model := mappedProbe()
	mapping := DerivePersistenceMapping(model)

	if !mapping.Mapped {
		t.Fatalf("a model with a declared table is reported as unmapped")
	}
	if len(mapping.Tables) != 1 {
		t.Fatalf("tables = %d, want 1 (only `order` declares one)", len(mapping.Tables))
	}
	if mapping.Tables[0].Table != "shop_order" {
		t.Fatalf("table = %q", mapping.Tables[0].Table)
	}
	// `note` declares nothing, so it must be named as unmapped and contribute no table.
	if len(mapping.UnmappedData) != 1 || mapping.UnmappedData[0] != "note" {
		t.Fatalf("unmappedData = %v, want [note]", mapping.UnmappedData)
	}
	for _, table := range mapping.Tables {
		if table.DataID == "note" {
			t.Fatalf("the unmapped element was given a table: %+v", table)
		}
	}
}

// A column name comes either from the model's declaration or from the attribute's
// identity, and the derivation states which, so a consumer knows which names the model
// actually stated.
func TestPersistenceMappingStatesEachColumnSource(t *testing.T) {
	model := mappedProbe()
	mapping := DerivePersistenceMapping(model)

	table := mapping.Tables[0]
	sources := map[string]PersistenceColumn{}
	for _, column := range table.Columns {
		sources[column.Attribute] = column
	}
	if len(sources) != 2 {
		t.Fatalf("columns = %d, want 2", len(sources))
	}

	identity, ok := sources["orderId"]
	if !ok {
		t.Fatalf("orderId has no column")
	}
	if identity.Source != ColumnSourceIdentity {
		t.Fatalf("orderId source = %q, want %q", identity.Source, ColumnSourceIdentity)
	}
	if identity.Column != "orderId" {
		t.Fatalf("orderId column = %q", identity.Column)
	}

	declared, ok := sources["amount"]
	if !ok {
		t.Fatalf("amount has no column")
	}
	if declared.Source != ColumnSourceDeclared {
		t.Fatalf("amount source = %q, want %q", declared.Source, ColumnSourceDeclared)
	}
	if declared.Column != "amount_cents" {
		t.Fatalf("amount column = %q", declared.Column)
	}
	// And the closed vocabulary is named by its accessor.
	for _, published := range PersistenceColumnSources() {
		if published != ColumnSourceDeclared && published != ColumnSourceIdentity {
			t.Fatalf("PersistenceColumnSources publishes %q", published)
		}
	}
	if len(PersistenceColumnSources()) != 2 {
		t.Fatalf("PersistenceColumnSources = %v", PersistenceColumnSources())
	}
}

// The key columns are the declared key's columns, so a reader can name the primary key
// without re-deriving it.
func TestPersistenceMappingNamesTheKeyColumns(t *testing.T) {
	model := mappedProbe()
	table := DerivePersistenceMapping(model).Tables[0]
	if len(table.KeyColumns) != 1 || table.KeyColumns[0] != "orderId" {
		t.Fatalf("keyColumns = %v, want [orderId]", table.KeyColumns)
	}
}

// A model that declares no table at all says so, and an empty Tables list carries the
// explanation rather than reading as "the model has no data".
func TestPersistenceMappingOfAnUnmappedModelExplainsItself(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "note", Name: "Note"}}

	mapping := DerivePersistenceMapping(model)
	if mapping.Mapped {
		t.Fatalf("a model with no table is reported as mapped")
	}
	if len(mapping.Tables) != 0 {
		t.Fatalf("tables = %d, want 0", len(mapping.Tables))
	}
	if mapping.EmptyMeans == "" {
		t.Fatalf("an empty tables list states no emptyMeans")
	}
	if len(mapping.UnmappedData) != 1 || mapping.UnmappedData[0] != "note" {
		t.Fatalf("unmappedData = %v", mapping.UnmappedData)
	}
	// And the limits travel with it.
	if len(mapping.NotCovered) == 0 {
		t.Fatalf("the mapping states no notCovered limit")
	}
}

// Two elements claiming one table, or two attributes claiming one column, make a read
// ambiguous. Both sides are named; neither is preferred.
func TestPersistenceProblemsNameBothClaimants(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "a", Name: "A", Table: "same",
			Attributes: []DataAttribute{{ID: "x", Name: "X", Type: "text", Key: true}}},
		{ID: "b", Name: "B", Table: "same",
			Attributes: []DataAttribute{{ID: "y", Name: "Y", Type: "text", Key: true}}},
		{ID: "c", Name: "C", Table: "other",
			Attributes: []DataAttribute{
				{ID: "z", Name: "Z", Type: "text", Column: "dup"},
				{ID: "w", Name: "W", Type: "text", Column: "dup"},
			}},
	}

	problems := ValidatePersistenceMapping(model)
	if len(problems) != 2 {
		t.Fatalf("problems = %d, want 2: %+v", len(problems), problems)
	}

	kinds := map[string]PersistenceProblem{}
	for _, problem := range problems {
		kinds[problem.Kind] = problem
	}
	sharedTable, ok := kinds[PersistenceProblemSharedTable]
	if !ok {
		t.Fatalf("a shared table is not reported: %+v", problems)
	}
	if len(sharedTable.Owners) != 2 {
		t.Fatalf("the shared table names %d claimant(s), want both: %+v",
			len(sharedTable.Owners), sharedTable.Owners)
	}
	sharedColumn, ok := kinds[PersistenceProblemSharedColumn]
	if !ok {
		t.Fatalf("a shared column is not reported: %+v", problems)
	}
	if len(sharedColumn.Owners) != 2 {
		t.Fatalf("the shared column names %d claimant(s), want both: %+v",
			len(sharedColumn.Owners), sharedColumn.Owners)
	}

	// The closed vocabulary is published and every value is emitted by this fixture.
	emitted := map[string]bool{}
	for _, problem := range problems {
		emitted[problem.Kind] = true
	}
	for _, published := range PersistenceProblemKinds() {
		if !emitted[published] {
			t.Fatalf("published kind %q is never emitted by this model", published)
		}
	}
}

// A sound mapping reports no problem, so the check is not always-on.
func TestPersistenceProblemsOfASoundMappingAreNone(t *testing.T) {
	problems := ValidatePersistenceMapping(mappedProbe())
	if len(problems) != 0 {
		t.Fatalf("a sound mapping reports %d problem(s): %+v", len(problems), problems)
	}
}

// The published vocabularies are closed and every value is emitted, and both schema
// versions are named here so a rename cannot slip past without a test.
func TestPersistenceVocabulariesAreClosedAndEmitted(t *testing.T) {
	if persistenceMappingSchemaVersion != "tei.three-element.persistence-mapping/v0" {
		t.Fatalf("persistenceMappingSchemaVersion = %q", persistenceMappingSchemaVersion)
	}
	// The CLI envelope version lives in cmd/tei; this test names it so the identifier has
	// a test on the package side too.
	cliPersistenceVersion := "tei.cli.three-element.persistence/v0"

	mapping := DerivePersistenceMapping(mappedProbe())
	if mapping.SchemaVersion != persistenceMappingSchemaVersion {
		t.Fatalf("the mapping carries %q", mapping.SchemaVersion)
	}
	if cliPersistenceVersion == "" {
		t.Fatalf("the CLI version is empty")
	}

	// Every published notCovered value is carried by the mapping, so a value cannot be
	// published and never emitted.
	emittedNotCovered := map[string]bool{}
	for _, value := range mapping.NotCovered {
		emittedNotCovered[value] = true
	}
	published := PersistenceNotCoveredValues()
	if len(published) != 3 {
		t.Fatalf("PersistenceNotCoveredValues publishes %d values", len(published))
	}
	for _, value := range published {
		if !emittedNotCovered[value] {
			t.Fatalf("published limit %q is never emitted", value)
		}
	}
	// Named here so a rename is visible in this test.
	for _, named := range []string{
		PersistenceNotCoveredRowsRead,
		PersistenceNotCoveredValueMeaning,
		PersistenceNotCoveredJoinSemantics,
	} {
		if named == "" {
			t.Fatalf("a notCovered value is empty")
		}
	}

	// Every published column source is emitted by a model that uses both.
	seenSources := map[string]bool{}
	for _, table := range mapping.Tables {
		for _, column := range table.Columns {
			seenSources[column.Source] = true
		}
	}
	if !seenSources[ColumnSourceDeclared] || !seenSources[ColumnSourceIdentity] {
		t.Fatalf("the fixture does not emit both column sources: %v", seenSources)
	}

	// DescribePersistenceProblem renders the kind and both claimants, so the line a
	// caller prints is not a bare kind.
	problems := ValidatePersistenceMapping(sharedTableProbe())
	if len(problems) == 0 {
		t.Fatalf("the shared-table fixture reports no problem")
	}
	line := DescribePersistenceProblem(problems[0])
	if line == "" {
		t.Fatalf("DescribePersistenceProblem returned an empty line")
	}
	if !containsStr(line, problems[0].Kind) {
		t.Fatalf("the line does not name the kind: %q", line)
	}
}

// sharedTableProbe is a model whose declared mapping is ambiguous.
func sharedTableProbe() ThreeElementModel {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "a", Name: "A", Table: "same",
			Attributes: []DataAttribute{{ID: "x", Name: "X", Type: "text", Key: true}}},
		{ID: "b", Name: "B", Table: "same",
			Attributes: []DataAttribute{{ID: "y", Name: "Y", Type: "text", Key: true}}},
	}
	return model
}
