package concern

// Kind names one cross-cutting concern.
//
// The vocabulary is closed on purpose: an unknown word would become a concern
// nobody owns, and a caller could not tell whether it ran. Kinds are declared,
// never inferred from a contribution's name.
type Kind string

const (
	// KindAuthentication establishes who is calling. It runs before an effect.
	KindAuthentication Kind = "authentication"
	// KindAuthorization decides whether the caller may proceed. It runs before
	// an effect and never runs after one: a decision taken after the effect
	// cannot stop it.
	KindAuthorization Kind = "authorization"
	// KindInspection checks the operation's inputs or context before the effect.
	KindInspection Kind = "inspection"
	// KindAudit records what happened. It may run before an effect (a prepared
	// record) and after one (the outcome record). An after record never rewrites
	// an already committed effect.
	KindAudit Kind = "audit"
	// KindNotification delivers a message about the effect. It observes; it
	// cannot stop the operation.
	KindNotification Kind = "notification"
	// KindMetrics counts and times the operation. It observes; it cannot stop
	// the operation.
	KindMetrics Kind = "metrics"
	// KindTransaction supplies the provider transaction boundary. It is the
	// only kind that may wrap the operation.
	KindTransaction Kind = "transaction"
)

// AllKinds returns the vocabulary in its canonical order. The order is for
// reporting and for a reader; the applied order is fixed by JoinPoint and
// Contribution.Order, never by this list.
func AllKinds() []Kind {
	return []Kind{
		KindAuthentication,
		KindAuthorization,
		KindInspection,
		KindAudit,
		KindNotification,
		KindMetrics,
		KindTransaction,
	}
}

// Known reports whether k is a declared kind.
func (k Kind) Known() bool {
	for _, known := range AllKinds() {
		if k == known {
			return true
		}
	}
	return false
}

// JoinPoint names where a contribution attaches relative to the operation.
//
// These are the boundaries the existing owners already publish; this package
// adds no new execution stage.
type JoinPoint string

const (
	// JoinBeforeEffect runs before the protected operation reaches an effect.
	// Only guards and prepared audit records may attach here.
	JoinBeforeEffect JoinPoint = "before-effect"
	// JoinAfterEffect runs after the operation returned and, when a transaction
	// is declared, after it committed. Only observers may attach here.
	JoinAfterEffect JoinPoint = "after-effect"
	// JoinTransaction wraps the operation in one provider transaction.
	JoinTransaction JoinPoint = "transaction"
)

// AllJoinPoints returns the join points in their applied order.
func AllJoinPoints() []JoinPoint {
	return []JoinPoint{JoinBeforeEffect, JoinTransaction, JoinAfterEffect}
}

// Known reports whether j is a declared join point.
func (j JoinPoint) Known() bool {
	for _, known := range AllJoinPoints() {
		if j == known {
			return true
		}
	}
	return false
}

// Rank returns the applied position of the join point, or -1 when it is not
// declared. Two contributions of different join points are never reordered by
// their Order values: the join point decides which runs first.
func (j JoinPoint) Rank() int {
	for index, known := range AllJoinPoints() {
		if j == known {
			return index
		}
	}
	return -1
}

// Role says what a contribution is allowed to decide.
//
// The role is declared, not derived from the Kind: an audit record may be a
// guard (prepared) or an observer (outcome), and a notification is never a
// guard.
type Role string

const (
	// RoleGuard may stop the operation before it reaches an effect.
	RoleGuard Role = "guard"
	// RoleObserver records what happened. A failure here is recorded but never
	// rewrites a committed effect.
	RoleObserver Role = "observer"
	// RoleBoundary wraps the operation in a provider transaction.
	RoleBoundary Role = "boundary"
)

// AllRoles returns the role vocabulary.
func AllRoles() []Role { return []Role{RoleGuard, RoleObserver, RoleBoundary} }

// Known reports whether r is a declared role.
func (r Role) Known() bool {
	for _, known := range AllRoles() {
		if r == known {
			return true
		}
	}
	return false
}

// Delivery states a notification contribution can report. "Sent" and
// "acknowledged" are different facts: a message that left this process was not
// necessarily received, and a receiver's acknowledgement is not proof that the
// business consequence happened.
const (
	DeliveryNotAttempted = "not-attempted"
	DeliverySent         = "sent"
	DeliveryAcknowledged = "acknowledged"
	DeliveryUnknown      = "unknown"
)

// KnownDelivery reports whether value is a declared delivery state. An empty
// value means the contribution did not report one; it is not "not-attempted".
func KnownDelivery(value string) bool {
	switch value {
	case DeliveryNotAttempted, DeliverySent, DeliveryAcknowledged, DeliveryUnknown:
		return true
	default:
		return false
	}
}

// Record statuses. A contribution that did not run is recorded as not-reached,
// so a missing success cannot be read as a silent pass.
const (
	// StatusApplied means the contribution ran and reported no failure.
	StatusApplied = "applied"
	// StatusWarned means an optional contribution failed and the operation
	// continued. The failure is recorded; it is not a success.
	StatusWarned = "warned"
	// StatusRefused means a required guard refused before the effect.
	StatusRefused = "refused"
	// StatusFailed means a required contribution failed. For a guard the effect
	// was not reached; for an observer the effect may already be committed.
	StatusFailed = "failed"
	// StatusSkippedUnresolved means the contribution did not run because the
	// effect's existence is unknown (a failed commit). It is not a success and
	// not a clean skip.
	StatusSkippedUnresolved = "skipped-unresolved"
	// StatusNotReached means the contribution never ran because an earlier
	// required contribution stopped the chain.
	StatusNotReached = "not-reached"
)

// Transaction states a run can report. "committed" and "rolled-back" are the
// only states that say what happened to the provider transaction; the failure
// states say only that the boundary could not establish it.
const (
	TransactionNone           = "none"
	TransactionCommitted      = "committed"
	TransactionRolledBack     = "rolled-back"
	TransactionRollbackFailed = "rollback-failed"
	TransactionBeginFailed    = "begin-failed"
	TransactionCommitFailed   = "commit-failed"
)
