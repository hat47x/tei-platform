//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	"tei/tools/reference-first-web-target/vmfence"
)

// This is an additional refusal, never a replacement for either member
// observation, the live directory, or the receipt's own authorization.
// A new direct connection avoids reusing a socket restored with the VM.
// Pin the original primary. Do not follow automatic promotion here.
func guardWriterVM(next http.Handler, auth *writerAuthority, issuer string) http.Handler {
	return vmfence.Guarded(next, func(ctx context.Context) string {
		return auth.incarnation(ctx, issuer)
	})
}

func (auth *writerAuthority) incarnation(ctx context.Context, issuer string) string {
	pair := auth.restorableGeneration(ctx, issuer)
	if pair == "" || auth.proof == "" || auth.proof == auth.identity || auth.proof == auth.peer || auth.proof == auth.witness || auth.proof == auth.directory {
		return ""
	}
	id, _, _ := strings.Cut(pair, "/")
	// Require a live comparison with the authority outside the restore set, never
	// reconstructed from a restored instance. The view is exclusive to this store.
	var current bool
	if !readAuthorityRowWithin(ctx, auth.proofTimeout, auth.proof, `SELECT incarnation=$2::uuid AND NOT pg_is_in_recovery()
 FROM public.live_application_writer_cut WHERE issuer=$1`, []any{&current}, issuer, id) || !current {
		return ""
	}
	return pair
}

// Diagnostic boundary: agreement inside the restore domain cannot authorize.
func (auth *writerAuthority) restorableGeneration(ctx context.Context, issuer string) string {
	pair := auth.admittedPair(ctx, issuer)
	if pair == "" || auth.peer == "" || auth.peer == auth.identity || auth.peer == auth.witness {
		return ""
	}
	// A physical restore can rewind every stored cut, including the standby.
	// Also require its live postmaster to be the explicitly admitted one.
	id, rest, valid := strings.Cut(pair, "/")
	_, expected, bound := strings.Cut(rest, "/")
	if !valid || !bound || expected == "" {
		return ""
	}
	var live string
	if !authorityRead(ctx, auth.peer, `SELECT `+standbyBootSQL+`
 FROM public.writer_incarnation WHERE issuer=$1 AND pg_is_in_recovery()
 AND incarnation=$2::uuid`, &live, issuer, id) || live != expected {
		return ""
	}
	return pair
}

// cluster_name is a fresh launch nonce supplied outside PGDATA. Time alone
// is insufficient: a guest clock can also move backwards.
const standbyBootSQL = `current_setting('cluster_name')||':'||extract(epoch from pg_postmaster_start_time())::text`

func (auth *writerAuthority) admittedPair(ctx context.Context, issuer string) string {
	id := auth.localIncarnation(ctx, issuer)
	if id == "" || auth.witness == "" || auth.witness == auth.identity {
		return ""
	}
	// A restored pair can agree on an obsolete cut. Require a separately
	// admitted postmaster, and bind both login and session to this boot.
	var boot string
	if !authorityRead(ctx, auth.witness, `SELECT b.boot||'/'||b.peer_boot
 FROM public.writer_checkpoint c CROSS JOIN public.writer_boot b
 WHERE c.issuer=$1 AND c.incarnation=$2::uuid
 AND b.boot=current_setting('cluster_name') AND b.started=pg_postmaster_start_time()
 AND NOT pg_is_in_recovery() AND EXISTS (
 SELECT FROM pg_catalog.pg_trigger WHERE tgrelid='public.writer_checkpoint'::regclass
 AND tgname='checkpoint_predecessor' AND tgenabled IN ('O','A')
 AND tgfoid='public.advance_checkpoint()'::regprocedure)`, &boot, issuer, id) || boot == "" {
		return ""
	}
	return id + "/" + boot
}

// Equal local rows and sequence values are not proof of freshness.
func (auth *writerAuthority) localIncarnation(ctx context.Context, issuer string) string {
	var id string
	if !authorityRead(ctx, auth.identity, `SELECT a.incarnation::text
 FROM public.writer_incarnation a
 JOIN LATERAL (SELECT generation,seal FROM public.writer_seal
    WHERE issuer=a.issuer AND subject='' ORDER BY generation DESC LIMIT 1) c
 ON (c.generation,c.seal)=(a.generation,a.seal)
 CROSS JOIN public.writer_cut_number n
 WHERE EXISTS (SELECT FROM pg_catalog.pg_trigger
 WHERE tgrelid='public.writer_incarnation'::regclass AND tgname='publish_cut'
 AND tgfoid='public.publish_cut()'::regprocedure AND tgenabled IN ('O','A'))
 AND n.is_called AND a.cut_number=n.last_value AND a.issuer=$1 AND NOT pg_is_in_recovery()
 AND a.origin=current_setting('cluster_name')||':'||left(pg_walfile_name(pg_current_wal_insert_lsn()),8)
 AND (SELECT count(*) FROM pg_catalog.pg_trigger
 WHERE tgenabled IN ('O','A') AND tgfoid='public.rotate_writer_incarnation()'::regprocedure
 AND (tgrelid,tgname) IN (
 ('public.writer_seal'::regclass,'incarnation_clock'),
 ('public.offline_user_session'::regclass,'incarnation_end'),
 ('public.user_entity'::regclass,'incarnation_disable')))=3`, &id, issuer) {
		return ""
	}
	return id
}

// The public origin belongs to the OIDC issuer registration. Only the
// private destination changes. Never reuse a restored proxy connection.
func writerGateProxy(target *url.URL) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = r.In.Host

	}, Transport: &http.Transport{DisableKeepAlives: true}}
}

// Use a private tunnel to a strict oidc-browser. This process needs only
// the generation reader, never the application's verifier or its CSRF key.
func runWriterGate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("vm-gate", flag.ContinueOnError)
	issuer := fs.String("issuer", "", "same issuer as the private OIDC browser")
	upstream := fs.String("upstream", "", "loopback HTTP origin of the private tunnel")
	addr := fs.String("listen", "127.0.0.1:8082", "loopback gate listener")
	if err := fs.Parse(args); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(*addr)
	target, bad := url.Parse(*upstream)
	dsn := os.Getenv("TEI_WRITER_IDENTITY_DSN")
	witness := os.Getenv("TEI_WRITER_WITNESS_DSN")
	peer := os.Getenv("TEI_WRITER_PEER_DSN")
	proof := os.Getenv("TEI_WRITER_PROOF_DSN")
	if err != nil || host != "127.0.0.1" || fs.NArg() != 0 || dsn == "" || witness == "" || witness == dsn || peer == "" || peer == dsn || peer == witness || proof == "" || proof == dsn || proof == peer || proof == witness || !browserURL(*issuer, true) ||
		bad != nil || !browserURL(*upstream, false) || target.Scheme != "http" || target.Hostname() != "127.0.0.1" || target.Port() == "" || target.Host == *addr {
		return errors.New("expected fixed identity endpoint, issuer and distinct private loopback tunnel")
	}
	handler := guardWriterVM(writerGateProxy(target), &writerAuthority{identity: dsn, witness: witness, peer: peer, proof: proof}, *issuer)
	srv := &http.Server{Addr: *addr, Handler: handler, ReadTimeout: 15 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: time.Minute}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	return srv.ListenAndServe()
}
