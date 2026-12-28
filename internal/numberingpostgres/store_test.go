package numberingpostgres

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"tei/internal/numbering"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

// These tests create and reset a table. A missing DSN skips them; a supplied DSN
// must explicitly select the confirmed disposable fixture. Neither a skip nor a
// successful fixture run qualifies a production database.
//
// Why a separate suite at all: the SQLite store keeps two writers apart with
// _txlock=immediate and a single connection. PostgreSQL has no such trick here; it
// keeps them apart with the WHERE clause on the version alone. The invariant is the
// same, the mechanism is not, so the invariant has to be pressed on this store too.

const numberingFixture = "tei_fixture"

func fixtureConfig(common, legacy, confirmation string) (*pgx.ConnConfig, error) {
	if common == "" {
		common = legacy
	} else if legacy != "" && legacy != common {
		return nil, errors.New("TEI_NUMBERING_POSTGRES_DSN conflicts with TEI_TEST_POSTGRES_DSN; use only the intended fixture DSN")
	}
	if common == "" {
		return nil, nil
	}
	if confirmation != numberingFixture {
		return nil, errors.New("confirm the disposable database with TEI_TEST_POSTGRES_CONFIRM_ISOLATED=tei_fixture")
	}

	// pgx fills in missing settings from the environment or a service file. For
	// keyword DSNs, supply an empty first dbname so only an explicit setting can
	// override it. For URIs, require the database in the path, not a query override.
	if strings.HasPrefix(common, "postgres://") || strings.HasPrefix(common, "postgresql://") {
		u, err := url.Parse(common)
		if err != nil || u.Path != "/"+numberingFixture || u.Query().Has("dbname") || u.Query().Has("database") {
			return nil, errors.New("name /tei_fixture in the PostgreSQL URI without a database override")
		}
	} else {
		common = "dbname='' " + common
	}
	cfg, err := pgx.ParseConfig(common)
	if err != nil || cfg.Database != numberingFixture {
		// A pgx parse error may contain fragments of the original DSN.
		return nil, errors.New("supply a valid PostgreSQL DSN explicitly naming tei_fixture")
	}
	// Open creates the table immediately. Check every physical connection before
	// it enters the pool, including connections made on reopen.
	cfg.AfterConnect = func(ctx context.Context, conn *pgconn.PgConn) error {
		r := conn.ExecParams(ctx, "SELECT pg_catalog.current_database()", nil, nil, nil, nil).Read()
		if r.Err != nil || len(r.Rows) != 1 || len(r.Rows[0]) != 1 || string(r.Rows[0][0]) != numberingFixture {
			return errors.New("cannot verify the connection to tei_fixture; refusing to modify it")
		}
		return nil
	}
	return cfg, nil
}

func postgresDSN(t *testing.T) string {
	t.Helper()
	cfg, err := fixtureConfig(os.Getenv("TEI_TEST_POSTGRES_DSN"), os.Getenv("TEI_NUMBERING_POSTGRES_DSN"), os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg == nil {
		t.Skip("set TEI_TEST_POSTGRES_DSN and confirm the disposable tei_fixture to run the PostgreSQL numbering suite")
	}
	key := stdlib.RegisterConnConfig(cfg)
	t.Cleanup(func() { stdlib.UnregisterConnConfig(key) })
	return key
}

func TestNumberingFixtureSelection(t *testing.T) {
	// Even a matching default must not stand in for an explicit database.
	t.Setenv("PGDATABASE", "tei_fixture")
	t.Setenv("PGSERVICE", "")
	const uri = "postgres://localhost/tei_fixture?sslmode=disable"
	const kw = "host=localhost dbname='tei_fixture' sslmode=disable"
	for _, tt := range []struct {
		name, common, legacy, confirm string
		want                          string
	}{
		{"absent", "", "", "", "skip"},
		{"CI", uri, "", "tei_fixture", "use"},
		{"legacy only", "", kw, "tei_fixture", "use"},
		{"same", uri, uri, "tei_fixture", "use"},
		{"conflicting legacy", uri, "dbname=other", "tei_fixture", "refuse"},
		{"different servers", uri, "postgres://elsewhere/tei_fixture", "tei_fixture", "refuse"},
		{"missing confirmation", uri, "", "", "refuse"},
		{"other confirmation", uri, "", "other", "refuse"},
		{"other database", "dbname=other", "", "tei_fixture", "refuse"},
		{"wrong pair", "dbname=other", "", "other", "refuse"},
		{"URI default", "postgresql://localhost/", "", "tei_fixture", "refuse"},
		{"keyword default", "host=localhost password='dbname=tei_fixture'", "", "tei_fixture", "refuse"},
		{"URI override", uri + "&dbname=other", "", "tei_fixture", "refuse"},
		{"invalid", "password='private-marker", "", "tei_fixture", "refuse"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := fixtureConfig(tt.common, tt.legacy, tt.confirm)
			got := "skip"
			if err != nil {
				if cfg != nil || strings.Contains(err.Error(), "private-marker") {
					t.Fatal("refused input returned a config or disclosed a secret")
				}
				got = "refuse"
			} else if cfg != nil {
				if cfg.Database != "tei_fixture" || cfg.AfterConnect == nil {
					t.Fatal("missing fixture name or live database check")
				}
				got = "use"
			}
			if got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	store, err := Open(ctx, postgresDSN(t), "numbering_counter_test")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	// A previous run's rows would make the first load look like a continuation.
	if _, err := store.db.ExecContext(ctx, `DELETE FROM "numbering_counter_test"`); err != nil {
		t.Fatalf("reset: %v", err)
	}
	return store
}

// TestPostgresStoreStartsAtZero checks the state a rule begins in.
func TestPostgresStoreStartsAtZero(t *testing.T) {
	store := openTestStore(t)
	state, version, err := store.Load(context.Background(), "order")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if state.Current != 0 || version != 0 {
		t.Fatalf("state=%+v version=%d, want zero at version zero", state, version)
	}
}

// TestPostgresReservesAcrossReopen checks that an issued number survives a new
// connection, which is the point of a durable store.
func TestPostgresReservesAcrossReopen(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	contract := numbering.Contract{Digits: 4}
	number, reservation, err := contract.Reserve(ctx, store, "order")
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if number != "0001" {
		t.Fatalf("number=%q", number)
	}
	if err := reservation.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	reopened, err := Open(ctx, postgresDSN(t), "numbering_counter_test")
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close() }()
	next, reservation2, err := contract.Reserve(ctx, reopened, "order")
	if err != nil {
		t.Fatalf("reserve after reopen: %v", err)
	}
	if next != "0002" {
		t.Fatalf("the counter did not survive the reopen: %q", next)
	}
	if err := reservation2.Commit(); err != nil {
		t.Fatalf("commit 2: %v", err)
	}
}

// TestPostgresRefusesAStaleVersion checks the conditional write: a caller holding an
// old version is refused rather than allowed to overwrite a newer counter.
func TestPostgresRefusesAStaleVersion(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 5}); err != nil {
		t.Fatalf("first save: %v", err)
	}
	// The row is now at version 1, so a writer that still thinks it is at 0 is stale.
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 9}); err == nil {
		t.Fatal("a stale version was accepted")
	}
	state, _, err := store.Load(ctx, "order")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if state.Current != 5 {
		t.Fatalf("the refused write still changed the counter: %d", state.Current)
	}
}

// TestPostgresRefusesAForeignFirstWrite checks that two "first writes" cannot both
// succeed: the second one is refused by the primary key.
func TestPostgresRefusesAForeignFirstWrite(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 1}); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 2}); err == nil {
		t.Fatal("a second first write was accepted")
	}
}

// TestPostgresRefusesANegativeCounter checks that an impossible counter is refused
// before it reaches the database.
func TestPostgresRefusesANegativeCounter(t *testing.T) {
	store := openTestStore(t)
	if err := store.Save(context.Background(), "order", 0, numbering.State{Current: -1}); err == nil {
		t.Fatal("a negative counter was accepted")
	}
}

// TestPostgresLoadRequiresARuleID checks that a missing identity is refused rather
// than read as some other rule.
func TestPostgresLoadRequiresARuleID(t *testing.T) {
	store := openTestStore(t)
	if _, _, err := store.Load(context.Background(), ""); err == nil {
		t.Fatal("a load without a rule id was accepted")
	}
}
