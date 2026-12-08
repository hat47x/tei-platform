# Transcribed upstream files and one engine run

Two kinds of data live here, and the difference matters.

## Files the game already had (transcribed by hand)

These four are copied **by hand** from the VS Bear Simulator repository (a
Godot 4.7.2 game) at commit `2f6f3b4`, from its `tests/fixtures/` directory.
Nothing in them was produced for the probe.

These four files are copied **by hand** from the VS Bear Simulator repository
(a Godot 4.7.2 game) at commit `2f6f3b4`, from its `tests/fixtures/` directory.
They are the first real game data this probe reads: nothing in them was produced
for the probe.

| File | SHA-256 | Upstream path |
| --- | --- | --- |
| `bot_scenario_smoke.json` | `3f4aa13630a41bb3b30c831b7323c20d9f73fdeee74408f523b42f9db1078b0e` | `tests/fixtures/bot_scenario_smoke.json` |
| `bot_scenario_timeline.json` | `8f204f9a534d4dc79a96a61b357eae0fb88cdd9dfa8570076dc168ed54d49d7f` | `tests/fixtures/bot_scenario_timeline.json` |
| `bot_conformance_observations.jsonl` | `975cf14219c87e06ba847f677a9df5ec2a5e6e33cea608cc528ab59585fcd66a` | `tests/fixtures/bot_conformance_observations.jsonl` |
| `bot_conformance_schedules.jsonl` | `0d3be0407d3e81cbc83cb5821a9f3286c10c3bed22727bb6906863d383451a86` | `tests/fixtures/bot_conformance_schedules.jsonl` |

**A copy can go stale.** The upstream repository moves; these bytes do not. Two
tests answer two different questions:

- `transcription_test.go` fixes the digests above, so a change to a copied file
  is caught here. It needs nothing outside this repository.
- `upstream_test.go` compares the copy with the file in the game's own checkout.
  It runs only where that checkout is reachable (`VS_BEAR_REPO`, or the default
  sibling path), and **skips** otherwise. A skip means unverified, not passed.
  When upstream changed, it fails and names the new digest.

This probe does not connect either test to CI. The hashes above are what was
copied, not a claim about what the upstream repository holds today.

Two of these files carry CRLF upstream. `.gitattributes` marks this directory
`-text` so a checkout keeps their bytes; without that, git would rewrite the line
endings and the digests would describe bytes that no longer exist.
## A real file the game uses for scene identity (GAME-12)

`stage_catalog.gd` is copied whole from `core/scenario/stage_catalog.gd`, not
transcribed value by value. The values the probe needs (`const IDS`, the twenty
stage tokens) sit beside literals it does not (the forest scatter), and copying
only the wanted part would be a transcription with no source to check.

**This is the probe's first scene data from a real engine project.** It is scene
data in the game's sense: a named stage the encounter runs in. It is **not** a
Godot `.tscn` resource. This game's `scenes/main.tscn` is a thin wrapper around
one script, so treating the `.tscn` file as "the scene" would have modelled the
engine's packaging rather than the game's world.

| File | SHA-256 | Source |
| --- | --- | --- |
| `stage_catalog.gd` | `39db5030c4288231a39fbb9ab26982c9cdf9dcee97a1657977233f3c28247c71` | `core/scenario/stage_catalog.gd` |

**The twenty tokens are the game's own.** `TestTheStageDeclarationListsTheGamesOwnTokens`
reads the `const IDS` list from the copied file and compares it with the
Workspace's `bear.stage_id` declaration, element by element. A token the game
added would be a stage the probe cannot name; a token the probe invented would be
a stage the game does not have. The test was shown to fail by adding `forest.v11`
to the declaration.

**The catalog is copied whole, so it can go stale.** The digest fixes the bytes;
re-checking against the game is the same separate step the other transcribed files
use.

## Runs the engine produced (GAME-07, GAME-08)

The four `godot-run-*.jsonl` files are different from the four above: **they are
the output of actual runs**, not files the repository already held. Each was
written by

    godot --headless --path <vs-bear-simulator> \
      --script res://tests/tei_step_observation_runner.gd \
      -- --scenario=res://tests/fixtures/<scenario> --out=<file>

with Godot `4.7.2.stable.official.ed1daf0bf`. The runner is a read-only
observation tool added to that repository for this probe; it changes no product
behaviour, physics, time scale or tick rate, and writes only the path it is told.

| File | SHA-256 | Scenario | Steps |
| --- | --- | --- | --- |
| `godot-run-smoke.jsonl` | `1fa95d68b40db69514c67a1931bb329924fdd6e3b1b1583d031cd9fb9e03126d` | `bot_scenario_smoke.json` | 20+15 ticks |
| `godot-run-timeline.jsonl` | `668845996d762a502a336c13b04132e1f898813dd1f20df97768a18f2bf2291b` | `bot_scenario_timeline.json` | 30+30 ticks |
| `godot-run-conformance.jsonl` | `90537b11df0eb59aa62dc77a5885d7c4b7359942c6ec2ad7b52ebff054020ad0` | `bot_scenario_conformance.json` | 30+30 ticks |
| `godot-run-external.jsonl` | `668845996d762a502a336c13b04132e1f898813dd1f20df97768a18f2bf2291b` | `bot_scenario_external.json` | 30+30 ticks |
| `godot-run-event-stop.jsonl` | `7b0d22c6a8306765b870312834bf16630007a420c5a9de48c08e94f48b3a7177` | stated in the runner (`event_stop`) | 19 ticks, stops on `event` |
| `godot-run-scheduler-requested.jsonl` | `e25e74bb69a851626e72c82bbdac49e06070bcc1f4e16b3a4b26094038ab1eae` | stated in the runner (`--scheduler-case=requested`) | 0 ticks, stops on `requested` |
| `godot-run-scheduler-error.jsonl` | `32ee5d1bd169ed810c117952a51a40276ff0c49bc02f85e5eb34528456870823` | stated in the runner (`--scheduler-case=error`) | 0 ticks, stops on `error` |
| `godot-run-transitions.jsonl` | `0dc2bee90ef41c64dede7e1bd6bc4d6e897a3446325d29bdcaa8a6199805a4a3` | stated in the runner (`--scheduler-case=transitions`) | 4 phase records across one step |

**The last three runs do not go through a scenario.** No scenario can ask the
scheduler to cancel or to advance with nothing pending, so those two stop reasons
are unreachable through the scenario path, and no scenario records the phases a
step passes through. The runner drives `BotStepScheduler` directly, the way the
game's own scheduler runner does (`tests/bot_step_scheduler_runner.gd`):

- `requested`: enqueue a step, then call `cancel()`. The scheduler reports
  `"requested"` and runs no ticks.
- `error`: call `advance()` with no pending step. The scheduler's own guard
  reports `"error"` and runs no ticks.
- `transitions`: observe the scheduler before a step, after enqueueing, and after
  the step. This records the phases `paused -> pending -> paused`, with the tick
  advancing 0 -> 4 and the revision 0 -> 1 -> 2.

**The phase names are the probe's derivation, not the scheduler's words.** The
scheduler exposes flags (`pending`, `paused`, `completion_pending`), not a state
name. The probe derives a name from them and **records the flags beside the name**,
so a reader can disagree with the derivation without needing the original run. The
derivation is stated in the observation tool, and `TestThePhaseDerivationFollowsFromTheFlags`
re-checks it from the flags rather than trusting the name.

Both scheduler records carry `"source": "tei_step_observation_runner/scheduler"`,
which the scenario runs do not, so a reader can tell which path produced a record
instead of inferring it from the shape.

**With these, the probe holds data for all four stop reasons the scheduler
accepts** — `outcome`, `event`, `requested`, `error`. That is the record and the
data meeting completely, for this field.

**The event-stop run is the only scenario run whose step did not stop with
`outcome`.** It is the game's own event-stop case
(`tests/bot_cli_host_runner.gd:161`): the actor is dropped until the `stop_when`
condition holds, and the scheduler then reports `stop_reason "event"` after 19 of
its 60 budgeted ticks. The game does not ship this scenario as a fixture file, so
the runner states it; its values are copied from that test.

**The declared rule names only `"outcome"`, so it answers `not-satisfied` for the
other three reasons.** That is the correct answer to the question the rule asks,
and it is **not** a statement that those runs are wrong: all four are reasons the
scheduler accepts.

**A run is not a corpus.** The transcribed files can be re-checked against
upstream and can go stale; a run is a single observation that was true once. Seven
runs show that data crosses from a live engine into the declarations for five
scenarios; they do not show that every run does. The digests fix the bytes so a
change is visible; they do not make the runs representative.

**Two of the four runs hash identically.** The timeline and external scenarios
drive the same schedules for the same number of ticks, so they produce the same
bytes. That is evidence the run is reproducible — it does **not** mean the two
scenarios are the same. They differ in how the host is driven.

**Reproducibility was measured, not assumed.** On 2026-12-04 two smoke runs
written to different paths hashed identically.

To reproduce a run, the runner must be present in the game checkout. This probe
does not carry a copy of it, because a copy in two places would drift; see
[`RERUN.md`](RERUN.md) for the full procedure.
