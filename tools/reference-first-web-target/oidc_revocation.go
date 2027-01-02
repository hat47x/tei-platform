//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

// An opt-in check for a single dedicated Keycloak installation. A cut is
// neither an application attempt nor a grant. Never copy it to the browser.
type revocationCut struct {
	Issuer, Origin string
	Number         int64
	Previous, ID   string
}

type revocationSource struct{ issuer, origin, local, outside string }

func configuredRevocations(issuer string) (*revocationSource, error) {
	r := &revocationSource{issuer, os.Getenv("TEI_REVOCATION_ORIGIN"), os.Getenv("TEI_REVOCATION_LOCAL"), os.Getenv("TEI_REVOCATION_OUTSIDE")}
	if r.origin == "" && r.local == "" && r.outside == "" {
		return nil, nil
	}
	if r.origin == "" || r.local == "" || r.outside == "" || r.local == r.outside || issuer == "" {
		return nil, errors.New("incomplete revocation configuration")
	}
	return r, nil
}

const cutColumns = "issuer, origin::text, cut_number, previous::text, incarnation::text"

func (c *revocationCut) fields() []any {
	return []any{&c.Issuer, &c.Origin, &c.Number, &c.Previous, &c.ID}
}
func (c revocationCut) args() []any { return []any{c.Issuer, c.Origin, c.Number, c.Previous, c.ID} }

type revocationState struct {
	Head, Next, Outside revocationCut
	Reason              string
}

func (r revocationSource) observe(ctx context.Context) (s revocationState) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	s.Reason = "unreachable"
	local, err := pgx.Connect(ctx, r.local)
	if err != nil {
		return
	}
	defer local.Close(ctx)
	// Head and oldest obligation must come from a single local snapshot.
	var boot bool
	var first int64
	err = local.QueryRow(ctx, `select `+cutColumns+`,admitted_boot=pg_postmaster_start_time(),
 coalesce((select min(cut_number) from public.writer_pending),0)
 from public.writer_incarnation where issuer=$1`, r.issuer).Scan(append(s.Head.fields(), &boot, &first)...)
	if errors.Is(err, pgx.ErrNoRows) {
		s.Reason = "missing"
	}
	if err != nil {
		return
	}
	if !boot {
		s.Reason = "quarantined"
		return
	}
	if s.Head.Origin != r.origin {
		s.Reason = "mismatch"
		return
	}
	if first != 0 {
		err = local.QueryRow(ctx, "select "+cutColumns+" from public.writer_pending where cut_number=$1", first).Scan(s.Next.fields()...)
		if err != nil {
			return
		} // concurrent acknowledgement: retry with a new snapshot
		if s.Next.Issuer != r.issuer || s.Next.Origin != r.origin || s.Next.Number > s.Head.Number ||
			(s.Next.Number == s.Head.Number && s.Next != s.Head) {
			s.Reason = "mismatch"
			return
		}
	}
	outside, err := pgx.Connect(ctx, r.outside)
	if err != nil {
		return
	}
	defer outside.Close(ctx)
	err = outside.QueryRow(ctx, "select "+cutColumns+" from public.writer_checkpoint where issuer=$1", r.issuer).Scan(s.Outside.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		s.Reason = "missing"
	}
	if err != nil {
		return
	}
	switch {
	case s.Outside.Origin != r.origin:
		s.Reason = "mismatch"
	case s.Outside.Number != s.Head.Number && s.Outside.ID == s.Head.ID:
		s.Reason = "number-drift"
	case s.Outside.Number > s.Head.Number:
		s.Reason = "stale"
	case first == 0 && s.Head == s.Outside:
		// Recheck after the remote read. A revocation committed while
		// the checkpoint was being read must close this request too.
		var verified revocationCut
		if err := local.QueryRow(ctx, `select `+cutColumns+` from public.writer_incarnation
 where issuer=$1 and admitted_boot=pg_postmaster_start_time()
 and not exists (select from public.writer_pending)`, r.issuer).Scan(verified.fields()...); err == nil && verified == s.Head {
			s.Reason = "current"
		} else if err == nil || errors.Is(err, pgx.ErrNoRows) {
			s.Reason = "changed"
		}
	case first != 0 && s.Outside == s.Next:
		s.Reason = "unacknowledged"
	case first != 0 && s.Outside.Number+1 == first && s.Outside.ID == s.Next.Previous:
		s.Reason = "pending"
	default:
		s.Reason = "mismatch"
	}
	return
}

// No authority transaction spans a network call. A failed or ambiguous
// external COMMIT leaves the original ID queued. A fresh read must confirm
// all five fields before deleting even one row. No implicit bootstrap.
func (r revocationSource) deliver(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		s := r.observe(ctx)
		if s.Reason == "current" {
			return nil
		}
		if err := r.advance(ctx, s); err != nil {
			return err
		}
	}
}

// Publish and acknowledge are separate steps. Never delete an obligation
// based on the result of the write itself, even on success.
func (r revocationSource) advance(ctx context.Context, s revocationState) error {
	switch s.Reason {
	case "pending":
		if !r.publish(ctx, s.Next) {
			return errors.New("checkpoint delivery not confirmed")
		}
	case "unacknowledged":
		if !applyCut(ctx, r.local, `delete from public.writer_pending
 where (issuer,origin,cut_number,previous,incarnation)=($1,$2::text::uuid,$3,$4::text::uuid,$5::text::uuid)`, s.Next) {
			return errors.New("checkpoint acknowledgement not confirmed")
		}
	default:
		return fmt.Errorf("revocation delivery stopped: %s", s.Reason)
	}
	return nil
}

func (r revocationSource) publish(ctx context.Context, cut revocationCut) bool {
	return applyCut(ctx, r.outside, `insert into public.writer_checkpoint(issuer,origin,cut_number,previous,incarnation)
 values ($1,$2::text::uuid,$3,$4::text::uuid,$5::text::uuid)`, cut)
}

func applyCut(ctx context.Context, dsn, query string, cut revocationCut) bool {
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return false
	}
	defer db.Close(ctx)
	_, err = db.Exec(ctx, query, cut.args()...)
	return err == nil
}

func (r *revocationSource) current(ctx context.Context) (string, bool) {
	if r == nil {
		return "", true
	}
	s := r.observe(ctx)
	return s.Head.ID, s.Reason == "current"
}
