// Package concern defines the typed cross-cutting contribution contract for
// TEI boundaries.
//
// A cross-cutting concern (authentication, authorization, inspection, audit,
// notification, metrics, transaction) is not a right to interrupt any code. It
// is a typed contribution to a join point that an existing owner publishes. This
// package therefore owns no authority of its own:
//
//   - it does not authenticate, authorize, validate, record, send, measure or
//     transact anything;
//   - it does not decide which grant is current, which provider is selected or
//     which contract version is accepted;
//   - it does not receive the protected operation, so a contribution cannot run
//     it a second time.
//
// It only enforces the declared shape of a contribution set (Kind, Join, Role,
// ordering, contract version), applies that set in a fixed order around one
// operation invocation, and returns records that say what was decided, what was
// observed and what could not be established. The caller — the boundary owner —
// remains the authority for every concern's meaning.
//
// The failure contract is the existing tei/internal/failure contract, not a
// second classifier: a contribution that reports a failure keeps its Kind and
// retry policy, and a failure that may already have applied an effect keeps the
// effect-unknown marker so a caller is never invited to resend blindly.
//
// Limits this package states about itself:
//
//   - a record is what a contribution said, not proof that the world changed;
//   - a guard that ran is not proof that the authority behind it is current;
//   - records never carry secrets, credentials or connection strings, and this
//     package does not detect them if a contribution puts them there;
//   - an operation that a plan did not declare is not covered by that plan: the
//     absence of a contribution is not evidence that a concern was satisfied.
package concern
