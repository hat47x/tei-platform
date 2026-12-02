# Transcribed upstream files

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