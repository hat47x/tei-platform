package driver

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"time"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/driver/queryresult"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/semantic"
)

// BrowseQueryResultは、Executorが観測したraw resultと、Canonical Queryの明示mappingを
// 適用した結果を分けて保持する。
//
// PayloadにはExecutor固有の非secret Evidenceを保持できる。実行時parameter値はここへ保存しない。
type BrowseQueryResult struct {
	Raw     queryresult.RawResult
	Mapped  queryresult.MappedResult
	Payload any
}

// BrowseQueryExecutorは、Canonical QueryとApplicationが明示したDatasourceを実行環境へ接続する。
//
// DriverはQuery.Sourceを解析して物理Databaseやtableを推測せず、解決済みのQueryとDatasourceを
// そのままExecutorへ渡す。接続情報やSQL placeholderの処理方法はExecutor側の責務とする。
// Executorは物理的に観測したRaw resultを返し、Semantic mappingはDriverがCanonical Queryから適用する。
type BrowseQueryExecutor interface {
	ExecuteBrowseQuery(
		context.Context,
		query.EmbeddedSQL,
		application.DatabaseRequirement,
		map[string]any,
	) (BrowseQueryResult, error)
}

// BrowseQueryExecutionは、どのPattern / Query / Datasourceを解決して実行したかと、
// Executorが返した結果をまとめる。実行時parameter自体は保持しない。
type BrowseQueryExecution struct {
	Resolution PatternResolution
	Result     BrowseQueryResult
}

// ExecuteBrowseQueryは、browse PatternをCanonical IDから解決し、
// Queryの正本とlogical Datasourceを変更せずExecutorへ渡す。
//
// Executorが返したraw resultにはQuery authoringの明示mappingだけを適用する。
// native SQL、列名の類似、Persistence MappingからSemantic attributeを推測しない。
// Executorの障害やmapping不整合は正常な空結果へ変換せず、Query実行を完了できなかったerrorとして返す。
func (r Resolver) ExecuteBrowseQuery(
	ctx context.Context,
	applicationID, patternID core.CanonicalID,
	executor BrowseQueryExecutor,
	parameters map[string]any,
) (BrowseQueryExecution, error) {
	resolved, err := r.ResolvePattern(applicationID, patternID)
	if err != nil {
		return BrowseQueryExecution{}, err
	}
	if resolved.Pattern.Kind != application.PatternBrowse {
		return BrowseQueryExecution{}, fmt.Errorf("Pattern %sはbrowseではありません: %s", resolved.Pattern.ID, resolved.Pattern.Kind)
	}
	if resolved.Query == nil {
		return BrowseQueryExecution{}, fmt.Errorf("browse Pattern %sのQueryが解決されていません", resolved.Pattern.ID)
	}
	if resolved.Datasource == nil {
		return BrowseQueryExecution{}, fmt.Errorf("browse Pattern %sのDatasourceが解決されていません", resolved.Pattern.ID)
	}
	if executor == nil {
		return BrowseQueryExecution{}, fmt.Errorf("browse Pattern %sを実行するQuery Executorが指定されていません", resolved.Pattern.ID)
	}

	// A resolved Query is not an invocation permission: reject missing, undeclared or
	// unsupported typed inputs before any provider can be called.
	if err := validateBrowseQueryParameters(r.world, *resolved.Query, parameters); err != nil {
		return BrowseQueryExecution{}, err
	}

	// An optional input the caller left out reaches the provider as SQL NULL.
	// The binding is written here, once, so the provider sees every declared
	// parameter and never reports a parameter with no value. The Query's own
	// SQL decides what an absent value means.
	bound := make(map[string]any, len(parameters))
	for name, value := range parameters {
		bound[name] = value
	}
	for _, in := range resolved.Query.Inputs {
		if in.Optional {
			if _, present := bound[string(in.Name)]; !present {
				bound[string(in.Name)] = nil
			}
		}
	}

	result, err := executor.ExecuteBrowseQuery(ctx, *resolved.Query, *resolved.Datasource, bound)
	if err != nil {
		return BrowseQueryExecution{}, fmt.Errorf("browse Pattern %sのQuery %sをDatasource %sで実行できませんでした: %w", resolved.Pattern.ID, resolved.Query.ID, resolved.Datasource.Alias, err)
	}
	mapped, err := queryresult.Map(*resolved.Query, result.Raw)
	if err != nil {
		return BrowseQueryExecution{}, fmt.Errorf("browse Pattern %sのQuery %s resultをSemantic attributeへ対応付けられません: %w", resolved.Pattern.ID, resolved.Query.ID, err)
	}
	result.Mapped = mapped
	return BrowseQueryExecution{Resolution: resolved, Result: result}, nil
}

// validateBrowseQueryParameters checks only the runtime representations for which
// this Browse path has an explicit mapping. An input's domain type declaration is
// not authority to infer a Go value or coerce a string to a timestamp.
//
// In particular, std.datetime and std.date are a time.Time, std.integer is an
// int64, and std.decimal is its decimal text, supplied by the caller. The
// decimal and integer bindings were checked against real PostgreSQL rows (the
// stock ledger's low-stock list, compared with a numeric column). NULL,
// absent values and undeclared names are not silently interpreted as defaults.
// The current Query/Input model does not declare optional or nullable inputs.
// Other semantic types stay unsupported until their own type-specific contract
// has an independently verified runtime binding. No parameter value is logged.
func validateBrowseQueryParameters(world ir.World, q query.EmbeddedSQL, parameters map[string]any) error {
	// The unqualified legacy synthetic Browse route remains compatible with
	// historical Source fixtures. The actual Environment-bound Provider path
	// rejects undeclared input values separately; only a declared Query gets
	// typed-input qualification here.
	if len(q.Inputs) == 0 {
		return nil
	}
	declared := make(map[string]core.CanonicalID, len(q.Inputs))
	for _, in := range q.Inputs {
		name := string(in.Name)
		if name == "" || in.Type == "" {
			return fmt.Errorf("Query %s has an incomplete input declaration", q.ID)
		}
		if _, exists := declared[name]; exists {
			return fmt.Errorf("Query %s declares input %s more than once", q.ID, name)
		}
		declared[name] = in.Type
	}

	// Sort map keys so diagnostics are stable across Go map iterations.
	keys := make([]string, 0, len(parameters))
	for name := range parameters {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		if _, ok := declared[name]; !ok {
			return fmt.Errorf("Query %s received undeclared input %s", q.ID, name)
		}
	}

	for _, in := range q.Inputs {
		name := string(in.Name)
		value, present := parameters[name]
		// A left-out optional input is SQL NULL by declaration: the Query's own
		// SQL decides what an absent value means, and the type checks below are
		// for values the caller supplied, which an absent value has not. The
		// caller binds the nil itself, so the provider sees every declared
		// parameter and never reports a parameter with no value.
		if !present && in.Optional {
			continue
		}
		if !present {
			return fmt.Errorf("Query %s requires input %s", q.ID, name)
		}
		if value == nil && !in.Optional {
			return fmt.Errorf("Query %s input %s is NULL without a nullable declaration", q.ID, name)
		}
		if value == nil {
			continue
		}
		// A Workspace declares its own types as aliases of the standard ones
		// (`type WarehouseId from std.identifier`). Binding only the literal
		// name would refuse the ordinary case and force every Query to spell
		// the standard type instead of the Workspace's own. The alias is
		// followed to the standard type it names; the strict representations
		// below are unchanged, so no value is coerced.
		switch standardType(world, in.Type) {
		case "std.datetime", "std.date":
			// Both are typed time values at the runtime boundary. A date is a
			// calendar day supplied as time.Time, not a string the provider has
			// to guess how to parse; the value is passed through unchanged.
			if _, ok := value.(time.Time); !ok {
				return fmt.Errorf("Query %s input %s requires %s (time.Time)", q.ID, name, in.Type)
			}
		case "std.integer":
			// A whole number crosses the boundary as int64, the value the CLI
			// parses from -input. Other Go integer kinds and numeric text are
			// refused rather than converted, so no caller-side guess decides
			// what number the database compares with.
			if _, ok := value.(int64); !ok {
				return fmt.Errorf("Query %s input %s requires %s (int64)", q.ID, name, in.Type)
			}
		case "std.decimal":
			// A decimal crosses the boundary as its decimal text, never as a
			// binary float (plan/NOW.md: 十進数は文字で渡す). The text must be a
			// plain decimal, so the database reads exactly the number given.
			text, ok := value.(string)
			if !ok || !decimalText.MatchString(text) {
				return fmt.Errorf("Query %s input %s requires %s as decimal text such as 50 or -12.5", q.ID, name, in.Type)
			}
		case "std.code", "std.text":
			if _, ok := value.(string); !ok {
				return fmt.Errorf("Query %s input %s requires %s as text", q.ID, name, in.Type)
			}
		case "std.identifier":
			// An identifier is an opaque token: its meaning is "the same one",
			// not a number or a word. TEI's persistence mappings store
			// identifiers as int64 (order_id) or as text (sku), so both are
			// accepted here and nothing is converted. A Workspace type declared
			// as an alias of std.identifier (`type WarehouseId from
			// std.identifier`) reaches this case through standardType, which is
			// the point: the Query may name the Workspace's type rather than the
			// standard one.
			switch value.(type) {
			case int64, string:
			default:
				return fmt.Errorf("Query %s input %s requires %s as an int64 or a text identifier", q.ID, name, in.Type)
			}
		default:
			return fmt.Errorf("Query %s input %s has unsupported runtime binding for type %s", q.ID, name, in.Type)
		}
	}
	return nil
}

// decimalText is a plain decimal: an optional sign, digits and an optional
// fraction. Exponents, spaces and grouping separators are refused.
var decimalText = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// standardType follows a declared type through the Workspace's aliases to the
// standard type it resolves to. A type that is already standard, or that is
// unknown or whose aliases form a cycle, is returned unchanged: the caller's
// switch then treats it as unsupported rather than guessing a representation.
func standardType(world ir.World, id core.CanonicalID) core.CanonicalID {
	types := map[core.CanonicalID]semantic.Type{}
	for _, namespace := range world.Semantics {
		for _, typ := range namespace.Types {
			types[typ.ID] = typ
		}
	}
	seen := map[core.CanonicalID]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		typ, known := types[id]
		if !known || typ.Kind != semantic.TypeAlias {
			return id
		}
		id = typ.Underlying
	}
	return ""
}

// RelationQueryResultは、Executorが観測したraw resultと、Canonical Relation Queryの明示mappingを
// 適用した結果を分けて保持する。
type RelationQueryResult struct {
	Raw     queryresult.RawResult
	Mapped  queryresult.MappedResult
	Payload any
}

// RelationQueryExecutorは、解決済みのRelation Queryを実行環境へ接続する。
type RelationQueryExecutor interface {
	ExecuteRelationQuery(
		context.Context,
		query.ResolvedRelationQuery,
		application.DatabaseRequirement,
		map[string]any,
	) (RelationQueryResult, error)
}

// RelationQueryExecutionは、解決したRelation QueryとExecutorが返した結果をまとめる。
type RelationQueryExecution struct {
	Resolution query.ResolvedRelationQuery
	Result     RelationQueryResult
}

// ExecuteRelationQueryは、Relation QueryをCanonical IDから解決し、
// SQLを生成してExecutorで実行する。
func (r Resolver) ExecuteRelationQuery(
	ctx context.Context,
	applicationID, queryID core.CanonicalID,
	executor RelationQueryExecutor,
	parameters map[string]any,
) (RelationQueryExecution, error) {
	resolved, err := r.ResolveRelationQuery(applicationID, queryID)
	if err != nil {
		return RelationQueryExecution{}, err
	}
	app, err := r.applicationByID(resolved.Query.Application)
	if err != nil {
		return RelationQueryExecution{}, fmt.Errorf("Relation Query %sのApplication %sを解決できません: %w", queryID, resolved.Query.Application, err)
	}
	datasource, err := readableDatasource(app, core.LocalName(resolved.Query.Datasource))
	if err != nil {
		return RelationQueryExecution{}, fmt.Errorf("Relation Query %sのDatasource %sを解決できません: %w", queryID, resolved.Query.Datasource, err)
	}
	if executor == nil {
		return RelationQueryExecution{}, fmt.Errorf("Relation Query %sを実行するExecutorが指定されていません", queryID)
	}

	queryResult, err := executor.ExecuteRelationQuery(ctx, resolved, datasource, parameters)
	if err != nil {
		return RelationQueryExecution{}, fmt.Errorf("Relation Query %sをDatasource %sで実行できませんでした: %w", queryID, datasource.Alias, err)
	}
	mapped, err := queryresult.MapRelationQuery(resolved, queryResult.Raw)
	if err != nil {
		return RelationQueryExecution{}, fmt.Errorf("Relation Query %sのresultをSemantic attributeへ対応付けられません: %w", queryID, err)
	}
	queryResult.Mapped = mapped
	return RelationQueryExecution{Resolution: resolved, Result: queryResult}, nil
}
