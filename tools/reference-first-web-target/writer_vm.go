//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"net/http"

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
	var id string
	if !authorityRead(ctx, auth.identity, `SELECT a.incarnation::text
 FROM public.writer_incarnation a
 JOIN LATERAL (SELECT generation,seal FROM public.writer_seal
    WHERE issuer=a.issuer AND subject='' ORDER BY generation DESC LIMIT 1) c
 ON (c.generation,c.seal)=(a.generation,a.seal)
 WHERE a.issuer=$1 AND NOT pg_is_in_recovery()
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
