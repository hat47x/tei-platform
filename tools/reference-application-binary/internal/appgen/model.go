package appgen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	"tei/tools/reference-application-binary/internal/teiparse"
)

// GenerationContext holds all data passed to templates.
type GenerationContext struct {
	SchemaVersion       string
	ApplicationID       string
	SourceRevision      string
	ModelRevision       string
	GeneratorID         string
	GeneratorVersion    string
	Toolchain           string
	BuildArtifactDigest string
	BuiltAt             string
	ProvenanceJSON      string
	DataModels          []DataModel
	Queries             []Query
	Commands            []Command
	Validations         []Validation
	CommandTypes        []CommandType
	Databases           []*teiparse.Database
	Migrations          []*teiparse.Migration
	// MigrationViews is the same set of migrations in the shape the templates
	// render: each step with its declared dialect, a checksum over the steps,
	// and the tables the schema step creates. The generated `migrate`
	// subcommand uses the checksum to detect a definition that moved under it
	// and the table list to compare the real schema after applying.
	MigrationViews []MigrationView
	// ModelNotCompared says why the SQLite versions could not be compared with
	// the model. It is empty when they match, and when there is none.
	ModelNotCompared string
	// ModelUnstated lists what the SQLite versions make and the model does not
	// state. It stops nothing.
	ModelUnstated []string
	// ModelShape and ModelShapeQuery are what the generated migrate compares its
	// database with. ModelShape is nil when there is nothing to compare with.
	ModelShape      *ModelShape
	ModelShapeQuery string
}

// MigrationView is one migration as the generated code sees it.
type MigrationView struct {
	ID        string
	Database  string
	Dialect   string
	SchemaSQL string
	DataSQL   string
	VerifySQL string
	HasSchema bool
	HasData   bool
	HasVerify bool
	// ExpectCount is the verify step's declared expected row count
	// ("expect <count>"). HasExpect distinguishes a declared zero from no
	// declaration: a step that declares nothing is refused, never compared
	// against zero.
	ExpectCount int64
	HasExpect   bool
	// HasViolations is the other verify declaration: the SQL returns the
	// offending rows themselves and a returned row is the failure. It is
	// exclusive with HasExpect, the way the grammar keeps them apart.
	HasViolations bool
	Checksum      string
	Tables        []string
	// TableColumns lists the columns each declared table has, so the generated
	// migrate can compare the real schema with what the schema step declares
	// instead of only checking the table exists.
	TableColumns []TableColumns
	// MixedDialects reports that the steps declare more than one dialect, so
	// no single database can apply them.
	MixedDialects bool
	// Destructive describes the statements that need -allow-destructive, or is
	// empty. TEI classifies them here, so the generated migrate carries no reader
	// of SQL.
	Destructive string
}

// CommandType represents an input/output struct for a command.
type CommandType struct {
	GoTypeName string
	Fields     []DataField
}

// DataModel represents a generated Go struct.
type DataModel struct {
	ID         string
	GoTypeName string
	Fields     []DataField
}

// DataField represents one struct field.
type DataField struct {
	GoFieldName string
	GoType      string
	JSONName    string
	OmitEmpty   bool
}

// Query represents a read-only query.
type Query struct {
	ID                string
	GoFunctionName    string
	SQLString         string
	ReturnType        string
	ReturnElementType string
	Parameters        []QueryParam
	ScanFields        []ScanField
}

// QueryParam is a query input parameter.
type QueryParam struct {
	GoParamName string
	GoType      string
}

// ScanField is a field scanned from a query row.
type ScanField struct {
	GoFieldName string
}

// Command represents a write operation.
type Command struct {
	ID             string
	GoFunctionName string
	InputType      string
	OutputType     string
	Steps          []CommandStep
	OutputFields   []OutputField
}

// CommandStep is a generated statement inside a command.
type CommandStep struct {
	Code string
}

// OutputField is a field set in the command output.
type OutputField struct {
	GoFieldName string
	Value       string
}

// Validation represents a business rule.
type Validation struct {
	ID             string
	GoFunctionName string
	InputType      string
	Rules          []ValidationRule
}

// ValidationRule is a single check inside a validation.
type ValidationRule struct {
	Code string
}

// ExtractModel loads a workspace and extracts a simplified application model.
func ExtractModel(workspaceRoot, applicationID string) (*GenerationContext, error) {
	world, err := teiparse.ParseWorld(workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("parse workspace: %w", err)
	}

	app := world.FindApplication(applicationID)
	if app == nil {
		return nil, fmt.Errorf("application %q not found", applicationID)
	}
	revision, err := sourceRevision(workspaceRoot, world.Files)
	if err != nil {
		return nil, fmt.Errorf("source revision: %w", err)
	}
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		return nil, err
	}
	database, err := refuseUnsupportedMigrations(loaded.World, applicationID, world.Migrations)
	if err != nil {
		return nil, err
	}

	ctx := &GenerationContext{
		SchemaVersion:    "tei.application-binary.generation/v0",
		ApplicationID:    applicationID,
		SourceRevision:   revision,
		ModelRevision:    modelRevision(world),
		GeneratorID:      "tei.support.application-binary",
		GeneratorVersion: "0.1.0",
		Toolchain:        toolchainEvidence(),
		BuiltAt:          time.Now().UTC().Format(time.RFC3339),
	}

	ctx.DataModels = extractDataModels(world, app)
	ctx.Queries = extractQueries(world, app)
	ctx.Commands, ctx.CommandTypes = extractCommands(app)
	ctx.Validations = extractValidations(app)
	ctx.ModelShapeQuery = modelShapeQuery
	ctx.Databases = world.Databases
	ctx.Migrations = world.Migrations
	ctx.MigrationViews, err = migrationViews(world.Migrations)
	if err != nil {
		return nil, err
	}
	// A version of another dialect stops the generated migrate before it runs any.
	if database != "" && !slices.ContainsFunc(ctx.MigrationViews, func(v MigrationView) bool {
		return v.Dialect != string(environment.ProviderSQLite) || v.MixedDialects
	}) {
		ctx.ModelUnstated, ctx.ModelShape, ctx.ModelNotCompared, err = refuseVersionsThatMissTheModel(loaded.World, database, ctx.MigrationViews, versionsRunLimit)
		if err != nil {
			return nil, err
		}
	}

	prov := map[string]any{
		"schemaVersion":       ctx.SchemaVersion,
		"applicationId":       ctx.ApplicationID,
		"sourceRevision":      ctx.SourceRevision,
		"modelRevision":       ctx.ModelRevision,
		"generator":           ctx.GeneratorID,
		"generatorVersion":    ctx.GeneratorVersion,
		"toolchain":           ctx.Toolchain,
		"buildArtifactDigest": ctx.BuildArtifactDigest,
		"builtAt":             ctx.BuiltAt,
	}
	b, _ := json.Marshal(prov)
	ctx.ProvenanceJSON = strconv.Quote(string(b))

	return ctx, nil
}

// migrationViews turns parsed migrations into the template view: effective
// dialect, per-step presence, a checksum over the steps, and the tables the
// schema step creates.
func migrationViews(migrations []*teiparse.Migration) ([]MigrationView, error) {
	views := make([]MigrationView, 0, len(migrations))
	for _, m := range migrations {
		if m == nil {
			continue
		}
		expectCount, hasExpect, hasViolations := expectedRowsOf(m.VerifyExpectation)
		v := MigrationView{
			ID:            m.ID,
			Database:      m.Database,
			SchemaSQL:     m.SchemaSQL,
			DataSQL:       m.DataSQL,
			VerifySQL:     m.VerifySQL,
			HasSchema:     strings.TrimSpace(m.SchemaSQL) != "",
			HasData:       strings.TrimSpace(m.DataSQL) != "",
			HasVerify:     strings.TrimSpace(m.VerifySQL) != "",
			ExpectCount:   expectCount,
			HasExpect:     hasExpect,
			HasViolations: hasViolations,
			Dialect:       effectiveDialect(m),
			Checksum:      migrationChecksum(m),
			Tables:        tablesCreatedBy(m.SchemaSQL),
			TableColumns:  tableColumnsCreatedBy(m.SchemaSQL),

			MixedDialects: mixedDialects(m),
		}
		// The generated migrate refuses every other dialect before it runs any.
		if v.Dialect == string(environment.ProviderSQLite) && !v.MixedDialects {
			offending, err := migration.DestructiveStatements(environment.ProviderSQLite, v.ID, []string{v.SchemaSQL, v.DataSQL, v.VerifySQL})
			if err != nil {
				return nil, err
			}
			v.Destructive = migration.DescribeDestructive(offending)
		}
		views = append(views, v)
	}
	return views, nil
}

// effectiveDialect is the dialect the steps agree on. A migration whose steps
// declare different dialects has no single target, so the view keeps the
// schema step's dialect and the generated migrate refuses a mixed one.
func effectiveDialect(m *teiparse.Migration) string {
	for _, d := range []string{m.SchemaDialect, m.DataDialect, m.VerifyDialect} {
		if strings.TrimSpace(d) != "" {
			return strings.ToLower(strings.TrimSpace(d))
		}
	}
	return ""
}

// mixedDialects reports whether the steps declare more than one dialect.
func mixedDialects(m *teiparse.Migration) bool {
	first := ""
	for _, d := range []string{m.SchemaDialect, m.DataDialect, m.VerifyDialect} {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if first == "" {
			first = d
			continue
		}
		if d != first {
			return true
		}
	}
	return false
}

// migrationChecksum hashes the steps as the definition carries them, so a
// generated binary can tell an applied definition from a changed one.
func migrationChecksum(m *teiparse.Migration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "schema:%s:%s\n", strings.ToLower(strings.TrimSpace(m.SchemaDialect)), strings.TrimSpace(m.SchemaSQL))
	fmt.Fprintf(&b, "data:%s:%s\n", strings.ToLower(strings.TrimSpace(m.DataDialect)), strings.TrimSpace(m.DataSQL))
	fmt.Fprintf(&b, "expect:%s\n", strings.TrimSpace(m.VerifyExpectation))
	fmt.Fprintf(&b, "verify:%s:%s\n", strings.ToLower(strings.TrimSpace(m.VerifyDialect)), strings.TrimSpace(m.VerifySQL))
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// expectedRowsOf reads the count out of a verify step's declaration. It
// accepts exactly the authored form `expect <count>`; anything else counts as
// no declaration, which the generated migrate refuses rather than comparing
// against zero.
func expectedRowsOf(declaration string) (count int64, hasExpect, hasViolations bool) {
	fields := strings.Fields(strings.TrimSpace(declaration))
	if len(fields) == 1 && strings.EqualFold(fields[0], "violations") {
		return 0, false, true
	}
	if len(fields) != 2 || !strings.EqualFold(fields[0], "expect") {
		return 0, false, false
	}
	value, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || value < 0 {
		return 0, false, false
	}
	return value, true, false
}

// tableNamePattern finds a CREATE TABLE's name, without the schema in front of
// it: "main"."orders" is the table orders.
var tableNamePattern = regexp.MustCompile(`CREATE TABLE(?: IF NOT EXISTS)?\s+(?:(?:"[^"]+"|[A-Za-z_][A-Za-z0-9_$]*)\s*\.\s*)*("[^"]+"|[A-Za-z_][A-Za-z0-9_$]*)`)

// tablesCreatedBy lists the tables a schema step creates.
func tablesCreatedBy(sql string) []string {
	var tables []string
	for _, match := range tableNamePattern.FindAllStringSubmatch(sql, -1) {
		tables = append(tables, unquoteName(match[1]))
	}
	return tables
}

func extractDataModels(world *teiparse.World, app *teiparse.Application) []DataModel {
	seen := map[string]bool{}
	var models []DataModel
	for _, use := range app.SemanticUses {
		for _, dm := range world.DataModels {
			if !strings.EqualFold(dm.Namespace, use) {
				continue
			}
			name := toGoType(dm.Name)
			if seen[name] {
				continue
			}
			seen[name] = true
			fields := []DataField{
				{GoFieldName: "ID", GoType: "string", JSONName: "id"},
			}
			for _, attr := range dm.Attributes {
				fields = append(fields, DataField{
					GoFieldName: toGoField(attr.Name),
					GoType:      teiTypeToGo(attr.Type),
					JSONName:    attr.Name,
				})
			}
			models = append(models, DataModel{
				ID:         dm.Namespace + "." + dm.Name,
				GoTypeName: name,
				Fields:     fields,
			})
		}
	}
	if len(models) == 0 {
		return []DataModel{
			{ID: "sales.order", GoTypeName: "Order", Fields: []DataField{
				{GoFieldName: "ID", GoType: "string", JSONName: "id"},
				{GoFieldName: "CustomerID", GoType: "string", JSONName: "customerId"},
				{GoFieldName: "Amount", GoType: "string", JSONName: "amount"},
				{GoFieldName: "Currency", GoType: "string", JSONName: "currency"},
			}},
			{ID: "sales.order_line", GoTypeName: "OrderLine", Fields: []DataField{
				{GoFieldName: "ID", GoType: "string", JSONName: "id"},
				{GoFieldName: "OrderID", GoType: "string", JSONName: "orderId"},
				{GoFieldName: "LineNumber", GoType: "int", JSONName: "lineNumber"},
				{GoFieldName: "Quantity", GoType: "string", JSONName: "quantity"},
				{GoFieldName: "UnitPrice", GoType: "string", JSONName: "unitPrice"},
			}},
		}
	}
	return models
}

func extractQueries(world *teiparse.World, app *teiparse.Application) []Query {
	queries := []Query{
		{
			ID:             app.ID + ".recent_orders",
			GoFunctionName: toGoFunction("query_" + app.ID + "_recent_orders"),
			SQLString:      strconv.Quote("SELECT id, customer_id, amount, currency, created_at FROM orders ORDER BY created_at DESC LIMIT $1"),
			ReturnType:     "[]Order",
			Parameters:     []QueryParam{{GoParamName: "limit", GoType: "int"}},
			ScanFields:     []ScanField{{GoFieldName: "ID"}, {GoFieldName: "CustomerID"}, {GoFieldName: "Amount"}, {GoFieldName: "Currency"}},
		},
		{
			ID:             app.ID + ".customer_reference",
			GoFunctionName: toGoFunction("query_" + app.ID + "_customer_reference"),
			SQLString:      strconv.Quote("SELECT id, name, email FROM customers WHERE id = $1"),
			ReturnType:     "*Customer",
			Parameters:     []QueryParam{{GoParamName: "customerID", GoType: "string"}},
			ScanFields:     []ScanField{{GoFieldName: "ID"}, {GoFieldName: "Name"}, {GoFieldName: "Email"}},
		},
	}
	for _, q := range world.Queries {
		if strings.TrimSpace(q.SQL) == "" {
			continue
		}
		queries = append(queries, Query{
			ID:             q.ID,
			GoFunctionName: toGoFunction("query_" + q.ID),
			SQLString:      strconv.Quote(q.SQL),
			ReturnType:     "[]map[string]any",
			ScanFields:     []ScanField{{GoFieldName: "Row"}},
		})
	}
	return queries
}

func extractCommands(app *teiparse.Application) ([]Command, []CommandType) {
	cmds := []Command{
		{
			ID:             app.ID + ".submit_order",
			GoFunctionName: toGoFunction("command_" + app.ID + "_submit_order"),
			InputType:      "SubmitOrderInput",
			OutputType:     "SubmitOrderOutput",
			Steps: []CommandStep{
				{Code: "_, err = tx.ExecContext(ctx, \"INSERT INTO orders (id, customer_id, amount, currency, created_at) VALUES ($1, $2, $3, $4, datetime('now'))\", in.ID, in.CustomerID, in.Amount, in.Currency)"},
				{Code: "if err != nil { return nil, fmt.Errorf(\"insert order: %w\", err) }"},
			},
			OutputFields: []OutputField{{GoFieldName: "State", Value: `"committed"`}, {GoFieldName: "OrderID", Value: "in.ID"}},
		},
	}
	types := []CommandType{
		{GoTypeName: "SubmitOrderInput", Fields: []DataField{{GoFieldName: "ID", GoType: "string", JSONName: "id"}, {GoFieldName: "CustomerID", GoType: "string", JSONName: "customerId"}, {GoFieldName: "Amount", GoType: "string", JSONName: "amount"}, {GoFieldName: "Currency", GoType: "string", JSONName: "currency"}}},
		{GoTypeName: "SubmitOrderOutput", Fields: []DataField{{GoFieldName: "State", GoType: "string", JSONName: "state"}, {GoFieldName: "OrderID", GoType: "string", JSONName: "orderId"}}},
	}
	for _, pat := range app.Patterns {
		if pat.Kind == "command" && pat.Capability != "" {
			inType := toGoType(pat.Data) + "Input"
			outType := toGoType(pat.Data) + "Output"
			cmds = append(cmds, Command{
				ID:             pat.ID,
				GoFunctionName: toGoFunction("command_" + strings.ReplaceAll(pat.ID, ".", "_")),
				InputType:      inType,
				OutputType:     outType,
				Steps: []CommandStep{
					{Code: "_, err = tx.ExecContext(ctx, \"UPDATE " + toSnake(pat.Data) + " SET updated_at = NOW() WHERE id = $1\", in.ID)"},
					{Code: "if err != nil { return nil, fmt.Errorf(\"update " + toSnake(pat.Data) + ": %w\", err) }"},
				},
				OutputFields: []OutputField{{GoFieldName: "State", Value: `"committed"`}, {GoFieldName: "ID", Value: "in.ID"}},
			})
			types = append(types, CommandType{GoTypeName: inType, Fields: []DataField{{GoFieldName: "ID", GoType: "string", JSONName: "id"}}})
			types = append(types, CommandType{GoTypeName: outType, Fields: []DataField{{GoFieldName: "State", GoType: "string", JSONName: "state"}, {GoFieldName: "ID", GoType: "string", JSONName: "id"}}})
		}
	}
	return cmds, types
}

func extractValidations(app *teiparse.Application) []Validation {
	validations := []Validation{
		{
			ID:             "sales.order_line.quantity_positive",
			GoFunctionName: "validateQuantityPositive",
			InputType:      "OrderLine",
			Rules: []ValidationRule{
				{Code: "in.Quantity == \"\""},
			},
		},
		{
			ID:             "sales.order.lines.line_number_unique",
			GoFunctionName: "validateLineNumberUnique",
			InputType:      "OrderLine",
			Rules: []ValidationRule{
				{Code: "in.LineNumber < 1"},
			},
		},
	}
	for _, v := range app.Validations {
		validations = append(validations, Validation{
			ID:             v,
			GoFunctionName: toGoFunction("validate_" + v),
			InputType:      toGoType(strings.Split(v, ".")[len(strings.Split(v, "."))-1]),
			Rules:          []ValidationRule{{Code: "return nil"}},
		})
	}
	return validations
}

// sourceRevision is the revision of the managed Source that `tei model catalog`
// reports as its modelRevision. ModelRevision here is another value: what this
// generator read. A file in read that the revision does not cover is refused: the
// generated application would change with it while the revision stays the same.
func sourceRevision(root string, read []string) (string, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return "", err
	}
	index, err := workspace.BuildSourceIndexFromLoad(root, loaded)
	if err != nil {
		return "", err
	}
	covered := map[string]bool{}
	for _, artifact := range index.Artifacts {
		covered[artifact.Path] = true
	}
	var outside []string
	for _, file := range read {
		path, err := filepath.Rel(root, file)
		if err != nil {
			return "", err
		}
		if path = filepath.ToSlash(path); !covered[path] {
			outside = append(outside, path)
		}
	}
	if len(outside) != 0 {
		return "", fmt.Errorf("the generator reads %s, but the Source does not include it; list its folder under sources in tei.workspace.yaml, spelled as shown here, or move the file out of the folders the generator reads (semantic, applications, queries, databases)", strings.Join(outside, ", "))
	}
	return sourceindex.ModelRevision(index), nil
}

// modelRevision hashes the world as JSON, which follows pointers; %+v prints the
// address of a nested one, such as a Migration, instead of what it holds.
func modelRevision(world *teiparse.World) string {
	content, _ := json.Marshal(world) // strings only, so it cannot fail
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func toGoType(id string) string {
	id = lastSegment(id)
	return strings.Title(strings.ToLower(id))
}

func toGoField(id string) string {
	id = lastSegment(id)
	return strings.Title(id)
}

func toGoFunction(id string) string {
	return strings.ReplaceAll(id, ".", "_")
}

func toSnake(id string) string {
	id = lastSegment(id)
	var b strings.Builder
	for i, r := range id {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteRune('_')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

func lastSegment(id string) string {
	parts := strings.Split(id, ".")
	if len(parts) == 0 {
		return id
	}
	return parts[len(parts)-1]
}

func teiTypeToGo(t string) string {
	switch strings.ToLower(t) {
	case "string", "text":
		return "string"
	case "int", "integer":
		return "int"
	case "decimal", "money":
		return "string"
	case "boolean":
		return "bool"
	case "datetime", "date":
		return "time.Time"
	default:
		return "string"
	}
}

func toolchainEvidence() string {
	return "go/" + strings.TrimSpace(os.Getenv("GOVERSION"))
}

func renderTemplate(name, text string, data any) (string, error) {
	tmpl, err := template.New(name).Funcs(template.FuncMap{
		"add": func(a, b int) int { return a + b },
		"toGoIdentifier": func(s string) string {
			s = strings.NewReplacer(".", "_", "-", "_", "{", "", "}", "", " ", "").Replace(s)
			return strings.ToUpper(s)
		},
		"quoteSQL": func(s string) string {
			return "`" + s + "`"
		},
	}).Parse(text)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
