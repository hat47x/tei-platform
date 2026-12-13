package targetgen

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/environment"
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
	filled := map[core.CanonicalID]bool{}
	for _, column := range r.Columns {
		filled[column.Attribute] = true
	}
	for attribute := range needed {
		if !filled[attribute] {
			return false
		}
	}
	return true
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
	}
	for _, readers := range r.readers {
		for _, reader := range readers {
			if reader.ID != readerID {
				continue
			}
			if !reader.fillsAll(needed) {
				return Reader{}, fmt.Errorf("the named reader %s does not fill every Attribute the selected Rules read",
					readerID)
			}
			return reader, nil
		}
	}
	return Reader{}, fmt.Errorf("the named reader %s is not declared by this Workspace", readerID)
}
