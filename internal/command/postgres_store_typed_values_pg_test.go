package command_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// typedValueWorld is one Data with a truth and omittable date, time, number and
// text values, and the create and the update a page sends for it.
func typedValueWorld() ir.World {
	attributes := []semantic.Attribute{
		{ID: "crm.contact.contact_id", Symbol: "contact_id", TypeRef: "std.integer", Required: true},
		{ID: "crm.contact.active", Symbol: "active", TypeRef: "std.boolean", Required: true},
		{ID: "crm.contact.since", Symbol: "since", TypeRef: "std.date", Required: true},
		{ID: "crm.contact.due", Symbol: "due", TypeRef: "std.date"},
		{ID: "crm.contact.credit", Symbol: "credit", TypeRef: "std.decimal"},
		{ID: "crm.contact.visits", Symbol: "visits", TypeRef: "std.integer"},
		{ID: "crm.contact.memo", Symbol: "memo", TypeRef: "std.text"},
		{ID: "crm.contact.seen", Symbol: "seen", TypeRef: "std.datetime"},
		{ID: "crm.contact.call_at", Symbol: "call_at", TypeRef: "std.time"},
	}
	storages := []persistence.StorageType{
		persistence.StorageInt64, persistence.StorageBoolean, persistence.StorageDate, persistence.StorageDate,
		persistence.StorageDecimal, persistence.StorageInt64, persistence.StorageText,
		persistence.StorageDateTimeTZ, persistence.StorageVarchar,
	}
	mapping := persistence.Mapping{
		ID: "crm.contact", Database: "crm_core", SemanticData: "crm.contact", Table: "public.pg_typed_contacts",
		PrimaryKey: []core.CanonicalID{"crm.contact.contact_id"},
	}
	var parameters []semantic.Parameter
	var bindings []application.CommandInputBinding
	for i, attribute := range attributes {
		nullability := persistence.Optional
		if attribute.Required {
			nullability = persistence.Required
		}
		mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{
			Attribute: attribute.ID, Column: attribute.Symbol, Storage: storages[i], Nullability: nullability,
		})
		parameters = append(parameters, semantic.Parameter{Name: core.LocalName(attribute.Symbol), Type: attribute.TypeRef})
		bindings = append(bindings, application.CommandInputBinding{Name: attribute.Symbol, Attribute: attribute.ID})
	}
	world := ir.World{
		Applications: []application.Application{{ID: "crm_app", SemanticUses: []core.CanonicalID{"crm"}}},
		Semantics:    []semantic.Namespace{{ID: "crm", Data: []semantic.Data{{ID: "crm.contact", Attributes: attributes}}}},
		Persistence:  []persistence.Mapping{mapping},
	}
	for _, kind := range []semantic.DataEffectKind{semantic.DataEffectCreate, semantic.DataEffectUpdate} {
		id := core.CanonicalID("crm.contact." + string(kind))
		world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
			ID: id, Inputs: parameters, Effect: &semantic.DataEffect{Kind: kind, Data: "crm.contact"},
		})
		world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
			ID: core.CanonicalID("crm_app." + string(kind)), Kind: application.PatternCommand,
			Data: "crm.contact", Query: id, Capability: id,
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: id, Inputs: bindings}}},
		})
	}
	return world
}

// The moment and the time are filled together with the due date.
func typedValueRequest(kind semantic.DataEffectKind, id, active, since, due, credit, visits, memo string) command.Request {
	seen, callAt := "", ""
	if due != "" {
		seen, callAt = "2026-12-24T09:30:00+09:00", "09:30"
	}
	return command.Request{
		Application: "crm_app",
		Pattern:     core.CanonicalID("crm_app." + string(kind)),
		Capability:  core.CanonicalID("crm.contact." + string(kind)),
		Inputs: map[string]string{
			"contact_id": id, "active": active, "since": since, "due": due,
			"credit": credit, "visits": visits, "memo": memo,
			"seen": seen, "call_at": callAt,
		},
	}
}

func refuseInput(t *testing.T, invoker command.Invoker, request command.Request, input string) {
	t.Helper()
	_, err := invoker.Invoke(context.Background(), request)
	var refusal *command.ExecutionError
	if !errors.As(err, &refusal) || refusal.Code != "INVALID_COMMAND_INPUT" || !strings.Contains(refusal.Message, input) {
		t.Fatalf("err=%v, want INVALID_COMMAND_INPUT naming %s", err, input)
	}
}

// The in-memory route answers as the PostgreSQL route does: a value left empty
// is absent from the record, and an empty text is a value.
func TestTheReferenceExecutorLeavesAnEmptyOmittableValueOut(t *testing.T) {
	world, store := typedValueWorld(), command.NewMemoryStore()
	invoker := command.Invoker{
		World: world, Authorizer: command.ReferenceAuthorizer{},
		Executor: command.ReferenceDataExecutor{World: world, Store: store, KeyFields: []string{"contact_id"}},
	}
	create := semantic.DataEffectCreate
	if _, err := invoker.Invoke(context.Background(), typedValueRequest(create, "1", "false", "2026-12-24", "", "", "", "")); err != nil {
		t.Fatalf("create: %v", err)
	}
	records := store.RecordsWithAttributes("crm.contact")
	if len(records) != 1 {
		t.Fatalf("records=%v, want one", records)
	}
	for _, name := range []string{"due", "credit", "visits", "seen", "call_at"} {
		_, value := records[0].Values[name]
		_, attribute := records[0].Attributes[core.CanonicalID("crm.contact."+name)]
		if value || attribute {
			t.Errorf("%s was left empty but the record states it: %v", name, records[0])
		}
	}
	if memo, stated := records[0].Values["memo"]; !stated || memo != "" {
		t.Errorf("memo=%q stated=%v, want the empty text", memo, stated)
	}
	refuseInput(t, invoker, typedValueRequest(create, "2", "true", "", "", "", "", ""), "since")
}

// A truth reaches its boolean column, and a date, time or number a create leaves
// empty is stored as NULL, not as the column default, where the attribute may be omitted.
func TestThePostgresExecutorStoresTruthsAndEmptyOmittableValues(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_typed_contacts without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	const drop = `drop table if exists public.pg_typed_contacts`
	if _, err := db.ExecContext(ctx, drop); err != nil {
		t.Fatalf("reset table: %v", err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), drop) })
	if _, err := db.ExecContext(ctx, `create table public.pg_typed_contacts (
		contact_id bigint primary key, active boolean not null, since date not null,
		due date, credit numeric(10,2), visits bigint default 7, memo text,
		seen timestamptz default now(), call_at varchar(5) default '00:00')`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	world := typedValueWorld()
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive the store mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: world}, mappings)
	if err != nil {
		t.Fatalf("build the store: %v", err)
	}
	invoker := command.Invoker{
		World: world, Authorizer: command.ReferenceAuthorizer{},
		Executor: command.PostgresDataExecutor{World: world, Store: store},
	}
	invoke := func(request command.Request) {
		t.Helper()
		if _, err := invoker.Invoke(ctx, request); err != nil {
			t.Fatalf("%s %v: %v", request.Capability, request.Inputs, err)
		}
	}
	// PostgreSQL itself writes the whole table as text; NULL prints as <null>.
	stored := func(want string) {
		t.Helper()
		var got string
		if err := db.QueryRowContext(ctx, `select coalesce(string_agg(concat_ws('|', contact_id, active, since,
			coalesce(due::text, '<null>'), coalesce(credit::text, '<null>'), coalesce(visits::text, '<null>'),
			coalesce('[' || memo || ']', '<null>'),
			coalesce((seen at time zone 'UTC')::text, '<null>'), coalesce(call_at, '<null>')), ' ' order by contact_id), '') from public.pg_typed_contacts`).Scan(&got); err != nil {
			t.Fatalf("read the table: %v", err)
		}
		if got != want {
			t.Fatalf("table\n got %s\nwant %s", got, want)
		}
	}
	create, update := semantic.DataEffectCreate, semantic.DataEffectUpdate

	invoke(typedValueRequest(create, "1", "true", "2026-12-24", "2027-01-31", "12.50", "0", "x"))
	invoke(typedValueRequest(create, "2", "false", "2026-12-24", "", "", "", ""))
	const created = `1|t|2026-12-24|2027-01-31|12.50|0|[x]|2026-12-24 00:30:00|09:30 2|f|2026-12-24|<null>|<null>|<null>|[]|<null>|<null>`
	stored(created)

	refuseInput(t, invoker, typedValueRequest(create, "3", "true", "", "", "", "", ""), "since")
	refuseInput(t, invoker, typedValueRequest(create, "3", "", "2026-12-24", "", "", "", ""), "active")
	refuseInput(t, invoker, typedValueRequest(create, "3", "true", "2026-12-24", "2026-02-30", "", "", ""), "due")
	refuseInput(t, invoker, typedValueRequest(create, "3", "true", "2026-12-24", " ", "", "", ""), "due")
	missing := typedValueRequest(create, "3", "true", "2026-12-24", "", "", "", "")
	delete(missing.Inputs, "due")
	refuseInput(t, invoker, missing, "due")
	// Emptying a stored value by an update is not what a create leaves out.
	refuseInput(t, invoker, typedValueRequest(update, "1", "true", "2026-12-24", "", "12.50", "0", "x"), "due")
	stored(created)

	// The truth the caller read decides whether the update applies.
	change := typedValueRequest(update, "1", "false", "2026-12-24", "2027-01-31", "12.50", "0", "x")
	truth := "false"
	change.ExpectedState = map[string]*string{}
	for name, value := range change.Inputs { // every other value is the stored one
		if name != "contact_id" {
			change.ExpectedState[name] = &value
		}
	}
	change.ExpectedState["active"] = &truth
	var conflict *saveunit.ExpectedStateConflict
	if _, err := invoker.Invoke(ctx, change); !errors.As(err, &conflict) {
		t.Fatalf("err=%v, want the expected-state conflict", err)
	}
	stored(created)
	truth = "true"
	invoke(change)
	stored(strings.Replace(created, "1|t|", "1|f|", 1))
}
