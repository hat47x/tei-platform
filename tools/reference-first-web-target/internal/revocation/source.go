//go:build !tei_order_only && !tei_repair_only

package revocation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

// An opt-in check for a single dedicated Keycloak installation. A cut is
// neither an application attempt nor a grant. Never copy it to the browser.
type Cut struct {
	Issuer, Origin string
	Number         int64
	Previous, ID   string
}

type Source struct{ issuer, origin, local, outside string }

func Configured(issuer string) (*Source, error) {
	r := &Source{issuer, os.Getenv("TEI_REVOCATION_ORIGIN"), os.Getenv("TEI_REVOCATION_LOCAL"), os.Getenv("TEI_REVOCATION_OUTSIDE")}
	if r.origin == "" && r.local == "" && r.outside == "" {
		return nil, nil
	}
	if r.origin == "" || r.local == "" || r.outside == "" || r.local == r.outside || issuer == "" {
		return nil, errors.New("incomplete revocation configuration")
	}
	return r, nil
}

const cutColumns = "issuer, origin::text, cut_number, previous::text, incarnation::text"

func (c *Cut) fields() []any {
	return []any{&c.Issuer, &c.Origin, &c.Number, &c.Previous, &c.ID}
}
func (c Cut) args() []any { return []any{c.Issuer, c.Origin, c.Number, c.Previous, c.ID} }

type State struct {
	Head, Next, Outside Cut
	Reason              string
}

func (r Source) Observe(ctx context.Context) (s State) {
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
	var pending []byte
	err = local.QueryRow(ctx, `select `+cutColumns+`,admitted_boot=pg_postmaster_start_time(),
 (select json_build_object('Issuer',issuer,'Origin',origin,'Number',cut_number,'Previous',previous,'ID',incarnation)
 from public.writer_pending order by cut_number limit 1)
 from public.writer_incarnation where issuer=$1`, r.issuer).Scan(append(s.Head.fields(), &boot, &pending)...)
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
	if pending != nil {
		if json.Unmarshal(pending, &s.Next) != nil || s.Next.Number <= 0 || s.Next.Issuer != r.issuer ||
			s.Next.Origin != r.origin || s.Next.Number > s.Head.Number || (s.Next.Number == s.Head.Number && s.Next != s.Head) {
			s.Reason = "mismatch"
			return
		}
	}
	first := s.Next.Number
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
		var verified Cut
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
func (r Source) Deliver(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		s := r.Observe(ctx)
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
func (r Source) advance(ctx context.Context, s State) error {
	switch s.Reason {
	case "pending":
		if !r.publish(ctx, s.Next) {
			return errors.New("checkpoint delivery not confirmed")
		}
	case "unacknowledged":
		n, err := applyCut(ctx, r.local, `delete from public.writer_pending
 where (issuer,origin,cut_number,previous,incarnation)=($1,$2::text::uuid,$3,$4::text::uuid,$5::text::uuid)`, s.Next)
		if err != nil {
			return errors.New("checkpoint acknowledgement not confirmed")
		}
		if n == 0 {
			// Another dispatcher may have removed A and advanced to B.
			// A suppressed DELETE is different: the same obligation remains.
			again := r.Observe(ctx)
			if again.Next == s.Next || (again.Reason != "current" && again.Reason != "pending" && again.Reason != "unacknowledged") {
				return errors.New("checkpoint acknowledgement not confirmed")
			}

		}
	default:
		return fmt.Errorf("revocation delivery stopped: %s", s.Reason)
	}
	return nil
}

func (r Source) publish(ctx context.Context, cut Cut) bool {
	_, err := applyCut(ctx, r.outside, `insert into public.writer_checkpoint(issuer,origin,cut_number,previous,incarnation)
 values ($1,$2::text::uuid,$3,$4::text::uuid,$5::text::uuid)`, cut)
	return err == nil
}

func applyCut(ctx context.Context, dsn, query string, cut Cut) (int64, error) {
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return 0, err
	}
	defer db.Close(ctx)
	tag, err := db.Exec(ctx, query, cut.args()...)
	return tag.RowsAffected(), err
}

func (r *Source) Current(ctx context.Context) (Cut, bool) {
	if r == nil {
		return Cut{}, true
	}
	s := r.Observe(ctx)
	return s.Head, s.Reason == "current"
}
