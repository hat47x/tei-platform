package numbering

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"tei/internal/failure"
	"tei/internal/semantic"
)

// Gaps names whether a rolled back business operation may leave a consumed
// number behind. It decides which commit unit the counter belongs to.
type Gaps string

const (
	// GapsAllowed advances the counter in a short transaction of its own, so a
	// rolled back business operation leaves the number consumed.
	GapsAllowed Gaps = "allowed"
	// GapsNotAllowed advances the counter inside the business transaction, so a
	// rolled back business operation takes the advance back with it.
	GapsNotAllowed Gaps = "not-allowed"
)

// Reset names when the counter goes back to its first value. It is compared
// against the business date.
type Reset string

const (
	ResetNever   Reset = "never"
	ResetYearly  Reset = "yearly"
	ResetMonthly Reset = "monthly"
	ResetDaily   Reset = "daily"
)

// DatePart names which part of the business date the number carries, between the
// prefix and the counter.
type DatePart string

const (
	DatePartNone  DatePart = ""
	DatePartYear  DatePart = "year"  // 2026
	DatePartMonth DatePart = "month" // 202611
	DatePartDay   DatePart = "day"   // 20261124
)

// Exhausted is the business refusal that the counter has reached the limit of
// its width. The counter is left as it was.
type Exhausted struct {
	Rule    string
	Current int
	Limit   int
}

// FailureCode is the stable reason a caller branches on.
func (e *Exhausted) FailureCode() string { return "sequence-exhausted" }

// FailureMessage is the human-readable description.
func (e *Exhausted) FailureMessage() string {
	return fmt.Sprintf("numbering rule %q has no number left: the counter is at %d and the width holds %d", e.Rule, e.Current, e.Limit)
}

// FailureCause returns no cause: exhaustion is not caused by another error.
func (e *Exhausted) FailureCause() error { return nil }

// Error satisfies the error interface.
func (e *Exhausted) Error() string { return e.FailureCode() + ": " + e.FailureMessage() }

// Kind classifies the refusal as a business rejection.
func (e *Exhausted) Kind() failure.Kind { return failure.BusinessRejection }

// Retryable forbids a blind retry: the same request cannot free a number.
func (e *Exhausted) Retryable() failure.RetryPolicy { return failure.NotRetryable }

// HasEffectUnknown is false: the counter was not written.
func (e *Exhausted) HasEffectUnknown() bool { return false }

var _ failure.Failure = (*Exhausted)(nil)

// ErrNumberingConflict reports that the counter changed between the read and the
// write. Issue re-reads and retries it (bounded) for a store that commits on its
// own, so a caller sees it only when the bound is exhausted or on a joined store. X-TEA wrote the counter back with an optimistic check on UPDCOUNTER and
// never inspected the result (D:Session.java L1995–2002), so a concurrent caller
// silently lost the issuance and two records could carry the same number. Here a
// conflict is reported, and the caller decides whether to retry.
var ErrNumberingConflict = errors.New("numbering conflict")

// CounterStore is where a counter lives. On its own it commits each Save by
// itself; a JoinedStore leaves that to the business transaction.
type CounterStore interface {
	// Load returns the counter and its version.
	Load(ctx context.Context, ruleID string) (State, int, error)
	// Save writes the counter when the version still matches, and returns
	// ErrNumberingConflict otherwise.
	Save(ctx context.Context, ruleID string, expectedVersion int, state State) error
}

// JoinedStore is a CounterStore bound to the caller's business transaction: its
// writes commit and roll back with that transaction, and Load keeps other
// issuers of the same counter waiting until it ends.
type JoinedStore interface {
	CounterStore
	// JoinsBusinessTransaction marks the implementation; it does nothing.
	JoinsBusinessTransaction()
}

// Issue advances the counter of one rule and returns the number.
//
// businessDate is the one date the whole operation was given: the caller fixes it
// once and passes the same value to every issuance. It selects the reset period
// and writes the date part; no clock is read and a zero date is refused. The
// date must be a std.date (years 0001 to 9999), except 0001-01-01: its midnight
// is Go's zero time, which means "not given", so that whole day is not accepted.
//
// The store must match the declared gaps: a JoinedStore for not-allowed, and a
// store that commits on its own for allowed. A mismatch is refused rather than
// compensated. Each reset period has its own counter, keyed "rule|period", so a
// new period starts at 1 without a write; ResetNever keeps the key "rule".
func (c Contract) Issue(ctx context.Context, store CounterStore, ruleID string, businessDate time.Time) (string, error) {
	if err := c.validate(); err != nil {
		return "", err
	}
	if c.Reset == "" || c.Gaps == "" {
		return "", fmt.Errorf("%w: rule %q must declare both reset and gaps; neither has a default", ErrNumbering, ruleID)
	}
	if store == nil {
		return "", fmt.Errorf("%w: no counter store is configured", ErrNumbering)
	}
	_, joined := store.(JoinedStore)
	if joined != (c.Gaps == GapsNotAllowed) {
		return "", fmt.Errorf("%w: rule %q declares gaps %s: not-allowed needs a store joined to the business transaction, allowed a store that commits on its own", ErrNumbering, ruleID, c.Gaps)
	}
	if ruleID == "" || strings.Contains(ruleID, "|") {
		return "", fmt.Errorf("%w: rule id %q is empty or contains %q", ErrNumbering, ruleID, "|")
	}
	if businessDate.IsZero() {
		return "", fmt.Errorf("%w: rule %q: no business date is given", ErrNumbering, ruleID)
	}
	// The period key and the date part read the calendar fields of the date, which
	// depend on its Location; one instant in two zones would open two counters.
	if businessDate.Location() != time.UTC {
		return "", fmt.Errorf("%w: rule %q: the business date must be in UTC (it is a calendar date, not an instant), got %s", ErrNumbering, ruleID, businessDate.Location())
	}

	// Checked before the counter is read, with the parser of std.date.
	if date, err := semantic.ParseCalendarDate(businessDate.Format("2006-01-02")); err != nil || date == (semantic.CalendarDate{Year: 1, Month: 1, Day: 1}) {
		return "", fmt.Errorf("%w: rule %q: the business date %s is outside 0001-01-02 to 9999-12-31", ErrNumbering, ruleID, businessDate.Format("2006-01-02"))
	}

	key := ruleID
	switch c.Reset {
	case ResetYearly:
		key += "|" + businessDate.Format("2006")
	case ResetMonthly:
		key += "|" + businessDate.Format("2006-01")
	case ResetDaily:
		key += "|" + businessDate.Format("2006-01-02")
	}
	datePart := ""
	switch c.DatePart {
	case DatePartYear:
		datePart = businessDate.Format("2006")
	case DatePartMonth:
		datePart = businessDate.Format("200601")
	case DatePartDay:
		datePart = businessDate.Format("20060102")
	}

	// A store that commits on its own can lose a race between its Load and Save
	// to another issuer of the same counter. Nothing was written then, so the
	// issuance is read again; a joined store holds a lock and never loses it.
	attempts := 1
	if !joined {
		attempts = maxIssueAttempts
	}
	for attempt := 1; ; attempt++ {
		state, version, err := store.Load(ctx, key)
		if err != nil {
			return "", fmt.Errorf("load counter %q: %w", key, err)
		}
		value, next, err := c.NextValue(state)
		if err != nil {
			var exhausted *Exhausted
			if errors.As(err, &exhausted) {
				exhausted.Rule = ruleID
			}
			return "", err
		}
		number, err := c.format(datePart, value)
		if err != nil {
			return "", err
		}
		err = store.Save(ctx, key, version, next)
		if err == nil {
			return number, nil
		}
		if !errors.Is(err, ErrNumberingConflict) || attempt >= attempts {
			return "", fmt.Errorf("advance counter %q: %w", key, err)
		}
	}
}

// maxIssueAttempts bounds the re-reads of a store that commits on its own. Each
// lost race means another issuer advanced the counter, so the bound is the number
// of issuers that can overtake one call; beyond it the conflict is reported.
const maxIssueAttempts = 64

// MemoryCounterStore keeps counters in memory with versions, for tests and for a
// reference wiring. It is not durable and joins no transaction.
type MemoryCounterStore struct {
	mu       sync.Mutex
	states   map[string]State
	versions map[string]int
}

// NewMemoryCounterStore creates an empty counter store.
func NewMemoryCounterStore() *MemoryCounterStore {
	return &MemoryCounterStore{states: map[string]State{}, versions: map[string]int{}}
}

// Load returns the counter and its version.
func (s *MemoryCounterStore) Load(_ context.Context, ruleID string) (State, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.states[ruleID], s.versions[ruleID], nil
}

// Save writes the counter when the version matches.
func (s *MemoryCounterStore) Save(_ context.Context, ruleID string, expectedVersion int, state State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.versions[ruleID] != expectedVersion {
		return fmt.Errorf("%w: rule %s moved from version %d", ErrNumberingConflict, ruleID, expectedVersion)
	}
	s.states[ruleID] = state
	s.versions[ruleID]++
	return nil
}
