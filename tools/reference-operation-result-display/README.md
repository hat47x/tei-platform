# Reference: operation result display

This directory is a display-side reference and pre-verification harness for the
payment-request vertical slice. It reads the public operation-result types and
turns them into a user's display, next action, and resend policy.

It is **not** a product entry, a new response contract, or an operation
implementation. It sends nothing, writes nothing, and opens no database. Its
tests substitute results only at the display boundary. Integration into an
existing UI/CLI still waits for the typed operation and re-read paths from the
other lanes.

## Existing result types read

| Source | What the display uses |
| --- | --- |
| [`internal/security/effectcommit/submit`](../../internal/security/effectcommit/submit/submit.go) | `Outcome{Disposition, Status, OperationID}` from `Classify` / `ClassifyLookup`, and the pre-execution sentinels `ErrIntentRejected`, `ErrInvalidIntent`, `ErrGrantUnavailable` |
| [`internal/failure`](../../internal/failure/failure.go) | the unified failure axes: `Kind`, `Retryable`, `HasEffectUnknown` |
| [`internal/command`](../../internal/command/invoke.go) | `ExecutionError` (as a `failure.Failure`), including the wrapper `Invoker.execute` builds |
| [`internal/saveunit`](../../internal/saveunit/saveunit.go) | `SaveResult.Committed` and `SaveError` / `ReferenceFailure` / `HookFailure` (all `failure.Failure`) |

The test fixtures in `testdata/` freeze these existing shapes:

- `known-conflict.json`, `outcome-unknown.json`, `confirmed.json`, `rejected.json`,
  `replayed.json`, `lookup-not-recorded.json`, `failed.json` are `submit.Outcome`
  values (the existing fields `Disposition`, `Status`, `OperationID`).
- `failure-*.json` uses the existing machine-readable failure fields already
  exposed by the CLI: `code`, `message`, `kind`, `retryable`, `effectUnknown`.
- `read-failed.json` is a **test-side** separate read attempt
  (`ReadOutcome{Attempted, Failed}`). It is not proposed as a response item.

## The three starting classes

| Class | Established by the current result types | Display | Next action | Action | Resend |
| --- | --- | --- | --- | --- | --- |
| Known conflict (write absence confirmed) | `submit.Outcome{Disposition: not-committed, Status: resource-conflict}`; a failure that is (or wraps) `*saveunit.ExpectedStateConflict`; a `BusinessRejection` with an existing conflict code | 既知の競合: 書込みは行われていません（書込み無しが確認済み）。 | Re-read the target key under the current authority, confirm its content, then perform a new explicit operation | `reread-target-then-new-operation` | Not allowed blind; `after-reread-and-new-operation` |
| Outcome unknown (write presence undecided) | `submit.Outcome{Disposition: uncertain}`; any failure with `HasEffectUnknown()` or `Retryable()==lookup_first`; `PartialSuccess` | 結果不明: 操作が確定したかどうかを確認できません（書込みの有無は未決です）。 | Look up the same operation ID with the existing result inquiry. A row disappearing from a list, or a list re-read, is not proof of success | `lookup-operation` | Not allowed blind; `after-lookup` |
| Confirmed, then list re-read failed | `submit.Outcome{Disposition: committed}` (or `SaveResult.Committed`) **plus** a separate read attempt that failed | 確定済み（再読失敗）: 操作は確定しましたが、一覧の再読に失敗し、表示の更新だけ確認できていません。 | Only retry the read ("re-read the list"). Do not resend the operation | `reread-list` | Never |

The three have different categories, different write states, different display
text, different next actions, different machine-readable action kinds, and
different resend policies. The test checks all of those pairwise. The action
kind lets an existing UI/CLI bind a button or command without parsing the human
sentence; a test also keeps it consistent with the resend/lookup/re-read flags.

**Lookup guidance is conditional.** The unknown-row next action and
`lookup-operation` action require both an operation ID (`Outcome.OperationID`,
or an explicit `Evidence.OperationID` for an error-only result) and
`Evidence.LookupAvailable=true`, which the caller sets only when an actually
usable, authorized lookup entry exists. If either is missing, the class is
unchanged but the view has `action=lookup-unavailable`,
`lookupUnavailable=true`, `resend=never`, display text containing `照会不可`,
and no suggestion to look up or resend. `lookupAvailable` is true only on the
usable guided path.

## Declared update answer adapter (generated POST boundary)

`DeclaredUpdateAnswerEvidence(status, code, conflict, reread)` adapts the
response fields shared by the Host's `DeclaredUpdateAnswer` and the generated
`operationAnswer` to the existing `submit.Outcome` inside `Evidence`. It adds no
enum or result type; the caller then uses the ordinary `Classify`, as in
`Classify(DeclaredUpdateAnswerEvidence(answer.Status, answer.Code, answer.Conflict, read))`.
The message text is not an input to classification.

This adapter reads **save** answers only. A result-inquiry answer (for example
`200 LOOKUP_CONFIRMED`, `409 LOOKUP_NOT_RECORDED`, or `502 LOOKUP_UNAVAILABLE`)
must not be passed to it: a lookup refusal or failure says nothing about the
original write, and only a confirmed matching attempt may establish that the
save happened. The generated screen applies that rule itself (only
`200 LOOKUP_CONFIRMED` with the matching attempt header is confirmed; every
other lookup answer leaves the outcome unknown).

| Existing answer | Mapping to `submit.Outcome` | Existing display |
| --- | --- | --- |
| `status=applied` (no code/conflict) | `Committed` | `confirmed`, write applied; no resend |
| `status=rejected` with `COMMAND_EXECUTION_FAILED`, `TIMEOUT`, or the typed `UNDECLARED_COMMAND_EFFECT` technical failure, even beside a conflict value | `Failed` | `failed`, write not established (the code does not show that nothing was written); `lookup-unavailable` and no resend |
| `status=rejected` with `SAVE_EXPECTED_STATE_CONFLICT` and no conflict or `row-version`/`expected-state`/`missing`; or `COMMAND_RESOURCE_CONFLICT` / `SAVE_DETAIL_DIGEST_CONFLICT` and no conflict | `NotCommitted` + `StatusConflict` | `known-conflict`; reread then a new explicit operation; no resend allowed |
| `status=rejected` with `STALE_WORKSPACE_REVISION` and no conflict or `workspace-revision` | `NotCommitted` with no Runner status | `known-rejection`, write not applied; `check-input`; no resend |
| `status=rejected` with no conflict and a code confirmed to be returned before any write (listed in `declaredUpdateRefusal`), such as `INVALID_REQUEST`, `HOST_REFUSED`, `TRANSITION_GUARD_UNRESOLVED`, `TARGET_OUT_OF_SCOPE`, `COMMAND_UNAUTHORIZED`, or the existing business-rejection code `COMMAND_BUSINESS_DENIED` | `NotCommitted` with no Runner status | `known-rejection`, write not applied; `check-input`; no resend |
| every other `status=rejected`: an empty or unlisted code (including `COMMAND_EFFECT_UNKNOWN`, `COMMAND_PARTIAL_SUCCESS`, `COMMAND_RECORD_FAILED`, `PROVIDER_PARTIAL`), or a code that contradicts its conflict value | `Uncertain` | `outcome-unknown`; `lookup-unavailable` and no resend |
| `status=unknown`, including `COMMAND_EFFECT_UNKNOWN` and `HOST_OUTCOME_UNKNOWN` | `Uncertain` | `outcome-unknown`; no operation ID or usable lookup entry exists in this answer, so `lookup-unavailable` and no resend |
| unrecognized status, or `applied` with a rejection field | `Uncertain` | stays unknown; never guessed successful |

`COMMAND_BUSINESS_DENIED` and `UNDECLARED_COMMAND_EFFECT` are existing codes
in the command failure vocabulary. The adapter recognises them for the review
of #8350; that recognition does not make the Invoker emit either one. Raw
storage codes such as `RECORD_MISSING` and `SAVE_PG_KEY_NOT_UNIQUE` stay
unknown at this boundary until the producer normalises a proven refusal under
the agreed command contract.

For an unknown or failed result without a usable lookup entry, the next action
also says that a re-read showing the expected value is not evidence that this
operation wrote it.

A stale Workspace revision is a refusal of this generated program, not a
row-version conflict of the target row, so it is a known rejection rather than
a known conflict. Conflict recognition uses only the machine-readable
`conflict`/`code` values; it does not parse message text.
A conflict value alone does not establish a conflict. A code added later reads
as an unknown result until it is listed. The generated screen applies the same
rules and also reads a non-string `status`/`code`/`conflict` as unknown; the
shared table `testdata/declared_update_answers.json` holds both to them.

The list of refusals that stay rejected on a 5xx is the update route's. The
generated create route keeps only `ENVIRONMENT_PREREQUISITE_MISMATCH`: a create
answered `503 TARGET_PERMISSION_UNAVAILABLE` or `503 RECEIPT_UNAVAILABLE` is
`502 HOST_OUTCOME_UNKNOWN`, the answer it gave before the update listed those two.

One difference is deliberate. A browser may repeat a POST when a reused
connection closes before the answer, and the page then sees only the second
answer. So the generated screen keeps the category, but shows the write as
`not-established` (`screenWrite` in the table) and asks for a reread, unless
the refusal is decided from the request and the declaration alone. This Go boundary reads the
answer to one request, so its `not-applied-confirmed` is unchanged.

The generated screen observes this distinction in a real Chrome: a test HTTP
hop reads the generated app's complete `200 applied` answer (so the Host has
committed), then answers the browser `421 Misdirected Request` with
`Connection: close`. Chromium's transport transparently retries the POST once;
the page script still makes one POST fetch call. A Host
`403 COMMAND_UNAUTHORIZED` on that retry reaches the page as `known-rejection`
with write `not-established`, and so does a Host
`503 TARGET_PERMISSION_UNAVAILABLE`: the Host says it refused the retry before
the change. A `503` that does not say so (no body, an unlisted code, or a
conflict beside the code) is mapped by the generated route to its
`502 HOST_OUTCOME_UNKNOWN` and displayed as `outcome-unknown`. None of these
says that the first attempt wrote nothing, and all refuse a resend. The test
observes two POSTs at the HTTP hop, the Host's answers above (for the last, a
`503` without a body), and the DB row written exactly once.

When the separate GET after an applied answer succeeds and still carries the
generated screen for the same complete key, the page shows that reread instead
of leaving old values. With a selected row the fresh operation form's
`data-target-key` must equal the submitted target; when the row has left the
list, the fresh page's `.selected-missing` and search form's `selected` value
must identify that same key. A matching page replaces the selected row/missing
marker and table, keeps the confirmed result and its disabled submit, and
updates the displayed version/values of every unedited operation form offered
for that row. A form with a changed input keeps its old version and expected
values, so the Host refuses it rather than silently overwriting the person's
edit; an operation the fresh page no longer offers has its button disabled.
If a newer operation for the same target has started, the older reread stays
stale and changes neither display. A different screen/key or an unidentifiable
page leaves the display alone and reports `confirmed-reread-failed`. No path
turns either case into a resend. A row whose displayed key or business version
is empty does not get an operation form: the Host requires a complete non-empty
key (`KEY_INCOMPLETE`) and version (`PRECONDITION_REQUIRED`).

The real generated multi-operation screen is exercised with two named
operations on the same order-line key and row version. Each operation has its
own route and form; the test holds both POST answers to reverse when the page
receives them. When the newer-started conflict answer arrives first, the late
older `applied` answer is `stale`, its later GET does not change the displayed
row/version or the other operation, and the newer result remains current.
When the older success finishes first, its successful reread updates the
selected row and every unedited operation form to the new version; a later
newer conflict result becomes current without reverting that display. A
success whose reread GET is `503` stays `confirmed-reread-failed` when a later
newer conflict arrives. Another complete key has its own ordering boundary,
and re-selecting the same row loads a fresh page with both forms at the new
version and no result or extra POST.

`reread` is the caller's separate read observation. On `applied` with a failed
read the write stays `applied-confirmed` and the existing display is
`confirmed-reread-failed`; on `unknown` it stays `outcome-unknown` with
`rereadFailed=true`. Neither state offers a resend.

This is a display-boundary adapter only. The current Host and generated app do
not call it, do not carry a per-operation ID or lookup entry, and do not carry
an attempted/failed reread fact in their answer; the caller has to supply that
read observation separately. The tests feed the existing answer field values
synthetically and do not start a Host, generated app, HTTP request, or database.

## Controls

The tests also hold these controls:

| Control | What the test expects |
| --- | --- |
| Known rejection | `not-committed/denied` and a business rejection show a refusal with no write, separately from a conflict |
| Replayed receipt | Already confirmed; this call did not write; resend is never offered |
| Lookup with no record | "No receipt in this DB" is not "no write"; next action is a re-read |
| Typed failure | A technical failure without effect-unknown does not claim unknown; resend is offered only when the contract says `retryable` |
| Unclassified executor cause under `COMMAND_EXECUTION_FAILED` | The display does not offer a blind retry. A result lookup is offered only when an operation ID and `LookupAvailable` are supplied; otherwise it says `照会不可` and never resends. A typed cause keeps its own retry policy through the same wrapper |
| Lookup guidance condition | Both an operation ID and a caller-stated usable authorized lookup entry (`Evidence.LookupAvailable=true`) are required for `lookup-operation`. Missing either yields `lookup-unavailable`, display `照会不可`, `resend=never`, and no resend |
| Same-key out-of-order completion | Two operations on the same key share a selection epoch; after the newer-started operation's result is displayed, a late response from the older-started operation is stale and does not overwrite it. Older-first then newer-later still replaces normally |
| Expected-state conflict | The existing `saveunit.ExpectedStateConflict` through the command wrapper is a known conflict (no write, re-read then a new operation), not `outcome unknown` |
| Commit failure vs lost response | Both arrive as effect-unknown, display identically, and name no DB event. A receipt error alone stays unknown; only `SaveResult.Committed=true` makes the post-Commit record failure distinct |
| Unclassified error | The write is not claimed absent; the display needs a result lookup and offers no blind resend. It guides that lookup only with an operation ID and `LookupAvailable=true`; otherwise it says `照会不可` |
| Result after `Commit` is recorded but its record is unconfirmed | `SaveResult.Committed=true` plus an effect-unknown error is its own observation: the rows are known stored, the operation record is not confirmed. It is not the unknown-commit example |
| A disappears from the list | A re-read that removes the selected key keeps it visible and marked missing, refuses operations on it, never selects the new first row, and does not upgrade unknown/conflict to success. The missing mark clears only when the same key returns |
| Stale response | A response for an operation started under an older selection does not overwrite the current selection or become its result |
| Result lookup after unknown | The screen allows the existing result lookup of the same operation identity (read, not resend), applies the lookup outcome without allowing a resend, and ties the lookup to the operation's target key even while that key is missing from the list |
| Stale lookup response | A lookup response for an earlier selection does not become the current view; the outcome is still recorded against the operation identity |
| Older same-key lookup | A lookup for an older-started operation on the same key is refused after a newer result; an in-flight old lookup response is stale and cannot overwrite the newer display |
| Selection by key | A key that moved position stays selected; a key outside the list cannot be selected |
| Confirmed operation resend | The view says never, and the display-side screen refuses to start the same operation identity again |
| Contradictory evidence | A committed save next to a known conflict (or an uncommitted save next to a confirmed result) is refused as inconsistent evidence |
| Pre-execution refusal | `ErrIntentRejected` / `ErrInvalidIntent` / `ErrGrantUnavailable` and `NotCommitted` without a Runner status show a no-write, not-executed refusal |

## Run

```bash
go test ./tools/reference-operation-result-display -count=1 -v
```

## Result-type findings handed back to the save/command lane

These are current-code observations from this display work. This change does
not modify the entry or save boundaries.

1. **The command wrapper drops a save-unit effect-unknown.** `Invoker.execute`
   ([`internal/command/invoke.go`](../../internal/command/invoke.go)) wraps an
   executor error as `ExecutionError{Code: "COMMAND_EXECUTION_FAILED",
   EffectUnknown: EffectMayBeUnknown(err)}`. `command.EffectMayBeUnknown`
   only checks `*ExecutionError`, so a `saveunit.SaveError{EffectUnknown: true}`
   underneath is not seen. The outer axes currently read
   `code=COMMAND_EXECUTION_FAILED retryable=retryable effectUnknown=false`
   (the test logs this). `command.ReportedFailure` and
   `execution.CapabilityStepRunner.StepFunc` read these axes, so a lost commit
   or a post-commit receipt failure can be shown as an ordinary retryable /
   rejected result outside this display layer. The display here walks the
   unwrap chain and still shows unknown, but the upstream loss should be fixed
   by the save/command owner.
   *Follow-up:* PR #9281 adds cause-chain preservation to
   `EffectMayBeUnknown` and `ReportedFailure`, so the effect-unknown loss above
   is being fixed by the save/command owner. The display still walks the chain
   and works with either version. A separate case remains at the boundary: a
   plain executor error (not satisfying `failure.Failure`) under
   `COMMAND_EXECUTION_FAILED` gets the wrapper's derived `retryable` policy, so
   the display treats that unclassified wrapper as needing a lookup and does
   not offer a blind retry; lookup is guided only with a supplied operation ID
   and usable authorized entry, otherwise it says `照会不可`. The boundary
   should classify its pre-write refusals.
2. **`submit.Outcome` does not carry the cause of `Uncertain`.** A commit
   failure, a lost commit acknowledgement, and a post-commit record failure
   all become `Uncertain` at that layer. The display therefore never names a
   cause there; it shows the unknown class. It directs the user to the
   operation-result lookup only when both an operation ID and a usable
   authorized lookup entry are supplied; otherwise it says `照会不可` and does
   not recommend a resend.
3. **The receipt failure is distinguishable only when `saveunit.SaveResult` is
   available.** `SAVE_RECEIPT_FAILED` carries `EffectUnknown` but the save
   unit separately returns `Committed=true`. With only the higher-level error,
   the display keeps the unknown class and does not claim the rows were stored.
4. **`not-recorded` is not proof of no write.** `submit`'s own comment says so;
   the display keeps it separate from both unknown and refusal.

## Limits

- No real UI, browser, CLI, HTTP, or database is exercised.
- Results are substituted at the display boundary only. This does not prove
  that a generated application reaches these paths or that an operation was
  actually executed.
- The display output is not an adopted wire contract. It exists so the
  existing UI/CLI lanes can attach wording and actions after their typed
  results and re-read paths exist.
