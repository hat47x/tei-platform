//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// One issuer per configured identity database/realm. The directory key is
// (issuer, verified subject). No caller-provided account, sid or database.
type writerAuthority struct {
	continuity                                *writerContinuity
	identity, directory, peer, witness, proof string
	proofTimeout                              time.Duration
}

func configuredAuthority(live bool) (*writerAuthority, error) {
	a := &writerAuthority{new(writerContinuity), os.Getenv("TEI_WRITER_IDENTITY_DSN"), os.Getenv("TEI_WRITER_DIRECTORY_DSN"), os.Getenv("TEI_WRITER_PEER_DSN"), os.Getenv("TEI_WRITER_WITNESS_DSN"), os.Getenv("TEI_WRITER_PROOF_DSN"), 0}
	seen := map[string]bool{}
	for _, dsn := range []string{a.identity, a.peer, a.directory, a.witness} {
		if !live || strings.TrimSpace(dsn) == "" || seen[dsn] {
			return nil, errors.New("writer authority requires cluster view, two fixed identity endpoints, directory and independent revision store")
		}
		seen[dsn] = true
	}
	return a, nil
}

// A new statement on the designated primary; no pooled transaction,
// result cache or fallback to a read replica. Never return driver errors
// (which may contain connection information) to the caller.
func authorityRead(ctx context.Context, dsn, sql string, dest any, args ...any) bool {
	return readAuthorityRow(ctx, dsn, sql, []any{dest}, args...)
}
func readAuthorityRow(ctx context.Context, dsn, sql string, dest []any, args ...any) bool {
	return readAuthorityRowWithin(ctx, 0, dsn, sql, dest, args...)
}

func readAuthorityRowWithin(ctx context.Context, timeout time.Duration, dsn, sql string, dest []any, args ...any) bool {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return false
	}
	defer conn.Close(ctx)
	return conn.QueryRow(ctx, sql, args...).Scan(dest...) == nil
}

func (a *writerAuthority) current(ctx context.Context, issuer string, generation int64, revision string) (bool, bool) {
	var match bool
	ok := authorityRead(ctx, a.witness, `SELECT generation=$2 AND revision=$3::uuid
 FROM public.revisions WHERE issuer=$1 AND NOT pg_is_in_recovery()
 ORDER BY generation DESC LIMIT 1`, &match, issuer, generation, revision)
	return match, ok
}

func (a *writerAuthority) login(ctx context.Context, issuer string) (int64, uint64, bool) {
	var generation int64
	var revision, origin string
	var seal []byte
	var retired bool
	if !readAuthorityRow(ctx, a.directory, `SELECT generation,revision::text,identity_origin,retired,
 public.seal_state(to_jsonb(c)) FROM public.directory_clock c
 WHERE issuer=$1 AND NOT pg_is_in_recovery()`, []any{&generation, &revision, &origin, &retired, &seal}, issuer) || generation <= 0 {
		return 0, 0, false
	}
	match, ok := a.current(ctx, issuer, generation, revision)
	if !ok || !match {
		return 0, 0, false
	}
	// Before the login redirect we know the issuer, but not the subject.
	var s browserSession
	s.principal.Issuer = issuer
	first, second := observeMember(ctx, a.identity, s), observeMember(ctx, a.peer, s)
	m, status := singleWriter(first, second)
	if status != 200 || (!retired && (!first.reachable || !second.reachable)) || m.origin != origin || len(seal) == 0 || !bytes.Equal(seal, m.clockSeal) {
		return 0, 0, false
	}
	ticket, status := a.continuity.check(ctx, a.endpoint(first), m, generation, nil)
	return generation, ticket, status == 200
}
func (a *writerAuthority) endpoint(first memberObservation) string {
	if first.reachable && !first.standby {
		return a.identity
	}
	return a.peer
}
func (a *writerAuthority) begin(ctx context.Context, issuer string) (int64, bool) {
	generation, _, ok := a.login(ctx, issuer)
	return generation, ok
}

type memberObservation struct {
	clockSeal, accountSeal     []byte
	reachable, standby, online bool
	origin                     string
}

func observeMember(ctx context.Context, dsn string, s browserSession) memberObservation {
	var m memberObservation
	// A standby is evidence about topology only. Never count its session rows.
	m.reachable = readAuthorityRow(ctx, dsn, `SELECT pg_is_in_recovery(),
 CASE WHEN NOT pg_is_in_recovery() THEN current_setting('cluster_name') || ':' ||
 left(pg_walfile_name(pg_current_wal_insert_lsn()),8) ELSE '' END,
 EXISTS(SELECT FROM public.writer_online WHERE realm=$1 AND subject=$2 AND sid=$3),
 (SELECT seal FROM public.writer_seal WHERE issuer=$4 AND subject='' ORDER BY generation DESC LIMIT 1),
 (SELECT seal FROM public.writer_seal WHERE issuer=$4 AND subject=$2 ORDER BY generation DESC LIMIT 1)`,
		[]any{&m.standby, &m.origin, &m.online, &m.clockSeal, &m.accountSeal},
		s.principal.Issuer[strings.LastIndex(s.principal.Issuer, "/")+1:], s.principal.Subject, s.loginID, s.principal.Issuer)
	return m
}

func singleWriter(first, second memberObservation) (memberObservation, int) {
	if !first.reachable || first.standby {
		first, second = second, first
	}
	if !first.reachable || first.standby {
		return memberObservation{}, 503
	}
	if second.reachable && !second.standby {
		return memberObservation{}, 401
	}
	if first.origin == "" || strings.HasPrefix(first.origin, ":") {
		return memberObservation{}, 401
	}
	return first, 200
}

func (a *writerAuthority) verify(ctx context.Context, s browserSession) int {
	if s.generation <= 0 || s.loginID == "" || s.principal.Subject == "" {
		return 401
	}
	first := observeMember(ctx, a.identity, s)
	second := observeMember(ctx, a.peer, s)
	member, status := singleWriter(first, second)
	if status != 200 {
		return status
	}
	if !member.online || len(member.clockSeal) == 0 || len(member.accountSeal) == 0 {
		return 401
	}
	// Loss of contact is not fencing. An unavailable peer is acceptable only
	// after independent retirement and a new admission for the surviving node.
	var generation int64
	var revision string
	var eligible bool
	if !readAuthorityRow(ctx, a.directory, `SELECT c.generation,c.revision::text,
 (c.identity_origin=$4 AND c.admitted_at>0 AND $3 BETWEEN c.admitted_at AND c.generation
 AND (c.retired OR $5) AND public.seal_state(to_jsonb(c))=$6 AND EXISTS(SELECT FROM public.directory_account a
 WHERE a.issuer=c.issuer AND a.subject=$2 AND a.enabled AND a.generation BETWEEN 1 AND $3 AND public.seal_state(to_jsonb(a))=$7))
 FROM public.directory_clock c WHERE c.issuer=$1 AND NOT pg_is_in_recovery()`,
		[]any{&generation, &revision, &eligible}, s.principal.Issuer, s.principal.Subject, s.generation, member.origin, first.reachable && second.reachable, member.clockSeal, member.accountSeal) {
		return 503
	}
	if !eligible {
		return 401
	}
	match, ok := a.current(ctx, s.principal.Issuer, generation, revision)
	if !ok {
		return 503
	}
	if !match {
		return 401
	}
	_, status = a.continuity.check(ctx, a.endpoint(first), member, generation, &s)
	return status
}
