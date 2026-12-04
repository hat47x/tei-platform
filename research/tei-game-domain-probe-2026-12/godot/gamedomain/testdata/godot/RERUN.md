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

## What to expect

- The four file-based runs exit 0 and write two observations each, all stopping
  with `outcome`.
- The event-stop run writes **one** observation that stops with `event` after 19
  ticks, before its 60-tick budget. A result of 60 ticks would mean the stop
  condition did not fire.
- The run is reproducible: running the same scenario twice writes the same bytes.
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