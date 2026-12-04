package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"time"

	"tei/internal/core"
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
	values, err := browseQueryInputValues(*resolved.Query, inputs)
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

// ruleNotAskedReason says why a rule is not asked of the rows a read returned,
// or "" when it can be asked. reader names the kind of read ("browse" or
// "header-detail") for the reason text.
//
// The reader refuses a rule whose attribute is not an item of the rows being
// read. That refusal is correct, but it is not a failure of the read: the
// Application may use rules about other Data, or about the rows of another
// relation that another of its Patterns reads. The rule is reported as not
// asked with the reason, so the page never shows an answer that belongs to
// different rows and never hides the rule either.
func ruleNotAskedReason(rule semantic.Validation, data semantic.Data, relation semantic.Relation, reader string) string {
	attributes := map[core.CanonicalID]bool{}
	for _, attribute := range data.Attributes {
		attributes[attribute.ID] = true
	}
	var named []core.CanonicalID
	if rule.Attribute != "" {
		named = append(named, rule.Attribute)
	}
	if rule.Compared != "" {
		named = append(named, rule.Compared)
	}
	for _, attribute := range named {
		if !attributes[attribute] {
			return fmt.Sprintf(
				"the rule is about %s, which is not an item of %s, the rows this %s Pattern reads; it is not asked here",
				attribute, data.ID, reader,
			)
		}
	}
	if rule.Relation != "" && rule.Relation != relation.ID {
		return fmt.Sprintf(
			"the rule is about the rows of relation %s, but this %s read returns the rows of %s; it is not asked here",
			rule.Relation, reader, relation.ID,
		)
	}
	return ""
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
// Only the runtime representations this Browse path already binds are accepted:
// a calendar day, a moment in time (both time.Time), an integer, and a decimal
// (kept as its decimal text). An
// undeclared name, a missing value, or a value of another declared type is
// refused before the Executor runs, so a Query is never handed a value its own
// declaration did not name.
// browseDecimalLiteral is a plain decimal: an optional sign, digits, and an
// optional fraction. Exponents, spaces, and grouping separators are refused so
// that the text the database reads is exactly the number the user wrote.
var browseDecimalLiteral = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

func browseQueryInputValues(q query.EmbeddedSQL, given map[string]string) (map[string]any, error) {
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
		typ := declared[name]
		switch typ {
		case "std.datetime":
			t, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return nil, fmt.Errorf("-input %s must be RFC3339 for type %s", name, typ)
			}
			values[name] = t
		case "std.date":
			t, err := time.Parse("2006-01-02", raw)
			if err != nil {
				return nil, fmt.Errorf("-input %s must be a calendar day (YYYY-MM-DD) for type %s", name, typ)
			}
			values[name] = t
		case "std.integer":
			// std.identifier is not read as a number here: elsewhere an
			// identifier is text (a zone code, a JSON string), so it stays
			// unbound until its own binding is decided.
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("-input %s must be an integer for type %s", name, typ)
			}
			values[name] = n
		case "std.decimal":
			// A decimal is passed as its decimal text, never as a binary
			// float, so 0.1 stays 0.1 (plan/NOW.md: 十進数は文字で渡す). The
			// database reads the text as the numeric type of the column it is
			// compared with.
			if !browseDecimalLiteral.MatchString(raw) {
				return nil, fmt.Errorf("-input %s must be a decimal number such as 50 or -12.5 for type %s", name, typ)
			}
			values[name] = raw
		default:
			return nil, fmt.Errorf("-input %s has type %s, which this read does not bind", name, typ)
		}
	}
	return values, nil
}
