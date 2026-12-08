# Re-running the engine observations

The four `godot-run-*.jsonl` files in `testdata/godot/` were produced by Godot, not
written by hand. This directory holds the command that reproduces them, so the
record can be re-made rather than only trusted.

## What is needed

- Godot 4.7.2 (`GODOT_BIN` in the game checkout's environment).
- A checkout of the VS Bear Simulator game.
- `tests/tei_step_observation_runner.gd` **in that checkout**. The probe does
  not carry a copy: a copy in two places drifts, and the runner must be run from
  the checkout it observes. The file is a read-only observation tool; it changes
  no product behaviour, physics, time scale or tick rate.

**The runner is committed to the game repository** on branch
`tools/tei-step-observation-runner` (commit `a09afa4`, pushed 2026-12-08 with the
owner's approval). Its content hashes to
`97407c47bfee386440fc12234b822006ba45e938` (`git hash-object`). **Until that
branch is merged into the game's `main`, a checkout of `main` alone cannot
reproduce the recorded runs** — the branch must be checked out. Once merged, the
runs become reproducible from a fresh checkout, and the digests in the test
record runs that can be independently re-made. Getting the runner committed is a prerequisite for treating the runs as
reproducible rather than as one-time observations.

## The command

From the game checkout:

```powershell
$env:GODOT_BIN --headless --path . `
  --script res://tests/tei_step_observation_runner.gd `
  -- --scenario=res://tests/fixtures/<scenario> --out=<absolute path>.jsonl
```

Run it once per scenario, and copy each output over the matching file here:

| Scenario file | Output file here |
| --- | --- |
| `tests/fixtures/bot_scenario_smoke.json` | `godot-run-smoke.jsonl` |
| `tests/fixtures/bot_scenario_timeline.json` | `godot-run-timeline.jsonl` |
| `tests/fixtures/bot_scenario_conformance.json` | `godot-run-conformance.jsonl` |
| `tests/fixtures/bot_scenario_external.json` | `godot-run-external.jsonl` |
| `event_stop` (stated in the runner, copied from `tests/bot_cli_host_runner.gd:161`) | `godot-run-event-stop.jsonl` |

Two stop reasons cannot be reached through a scenario, so they have their own
mode. Use `--scheduler-case=<name>` instead of `--scenario=`:

| Scheduler case | Output file here |
| --- | --- |
| `--scheduler-case=requested` (enqueue, then `cancel()`) | `godot-run-scheduler-requested.jsonl` |
| `--scheduler-case=error` (advance with nothing pending) | `godot-run-scheduler-error.jsonl` |

## What to expect

- The four file-based runs exit 0 and write two observations each, all stopping
  with `outcome`.
- The event-stop run writes **one** observation that stops with `event` after 19
  ticks, before its 60-tick budget. A result of 60 ticks would mean the stop
  condition did not fire.
- Both scheduler runs write **one** observation each, with 0 ticks: `requested`
  and `error` stop before the world advances.
- Together the seven runs cover all four stop reasons the scheduler accepts.
- The run is reproducible: running the same case twice writes the same bytes.
  This was measured on 2026-12-04 — two smoke runs hashed identically, and two
  event-stop runs hashed identically.
- The timeline and external runs produce the same bytes as each other, because
  they drive the same schedules for the same number of ticks. They differ in how
  the host is driven, and the files being equal does not mean the scenarios are
  the same.

## If a run differs

`engine_run_test.go` fails with the new digest. That is the intended behaviour: a
different result means either the game changed or the run is not reproducible,
and both are worth knowing. Re-copy the file and update the digest in that test,
**after deciding which of the two happened**. Do not update the digest to make a
failure go away.