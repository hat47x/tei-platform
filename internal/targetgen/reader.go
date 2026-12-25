package targetgen

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/workspace"
)

// Reader is one declared way to read rows for a Rule's Attribute: the SQL the
// Workspace names, the parameters that SQL takes, and how each result column
// maps onto an Attribute.
//
// It is what the generator needs to emit a reader instead of asking the caller
// for a JSON record. The Workspace already declares all of it — the SQL file,
// the input names, and the column-to-Attribute mapping — so the generator does
// not parse SQL or guess the mapping.
type Reader struct {
	// ID names the realization: <contract>/<query>, which is the identity the
	// Workspace's diagnostics use too.
	ID string
	// Database is the Database definition the query belongs to.
	Database core.CanonicalID
	// Contract is the Database Contract the query is declared on.
	Contract core.CanonicalID
	// Query is the Contract Query name.
	Query string
	// Provider is the database provider the SQL targets.
	Provider environment.DatabaseProvider
	// Source is the SQL text itself, read from the Workspace file the
	// realization names.
	Source string
	// Inputs are the SQL's parameters and the Contract Query input each one
	// carries.
	Inputs []ReaderInput
	// Columns are the result columns and the Attribute each one holds.
	Columns []ReaderColumn
	// Coverage is the relation-coverage qualification the generator resolved
	// for this reader, when the Workspace declares a header-detail binding that
	// covers a relation and the declared SQL is matched to its storage. A nil
	// value means the reader cannot qualify its read, and the generated program
	// reports partial for every request.
	Coverage *ReaderCoverage
	// KeyAttributes are the Attributes the persistence mapping of the Query's
	// result Data names as identifying a row, when this read fills every one of
	// them. The key is shown for a list read too, not only for a header-detail
	// relation: the display position never identifies the entity. It is empty
	// when the Query's result Data has no usable mapping or key.
	KeyAttributes []core.CanonicalID
	// Guard is set on a detail reader when a declared operation must compare the
	// detail set this reader shows.
	Guard *DetailGuardRead
}

// ReaderCoverage is what generation resolved about whether this reader returns
// every row of its relation. The decision comes from internal/driver, the
// same authority the product CLI uses; the physical facts are what the
// generated program re-checks in the read transaction.
type ReaderCoverage struct {
	// Relation is the Relation whose rows this qualification is about.
	Relation core.CanonicalID
	// Declared is what the header-detail binding states.
	Declared string
	// Complete is true only when the declared SQL was matched to the relation's
	// storage by the shared qualifier.
	Complete bool
	// Status is the three-valued coverage the shared qualifier reported:
	// "complete", "partial", or "unestablished". `tei view` reports the same
	// word for the same workspace, and the generated application must not turn
	// "nothing could be established" into "a part was read".
	Status string
	// Basis says, when Complete, which definitions the SQL was matched against.
	Basis string
	// Reason says, when not Complete, the first condition that failed.
	Reason string
	// PhysicalSchema and PhysicalTable are the qualified table the read is
	// expected to come from.
	PhysicalSchema string
	PhysicalTable  string
	// DeclaredColumns are the persistence columns the table must hold.
	DeclaredColumns []string
	// HeaderParameters names, when Complete, the SQL parameter each header
	// Attribute fills.
	HeaderParameters map[core.CanonicalID]string
}

// ReaderInput is one parameter the SQL takes and the input that fills it.
type ReaderInput struct {
	// Input is the Contract Query input name.
	Input string
	// Parameter is the placeholder the SQL uses for it.
	Parameter string
	// Nullable says the input may be absent, in which case the parameter is
	// bound to SQL NULL rather than refused.
	Nullable bool
	// Initial optionally names the environment Settings from which the screen
	// derives the input's initial date. It is (#6070) bound
	// explicitly from an application browse Filter to this screen; it changes
	// only the value shown in the unsearched GET form.
	Initial *application.FilterInitial
}

// ReaderColumn is one result column and the Attribute it holds.
type ReaderColumn struct {
	// Column is the raw result column name the SQL returns.
	Column string
	// Attribute is the semantic Attribute the column carries.
	Attribute core.CanonicalID
}

// Attributes returns the Attributes this reader fills, sorted.
func (r Reader) Attributes() []core.CanonicalID {
	out := make([]core.CanonicalID, 0, len(r.Columns))
	for _, column := range r.Columns {
		out = append(out, column.Attribute)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// resolveReaders reads the Workspace's declared Contract Query SQL realizations.
//
// Only PostgreSQL realizations are kept: the generated application opens a
// PostgreSQL connection, and a realization for another provider would be a
// reader the application cannot run. A realization that names no SQL, no
// columns, or a column whose Attribute no Rule or type is declared for is
// refused rather than emitted: a reader that cannot fill an Attribute would
// make every Rule that reads it undecided without saying why.
func resolveReaders(loaded workspace.Result) ([]Reader, error) {
	var readers []Reader
	nativeTargets := map[string]string{}
	for _, realization := range loaded.World.ContractQuerySQLRealizations {
		if realization.Provider != environment.ProviderPostgres {
			continue
		}
		if !realization.Target.Valid() {
			return nil, fmt.Errorf("a Contract Query SQL realization names no database, contract or query")
		}
		if strings.TrimSpace(realization.Source) == "" {
			return nil, fmt.Errorf("%s names no SQL", realization.Identity())
		}
		if len(realization.ResultColumns) == 0 {
			return nil, fmt.Errorf("%s maps no result column to an Attribute; a reader with no columns fills nothing",
				realization.Identity())
		}
		reader := Reader{
			ID:       realization.Identity(),
			Database: realization.Target.Database,
			Contract: realization.Target.Contract,
			Query:    string(realization.Target.Query),
			Provider: realization.Provider,
			Source:   realization.Source,
		}
		for _, input := range realization.Inputs {
			if string(input.Input) == "" || strings.TrimSpace(input.Parameter) == "" {
				return nil, fmt.Errorf("%s declares an input with no name or no parameter", realization.Identity())
			}
			reader.Inputs = append(reader.Inputs, ReaderInput{
				Input:     string(input.Input),
				Parameter: input.Parameter,
				Nullable:  input.Nullable,
			})
		}
		for _, column := range realization.ResultColumns {
			if strings.TrimSpace(column.Column) == "" || column.Attribute == "" {
				return nil, fmt.Errorf("%s maps a column with no name or no Attribute", realization.Identity())
			}
			reader.Columns = append(reader.Columns, ReaderColumn{
				Column:    column.Column,
				Attribute: column.Attribute,
			})
		}
		sort.Slice(reader.Columns, func(i, j int) bool {
			return reader.Columns[i].Attribute < reader.Columns[j].Attribute
		})
		reader.Coverage = resolveReaderCoverage(loaded, realization)
		// The key comes from the Query's result Data, so a list Query that has
		// no header-detail binding still shows the business key beside the
		// display position. The mapping and the read columns decide whether a
		// key is usable; the coverage verdict does not.
		if resultData := contractQueryResultData(loaded, realization.Target); resultData != "" {
			reader.KeyAttributes = readerKeyAttributes(loaded, realization.Target.Database, resultData,
				realization.ResultColumns)
		}
		readers = append(readers, reader)
		nativeTargets[realization.Target.Identity()] = realization.Identity()
	}
	// A generated application has no executor Binding and no execution-form
	// switch: it reads through the native SQL it was generated from. A Binding
	// that selects a callable form for the same target would make the same
	// declaration behave differently on TEI and on the generated application
	// (ADR-0049: the generated artifact runs without TEI), so generation stops
	// and names the binding instead of emitting a reader that disagrees with
	// the composed executor. A target whose Binding names a callable form but
	// has no native realization keeps today's behaviour: no reader is emitted.
	for _, binding := range loaded.World.ContractQueryExecutorBindings {
		if !binding.EffectiveForm().Callable() {
			continue
		}
		if sqlRealization, conflicts := nativeTargets[binding.Target.Identity()]; conflicts {
			return nil, fmt.Errorf(
				"executor binding %s selects form %s for target %s, whose native SQL realization %s a generated application would read instead; a generated artifact has no execution-form switch, so generation stops rather than emitting a reader that disagrees with the composed executor",
				binding.Identity(), binding.EffectiveForm(), binding.Target.Identity(), sqlRealization)
		}
	}
	sort.Slice(readers, func(i, j int) bool { return readers[i].ID < readers[j].ID })
	return readers, nil
}

// readerKeyAttributes names the Attributes the persistence mapping uses to
// identify a row of targetData in the given database.
//
// A row's identity does not depend on whether this read covers the whole
// relation: a filtered read is exactly where a person most needs the key, because
// the list is already known to be incomplete and the display position cannot
// stand in for the entity. The key columns are therefore read from the mapping
// before the coverage verdict can return.
//
// A key is usable only when the mapping is declared once, has a physical table,
// names a non-empty key, and this read fills every Attribute that key is made of.
// A part of a composite key identifies nothing, so it is not shown as one, and an
// Attribute the read did not fetch is never invented.
func readerKeyAttributes(loaded workspace.Result, database core.CanonicalID, targetData core.CanonicalID, columns []query.ResultColumnMapping) []core.CanonicalID {
	var mapping *persistence.Mapping
	for i := range loaded.World.Persistence {
		candidate := &loaded.World.Persistence[i]
		if candidate.Database != database || candidate.SemanticData != targetData {
			continue
		}
		if mapping != nil {
			return nil
		}
		mapping = candidate
	}
	if mapping == nil || mapping.Table == "" || len(mapping.PrimaryKey) == 0 {
		return nil
	}
	fills := map[core.CanonicalID]bool{}
	for _, column := range columns {
		if column.Attribute != "" {
			fills[column.Attribute] = true
		}
	}
	for _, key := range mapping.PrimaryKey {
		if !fills[key] {
			return nil
		}
	}
	return append([]core.CanonicalID(nil), mapping.PrimaryKey...)
}

// contractQueryResultData returns the Semantic Data a Contract Query declares
// as its result. A list Query reads that Data just as a detail Query does, so
// it is the Data whose persistence key identifies the returned rows.
func contractQueryResultData(loaded workspace.Result, target realization.ContractQueryTarget) core.CanonicalID {
	for _, database := range loaded.World.Databases {
		if database.ID != target.Database {
			continue
		}
		for _, contract := range database.Contracts {
			if contract.ID != target.Contract {
				continue
			}
			for _, query := range contract.Queries {
				if query.Name == string(target.Query) {
					return query.Result
				}
			}
		}
	}
	return ""
}

// resolveReaderCoverage resolves what the Workspace says about whether this
// reader returns every row of its header-detail relation, using the shared
// qualifier in internal/driver. It returns nil when the Workspace declares no
// header-detail binding for the reader's Contract Query target: there is then
// nothing to qualify and the generated program reports partial.
func resolveReaderCoverage(loaded workspace.Result, sqlReading realization.ContractQuerySQLRealization) *ReaderCoverage {
	var binding *realization.HeaderDetailContractQueryBinding
	matches := 0
	for i := range loaded.World.HeaderDetailContractQueryBindings {
		candidate := &loaded.World.HeaderDetailContractQueryBindings[i]
		if candidate.Target.Identity() != sqlReading.Target.Identity() {
			continue
		}
		matches++
		if matches > 1 {
			return &ReaderCoverage{Reason: "more than one header-detail binding names this Contract Query target"}
		}
		binding = candidate
	}
	if binding == nil {
		return nil
	}
	var relation core.CanonicalID
	patternFound := false
	for _, app := range loaded.World.Applications {
		for _, pattern := range app.Patterns {
			if pattern.ID != binding.Pattern {
				continue
			}
			patternFound = true
			relation = pattern.Relation
		}
	}
	if !patternFound || relation == "" {
		return &ReaderCoverage{Declared: string(binding.CoversRelation),
			Reason: fmt.Sprintf("the header-detail Pattern %s names no Relation", binding.Pattern)}
	}
	var targetData core.CanonicalID
	relationFound := false
	for _, namespace := range loaded.World.Semantics {
		for _, data := range namespace.Data {
			for _, rel := range data.Relations {
				if rel.ID == relation {
					targetData = rel.Target
					relationFound = true
				}
			}
		}
	}
	if !relationFound {
		return &ReaderCoverage{Relation: relation, Declared: string(binding.CoversRelation),
			Reason: fmt.Sprintf("the Relation %s is not declared by any Data", relation)}
	}
	qualification := driver.Qualify(*binding, relation, targetData, sqlReading.Provider,
		loaded.World.ContractQuerySQLRealizations, loaded.World.Persistence)
	out := &ReaderCoverage{
		Relation: relation,
		Declared: qualification.Declared,
		Complete: qualification.Complete,
		Status:   string(qualification.Coverage),
		Basis:    qualification.Basis,
		Reason:   qualification.Reason,
	}
	if out.Status == "" {
		out.Status = "partial"
	}
	if qualification.Complete {
		out.Status = "complete"
	}
	if !qualification.Complete {
		return out
	}
	var mapping *persistence.Mapping
	for i := range loaded.World.Persistence {
		candidate := &loaded.World.Persistence[i]
		if candidate.Database != binding.Target.Database || candidate.SemanticData != targetData {
			continue
		}
		if mapping != nil {
			out.Complete, out.Basis = false, ""
			out.Reason = fmt.Sprintf("database %s declares more than one persistence mapping of %s", binding.Target.Database, targetData)
			return out
		}
		mapping = candidate
	}
	if mapping == nil || mapping.Table == "" {
		out.Complete, out.Basis = false, ""
		out.Reason = fmt.Sprintf("database %s declares no persistence table for %s", binding.Target.Database, targetData)
		return out
	}
	schema, table, qualified := strings.Cut(mapping.Table, ".")
	if !qualified || schema == "" || table == "" || strings.Contains(table, ".") {
		out.Complete, out.Basis = false, ""
		out.Reason = "the persistence table needs an unambiguous schema-qualified name"
		return out
	}
	out.PhysicalSchema, out.PhysicalTable = schema, table
	out.HeaderParameters = map[core.CanonicalID]string{}
	for _, bound := range binding.Inputs {
		for _, input := range sqlReading.Inputs {
			if input.Input == bound.Input {
				out.HeaderParameters[bound.SourceAttribute] = input.Parameter
			}
		}
	}
	for _, column := range mapping.Columns {
		if column.Column != "" {
			out.DeclaredColumns = append(out.DeclaredColumns, column.Column)
		}
	}
	return out
}

// DeclaredReaders returns the PostgreSQL readers the Workspace declares. It is
// the resolution a generation uses, exported so a caller can ask what a
// Workspace offers without generating anything.
func DeclaredReaders(loaded workspace.Result) ([]Reader, error) {
	return resolveReaders(loaded)
}

// ReaderForRules chooses the reader that fills the Attributes the given Rules
// read, and refuses when no single reader fills all of them.
//
// A Rule whose Attribute no reader fills is refused rather than generated
// against an empty record: an application that reads a real table and cannot
// get the value a Rule asks about would answer "undecided" for every row and
// say nothing about why.
func ReaderForRules(root string, ruleIDs []string) (Reader, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return Reader{}, fmt.Errorf("load the Workspace: %w", err)
	}
	resources, err := Resolve(loaded)
	if err != nil {
		return Reader{}, err
	}
	chosen, _, _, err := resources.Select(Options{Rules: ruleIDs})
	if err != nil {
		return Reader{}, err
	}
	return resources.ChooseReader(chosen)
}

// ChooseReader picks the one reader that fills every Attribute the selected
// Rules read.
func (r Resources) ChooseReader(rules []Rule) (Reader, error) {
	if len(rules) == 0 {
		return Reader{}, fmt.Errorf("no Rule was selected, so there is nothing for a reader to fill")
	}
	needed := map[core.CanonicalID]bool{}
	for _, rule := range rules {
		needed[core.CanonicalID(rule.Attribute)] = true
		if rule.HighAttribute != "" {
			needed[core.CanonicalID(rule.HighAttribute)] = true
		}
		if rule.LimitAttribute != "" {
			needed[core.CanonicalID(rule.LimitAttribute)] = true
		}
		if rule.FloorAttribute != "" {
			needed[core.CanonicalID(rule.FloorAttribute)] = true
		}
		if rule.ComparedAttribute != "" {
			needed[core.CanonicalID(rule.ComparedAttribute)] = true
		}
		if rule.OverlapStart != "" {
			needed[core.CanonicalID(rule.OverlapStart)] = true
		}
		if rule.OverlapEnd != "" {
			needed[core.CanonicalID(rule.OverlapEnd)] = true
		}
		if rule.OverlapGroup != "" {
			needed[core.CanonicalID(rule.OverlapGroup)] = true
		}
		if rule.LimitColumn != "" {
			needed[core.CanonicalID(rule.LimitColumn)] = true
		}
	}
	var candidates []Reader
	seen := map[string]bool{}
	for attribute := range needed {
		for _, reader := range r.readers[attribute] {
			if seen[reader.ID] {
				continue
			}
			if reader.fillsAll(needed) {
				seen[reader.ID] = true
				candidates = append(candidates, reader)
			}
		}
	}
	switch len(candidates) {
	case 0:
		var missing []string
		for attribute := range needed {
			if len(r.readers[attribute]) == 0 {
				missing = append(missing, string(attribute))
			}
		}
		sort.Strings(missing)
		return Reader{}, fmt.Errorf("no declared reader fills every Attribute the selected Rules read; these have no reader: %s",
			strings.Join(missing, ", "))
	case 1:
		return candidates[0], nil
	default:
		var ids []string
		for _, reader := range candidates {
			ids = append(ids, reader.ID)
		}
		sort.Strings(ids)
		return Reader{}, fmt.Errorf("more than one declared reader fills these Rules: %s; name one",
			strings.Join(ids, ", "))
	}
}

// fillsAll reports whether this reader maps a column for every needed
// Attribute.
func (r Reader) fillsAll(needed map[core.CanonicalID]bool) bool {
	filled := r.filledAttributes()
	for attribute := range needed {
		if !filled[attribute] {
			return false
		}
	}
	return true
}

// filledAttributes indexes the mapped columns once per coverage check, so
// checking multiple required attributes does not rescan every result column.
func (r Reader) filledAttributes() map[core.CanonicalID]bool {
	filled := map[core.CanonicalID]bool{}
	for _, column := range r.Columns {
		filled[column.Attribute] = true
	}
	return filled
}

// unfilledAttributes names the needed Attributes this reader does not map a
// column for, in a stable order. A refusal that names them tells the author
// which Query to fix; one that does not leaves them to guess.
func (r Reader) unfilledAttributes(needed map[core.CanonicalID]bool) []string {
	filled := r.filledAttributes()
	var missing []string
	for attribute := range needed {
		if !filled[attribute] {
			missing = append(missing, string(attribute))
		}
	}
	sort.Strings(missing)
	return missing
}

// ReaderByID chooses the named reader, refusing when it is not declared or
// does not fill every Attribute the selected Rules read.
func ReaderByID(root string, ruleIDs []string, readerID string) (Reader, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return Reader{}, fmt.Errorf("load the Workspace: %w", err)
	}
	resources, err := Resolve(loaded)
	if err != nil {
		return Reader{}, err
	}
	chosen, _, _, err := resources.Select(Options{Rules: ruleIDs})
	if err != nil {
		return Reader{}, err
	}
	return resources.ChooseNamedReader(chosen, readerID)
}

// ChooseNamedReader returns the named reader after checking that it fills
// every Attribute the selected Rules read.
func (r Resources) ChooseNamedReader(rules []Rule, readerID string) (Reader, error) {
	if readerID == "" {
		return Reader{}, fmt.Errorf("no reader was named")
	}
	needed := map[core.CanonicalID]bool{}
	for _, rule := range rules {
		needed[core.CanonicalID(rule.Attribute)] = true
		if rule.HighAttribute != "" {
			needed[core.CanonicalID(rule.HighAttribute)] = true
		}
		if rule.LimitAttribute != "" {
			needed[core.CanonicalID(rule.LimitAttribute)] = true
		}
		if rule.FloorAttribute != "" {
			needed[core.CanonicalID(rule.FloorAttribute)] = true
		}
		if rule.ComparedAttribute != "" {
			needed[core.CanonicalID(rule.ComparedAttribute)] = true
		}
		if rule.OverlapStart != "" {
			needed[core.CanonicalID(rule.OverlapStart)] = true
		}
		if rule.OverlapEnd != "" {
			needed[core.CanonicalID(rule.OverlapEnd)] = true
		}
		if rule.OverlapGroup != "" {
			needed[core.CanonicalID(rule.OverlapGroup)] = true
		}
		if rule.LimitColumn != "" {
			needed[core.CanonicalID(rule.LimitColumn)] = true
		}
	}
	for _, readers := range r.readers {
		for _, reader := range readers {
			if reader.ID != readerID {
				continue
			}
			if missing := reader.unfilledAttributes(needed); len(missing) != 0 {
				return Reader{}, fmt.Errorf("the named reader %s does not fill every Attribute the selected Rules read: %s",
					readerID, strings.Join(missing, ", "))
			}
			return reader, nil
		}
	}
	return Reader{}, readerNotDeclared(r, readerID)
}
