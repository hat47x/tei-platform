//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// #9415: refusing stale state must not make revocation itself impossible.
// Needs one disposable PostgreSQL, no VM:
//
//	TEI_REVOCATION_DSN='postgres://postgres:x@127.0.0.1:5432/postgres?sslmode=disable' \
//	  go test ./tools/reference-first-web-target -run '^TestRevocation' -v
//
// It drops and recreates the databases tei_rev_identity, tei_rev_outside and
// tei_rev_cut. The server must accept connections to itself on 127.0.0.1:5432.

type revocationDesign struct {
	control string // SQL loaded over the candidate's files; "" is the candidate as is
	deliver string // sends what is still owed to the witness; "" sends inside the revocation
	status  string // tells an operator why admission is closed
	gate    func(*revocationWorld) string
}

type revocationWorld struct {
	t      *testing.T
	admin  string
	design revocationDesign
}

func (w *revocationWorld) dsn(db string) string {
	u, err := url.Parse(w.admin)
	if err != nil {
		w.t.Fatal("invalid TEI_REVOCATION_DSN")
	}
	if db != "" {
		u.Path = "/tei_rev_" + db
	}
	return u.String()
}

func (w *revocationWorld) try(db, sql string) (string, error) {
	conn, err := pgx.Connect(w.t.Context(), w.dsn(db))
	if err != nil {
		return "", err
	}
	defer conn.Close(context.Background())
	results, err := conn.PgConn().Exec(w.t.Context(), sql).ReadAll()
	if err != nil {
		return "", err
	}
	if n := len(results); n > 0 && len(results[n-1].Rows) > 0 {
		return string(results[n-1].Rows[0][0]), nil
	}
	return "", nil
}

// must is for steps whose failure means a broken fixture, not a finding.
func (w *revocationWorld) must(db, sql string) string {
	w.t.Helper()
	got, err := w.try(db, sql)
	if err != nil {
		w.t.Fatalf("fixture %s: %v", db, err)
	}
	return got
}

func (w *revocationWorld) file(name string) string {
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		w.t.Fatal(err)
	}
	return string(b)
}

func newRevocationWorld(t *testing.T, design revocationDesign) *revocationWorld {
	admin := os.Getenv("TEI_REVOCATION_DSN")
	if admin == "" {
		t.Skip("needs TEI_REVOCATION_DSN for a disposable PostgreSQL")
	}
	w := &revocationWorld{t: t, admin: admin, design: design}
	for _, role := range []string{"writer_reader", "cut_append"} {
		if w.must("", "select count(*) from pg_roles where rolname='"+role+"'") == "0" {
			w.must("", "create role "+role+" login password 'x'")
		}
	}
	for _, db := range []string{"identity", "outside", "cut"} {
		w.must("", "drop database if exists tei_rev_"+db+" with (force)")
		w.must("", "create database tei_rev_"+db)
	}
	w.must("outside", w.file("writer-checkpoint.sql"))
	w.must("cut", w.file("writer-checkpoint.sql"))
	// Only the Keycloak columns that the candidate's triggers read.
	w.must("identity", `create table user_entity(id text primary key, enabled boolean not null);
create table offline_user_session(user_session_id text, offline_flag text);
create table writer_seal(issuer text, subject text, generation bigint, seal bytea not null, primary key(issuer,subject,generation));
insert into user_entity values ('a',true),('b',true),('c',true);
insert into offline_user_session values ('s','0');
create extension postgres_fdw;
create server outside_server foreign data wrapper postgres_fdw options(host '127.0.0.1',port '5432',dbname 'tei_rev_outside',connect_timeout '3');
create server checkpoint_server foreign data wrapper postgres_fdw options(host '127.0.0.1',port '5432',dbname 'tei_rev_cut',connect_timeout '3');
create user mapping for current_user server outside_server options(user 'cut_append',password 'x');
create user mapping for current_user server checkpoint_server options(user 'cut_append',password 'x')`)
	w.must("identity", w.file("writer-incarnation.sql"))
	w.must("identity", w.file("writer-publish.sql"))
	if design.control != "" {
		w.must("identity", design.control)
	}
	w.must("identity", `insert into writer_seal values ('i','',1,'\x01')`)
	_ = w.deliver()
	return w
}

func (w *revocationWorld) deliver() error {
	if w.design.deliver == "" {
		return nil
	}
	_, err := w.try("identity", w.design.deliver)
	return err
}

// reachable breaks or repairs only the identity server's route to the witness.
func (w *revocationWorld) reachable(ok bool) {
	port := "1"
	if ok {
		port = "5432"
	}
	w.must("identity", `do $$ declare s text; begin
 for s in select srvname from pg_foreign_server where srvname like 'outside%' loop
  execute format('alter server %I options (set port ''`+port+`'')', s);
 end loop; end $$`)
}

func (w *revocationWorld) local() string {
	return w.must("identity", "select incarnation from writer_incarnation")
}
func (w *revocationWorld) witness() string {
	return w.must("outside", "select incarnation from writer_checkpoint")
}

// currentWriterCut is the candidate's own local check plus the external row.
func currentWriterCut(w *revocationWorld) string {
	id := (&writerAuthority{identity: w.dsn("identity")}).localIncarnation(w.t.Context(), "i")
	if id == "" || id != w.witness() {
		return ""
	}
	return id
}
func (w *revocationWorld) open() bool {
	if w.design.gate != nil {
		return w.design.gate(w) != ""
	}
	return currentWriterCut(w) != ""
}

type revocation struct{ name, sql, done string }

func disable(id string) revocation {
	return revocation{"disable " + id, "update user_entity set enabled=false where id='" + id + "'",
		"select not enabled from user_entity where id='" + id + "'"}
}

var (
	endSession    = revocation{"end session", "delete from offline_user_session", "select count(*)=0 from offline_user_session"}
	nextDirectory = revocation{"next directory generation", `insert into writer_seal values ('i','',2,'\x02')`, "select count(*)=1 from writer_seal where generation=2"}
)

// revoke reads the outcome back: a statement without an error is no evidence.
func (w *revocationWorld) revoke(r revocation) error {
	_, err := w.try("identity", r.sql)
	if w.must("identity", r.done) != "t" {
		return fmt.Errorf("%s did not take effect: %v", r.name, err)
	}
	return err
}

func (w *revocationWorld) settled(r revocation) error {
	if err := w.revoke(r); err != nil {
		return err
	}
	if err := w.deliver(); err != nil {
		return fmt.Errorf("%s was not delivered: %w", r.name, err)
	}
	if !w.open() {
		return fmt.Errorf("admission stays closed after %s reached the witness", r.name)
	}
	return nil
}

// restore returns the whole identity side, sequence included, to before "b"
// was disabled. Only the external row keeps the newer cut.
func (w *revocationWorld) restoreBeforeB() error {
	w.must("identity", "create table old_cut as select * from writer_incarnation; create table old_number as select last_value from writer_cut_number")
	if err := w.settled(disable("b")); err != nil {
		return err
	}
	w.must("identity", `begin; set local session_replication_role=replica;
update user_entity set enabled=true where id='b';
delete from writer_incarnation; insert into writer_incarnation select * from old_cut;
select setval('writer_cut_number',(select last_value from old_number)); commit`)
	if (&writerAuthority{identity: w.dsn("identity")}).localIncarnation(w.t.Context(), "i") == "" {
		w.t.Fatal("fixture: the restored side must look consistent on its own")
	}
	return nil
}

func offlineCase(r revocation) func(*revocationWorld) error {
	return func(w *revocationWorld) error {
		w.reachable(false)
		if err := w.revoke(r); err != nil {
			return err
		}
		if w.open() {
			return errors.New("admission open while the witness has not seen the revocation")
		}
		return nil
	}
}

var revocationCases = []struct {
	name string
	run  func(*revocationWorld) error
}{
	{"S0 witness reachable", func(w *revocationWorld) error {
		for _, r := range []revocation{disable("a"), endSession, nextDirectory, disable("b")} {
			if err := w.settled(r); err != nil {
				return err
			}
		}
		return nil
	}},
	{"S1 restored state stays closed", func(w *revocationWorld) error {
		if err := w.restoreBeforeB(); err != nil {
			return err
		}
		if w.open() {
			return errors.New("restored state admitted")
		}
		// A later revocation must not make the restored row look current.
		_ = w.revoke(disable("c"))
		_ = w.deliver()
		if w.open() {
			return errors.New("restored state admitted after a later revocation")
		}
		return nil
	}},
	{"L1 disable while witness is unreachable", offlineCase(disable("b"))},
	{"L1 end session while witness is unreachable", offlineCase(endSession)},
	{"L1 next directory generation while witness is unreachable", offlineCase(nextDirectory)},
	{"L2 revocation resumes when the witness returns", func(w *revocationWorld) error {
		w.reachable(false)
		first := w.revoke(disable("b"))
		owed := w.local()
		w.reachable(true)
		if first != nil { // the only recovery left is to ask again
			if err := w.revoke(disable("b")); err != nil {
				return fmt.Errorf("asked again after the witness returned: %w", err)
			}
		}
		if err := w.deliver(); err != nil {
			return err
		}
		if first == nil && w.witness() != owed {
			return errors.New("witness recorded another identifier than the revocation's own")
		}
		for _, r := range []revocation{disable("c"), endSession, nextDirectory} {
			if err := w.settled(r); err != nil {
				return err
			}
		}
		return nil
	}},
	{"L2 witness refuses at commit once", func(w *revocationWorld) error {
		w.must("outside", `create function refuse() returns trigger language plpgsql as 'begin raise exception ''injected''; end';
create constraint trigger refuse after insert or update on writer_checkpoint deferrable initially deferred for each row execute function refuse()`)
		first := w.revoke(disable("b"))
		if w.design.deliver != "" && w.deliver() == nil {
			w.t.Fatal("fixture: the injected refusal did not fire")
		}
		w.must("outside", "drop trigger refuse on writer_checkpoint")
		if first != nil {
			if err := w.revoke(disable("b")); err != nil {
				return fmt.Errorf("asked again after the refusal ended: %w", err)
			}
		}
		if err := w.deliver(); err != nil {
			return err
		}
		return w.settled(disable("c"))
	}},
	{"L2 acknowledgement lost after the witness committed", func(w *revocationWorld) error {
		w.reachable(false)
		if err := w.revoke(disable("b")); err != nil {
			return err
		}
		row := w.must("identity", "select format('%L,%L,%s,%L',issuer,incarnation,cut_number,origin) from writer_incarnation")
		part := strings.SplitN(row, ",", 2)
		w.must("outside", "insert into writer_checkpoint(issuer,previous,incarnation,cut_number,origin) select "+part[0]+",incarnation,"+part[1]+" from writer_checkpoint")
		w.reachable(true)
		if err := w.deliver(); err != nil {
			return err
		}
		if !w.open() {
			return errors.New("admission stays closed although the witness holds this cut")
		}
		return w.settled(disable("c"))
	}},
	{"L2 an aborted revocation does not stop the next one", func(w *revocationWorld) error {
		w.must("identity", "begin; update user_entity set enabled=false where id='b'; rollback")
		return w.settled(disable("c"))
	}},
	{"L3 operator can tell the causes apart", func(w *revocationWorld) error {
		if w.design.status == "" {
			return errors.New("no operator-readable cause exists")
		}
		seen := map[string]string{}
		note := func(cause string) error {
			got := w.must("identity", w.design.status)
			if other, dup := seen[got]; got == "" || dup {
				return fmt.Errorf("%q is reported as %q, same as %q", cause, got, other)
			}
			seen[got] = cause
			return nil
		}
		var errs []error
		errs = append(errs, note("current"))
		w.reachable(false)
		errs = append(errs, w.revoke(disable("a")), note("unreachable"))
		w.reachable(true)
		errs = append(errs, note("undelivered"), w.deliver(), w.restoreBeforeB(), note("stale"))
		return errors.Join(errs...)
	}},
}

func controlDesign(t *testing.T) revocationDesign {
	b, err := os.ReadFile("testdata/writer-revocation-control.sql")
	if err != nil {
		t.Fatal(err)
	}
	return revocationDesign{control: string(b), deliver: "select deliver_cuts()", status: "select writer_cut_status()"}
}

// Red by design on 3f6f8e5611: S0 and S1 pass, every L case fails.
func TestRevocationLiveness(t *testing.T) {
	for _, c := range revocationCases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.run(newRevocationWorld(t, revocationDesign{})); err != nil {
				t.Error(err)
			}
		})
	}
}

// The same cases can all hold at once, so the red result is not a contradiction
// in the requirements.
func TestRevocationLivenessControl(t *testing.T) {
	for _, c := range revocationCases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.run(newRevocationWorld(t, controlDesign(t))); err != nil {
				t.Error(err)
			}
		})
	}
}

// Each defect put into the control must be caught by the case named for it.
func TestRevocationLivenessMutations(t *testing.T) {
	replace := func(old, new string) func(*revocationDesign) {
		return func(d *revocationDesign) {
			if strings.Count(d.control, old) != 1 {
				t.Fatalf("mutation anchor not unique: %q", old)
			}
			d.control = strings.Replace(d.control, old, new, 1)
		}
	}
	for _, m := range []struct {
		name, caught string
		mutate       func(*revocationDesign)
	}{
		{"always refuse", "S0", func(d *revocationDesign) { d.gate = func(*revocationWorld) string { return "" } }},
		{"trust the local row alone", "S1", func(d *revocationDesign) {
			d.gate = func(w *revocationWorld) string {
				return (&writerAuthority{identity: w.dsn("identity")}).localIncarnation(w.t.Context(), "i")
			}
		}},
		{"drop the revocation silently", "L1 disable", func(d *revocationDesign) {
			d.control += `;create function swallow() returns trigger language plpgsql as $$ begin
 if exists(select from pg_foreign_server where srvname='outside_server' and 'port=1'=any(srvoptions)) then return null; end if;
 return new; end $$; create trigger swallow before update on user_entity for each row execute function swallow()`
		}},
		{"send inside the revocation", "L1 end session", replace(
			"(NEW.cut_number,NEW.issuer,OLD.incarnation,NEW.incarnation,NEW.origin);\n",
			"(NEW.cut_number,NEW.issuer,OLD.incarnation,NEW.incarnation,NEW.origin);\n PERFORM public.deliver_cuts();\n")},
		{"new identifier on every send", "L2 revocation resumes", replace("(p.issuer,p.previous,p.incarnation,", "(p.issuer,p.previous,gen_random_uuid(),")},
		{"forget that the witness already accepted", "L2 acknowledgement", replace(" DELETE FROM public.writer_cut_outbox WHERE cut_number<=last;\n", "")},
		{"number revocations by a sequence", "L2 an aborted", func(d *revocationDesign) {
			head, rest, ok := strings.Cut(d.control, "-- rotate-begin")
			_, tail, ok2 := strings.Cut(rest, "-- rotate-end")
			if !ok || !ok2 {
				t.Fatal("rotation markers missing")
			}
			d.control = head + tail
		}},
		{"report an unreachable witness as stale", "L3", replace("RETURN 'unreachable'", "RETURN 'stale'")},
	} {
		t.Run(m.name, func(t *testing.T) {
			design := controlDesign(t)
			m.mutate(&design)
			ran := 0
			for _, c := range revocationCases {
				if !strings.HasPrefix(c.name, m.caught) {
					continue
				}
				ran++
				err := c.run(newRevocationWorld(t, design))
				if err == nil {
					t.Errorf("not caught by %q", c.name)
				}
				t.Logf("%s: %v", c.name, err)
			}
			if ran != 1 {
				t.Fatalf("%q names %d cases", m.caught, ran)
			}
		})
	}
}
