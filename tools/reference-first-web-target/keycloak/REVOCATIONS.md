# Revocations at the reference OIDC browser (#9669)

This opt-in experiment covers the dedicated Keycloak installation used by
`run-oidc-writer.sh --freshness`. #9415 governs which saved attempt can be
recovered. This check restricts **when a session can reach that protocol**.
A refused lookup leaves the outcome of the original save unknown to the
caller. Keep the original attempt. Never issue another save on that basis.

## Assumptions and operation

* Provision an isolated single-writer PostgreSQL authority for one issuer,
  plus an independently protected PostgreSQL outside its restore set. Pin
  the primary endpoints, verify transport and restrict credentials outside
  the application. Neither a connection string nor a UUID authenticates a
  database. The test uses disposable loopback connections. Fence old
  primaries before changing endpoints. Do not use lagging replicas.
* Provision `writer_reader` and `writer_dispatch` on both. Apply
  `checkpoint.sql` outside and `revocations.sql` on the authority as a
  trusted schema owner after Keycloak creates its tables, before allowing
  sign-in. Supply the **same** psql variables `issuer`, `origin` and
  `anchor` (issuer URL and two fresh UUIDs). Seeding is one-time only.
  Keycloak needs neither dispatcher rights nor access to the outside.
* Set `TEI_REVOCATION_ORIGIN` to that origin UUID and
  `TEI_REVOCATION_LOCAL` / `TEI_REVOCATION_OUTSIDE` to the respective
  pgx DSNs. For the browser use reader credentials and add
  `-revocations=enforce` to the existing `oidc-browser` command. This
  requires all three settings. Without this flag and with no settings,
  existing UserInfo-only deployments keep their behavior. Partial
  configuration fails startup. Keep the application and Host private.
* Operators use the same issuer configuration with
  `oidc-browser -declared-update-config FILE -revocations=status`.
  Schedule `-revocations=deliver` separately using dispatcher credentials
  and retry failures with backoff. This command drains pending work,
  bounded to 30 seconds per run. Monitor backlog and storage. No delivery
  is attempted on the user request path. Browser responses contain no
  diagnostic state or proof.

## Reachable transitions

1. L1. A committed enabled-to-disabled change or deletion of a persisted
   online session increments a locked issuer row, creates a random ID and
   queues it **in that same transaction**. An ordinary abort rolls back all
   three. Independent subjects serialize locally. An unavailable checkpoint
   cannot abort the transaction. A local storage failure still can.
2. L2. Deliver the oldest obligation. Outside, the issuer and origin must
   match, the predecessor must be current and the number exactly next.
   Concurrent publishers can race and retry. After a lost response, read
   again. Only a match on issuer, origin, number, predecessor and ID permits
   deletion of that exact obligation. Never infer delivery of A from B.
   Catch-up requires intact local state, a writable checkpoint and scheduled
   retries. A permanently unavailable checkpoint keeps the entrance closed.
3. L3. `pending` and `unacknowledged` allow delivery only. `unreachable`
   includes read errors. `missing` includes rows hidden by policy.
   `number-drift` means equal IDs with unequal numbers. `stale` means the
   outside is ahead, `mismatch` includes forks, and `changed` indicates
   a concurrent change. Retry transient reads. Isolate unexplained differences.
4. Only `current` (same complete rows, empty queue, admitted boot) permits
   the existing login or UserInfo check. Recheck after identity verification.
   A login in flight and each session are bound to their initial ID. A
   change retires **all** old sessions for this issuer, even dormant ones.
   This conservative cost avoids adding another per-user authority.
   Uncertain freshness returns 503. Old session POSTs after convergence
   return 401. A fresh login still needs the original subject, target,
   attempt, receipt and current grant. There is no distributed lock from
   the final check to business COMMIT or network delivery.

## Recovery boundary

A different PostgreSQL start time yields `quarantined`. This is an
interlock, **not proof** of freshness. Fence browser traffic and dispatchers
before *any* restore or failover, including live restores without a restart.
Verify the authoritative account and session changes, exact committed head,
queue and outside predecessor against independently retained recovery
evidence. Restore lost obligations with their original IDs. Only after
that verification may the trusted owner admit the verified boot (set
`admitted_boot` on the verified row to `pg_postmaster_start_time()`),
drain delivery and check `current`. Restart every OIDC browser while fenced to discard all cookies'
server-side sessions and outstanding login callbacks, even if the cut
is unchanged. Require fresh authentication before removing the fence. If verification
is unavailable, stay isolated. Never copy the outside row over the local
head or initialize a missing row from its peer.

If an offline revocation and its queue disappear together, both visible
rows can equal the old value. Without an independent signal this is
indistinguishable from no revocation. The same applies to simultaneous
rollback of all evidence including the interlock. More synchronous
witnesses would add failure dependencies to the admin transaction.
Unobserved directory-only changes, multiple writable authorities, live
snapshot detection and production recovery automation are outside this
experiment. Recheck trigger coverage when changing Keycloak schema or mode.

## Reproduce

With the ordinary browser fixture prerequisites, from this tool directory:

```sh
bash run-writer-pair.sh
bash run-oidc-writer.sh
bash run-oidc-writer.sh --freshness
```

The third command runs the ten review cases plus two-dispatcher contention, suppressed ACK and
isolation on disposable PG. The directory event is synthetic. Then it uses
real Keycloak admin actions, separate Chromium processes, generated routes
and both business databases. It launches the browser CLI with reader
credentials, runs status as that reader and uses a separate dispatcher
for delivery. The writer-pair workflow runs all three commands. It refuses connection at the outside roles,
hides a row through RLS, delays delivery and restores the authority head
and queue before and after delivery. The boot mismatch is injected. The
test keeps trusted copies and restores them between probes. No VM, live
directory or full cluster rollback is implied. The final verifier checks
the emitted observations, including both sides of each refusal and the
one pending-owner change per authorized confirmation.

## What the additional timing checks establish

The reader checks the current generation again after UserInfo, including
401, 403 and subject mismatch. A stable denial can start a fresh login.
A generation that changes during the check, an unverifiable result, or a
newer observation under the session lock yields 503 without setting a login
cookie or redirecting. These races run against the real handler and two
disposable databases with a controlled IdP and application. They also check
that a valid login in the new generation survives.

The browser fixture uses the real provider and distinct attempts. For each
refusal it sends list, resume, acknowledge and an ordinary save with the
current version. It compares both business databases before and after each
administrative change, delivery and simulated restore, including audit IDs,
the sequence and all receipt owners. The earlier forced rollback consumes
audit ID 2. The selected writer has audit IDs 1 and 3 through recovery.
The other writer has none.

In two more trials the relay holds a real successful resume response while
the provider logs the user out. The original result remains confirmed even
if the automatic acknowledgement receives 503 (pending delivery) or 401
(delivered). The owner notification remains pending. Only after a new login
can the browser acknowledge it. A separate ordinary save of 45 using version
3 then commits once on the selected writer as version 4, audit ID 4. This
positive control is a new edit, never a resend of the lost save. These tests
do not retract responses already authorized and forwarded.
