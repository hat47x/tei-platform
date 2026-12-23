package command

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// A Capability that declares `detailGuard digest` requires the caller to state
// the digest. An executor that has no way to receive it must refuse, as the
// single-row adapter and the run plan already do.
func TestADeclaredDetailGuardIsNotDroppedByThePostgresExecutor(t *testing.T) {
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" || os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Skip("real PostgreSQL evidence unavailable")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`DROP TABLE IF EXISTS public.guard_request`,
		`CREATE TABLE public.guard_request (request_no text PRIMARY KEY, state text NOT NULL, rev bigint NOT NULL)`,
		`INSERT INTO public.guard_request VALUES ('R1','open',7)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	defer db.Exec(`DROP TABLE IF EXISTS public.guard_request`)

	const approve = core.CanonicalID("desk.request.approve")
	world := ir.World{
		Applications: []application.Application{{ID: "desk_app", SemanticUses: []core.CanonicalID{"desk"}, Patterns: []application.Pattern{{
			ID: "desk_app.approve", Kind: application.PatternRecord, Data: "desk.request", Capability: approve,
			Transition: &application.Transition{Attribute: "desk.request.state", From: "open", To: "approved"},
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: approve,
				Inputs: []application.CommandInputBinding{{Name: "no", Attribute: "desk.request.no"}}}}},
		}}}},
		Semantics: []semantic.Namespace{{ID: "desk",
			Data: []semantic.Data{{ID: "desk.request", Attributes: []semantic.Attribute{
				{ID: "desk.request.no", TypeRef: "std.identifier"}, {ID: "desk.request.state", TypeRef: "std.text"}, {ID: "desk.request.rev", TypeRef: "std.integer"}}}},
			Capabilities: []semantic.Capability{{ID: approve, DetailGuard: semantic.DetailGuardDigest,
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "desk.request"},
				Inputs: []semantic.Parameter{{Name: "no", Type: "std.identifier"}}}},
		}},
		Persistence: []persistence.Mapping{{ID: "desk_db.request", SemanticData: "desk.request", Table: "public.guard_request",
			PrimaryKey: []core.CanonicalID{"desk.request.no"}, VersionAttribute: "desk.request.rev",
			Columns: []persistence.ColumnMapping{
				{Attribute: "desk.request.no", Column: "request_no", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "desk.request.state", Column: "state", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "desk.request.rev", Column: "rev", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			}}},
	}
	mappings, err := PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, WorldSemantics{World: world}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	open, version := "open", "7"
	_, err = PostgresDataExecutor{World: world, Store: store,
		FixedValues: map[core.CanonicalID]string{"desk.request.state": "approved"},
	}.Execute(context.Background(), Request{Application: "desk_app", Pattern: "desk_app.approve", Capability: approve,
		Inputs: map[string]string{"no": "R1"}, ExpectedState: map[string]*string{"desk.request.state": &open}, ExpectedVersion: &version})
	var state string
	var rev int64
	if e := db.QueryRow(`select state, rev from public.guard_request`).Scan(&state, &rev); e != nil {
		t.Fatal(e)
	}
	t.Logf("err=%v stored=%s/%d", err, state, rev)
	if err == nil || state != "open" || rev != 7 {
		t.Errorf("the declared detail guard was dropped: err=%v stored=%s/%d, want a refusal and open/7", err, state, rev)
	}
}
