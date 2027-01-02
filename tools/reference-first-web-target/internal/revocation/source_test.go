//go:build !tei_order_only && !tei_repair_only

package revocation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Port of the ten cases from 6f982b7672 (review fixture, #9415).
// #9669 uses direct read and delivery connections and a transactional number.
// Only run on the disposable, marked server in run-oidc-writer.sh --freshness.
type revocationWorld struct {
	t             *testing.T
	admin, prefix string
	source        Source
}

func (w *revocationWorld) dsn(db string) string {
	u, err := url.Parse(w.admin)
	if err != nil {
		w.t.Fatal("invalid TEI_REVOCATION_DSN")
	}
	if db != "" {
		u.Path = "/" + w.prefix + db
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

const fixtureOrigin = "00000000-1111-4444-8000-000000000001"

func newRevocationWorld(t *testing.T) *revocationWorld {
	dsn := os.Getenv("TEI_REVOCATION_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	marker := os.Getenv("TEI_REVOCATION_MARKER")
	w := &revocationWorld{t: t, admin: dsn, prefix: fmt.Sprintf("tei_rev_%x_", rand.Uint64())}
	if marker == "" || w.must("", "select marker from public.revocation_fixture") != marker {
		t.Fatal("missing disposable marker")
	}
	for _, db := range []string{"identity", "outside"} {
		name := w.prefix + db
		w.must("", "create database "+name)
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			c, e := pgx.Connect(ctx, dsn)
			if e != nil {
				t.Error("cleanup connection")
				return
			}
			defer c.Close(ctx)
			if _, e = c.Exec(ctx, "drop database "+name); e != nil {
				t.Error("cleanup database")
			}
		})
	}
	w.must("identity", `create table user_entity(id text primary key, enabled boolean not null);
 create table offline_user_session(user_session_id text,offline_flag text);
 create table writer_seal(issuer text,subject text,generation bigint,seal bytea not null,primary key(issuer,subject,generation));
 insert into user_entity values ('a',true),('b',true),('c',true);
 insert into offline_user_session values ('s','0');`)
	for db, path := range map[string]string{"identity": "revocations", "outside": "checkpoint"} {
		b, err := os.ReadFile("../../keycloak/" + path + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		w.must(db, strings.NewReplacer(":'issuer'", "'i'", ":'origin'", "'"+fixtureOrigin+"'", ":'anchor'", "'00000000-2222-4444-8000-000000000001'").Replace(string(b)))
	}
	w.must("identity", `create trigger directory_change after insert on writer_seal for each row execute function record_writer_revocation();
 insert into writer_seal values ('i','',1,'\x01')`)
	w.source = Source{"i", fixtureOrigin, w.dsn("identity"), w.dsn("outside")}
	if e := w.deliver(); e != nil {
		t.Fatal(e)
	}
	return w
}
func (w *revocationWorld) deliver() error { return w.source.Deliver(w.t.Context()) }
func (w *revocationWorld) reachable(ok bool) {
	w.source.outside = w.dsn("outside")
	if !ok {
		u, _ := url.Parse(w.source.outside)
		u.Host = "127.0.0.1:1"
		w.source.outside = u.String()
	}
}

func (w *revocationWorld) local() string {
	return w.must("identity", "select incarnation from writer_incarnation")
}
func (w *revocationWorld) witness() string {
	return w.must("outside", "select incarnation from writer_checkpoint")
}

func (w *revocationWorld) open() bool   { _, ok := w.source.Current(w.t.Context()); return ok }
func (w *revocationWorld) state() State { return w.source.Observe(w.t.Context()) }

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

// Check the exact committed successor before allowing another action.
// Admission alone could succeed if the trigger silently ignored this event.
func (w *revocationWorld) record(r revocation, offline bool) (Cut, error) {
	before := w.state()
	if before.Reason != "current" {
		return Cut{}, errors.New("initial cut unavailable")
	}
	if offline {
		w.reachable(false)
	}
	if err := w.revoke(r); err != nil {
		return Cut{}, err
	}
	if offline && w.open() {
		return Cut{}, errors.New("admission open while the witness has not seen the revocation")
	}
	w.reachable(true)
	s := w.state()
	if s.Reason != "pending" || s.Outside != before.Head || s.Next != s.Head || s.Head.Previous != before.Head.ID || s.Head.Number != before.Head.Number+1 || s.Head.ID == before.Head.ID {
		return Cut{}, fmt.Errorf("%s did not queue its own successor: %s", r.name, s.Reason)
	}
	return s.Head, nil
}

func (w *revocationWorld) converge(r revocation, owed Cut) error {
	if err := w.deliver(); err != nil {
		return fmt.Errorf("%s was not delivered: %w", r.name, err)
	}
	if !w.open() {
		return fmt.Errorf("admission stays closed after %s reached the witness", r.name)
	}
	if s := w.state(); s.Head != owed || s.Outside != owed || s.Next != (Cut{}) {
		return fmt.Errorf("%s did not converge on its original ID", r.name)
	}
	return nil
}

func (w *revocationWorld) settled(r revocation) error {
	owed, err := w.record(r, false)
	if err != nil {
		return err
	}
	return w.converge(r, owed)
}

// Restore the head and account to before "b"
// was disabled. Only the external row keeps the newer cut.
func (w *revocationWorld) restoreBeforeB() error {
	w.must("identity", "create table old_cut as select * from writer_incarnation")
	if err := w.settled(disable("b")); err != nil {
		return err
	}
	w.must("identity", `begin; set local session_replication_role=replica;
update user_entity set enabled=true where id='b';
delete from writer_incarnation; insert into writer_incarnation select * from old_cut;
commit`)
	if w.local() == "" {
		w.t.Fatal("empty restored head")
	}
	return nil
}

func offlineCase(r revocation) func(*revocationWorld) error {
	return func(w *revocationWorld) error {
		_, err := w.record(r, true)
		return err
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
		owed, err := w.record(disable("b"), true)
		if err != nil {
			return err
		}
		if err = w.converge(disable("b"), owed); err != nil {
			return err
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
		owed, err := w.record(disable("b"), false)
		if err != nil {
			return err
		}
		if w.deliver() == nil {
			w.t.Fatal("fixture: the injected refusal did not fire")
		}
		if s := w.state(); s.Reason != "pending" || s.Next != owed || s.Outside.ID != owed.Previous {
			return errors.New("refusal lost or advanced the cut")
		}
		w.must("outside", "drop trigger refuse on writer_checkpoint")
		if err = w.converge(disable("b"), owed); err != nil {
			return err
		}
		return w.settled(disable("c"))
	}},
	{"L2 acknowledgement lost after the witness committed", func(w *revocationWorld) error {
		owed, err := w.record(disable("b"), true)
		if err != nil {
			return err
		}
		if !w.source.publish(w.t.Context(), owed) {
			w.t.Fatal("checkpoint never committed")
		}
		if s := w.state(); s.Reason != "unacknowledged" || s.Next != owed || s.Outside != owed {
			return errors.New("did not reach ACK loss")
		}
		if err = w.converge(disable("b"), owed); err != nil {
			return err
		}
		return w.settled(disable("c"))
	}},
	{"L2 an aborted revocation does not stop the next one", func(w *revocationWorld) error {
		w.must("identity", "begin; update user_entity set enabled=false where id='b'; rollback")
		return w.settled(disable("c"))
	}},
	{"L3 operator can tell the causes apart", func(w *revocationWorld) error {
		note := func(cause string) error {
			got := w.state().Reason
			if got != cause {
				return fmt.Errorf("want %s, got %s", cause, got)
			}
			return nil
		}
		var errs []error
		errs = append(errs, note("current"))
		w.reachable(false)
		errs = append(errs, w.revoke(disable("a")), note("unreachable"))
		w.reachable(true)
		errs = append(errs, note("pending"), w.deliver(), w.restoreBeforeB(), note("stale"))
		return errors.Join(errs...)
	}},
}

func TestRevocationLiveness(t *testing.T) {
	for _, c := range revocationCases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.run(newRevocationWorld(t)); err != nil {
				t.Error(err)
			}
		})
	}
}

// Race two independent authorities' requests against one aborted transaction.
// Capture the real queue order, never infer it from goroutine launch order.
func TestRevocationDelivery(t *testing.T) {
	w := newRevocationWorld(t)
	ctx := t.Context()
	initial := w.state()
	w.reachable(false)
	start := make(chan struct{})
	done := make(chan error, 3)
	for _, q := range []string{disable("a").sql, disable("b").sql, "begin;" + disable("c").sql + ";rollback"} {
		go func() { <-start; _, err := w.try("identity", q); done <- err }()
	}
	close(start)
	for range 3 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if w.must("identity", "select string_agg(id,',' order by id) from user_entity where not enabled") != "a,b" || w.deliver() == nil {
		t.Fatal("revocations must commit without delivery")
	}
	w.reachable(true)
	trace := []State{initial}
	check := func(reason string, ids ...string) State {
		t.Helper()
		s := w.state()
		got := w.must("identity", "select coalesce(string_agg(incarnation::text,',' order by cut_number),'') from writer_pending")
		if s.Reason != reason || got != strings.Join(ids, ",") || s.Outside.ID != w.witness() || s.Head.ID != w.local() {
			t.Fatalf("got %+v and queue %s; want %s and %v", s, got, reason, ids)
		}
		trace = append(trace, s)
		return s
	}
	s := w.state()
	a, b := s.Next, s.Head
	if a.Number != initial.Head.Number+1 || b.Number != a.Number+1 || a.Previous != initial.Head.ID || b.Previous != a.ID || a.ID == b.ID || s.Outside != initial.Head {
		t.Fatal("incorrect order or rollback gap")
	}
	check("pending", a.ID, b.ID)
	if w.source.publish(ctx, b) {
		t.Fatal("B accepted before A")
	}
	s = check("pending", a.ID, b.ID)
	if err := w.source.advance(ctx, s); err != nil {
		t.Fatal(err)
	}
	// Stop after COMMIT, before an ACK. Retry must not mint a new ID.
	if w.source.publish(ctx, a) {
		t.Fatal("duplicate advanced checkpoint")
	}
	if check("unacknowledged", a.ID, b.ID).Outside != a {
		t.Fatal("first cut absent")
	}
	w.must("outside", "create table correct as select * from writer_checkpoint")
	for _, field := range []string{"issuer='other'", "origin=gen_random_uuid()", "previous=gen_random_uuid()", "cut_number=cut_number+1"} {
		w.must("outside", "update writer_checkpoint set "+field)
		if w.deliver() == nil || w.open() {
			t.Fatal("inexact ACK accepted: " + field)
		}
		w.must("outside", "update writer_checkpoint w set (issuer,origin,previous,cut_number)=(select issuer,origin,previous,cut_number from correct)")
		check("unacknowledged", a.ID, b.ID)
	}
	if err := w.source.advance(ctx, w.state()); err != nil {
		t.Fatal(err)
	}
	s = check("pending", b.ID)
	if s.Outside != a || s.Next != b {
		t.Fatal("first ACK skipped the second cut")
	}
	if err := w.source.advance(ctx, s); err != nil {
		t.Fatal(err)
	}
	if check("unacknowledged", b.ID).Outside != b || w.source.publish(ctx, a) {
		t.Fatal("late A")
	}
	if err := w.deliver(); err != nil {
		t.Fatal(err)
	}
	if check("current").Outside != b {
		t.Fatal("not the second committed cut")
	}
	data, _ := json.Marshal(trace)
	t.Logf("ordered-delivery %s", data)
}

func TestRevocationIsolation(t *testing.T) {
	w := newRevocationWorld(t)
	blocked := func(reason string) {
		t.Helper()
		if s := w.state(); s.Reason != reason || w.deliver() == nil || w.open() {
			t.Fatalf("want %s, got %+v", reason, s)
		}
	}
	w.must("identity", "update writer_incarnation set cut_number=cut_number+1")
	blocked("number-drift")
	w.must("identity", "update writer_incarnation set cut_number=cut_number-1; create table saved as select * from writer_incarnation")
	w.reachable(false)
	if err := w.revoke(disable("a")); err != nil {
		t.Fatal(err)
	}
	w.must("identity", `create table real_head as select * from writer_incarnation;
 create table real_queue as select * from writer_pending;
 delete from writer_pending;delete from writer_incarnation;
 insert into writer_incarnation select * from saved;
 update writer_incarnation set admitted_boot='-infinity';
 update user_entity set enabled=true`)
	w.reachable(true)
	if w.local() != w.witness() {
		t.Fatal("expected equal old evidence")
	}
	blocked("quarantined")
	// Only the fixture has independent copies of the committed state.
	w.must("identity", `begin;update user_entity set enabled=false where id='a';
 delete from writer_pending;delete from writer_incarnation;
 insert into writer_incarnation select * from real_head;
 insert into writer_pending select * from real_queue;commit`)
	if w.open() || w.deliver() != nil || !w.open() || w.must("identity", disable("a").done) != "t" {
		t.Fatal("verified recovery failed")
	}
	w.must("outside", "delete from writer_checkpoint")
	blocked("missing")
	if err := w.revoke(disable("b")); err != nil {
		t.Fatal(err)
	}
	blocked("missing")
	if w.witness() != "" {
		t.Fatal("missing row recreated")
	}
}

func TestRevocationDispatchers(t *testing.T) {
	w := newRevocationWorld(t)
	ctx := t.Context()
	for _, id := range []string{"a", "b"} {
		if err := w.revoke(disable(id)); err != nil {
			t.Fatal(err)
		}
	}
	start := w.state()
	a, b := start.Next, start.Head
	if start.Reason != "pending" || a.Previous != start.Outside.ID || b.Previous != a.ID {
		t.Fatal("need two ordered obligations")
	}
	inspect := func(stage string, outside Cut, queue []Cut, results [2]bool) {
		t.Helper()
		var got []Cut
		raw := w.must("identity", `select coalesce(json_agg(json_build_object('Issuer',issuer,'Origin',origin,'Number',cut_number,'Previous',previous,'ID',incarnation) order by cut_number),'[]') from writer_pending`)
		s := w.state()
		if json.Unmarshal([]byte(raw), &got) != nil || !slices.Equal(got, queue) || s.Outside != outside || s.Head != b || w.witness() != outside.ID {
			t.Fatalf("bad independent state after %s", stage)
		}
		data, _ := json.Marshal(map[string]any{"stage": stage, "results": results, "outside": outside, "queue": got, "head": s.Head})
		t.Logf("dispatcher %s", data)
	}
	race := func(want string) [2]bool {
		ready := make(chan State, 2)
		start := make(chan struct{})
		done := make(chan int, 2)
		var result [2]bool
		for i := range result {
			go func() {
				sender := w.source
				s := sender.Observe(ctx)
				ready <- s
				<-start
				result[i] = sender.advance(ctx, s) == nil
				done <- i
			}()
		}
		left, right := <-ready, <-ready
		close(start)
		<-done
		<-done
		if left != right || left.Next != a || left.Reason != want {
			t.Fatal("dispatch barrier not reached")
		}
		return result
	}
	inspect("queued", start.Outside, []Cut{a, b}, [2]bool{})
	published := race("pending")
	if published[0] == published[1] {
		t.Fatal("expected one CAS winner")
	}
	inspect("published", a, []Cut{a, b}, published)
	w.must("identity", `create function ignore_ack() returns trigger language plpgsql as 'begin return null; end';
create trigger suppress before delete on writer_pending for each row execute function ignore_ack()`)
	if err := w.source.advance(ctx, w.state()); err == nil || err.Error() != "checkpoint acknowledgement not confirmed" {
		t.Fatal("undetected suppressed ACK")
	}
	inspect("suppressed", a, []Cut{a, b}, [2]bool{})
	w.must("identity", "drop trigger suppress on writer_pending")
	acked := race("unacknowledged")
	if !acked[0] || !acked[1] {
		t.Fatal("ACK race did not converge")
	}
	inspect("acknowledged", a, []Cut{b}, acked)
	var retries [2]bool
	for i := range retries {
		retries[i] = w.deliver() == nil
	}
	if !retries[0] || !retries[1] || w.source.publish(ctx, a) || !w.open() {
		t.Fatal("late delivery changed B")
	}
	inspect("settled", b, nil, retries)
}
