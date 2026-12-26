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
	markLength := 3
	attributes := []semantic.Attribute{
		{ID: "crm.contact.contact_id", Symbol: "contact_id", TypeRef: "std.integer", Required: true},
		{ID: "crm.contact.active", Symbol: "active", TypeRef: "std.boolean", Required: true},
		{ID: "crm.contact.since", Symbol: "since", TypeRef: "std.date", Required: true},
		{ID: "crm.contact.due", Symbol: "due", TypeRef: "std.date"},
		{ID: "crm.contact.credit", Symbol: "credit", TypeRef: "std.decimal"},
		{ID: "crm.contact.visits", Symbol: "visits", TypeRef: "std.integer"},
		{ID: "crm.contact.memo", Symbol: "memo", TypeRef: "crm.mark", MaxLength: &markLength},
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
		Semantics: []semantic.Namespace{{
			ID: "crm", Data: []semantic.Data{{ID: "crm.contact", Attributes: attributes}},
			Types: []semantic.Type{{ID: "crm.mark", Symbol: "mark", Kind: semantic.TypeAlias, Underlying: "std.text", Values: []string{"x", "ABCD"}}},
		}},
		Persistence: []persistence.Mapping{mapping},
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
	// The column is text, so only the attribute's max-length holds this one.
	refuseInput(t, invoker, typedValueRequest(create, "3", "true", "2026-12-24", "", "", "", "ABCD"), "memo")
	for _, outside := range []string{"y", " "} {
		if _, err := invoker.Invoke(ctx, typedValueRequest(create, "3", "true", "2026-12-24", "", "", "", outside)); err == nil {
			t.Fatalf("memo %q is outside its declared values and was stored", outside)
		}
	}
	missing := typedValueRequest(create, "3", "true", "2026-12-24", "", "", "", "")
	delete(missing.Inputs, "due")
	refuseInput(t, invoker, missing, "due")
	// Emptying a stored value by an update is not what a create leaves out.
	refuseInput(t, invoker, typedValueRequest(update, "1", "true", "2026-12-24", "", "12.50", "0", "x"), "due")
	stored(created)

	// The truth the caller read decides whether the update applies.
	change := typedValueRequest(update, "1", "false", "2026-12-24", "2027-01-31", "12.50", "0", "x")
	truth, old := "false", "ABCD"
	change.ExpectedState = map[string]*string{"active": &truth}
	for name, value := range change.Inputs { // every other value is the stored one
		if name != "contact_id" && name != "active" {
			change.ExpectedState[name] = &value
		}
	}
	var conflict *saveunit.ExpectedStateConflict
	if _, err := invoker.Invoke(ctx, change); !errors.As(err, &conflict) {
		t.Fatalf("err=%v, want the expected-state conflict", err)
	}
	stored(created)
	truth = "true"
	invoke(change)
	stored(strings.Replace(created, "1|t|", "1|f|", 1))
	// A value longer than its declared length is refused when changed and kept when it was already there.
	change.Inputs["memo"], truth = "ABCD", "false"
	refuseInput(t, invoker, change, "memo")
	if _, err := db.ExecContext(ctx, `update public.pg_typed_contacts set memo = 'ABCD' where contact_id = 1`); err != nil {
		t.Fatal(err)
	}
	change.ExpectedState["memo"] = &old
	invoke(change)
	stored(strings.Replace(strings.Replace(created, "1|t|", "1|f|", 1), "[x]", "[ABCD]", 1))
	// A choice left empty is one an update may send back.
	change.Inputs["memo"], truth = "", "false"
	invoke(change)
	stored(strings.Replace(strings.Replace(created, "1|t|", "1|f|", 1), "[x]", "[]", 1))
}

// A caller may state what it read in the typed field, under a reserved input
// name, by the attribute's full or local name, or in both places. An old value
// wider than its column is kept under every spelling, and only a changed one is
// asked whether it fits.
func TestEverySpellingOfAReadValueKeepsAnOldValueOnRealPostgres(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_read_spellings without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.pg_read_spellings`) })
	if _, err := db.Exec(`drop table if exists public.pg_read_spellings;
		create table public.pg_read_spellings (contact_id bigint primary key, credit numeric, visits bigint not null)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	const full, local = "crm.contact.credit", "credit"
	text := func(value string) *string { return &value }
	none := map[string]string{}
	for _, immutable := range []bool{false, true} {
		world, precision, scale := typedValueWorld(), 12, 3
		data, mapping := &world.Semantics[0].Data[0], &world.Persistence[0]
		data.Attributes = []semantic.Attribute{data.Attributes[0], data.Attributes[4], data.Attributes[5]}
		data.Attributes[1].Immutable = immutable
		data.Attributes[2].Required = true
		mapping.Columns = []persistence.ColumnMapping{mapping.Columns[0], mapping.Columns[4], mapping.Columns[5]}
		mapping.Columns[2].Nullability = persistence.Required
		mapping.Columns[1].Precision, mapping.Columns[1].Scale = &precision, &scale
		mapping.Table, mapping.VersionAttribute = "public.pg_read_spellings", "crm.contact.visits"
		update := &world.Semantics[0].Capabilities[1]
		update.Inputs = []semantic.Parameter{update.Inputs[0], update.Inputs[4]}
		mappings, err := command.PostgresMappingsFromWorld(world)
		if err != nil {
			t.Fatalf("mappings: %v", err)
		}
		store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: world}, mappings)
		if err != nil {
			t.Fatalf("store: %v", err)
		}
		invoker := command.Invoker{
			World: world, Executor: command.PostgresDataExecutor{World: world, Store: store},
			UnitOfWork: &command.MemoryUnitOfWork{}, Authorizer: command.ReferenceAuthorizer{},
		}
		changed, differs := "applied", "COMMAND_RESOURCE_CONFLICT"
		if immutable {
			changed, differs = "COMMAND_BUSINESS_DENIED", "COMMAND_BUSINESS_DENIED"
		}
		for _, c := range []struct {
			name, sent, version string
			typed               map[string]*string
			reserved            map[string]string
			want                string
		}{
			{"reserved full name", "1.2345", "7", nil, map[string]string{full: "1.2345"}, "applied"},
			{"reserved local name", "1.2345", "7", nil, map[string]string{local: "1.2345"}, "applied"},
			{"typed full name", "1.2345", "7", map[string]*string{full: text("1.2345")}, none, "applied"},
			{"typed local name", "1.2345", "7", map[string]*string{local: text("1.2345")}, none, "applied"},
			{"both agree", "1.2345", "7", map[string]*string{full: text("1.2345")}, map[string]string{full: "1.2345"}, "applied"},
			{"both agree, two names", "1.2345", "7", map[string]*string{full: text("1.2345")}, map[string]string{local: "1.2345"}, "applied"},
			{"both disagree", "1.2345", "7", map[string]*string{full: text("1.2345")}, map[string]string{full: "1.5"}, "INVALID_COMMAND_INPUT"},
			{"both disagree, two names", "1.2345", "7", map[string]*string{full: text("1.2345")}, map[string]string{local: "1.5"}, "INVALID_COMMAND_INPUT"},
			{"read value was NULL", "1.2345", "7", map[string]*string{full: nil}, none, "INVALID_COMMAND_INPUT"},
			{"nothing read", "1.2345", "7", nil, none, "INVALID_COMMAND_INPUT"},
			{"changed, does not fit", "1.2346", "7", map[string]*string{full: text("1.2345")}, none, "INVALID_COMMAND_INPUT"},
			{"changed, fits", "2.5", "7", map[string]*string{full: text("1.2345")}, none, changed},
			{"false read value", "9.8765", "7", map[string]*string{full: text("9.8765")}, none, differs},
			{"stale version", "1.2345", "6", map[string]*string{full: text("1.2345")}, none, "COMMAND_RESOURCE_CONFLICT"},
		} {
			if _, err := db.Exec(`delete from public.pg_read_spellings; insert into public.pg_read_spellings values (1, 1.2345, 7)`); err != nil {
				t.Fatalf("seed: %v", err)
			}
			row := func() (credit, visits, writer string) {
				if err := db.QueryRow(`select credit::text, visits::text, xmin::text from public.pg_read_spellings`).Scan(&credit, &visits, &writer); err != nil {
					t.Fatalf("read back: %v", err)
				}
				return
			}
			_, _, before := row()
			inputs := map[string]string{"contact_id": "1", "credit": c.sent}
			for attribute, value := range c.reserved {
				inputs["expected:"+attribute] = value
			}
			_, err := invoker.Invoke(context.Background(), command.Request{
				Application: "crm_app", Pattern: "crm_app.update", Capability: "crm.contact.update",
				Inputs: inputs, ExpectedState: c.typed, ExpectedVersion: &c.version,
			})
			got := "applied"
			var refusal *command.ExecutionError
			if errors.As(err, &refusal) {
				got = refusal.Code
			} else if err != nil {
				got = err.Error()
			}
			credit, visits, writer := row()
			wantCredit, wantVisits := "1.2345", "7"
			// The stored value sent back completes without a write: the version stays.
			wantWrite := c.want == "applied" && c.sent != "1.2345"
			if wantWrite {
				wantCredit, wantVisits = c.sent, "8"
			}
			if got != c.want || credit != wantCredit || visits != wantVisits || (writer != before) != wantWrite {
				t.Errorf("immutable=%v %s: got %s credit=%s visits=%s rewritten=%v, want %s (%v)", immutable, c.name, got, credit, visits, writer != before, c.want, err)
			}
		}
	}
}
