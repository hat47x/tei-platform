package concern

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"tei/internal/failure"
)

// Handler is the implementation of one contribution.
//
// The handler receives a snapshot of the operation and returns an observation.
// It is not given a way to run the protected operation: the chain runs the
// operation exactly once, so a contribution cannot turn one declaration into a
// second invitation to the provider.
type Handler interface {
	Handle(ctx context.Context, operation Operation) (Observation, error)
}

// HandlerFunc adapts a function to a Handler.
type HandlerFunc func(context.Context, Operation) (Observation, error)

// Handle calls the function.
func (f HandlerFunc) Handle(ctx context.Context, operation Operation) (Observation, error) {
	return f(ctx, operation)
}

// Observation is what a contribution reports. It carries no authority: a
// contribution saying "allowed" does not mean an authority granted anything.
type Observation struct {
	// Code is a short machine-readable word for the answer, if the
	// contribution has one. It is copied into the record.
	Code string
	// Message is the human-readable detail. It must not carry secrets,
	// credentials or connection strings.
	Message string
	// Delivery is the notification delivery state. An empty value means the
	// contribution did not report one, which is different from
	// DeliveryNotAttempted.
	Delivery string
	// Counts are open numeric facts for metrics. They are copied into the
	// record; a name is not a meaning this package interprets.
	Counts map[string]int64
}

// Contribution is one declaration of a cross-cutting concern.
//
// Contract is the versioned word this contribution implements. It is required
// because a contribution whose contract version is unstated cannot be reopened
// or verified later; an empty value is refused rather than defaulted.
type Contribution struct {
	// ID identifies this contribution in the records. Two contributions of one
	// plan may not share it.
	ID string
	// Kind is the concern.
	Kind Kind
	// Join is the boundary the contribution attaches to.
	Join JoinPoint
	// Role is what the contribution is allowed to decide.
	Role Role
	// Order is the declared position inside the join point. Two contributions
	// of the same join point may not share an Order: the chain never invents an
	// order between two contributions whose relative order nobody declared.
	Order int
	// Required says whether a failure stops the chain (guard) or is surfaced
	// after the operation (observer). A non-required guard still runs before the
	// effect, but its failure is recorded as warned and the operation continues.
	Required bool
	// Contract is the versioned contract word, for example "tei.concern/v1".
	Contract string
	// Handler is the implementation. A nil handler is refused at resolve time:
	// a declaration that can never run is a declared-but-inert definition.
	Handler Handler
}

// Plan is a resolved, ordered contribution set. It is produced by Resolve; a
// zero Plan runs no contribution and states no coverage.
type Plan struct {
	contributions []Contribution
}

// Resolve validates and orders a contribution set.
//
// Resolution refuses, instead of guessing:
//   - an unknown Kind, JoinPoint or Role;
//   - a Kind/Join/Role combination the boundary cannot honour (a notification
//     before an effect, an authorization after one, a transaction that is not
//     the boundary);
//   - a missing or duplicate ID, a missing contract version, a nil handler;
//   - a negative Order, or two contributions of one join point with the same
//     Order;
//   - more than one transaction contribution.
func Resolve(contributions []Contribution) (Plan, error) {
	if len(contributions) == 0 {
		return Plan{}, nil
	}
	ids := map[string]bool{}
	orders := map[JoinPoint]map[int]string{}
	transactions := 0
	resolved := make([]Contribution, 0, len(contributions))
	for _, contribution := range contributions {
		normalized, err := validateContribution(contribution, ids, orders)
		if err != nil {
			return Plan{}, err
		}
		ids[contribution.ID] = true
		if orderSet, ok := orders[normalized.Join]; ok {
			orderSet[normalized.Order] = normalized.ID
		} else {
			orders[normalized.Join] = map[int]string{normalized.Order: normalized.ID}
		}
		if normalized.Join == JoinTransaction {
			transactions++
			if transactions > 1 {
				return Plan{}, newError(
					"CONCERN_TRANSACTION_DUPLICATE",
					fmt.Sprintf("contribution %s declares a second transaction boundary; one operation can have at most one", normalized.ID),
					nil, failure.BusinessRejection, failure.NotRetryable, false,
				)
			}
		}
		resolved = append(resolved, normalized)
	}
	sort.SliceStable(resolved, func(i, j int) bool {
		left, right := resolved[i], resolved[j]
		if left.Join.Rank() != right.Join.Rank() {
			return left.Join.Rank() < right.Join.Rank()
		}
		return left.Order < right.Order
	})
	return Plan{contributions: resolved}, nil
}

// validateContribution checks one declaration and returns it unchanged on
// success. It records the duplicate checks in the caller's maps.
func validateContribution(contribution Contribution, ids map[string]bool, orders map[JoinPoint]map[int]string) (Contribution, error) {
	if strings.TrimSpace(contribution.ID) == "" {
		return Contribution{}, newError(
			"CONCERN_ID_REQUIRED",
			"a cross-cutting contribution must declare an ID: a record without one cannot be attributed",
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if ids[contribution.ID] {
		return Contribution{}, newError(
			"CONCERN_ID_DUPLICATE",
			fmt.Sprintf("contribution ID %s is declared twice", contribution.ID),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if !contribution.Kind.Known() {
		return Contribution{}, newError(
			"CONCERN_KIND_UNKNOWN",
			fmt.Sprintf("contribution %s declares unknown concern kind %q", contribution.ID, string(contribution.Kind)),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if !contribution.Join.Known() {
		return Contribution{}, newError(
			"CONCERN_JOIN_UNKNOWN",
			fmt.Sprintf("contribution %s declares unknown join point %q", contribution.ID, string(contribution.Join)),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if !contribution.Role.Known() {
		return Contribution{}, newError(
			"CONCERN_ROLE_UNKNOWN",
			fmt.Sprintf("contribution %s declares unknown role %q", contribution.ID, string(contribution.Role)),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if err := validateCombination(contribution); err != nil {
		return Contribution{}, err
	}
	if strings.TrimSpace(contribution.Contract) == "" {
		return Contribution{}, newError(
			"CONCERN_CONTRACT_REQUIRED",
			fmt.Sprintf("contribution %s does not state the contract version it implements", contribution.ID),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if contribution.Join == JoinTransaction && !contribution.Required {
		// A transaction that may be skipped silently is a declaration that
		// could run without covering the operation. Refuse it rather than admit
		// a boundary nobody has to honour.
		return Contribution{}, newError(
			"CONCERN_TRANSACTION_OPTIONAL",
			fmt.Sprintf("contribution %s declares the transaction boundary as optional; a transaction cannot be skipped silently", contribution.ID),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if contribution.Handler == nil || isNilValue(contribution.Handler) {
		return Contribution{}, newError(
			"CONCERN_HANDLER_REQUIRED",
			fmt.Sprintf("contribution %s has no handler; a declaration that cannot run would pass silently", contribution.ID),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if contribution.Order < 0 {
		return Contribution{}, newError(
			"CONCERN_ORDER_INVALID",
			fmt.Sprintf("contribution %s declares negative order %d", contribution.ID, contribution.Order),
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	if orderSet, ok := orders[contribution.Join]; ok {
		if other, taken := orderSet[contribution.Order]; taken {
			return Contribution{}, newError(
				"CONCERN_ORDER_AMBIGUOUS",
				fmt.Sprintf("contributions %s and %s both declare order %d in join point %s; the chain never invents an order nobody declared", other, contribution.ID, contribution.Order, string(contribution.Join)),
				nil, failure.BusinessRejection, failure.NotRetryable, false,
			)
		}
	}
	return contribution, nil
}

// validateCombination refuses kind/join/role combinations that cannot be
// honoured, instead of admitting a declaration that would be skipped or would
// silently mean something else.
func validateCombination(contribution Contribution) error {
	switch contribution.Join {
	case JoinBeforeEffect:
		if contribution.Role != RoleGuard {
			return newError(
				"CONCERN_JOIN_ROLE_INVALID",
				fmt.Sprintf("contribution %s attaches to %s with role %s; only a guard may stop before an effect", contribution.ID, string(contribution.Join), string(contribution.Role)),
				nil, failure.BusinessRejection, failure.NotRetryable, false,
			)
		}
		switch contribution.Kind {
		case KindAuthentication, KindAuthorization, KindInspection, KindAudit:
		default:
			return newError(
				"CONCERN_JOIN_KIND_INVALID",
				fmt.Sprintf("contribution %s declares %s before an effect; a %s cannot stop the operation and does not observe it there", contribution.ID, string(contribution.Kind), string(contribution.Kind)),
				nil, failure.BusinessRejection, failure.NotRetryable, false,
			)
		}
	case JoinAfterEffect:
		if contribution.Role != RoleObserver {
			return newError(
				"CONCERN_JOIN_ROLE_INVALID",
				fmt.Sprintf("contribution %s attaches to %s with role %s; only an observer may run after an effect", contribution.ID, string(contribution.Join), string(contribution.Role)),
				nil, failure.BusinessRejection, failure.NotRetryable, false,
			)
		}
		switch contribution.Kind {
		case KindAudit, KindNotification, KindMetrics:
		default:
			return newError(
				"CONCERN_JOIN_KIND_INVALID",
				fmt.Sprintf("contribution %s declares %s after an effect; a decision taken after the effect cannot stop it", contribution.ID, string(contribution.Kind)),
				nil, failure.BusinessRejection, failure.NotRetryable, false,
			)
		}
	case JoinTransaction:
		if contribution.Role != RoleBoundary {
			return newError(
				"CONCERN_JOIN_ROLE_INVALID",
				fmt.Sprintf("contribution %s attaches to %s with role %s; only a boundary may wrap the operation", contribution.ID, string(contribution.Join), string(contribution.Role)),
				nil, failure.BusinessRejection, failure.NotRetryable, false,
			)
		}
		if contribution.Kind != KindTransaction {
			return newError(
				"CONCERN_JOIN_KIND_INVALID",
				fmt.Sprintf("contribution %s declares %s as the transaction boundary; only a transaction contribution may wrap the operation", contribution.ID, string(contribution.Kind)),
				nil, failure.BusinessRejection, failure.NotRetryable, false,
			)
		}
	}
	return nil
}

// Contributions returns the resolved contributions in applied order. The slice
// is a copy: a caller that edits it does not change the plan.
func (p Plan) Contributions() []Contribution {
	return append([]Contribution(nil), p.contributions...)
}

// Empty reports whether the plan has no contribution. An empty plan runs the
// operation and states nothing else: it is not evidence that a concern was
// satisfied.
func (p Plan) Empty() bool { return len(p.contributions) == 0 }

// Declares reports whether the plan declares at least one contribution of kind.
// An adapter uses it to refuse a plan that would duplicate a decision the
// wrapped boundary already owns (for example a second authorization).
func (p Plan) Declares(kind Kind) bool {
	for _, contribution := range p.contributions {
		if contribution.Kind == kind {
			return true
		}
	}
	return false
}

// RequiresUnitOfWork reports whether the plan declares a transaction boundary.
// A plan that requires one and is run without a UnitOfWork is refused before
// the operation; the declaration is never left inert.
func (p Plan) RequiresUnitOfWork() bool {
	for _, contribution := range p.contributions {
		if contribution.Join == JoinTransaction {
			return true
		}
	}
	return false
}

// requiredRecord reports whether the plan declares any contribution whose record
// must be stored. When it does, a records sink failure is reported as a failure
// rather than a note: an operation whose required evidence could not be recorded
// is not a clean success. The check covers every required contribution, not only
// audit: a required notification that was sent but not recorded is the same kind
// of gap.
func (p Plan) requiredRecord() bool {
	for _, contribution := range p.contributions {
		if contribution.Required {
			return true
		}
	}
	return false
}

// HasRequiredRecords reports whether the plan declares a contribution whose
// record must be stored. An adapter that cannot return the run's records to its
// caller (a hook adapter, for example) refuses such a plan when no sink is
// configured, so the required record is not silently dropped.
func (p Plan) HasRequiredRecords() bool { return p.requiredRecord() }
