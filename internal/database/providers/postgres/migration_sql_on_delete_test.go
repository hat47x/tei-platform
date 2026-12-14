package postgres

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The declared on-delete policy reaches the DDL: cascade renders ON DELETE
// CASCADE, restrict renders ON DELETE RESTRICT, and preserve is refused because
// a clause-less key enforces NO ACTION — the opposite of what preserve states.
func TestRenderMigrationSQLCarriesTheOnDeletePolicy(t *testing.T) {
	fkChange := func(policy string) schemadiff.Change {
		return schemadiff.Change{
			Kind: schemadiff.AddForeignKey, Table: "public.child",
			ForeignKey: &physical.ForeignKey{
				Name: "child_parent_fk", Columns: []string{"parent_id"},
				ReferencedSchema: "public", ReferencedTable: "parent",
				ReferencedColumns: []string{"id"}, OnDelete: policy,
			}}
	}
	render := func(policy string) ([]string, error) {
		diff := schemadiff.Diff{Database: "sales_core", Changes: []schemadiff.Change{fkChange(policy)}}
		observation := SchemaObservation{
			Snapshot: physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{
				{Schema: "public", Name: "child", Columns: []physical.Column{
					{Name: "parent_id", PhysicalType: "bigint"},
				}},
			}},
			PartitionObservationComplete: true,
			ConstraintData: []ConstraintDataCheck{{
				Kind: ConstraintDataForeignKey, Table: "public.child",
				Columns: []string{"parent_id"}, ReferencedTable: "public.parent",
				ReferencedColumns: []string{"id"}, Observed: true,
			}},
		}
		return RenderMigrationSQLWithObservation(diff, observation)
	}

	statements, err := render("cascade")
	if err != nil {
		t.Fatalf("cascade: %v", err)
	}
	if !strings.Contains(statements[0], "ON DELETE CASCADE") {
		t.Fatalf("cascade did not reach the clause: %s", statements[0])
	}

	statements, err = render("restrict")
	if err != nil {
		t.Fatalf("restrict: %v", err)
	}
	if !strings.Contains(statements[0], "ON DELETE RESTRICT") {
		t.Fatalf("restrict did not reach the clause: %s", statements[0])
	}

	statements, err = render("")
	if err != nil {
		t.Fatalf("no policy: %v", err)
	}
	if strings.Contains(statements[0], "ON DELETE") {
		t.Fatalf("a key stating no policy must render no clause: %s", statements[0])
	}

	if _, err := render("preserve"); err == nil {
		t.Fatalf("preserve was rendered; rendering it would enforce NO ACTION, the opposite of the stated policy")
	} else if !strings.Contains(err.Error(), "preserve") {
		t.Fatalf("the refusal does not name the policy: %v", err)
	}
}

// Real PostgreSQL: the clause the DDL creates is enforced. Deleting the
// referenced row deletes the referencing rows under cascade, and is refused
// under restrict. This is the observation the correspondence check's carried
// case rests on: the policy is not a comment, it is what the database does.
func TestOnDeletePolicyIsEnforcedByRealPostgres(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ON_DELETE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ON_DELETE_PG_DSN unset")
	}
	if os.Getenv("TEI_ON_DELETE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the on-delete tables without the explicit disposable "+
			"database confirmation (want TEI_ON_DELETE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	drops := []string{
		"drop table if exists public.on_delete_restrict_child",
		"drop table if exists public.on_delete_cascade_child",
		"drop table if exists public.on_delete_parent",
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})

	// The statements come from the renderer, so the test observes what TEI
	// ships, not hand-written DDL. Adding a key to an existing table goes through
	// ObserveConstraintData, which counts the existing rows on the live database
	// before the render resolves.
	render := func(fk physical.ForeignKey, table string) string {
		diff := schemadiff.Diff{Database: "sales_core", Changes: []schemadiff.Change{{
			Kind: schemadiff.AddForeignKey, Table: table, ForeignKey: &fk,
		}}}
		base := SchemaObservation{
			Snapshot:                     physical.SchemaSnapshot{Database: "sales_core"},
			Partitions:                   []PartitionRelation{},
			PartitionObservationComplete: true,
		}
		provider := Provider{Catalog: SQLCatalogReader{DB: db}}
		observed, err := provider.ObserveConstraintData(ctx, base, diff)
		if err != nil {
			t.Fatalf("observe %s: %v", table, err)
		}
		statements, err := RenderMigrationSQLWithObservation(diff, observed)
		if err != nil {
			t.Fatalf("render %s: %v", table, err)
		}
		return statements[0]
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	exec(`create table public.on_delete_parent ("id" bigint primary key)`)
	exec(`create table public.on_delete_cascade_child ("id" bigint primary key, "parent_id" bigint not null)`)
	exec(`create table public.on_delete_restrict_child ("id" bigint primary key, "parent_id" bigint not null)`)
	// The observation's snapshot must describe the tables as they are now, so the
	// readiness assessment sees the child tables exist.
	snapshotTables := func() physical.SchemaSnapshot {
		return physical.SchemaSnapshot{Database: "sales_core", Tables: []physical.Table{
			{Schema: "public", Name: "on_delete_parent", Columns: []physical.Column{
				{Name: "id", PhysicalType: "bigint"}}, PrimaryKey: []string{"id"}},
			{Schema: "public", Name: "on_delete_cascade_child", Columns: []physical.Column{
				{Name: "id", PhysicalType: "bigint"}, {Name: "parent_id", PhysicalType: "bigint"}},
				PrimaryKey: []string{"id"}},
			{Schema: "public", Name: "on_delete_restrict_child", Columns: []physical.Column{
				{Name: "id", PhysicalType: "bigint"}, {Name: "parent_id", PhysicalType: "bigint"}},
				PrimaryKey: []string{"id"}},
		}}
	}
	_ = snapshotTables
	exec(render(physical.ForeignKey{
		Name: "cascade_child_parent", Columns: []string{"parent_id"},
		ReferencedSchema: "public", ReferencedTable: "on_delete_parent",
		ReferencedColumns: []string{"id"}, OnDelete: "cascade",
	}, "public.on_delete_cascade_child"))
	exec(render(physical.ForeignKey{
		Name: "restrict_child_parent", Columns: []string{"parent_id"},
		ReferencedSchema: "public", ReferencedTable: "on_delete_parent",
		ReferencedColumns: []string{"id"}, OnDelete: "restrict",
	}, "public.on_delete_restrict_child"))

	exec(`insert into public.on_delete_parent values (1), (2)`)
	exec(`insert into public.on_delete_cascade_child values (11, 1)`)
	exec(`insert into public.on_delete_restrict_child values (21, 2)`)

	// cascade: deleting the parent removes the referencing rows.
	if _, err := db.ExecContext(ctx, `delete from public.on_delete_parent where id = 1`); err != nil {
		t.Fatalf("the cascade delete was refused: %v", err)
	}
	var cascaded int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.on_delete_cascade_child where parent_id = 1`).Scan(&cascaded); err != nil {
		t.Fatalf("count cascade child: %v", err)
	}
	if cascaded != 0 {
		t.Fatalf("cascade left %d referencing row(s); the policy is not enforced", cascaded)
	}

	// restrict: deleting the referenced row is refused, and the row survives.
	if _, err := db.ExecContext(ctx, `delete from public.on_delete_parent where id = 2`); err == nil {
		t.Fatalf("the restrict delete was accepted; the policy is not enforced")
	} else if !strings.Contains(err.Error(), "restrict_child_parent") {
		t.Fatalf("the refusal does not name the restrict constraint: %v", err)
	}
	var restricted int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.on_delete_parent where id = 2`).Scan(&restricted); err != nil {
		t.Fatalf("count parent: %v", err)
	}
	if restricted != 1 {
		t.Fatalf("the parent row is gone after a refused delete")
	}
}

// The whole loop, on a real database: what the database ENFORCES is read back
// and compared with what the declaration states, and a difference is planned and
// applied. Before this, the observation carried no delete action and the diff
// compared foreign keys by name only, so a declaration of `cascade` against a
// database enforcing NO ACTION produced an empty plan.
func TestTheObservedDeleteActionIsComparedAndChangedByARealPlan(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ON_DELETE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ON_DELETE_PG_DSN unset")
	}
	if os.Getenv("TEI_ON_DELETE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the on-delete tables without the explicit disposable "+
			"database confirmation (want TEI_ON_DELETE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	drops := []string{
		"drop table if exists public.policy_child",
		"drop table if exists public.policy_parent",
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})

	// The existing database: a key the database enforces as NO ACTION (the
	// default when no clause is written).
	for _, statement := range []string{
		`create table public.policy_parent ("id" bigint primary key)`,
		`create table public.policy_child (
			"id" bigint primary key,
			"parent_id" bigint not null,
			constraint policy_child_parent_fk foreign key ("parent_id") references public.policy_parent ("id")
		)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	reader := SQLCatalogReader{DB: db}
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(databaseName),
		Definition: core.MustCanonicalID(databaseName),
		Provider:   environment.ProviderPostgres,
	}
	introspect := func(t *testing.T) physical.SchemaSnapshot {
		t.Helper()
		snapshot, err := Provider{Catalog: reader}.Introspect(ctx, instance)
		if err != nil {
			t.Fatalf("introspect: %v", err)
		}
		return snapshot
	}
	deleteActionOf := func(t *testing.T, snapshot physical.SchemaSnapshot, table, name string) string {
		t.Helper()
		for _, observed := range snapshot.Tables {
			if observed.Name != table {
				continue
			}
			for _, fk := range observed.ForeignKeys {
				if fk.Name == name {
					return fk.OnDelete
				}
			}
		}
		t.Fatalf("the observation has no key %s on %s", name, table)
		return ""
	}

	// 1. The observation states what the database enforces.
	observed := introspect(t)
	if got := deleteActionOf(t, observed, "policy_child", "policy_child_parent_fk"); got != physical.OnDeleteNoAction {
		t.Fatalf("observed on-delete = %q, want %q (the key was created without a clause)", got, physical.OnDeleteNoAction)
	}

	// 2. A declaration that matches produces no change. The desired snapshot is
	// the observation with the key's action written as the declaration states it.
	desire := func(action string) physical.SchemaSnapshot {
		out := observed
		out.Tables = append([]physical.Table(nil), observed.Tables...)
		for i := range out.Tables {
			if out.Tables[i].Name != "policy_child" {
				continue
			}
			out.Tables[i].ForeignKeys = append([]physical.ForeignKey(nil), out.Tables[i].ForeignKeys...)
			for j := range out.Tables[i].ForeignKeys {
				out.Tables[i].ForeignKeys[j].OnDelete = action
			}
		}
		return out
	}
	plan := func(t *testing.T, desired physical.SchemaSnapshot) schemadiff.Diff {
		t.Helper()
		diff, err := schemadiff.Compare(desired.Normalize(), observed.Normalize())
		if err != nil {
			t.Fatalf("compare: %v", err)
		}
		return diff
	}

	if diff := plan(t, desire(physical.OnDeleteNoAction)); len(diff.Changes) != 0 {
		t.Fatalf("a declaration that matches the database produced %#v", diff.Changes)
	}
	if diff := plan(t, desire("")); len(diff.Changes) != 0 {
		t.Fatalf("an unstated policy against NO ACTION produced %#v: they are the same enforcement", diff.Changes)
	}

	// 3. A declaration of cascade against NO ACTION is drift, and the plan is the
	// drop of the observed key plus the add that carries the declared action.
	diff := plan(t, desire(physical.OnDeleteCascade))
	if len(diff.Changes) != 2 ||
		diff.Changes[0].Kind != schemadiff.DropForeignKey ||
		diff.Changes[1].Kind != schemadiff.AddForeignKey {
		t.Fatalf("changes=%#v, want the drop and the add", diff.Changes)
	}

	provider := Provider{Catalog: reader}
	observation, err := provider.ObserveConstraintData(ctx,
		SchemaObservation{Snapshot: observed, PartitionObservationComplete: true}, diff)
	if err != nil {
		t.Fatalf("observe constraint data: %v", err)
	}
	statements, err := RenderMigrationSQLWithObservation(diff, observation)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	// 4. The database now enforces the declared action, and does so visibly.
	after := introspect(t)
	if got := deleteActionOf(t, after, "policy_child", "policy_child_parent_fk"); got != physical.OnDeleteCascade {
		t.Fatalf("after applying the plan, on-delete = %q, want %q", got, physical.OnDeleteCascade)
	}
	if _, err := db.ExecContext(ctx, `insert into public.policy_parent values (1)`); err != nil {
		t.Fatalf("insert parent: %v", err)
	}
	if _, err := db.ExecContext(ctx, `insert into public.policy_child values (11, 1)`); err != nil {
		t.Fatalf("insert child: %v", err)
	}
	if _, err := db.ExecContext(ctx, `delete from public.policy_parent where id = 1`); err != nil {
		t.Fatalf("the cascade delete was refused: %v", err)
	}
	var lines int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.policy_child where parent_id = 1`).Scan(&lines); err != nil {
		t.Fatalf("count children: %v", err)
	}
	if lines != 0 {
		t.Fatalf("the applied cascade left %d child row(s)", lines)
	}
	// An empty plan afterwards: the database now matches the declaration.
	observed = introspect(t)
	if diff := plan(t, desire(physical.OnDeleteCascade)); len(diff.Changes) != 0 {
		t.Fatalf("after the change the plan is not empty: %#v", diff.Changes)
	}
}

// The update side of a foreign key, on a real database. TEI's declaration
// language states no update-time related-row policy (internal/semantic locks the
// relation to on-delete), so the observation records what the database enforces
// and the diff reports a non-default action as UNDERDECLARED rather than as a
// change or as a match. A plan for an unrelated change must still render: TEI
// does not rewrite a behaviour it cannot declare.
func TestTheObservedUpdateActionIsReportedAsUndeclared(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ON_DELETE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ON_DELETE_PG_DSN unset")
	}
	if os.Getenv("TEI_ON_DELETE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the update-action tables without the explicit disposable "+
			"database confirmation (want TEI_ON_DELETE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	drops := []string{
		"drop table if exists public.upd_child cascade",
		"drop table if exists public.upd_parent cascade",
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})

	reader := SQLCatalogReader{DB: db}
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(databaseName),
		Definition: core.MustCanonicalID(databaseName),
		Provider:   environment.ProviderPostgres,
	}
	introspect := func(t *testing.T) physical.SchemaSnapshot {
		t.Helper()
		snapshot, err := Provider{Catalog: reader}.Introspect(ctx, instance)
		if err != nil {
			t.Fatalf("introspect: %v", err)
		}
		return snapshot
	}
	keyOf := func(t *testing.T, snapshot physical.SchemaSnapshot, table, name string) physical.ForeignKey {
		t.Helper()
		for _, observed := range snapshot.Tables {
			if observed.Name != table {
				continue
			}
			for _, fk := range observed.ForeignKeys {
				if fk.Name == name {
					return fk
				}
			}
		}
		t.Fatalf("the observation has no key %s on %s", name, table)
		return physical.ForeignKey{}
	}

	// 1. A key created without a clause: the database reports NO ACTION, and the
	// model's silence about updates is not a difference.
	for _, statement := range []string{
		`create table public.upd_parent ("id" bigint primary key)`,
		`create table public.upd_child (
			"id" bigint primary key,
			"parent_id" bigint,
			"note" text,
			constraint upd_child_parent_fk foreign key ("parent_id") references public.upd_parent ("id")
		)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	observed := introspect(t)
	if got := keyOf(t, observed, "upd_child", "upd_child_parent_fk").OnUpdate; got != physical.OnDeleteNoAction {
		t.Fatalf("observed on-update = %q, want %q", got, physical.OnDeleteNoAction)
	}
	if diff, err := schemadiff.Compare(observed.Normalize(), observed.Normalize()); err != nil {
		t.Fatalf("compare: %v", err)
	} else if len(diff.Undeclared) != 0 {
		t.Fatalf("a default update action is reported undeclared: %#v", diff.Undeclared)
	}

	// 2. The database enforces ON UPDATE CASCADE. The observation states it, and
	// the diff reports it as undeclared — not as a change.
	if _, err := db.ExecContext(ctx, `drop table public.upd_child`); err != nil {
		t.Fatalf("recreate child: %v", err)
	}
	if _, err := db.ExecContext(ctx, `create table public.upd_child (
		"id" bigint primary key,
		"parent_id" bigint,
		"note" text,
		constraint upd_child_parent_fk foreign key ("parent_id") references public.upd_parent ("id") on update cascade
	)`); err != nil {
		t.Fatalf("create child: %v", err)
	}
	observed = introspect(t)
	if got := keyOf(t, observed, "upd_child", "upd_child_parent_fk").OnUpdate; got != physical.OnDeleteCascade {
		t.Fatalf("observed on-update = %q, want %q", got, physical.OnDeleteCascade)
	}

	diff, err := schemadiff.Compare(observed.Normalize(), observed.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if len(diff.Changes) != 0 {
		t.Fatalf("changes=%#v: the enforced update action must not be planned as drift", diff.Changes)
	}
	if len(diff.Undeclared) != 1 {
		t.Fatalf("undeclared=%#v, want the update action named", diff.Undeclared)
	}
	entry := diff.Undeclared[0]
	if entry.Kind != schemadiff.UndeclaredForeignKeyOnUpdate ||
		entry.ObjectName != "upd_child_parent_fk" ||
		physical.EffectiveForeignKeyAction(entry.ActualValue) != physical.OnDeleteCascade {
		t.Fatalf("undeclared entry=%+v", entry)
	}

	// 3. It does not block an unrelated plan: a column addition on the same table
	// still renders while the undeclared update action is reported alongside.
	desired := observed
	desired.Tables = append([]physical.Table(nil), observed.Tables...)
	for i := range desired.Tables {
		if desired.Tables[i].Name != "upd_child" {
			continue
		}
		desired.Tables[i].Columns = append(append([]physical.Column(nil), desired.Tables[i].Columns...),
			physical.Column{Name: "added_later", PhysicalType: "text", Nullable: true})
	}
	planDiff, err := schemadiff.Compare(desired.Normalize(), observed.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if len(planDiff.Changes) != 1 || planDiff.Changes[0].Kind != schemadiff.AddColumn {
		t.Fatalf("changes=%#v, want the column addition", planDiff.Changes)
	}
	if len(planDiff.Undeclared) != 1 {
		t.Fatalf("undeclared=%#v, want the update action carried alongside", planDiff.Undeclared)
	}
	statements, err := RenderMigrationSQL(planDiff)
	if err != nil {
		t.Fatalf("an unrelated plan was blocked by the undeclared update action: %v", err)
	}
	if len(statements) != 1 {
		t.Fatalf("statements=%#v", statements)
	}
	if _, err := db.ExecContext(ctx, statements[0]); err != nil {
		t.Fatalf("%s: %v", statements[0], err)
	}
}

// The database still cascades the parent key update, so the undeclared action is
// real: an update to the referenced key rewrites the referencing rows.
func TestTheObservedUpdateCascadeIsEnforced(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ON_DELETE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ON_DELETE_PG_DSN unset")
	}
	if os.Getenv("TEI_ON_DELETE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the update-action tables without the explicit disposable "+
			"database confirmation (want TEI_ON_DELETE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	for _, statement := range []string{
		"drop table if exists public.upd2_child cascade",
		"drop table if exists public.upd2_parent cascade",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range []string{
			"drop table if exists public.upd2_child cascade",
			"drop table if exists public.upd2_parent cascade",
		} {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})
	for _, statement := range []string{
		`create table public.upd2_parent ("id" bigint primary key)`,
		`create table public.upd2_child ("id" bigint primary key, "parent_id" bigint,
			constraint upd2_child_parent_fk foreign key ("parent_id") references public.upd2_parent ("id") on update cascade)`,
		`insert into public.upd2_parent values (1)`,
		`insert into public.upd2_child values (11, 1)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	// The undeclared action is real: changing the parent key rewrites the child.
	if _, err := db.ExecContext(ctx, `update public.upd2_parent set id = 2 where id = 1`); err != nil {
		t.Fatalf("the cascading update was refused: %v", err)
	}
	var parentID int64
	if err := db.QueryRowContext(ctx, `select parent_id from public.upd2_child where id = 11`).Scan(&parentID); err != nil {
		t.Fatalf("read child: %v", err)
	}
	if parentID != 2 {
		t.Fatalf("child parent_id = %d, want 2: the database did not cascade the update", parentID)
	}
}
