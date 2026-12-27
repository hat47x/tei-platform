//go:build !tei_order_only && !tei_repair_only

package main

import (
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
	identity, directory string
}

func configuredAuthority(live bool) (*writerAuthority, error) {
	a := &writerAuthority{os.Getenv("TEI_WRITER_IDENTITY_DSN"), os.Getenv("TEI_WRITER_DIRECTORY_DSN")}
	if !live || strings.TrimSpace(a.identity) == "" || strings.TrimSpace(a.directory) == "" || a.identity == a.directory {
		return nil, errors.New("writer authority requires cluster view and two dedicated database connections")
	}
	return a, nil
}

// A new statement on the designated primary; no pooled transaction,
// result cache or fallback to a read replica. Never return driver errors
// (which may contain connection information) to the caller.
func authorityRead(ctx context.Context, dsn, sql string, dest any, args ...any) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return false
	}
	defer conn.Close(ctx)
	return conn.QueryRow(ctx, sql, args...).Scan(dest) == nil
}

func (a *writerAuthority) begin(ctx context.Context, issuer string) (int64, bool) {
	var generation int64
	ok := authorityRead(ctx, a.directory, `SELECT generation FROM public.directory_clock
 WHERE issuer=$1 AND NOT pg_is_in_recovery()`, &generation, issuer)
	return generation, ok && generation > 0
}

func (a *writerAuthority) verify(ctx context.Context, s browserSession) int {
	if s.generation <= 0 || s.loginID == "" || s.principal.Subject == "" {
		return 401
	}
	var ok bool
	if !authorityRead(ctx, a.identity, `SELECT EXISTS(SELECT FROM public.writer_online
 WHERE realm=$1 AND subject=$2 AND sid=$3) WHERE NOT pg_is_in_recovery()`, &ok,
		s.principal.Issuer[strings.LastIndex(s.principal.Issuer, "/")+1:], s.principal.Subject, s.loginID) {
		return 503
	}
	if !ok {
		return 401
	}
	if !authorityRead(ctx, a.directory, `SELECT EXISTS(SELECT FROM public.directory_account
 WHERE issuer=$1 AND subject=$2 AND enabled AND generation BETWEEN 1 AND $3)
 WHERE NOT pg_is_in_recovery()`, &ok, s.principal.Issuer, s.principal.Subject, s.generation) {
		return 503
	}
	if !ok {
		return 401
	}
	return 200
}
