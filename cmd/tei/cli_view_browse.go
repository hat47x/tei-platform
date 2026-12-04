package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/driver/validationread"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// browseRead is the read-only runtime result of `tei view -environment` for a
// browse Pattern.
//
// It is deliberately not destinationRead. A browse Query is an Application
// Query whose author may put a search condition, a page size or an ORDER BY in
// the SQL; the rows it returns are the rows the Query asked for, not "every row
// of a Relation for one header record". Reusing the header-detail type would
// have let a reader take `coverage: complete` from a declaration this read
// never made.
//
// Coverage is always partial here, and the report says why. A browse read does
// not compare the Query's WHERE or LIMIT with the relation's persistence
// mapping, so it cannot say it saw every row. Relation-wide rules are not asked
// at all: answering them over the returned page would read as an answer about
// the relation.
type browseRead struct {
	Application     core.CanonicalID             `json:"application"`
	Pattern         core.CanonicalID             `json:"pattern"`
	Environment     core.CanonicalID             `json:"environment"`
	Query           core.CanonicalID             `json:"query"`
	Data            core.CanonicalID             `json:"data"`
	Relation        core.CanonicalID             `json:"relation"`
	KeyAttributes   []core.CanonicalID           `json:"keyAttributes"`
	Coverage        string                       `json:"coverage"`
	CoverageWhy     string                       `json:"coverageWhy"`
	Rows            []destinationRow             `json:"rows"`
	PerRow          map[string]map[string]string `json:"perRow"`
	PerRowUndecided map[string]map[string]string `json:"perRowUndecided,omitempty"`
	// NotAsked names the rules this read refused to ask, with the reason. A
	// rule about every row of a relation over a page of rows would answer
	// about the page.
	NotAsked map[string]string `json:"notAsked,omitempty"`
}

// readBrowseRows runs one browse Pattern's Application Query against the
// PostgreSQL instance the Environment binds, and answers the row-scoped rules
// the Application uses.
//
// It reads the Query the Workspace authored, through the Environment binding,
// inside a server-enforced read-only transaction. It reconstructs no query and
// no mapping: driver.ExecuteBrowseQuery applies only the Query's declared
// result mapping.
//
// Refusals that need no database happen before the connection is opened: a
// Pattern that is not browse, an -input the Query does not declare or cannot
// bind, an Environment that does not bind the datatsource, and a rule whose
// operator implementation the binary does not carry.
func readBrowseRows(
	world ir.World,
	appID, patternID, envID core.CanonicalID,
	inputs map[string]string,
	selections []validationeval.ImplementationSelection,
) (browseRead, error) {
	resolver := driver.NewResolver(world)
	resolved, err := resolver.ResolvePattern(appID, patternID)
	if err != nil {
		return browseRead{}, err
	}
	if resolved.Query == nil {
		return browseRead{}, fmt.Errorf("browse Pattern %s has no resolved Query", patternID)
	}
	values, err := browseQueryInputValues(world, *resolved.Query, inputs)
	if err != nil {
		return browseRead{}, fmt.Errorf("%w: %v", errViewEnvironmentInput, err)
	}
	relation := browseRelation(*resolved.Data)
	instance, err := resolver.ResolveBrowseQueryInstance(envID, appID, patternID)
	if err != nil {
		return browseRead{}, err
	}
	if instance.Provider != environment.ProviderPostgres {
		return browseRead{}, fmt.Errorf(
			"browse Pattern %s binds a database instance whose provider is %s; this read supports PostgreSQL only",
			patternID, instance.Provider,
		)
	}
	// The Workspace's operator implementation choice is resolved to what this
	// binary carries before any row is read, the same way the header-detail
	// read does it. A rule that names an operator with no selected
	// implementation stops the read instead of falling back to another one.
	implementations, err := validationeval.ResolveImplementations(
		selections, validationeval.BuiltinImplementations(), nil,
	)
	if err != nil {
		return browseRead{}, err
	}
	operators := validationeval.Operators{
		Declared:        resolver.Operators(),
		Implementations: implementations,
	}
	rules, err := resolver.ResolveApplicationValidations(appID)
	if err != nil {
		return browseRead{}, err
	}
	keyAttributes, err := environmentRowKey(world, resolved.Datasource.TargetDatabase, resolved.Data.ID)
	if err != nil {
		return browseRead{}, err
	}

	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		return browseRead{}, fmt.Errorf("TEI_VIEW_PG_DSN must be set outside the Workspace")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return browseRead{}, fmt.Errorf("PostgreSQL connection initialization failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return browseRead{}, fmt.Errorf("PostgreSQL connection failed")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return browseRead{}, fmt.Errorf("cannot begin a read-only PostgreSQL transaction")
	}
	defer tx.Rollback()

	registry := driver.BrowseQueryExecutorMap{
		{Environment: envID, Instance: instance.ID}: postgresquery.Executor{
			DB:       tx,
			Database: instance.Definition,
		},
	}
	execution, err := resolver.ExecuteBrowseQueryInEnvironment(ctx, envID, appID, patternID, registry, values)
	if err != nil {
		return browseRead{}, fmt.Errorf("browse Query execution failed; check the environment binding and database")
	}
	rows := browseRowsOf(execution.Execution.Result.Mapped)
	detail, err := validationread.NewDetail(
		world.Semantics, relation, *resolved.Data, rows, validationeval.CoveragePartial,
	)
	if err != nil {
		return browseRead{}, err
	}

	result := browseRead{
		Application:   appID,
		Pattern:       patternID,
		Environment:   envID,
		Query:         resolved.Query.ID,
		Data:          resolved.Data.ID,
		Relation:      relation.ID,
		KeyAttributes: keyAttributes,
		Coverage:      string(validationeval.CoveragePartial),
		CoverageWhy:   "a browse Query may restrict or limit the rows it returns; this read does not compare the Query's SQL with the relation storage, so it does not claim every row",
		Rows:          make([]destinationRow, 0, len(rows)),
		PerRow:        map[string]map[string]string{},
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		key, err := environmentRowKeyValue(row.Attributes, keyAttributes)
		if err != nil {
			return browseRead{}, err
		}
		if _, duplicate := result.PerRow[key]; duplicate {
			return browseRead{}, fmt.Errorf("the browse Query returned two rows with the key %s", key)
		}
		ids = append(ids, key)
		result.PerRow[key] = map[string]string{}
		item := destinationRow{Key: key, Fields: map[string]destinationField{}}
		for _, attribute := range resolved.Data.Attributes {
			value, held := row.Attributes[attribute.ID]
			field := destinationField{State: "not-fetched"}
			if held {
				if value == nil {
					field.State = "null"
				} else {
					field.State, field.Value = "present", value
				}
			}
			item.Fields[string(attribute.ID)] = field
		}
		result.Rows = append(result.Rows, item)
	}
	for _, rule := range rules {
		// A rule is asked only when it speaks about the rows this read
		// returned. An Application may use rules about several Data; a browse
		// Pattern names one of them. Asking the others here would answer about
		// attributes these rows do not have, and reporting them as decided
		// would attach an answer to the wrong rows.
		if reason := ruleNotAskedReason(rule, *resolved.Data, relation, "browse"); reason != "" {
			if result.NotAsked == nil {
				result.NotAsked = map[string]string{}
			}
			result.NotAsked[string(rule.ID)] = reason
			continue
		}
		decisions, err := detail.Decide(rule, operators)
		if err != nil {
			return browseRead{}, fmt.Errorf("cannot decide rule %s: %w", rule.ID, err)
		}
		if decisions.Relation != nil {
			// A rule about every row of a relation cannot be answered from a
			// page of rows. Saying so is the point: reporting it as decided
			// would turn "the page holds no counterexample" into "the relation
			// satisfies it".
			if result.NotAsked == nil {
				result.NotAsked = map[string]string{}
			}
			result.NotAsked[string(rule.ID)] = "the rule is about every row of a relation, but this browse read returns the rows one Query selected; it is not asked"
			continue
		}
		if len(decisions.Rows) != len(ids) {
			return browseRead{}, fmt.Errorf("rule %s did not return one answer for each observed row", rule.ID)
		}
		for i, decision := range decisions.Rows {
			answer, reason := destinationDecision(decision)
			result.PerRow[ids[i]][string(rule.ID)] = answer
			if reason != "" {
				if result.PerRowUndecided == nil {
					result.PerRowUndecided = map[string]map[string]string{}
				}
				if result.PerRowUndecided[ids[i]] == nil {
					result.PerRowUndecided[ids[i]] = map[string]string{}
				}
				result.PerRowUndecided[ids[i]][string(rule.ID)] = reason
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return browseRead{}, fmt.Errorf("read-only PostgreSQL transaction did not complete")
	}
	return result, nil
}

// browseRelation is the relation naming the rows a browse list shows.
//
// A browse Pattern declares a Data and a Query, not a Relation. The rows the
// Query returns are that Data's rows, so the relation used to ask row-scoped
// rules is the Data's own row set, named by the Data's ID and targeting it.
// This is a name for "the rows of this Data", not an authored Relation: no
// relation-unique rule is asked from a browse read (a page of rows cannot
// refute or establish one), and the report says so in NotAsked.
//
// The synthetic name is used only where the reader asks "is this attribute an
// item of the rows being read". Those are the same rows the Query returned and
// the same attributes the Data declares, so the question is answered about the
// rows actually read.
func browseRelation(data semantic.Data) semantic.Relation {
	return semantic.Relation{
		ID:          data.ID,
		Symbol:      data.Symbol,
		Target:      data.ID,
		Cardinality: semantic.CardinalityMany,
	}
}

func browseRowsOf(mapped queryresult.MappedResult) []driver.ContractQueryRow {
	rows := make([]driver.ContractQueryRow, 0, len(mapped.Rows))
	for _, values := range mapped.Rows {
		attributes := map[core.CanonicalID]any{}
		for i, column := range mapped.Columns {
			if i >= len(values) {
				continue
			}
			attributes[column.Attribute] = values[i]
		}
		rows = append(rows, driver.ContractQueryRow{Attributes: attributes})
	}
	return rows
}

// browseQueryInputValues binds -input to the Query's declared inputs.
//
// An input's declared type is a semantic type; its runtime representation is
// the storage the Workspace's persistence mapping declares for the attribute
// that type belongs to. Binding by storage is what the header-detail read
// already does, and it is why a Workspace's own type (`type WarehouseId from
// std.identifier`, stored as int64) binds without the CLI knowing that name.
//
// An input type with no persistence mapping in this Workspace, and a value
// that does not match the declared storage, are refused before the Executor
// runs. A Query is never handed a value its own declaration did not name.
func browseQueryInputValues(world ir.World, q query.EmbeddedSQL, given map[string]string) (map[string]any, error) {
	declared := map[string]core.CanonicalID{}
	names := make([]string, 0, len(q.Inputs))
	for _, in := range q.Inputs {
		name := string(in.Name)
		if name == "" || in.Type == "" {
			return nil, fmt.Errorf("Query %s has an incomplete input declaration", q.ID)
		}
		if _, exists := declared[name]; exists {
			return nil, fmt.Errorf("Query %s declares input %s more than once", q.ID, name)
		}
		declared[name] = in.Type
		names = append(names, name)
	}
	sort.Strings(names)
	for name := range given {
		if _, ok := declared[name]; !ok {
			return nil, fmt.Errorf("-input %s is not an input of Query %s; its inputs are %v", name, q.ID, names)
		}
	}
	values := map[string]any{}
	for _, name := range names {
		raw, ok := given[name]
		if !ok || raw == "" {
			return nil, fmt.Errorf("Query %s needs -input %s=<value>; its inputs are %v", q.ID, name, names)
		}
		value, err := browseInputValue(world, declared[name], raw)
		if err != nil {
			return nil, fmt.Errorf("-input %s: %w", name, err)
		}
		values[name] = value
	}
	return values, nil
}

// browseInputValue reads one -input value as the storage of the attribute the
// input type describes. The attribute is found by its declared type: the
// Workspace's type, or the standard type it resolves to.
//
// A type that no persisted attribute uses has no storage to bind to; it is
// refused rather than passed through as an unchecked string, because a Query
// parameter that silently reaches the provider as text is how a typed
// declaration stops meaning anything.
func browseInputValue(world ir.World, typ core.CanonicalID, raw string) (any, error) {
	dataByAttribute := map[core.CanonicalID]core.CanonicalID{}
	typeByAttribute := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				dataByAttribute[attribute.ID] = data.ID
				typeByAttribute[attribute.ID] = attribute.TypeRef
			}
		}
	}
	for _, mapping := range world.Persistence {
		for _, column := range mapping.Columns {
			if typeByAttribute[column.Attribute] != typ {
				continue
			}
			switch column.Storage {
			case persistence.StorageInt64:
				number, err := strconv.ParseInt(raw, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("attribute %s is stored as int64; the value is not an integer", column.Attribute)
				}
				return number, nil
			case persistence.StorageDate:
				if _, err := semantic.ParseCalendarDate(raw); err != nil {
					return nil, fmt.Errorf("attribute %s is a calendar date: %w", column.Attribute, err)
				}
				return raw, nil
			case persistence.StorageDateTimeTZ:
				t, err := time.Parse(time.RFC3339Nano, raw)
				if err != nil {
					return nil, fmt.Errorf("attribute %s is a moment in time; write it as RFC3339", column.Attribute)
				}
				return t, nil
			case persistence.StorageVarchar, persistence.StorageText:
				return raw, nil
			}
		}
	}
	return nil, fmt.Errorf(
		"type %s has no persisted attribute in this Workspace, so this read has no storage to bind the value to",
		typ,
	)
}
