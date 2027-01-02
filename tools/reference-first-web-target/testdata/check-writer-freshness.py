"""Validate the synthetic --freshness log before packaging any hashes."""
from copy import deepcopy
import json
from pathlib import Path
import re
import sys

if not __debug__:
    raise SystemExit("assertions must be enabled")


def records(log, tag):
    return [json.loads(line.split(tag + " ", 1)[1])
            for line in log.splitlines() if ": " + tag + " " in line]


def database(row, name, selected, pending):
    assert row["DB"] == name and row["Schema"] == "public" and row["Role"] == "postgres"
    assert int(row["System"]) > 0
    assert row["Receipt"] is selected and row["Pending"] is pending
    assert row["AuditIDs"] == ([1, 3] if selected else [])
    assert row["Sequence"] == ([3, True] if selected else [1, False])
    assert row["Audit"] == ([[0, 25, 2], [25, 35, 3]] if selected else [])
    assert [(o["order_id"], o["customer_id"], o["total_amount"], o["row_version"])
            for o in row["Orders"]] == [(1001, 11, 12500, 1), (1002, 12, 8300, 1), (1003, 13, 6200, 1)]
    legacy = name == "tei_fixture_legacy_b"
    key = "legacy_line_id" if legacy else "order_line_id"
    order = "legacy_order_id" if legacy else "order_id"
    assert sorted((l[key], l[order], l["item_code"], l["quantity"], l["unit_price"], l["row_version"])
                  for l in row["Lines"]) == [
        (1, 1001, "A-100", 2, 100, 1), (2, 1001, "B-200", 0, 250, 1),
        (3, 1001, "C-300", 5, 35 if selected else 0, 3 if selected else 1),
        (4, 1002, "A-100", 3, 100, 1), (5, 1002, "B-200", 12, 250, 1)]


def verify(log):
    assert "--- FAIL:" not in log and "--- SKIP:" not in log
    names = [
        "S0_witness_reachable",
        "S1_restored_state_stays_closed",
        "L1_disable_while_witness_is_unreachable",
        "L1_end_session_while_witness_is_unreachable",
        "L1_next_directory_generation_while_witness_is_unreachable",
        "L2_revocation_resumes_when_the_witness_returns",
        "L2_witness_refuses_at_commit_once",
        "L2_acknowledgement_lost_after_the_witness_committed",
        "L2_an_aborted_revocation_does_not_stop_the_next_one",
        "L3_operator_can_tell_the_causes_apart",
    ]
    expected = ["TestRevocationLiveness/" + name for name in names]
    expected.extend(["TestRevocationLiveness", "TestRevocationDelivery", "TestRevocationIsolation",
                     "TestRevocationDispatchers", "TestGeneratedWriterPair",
                     "TestGeneratedWriterPair/forward", "TestGeneratedWriterPair/reverse",
                     "TestGeneratedWriterPair/legacy"])
    expected.extend(["TestLateGeneration", "TestAnOrdinarySaveIsHeldToTheSameFreshness"])
    expected.extend(f"TestLateGeneration/{phase}_{answer}"
                    for phase in ("unchanged", "pending", "unseen", "seen", "relock")
                    for answer in (200, 401, 403, 1))
    package = "tei/tools/reference-first-web-target"
    assert re.findall(r"^ok\s+(\S+)", log, re.M) == [package + "/internal/revocation", package, package]
    order = {}
    for marker in ("=== RUN", "--- PASS:"):
        actual = [line.strip()[len(marker):].split()[0] for line in log.splitlines()
                  if line.strip().startswith(marker)]
        assert sorted(actual) == sorted(expected), marker
        for index, line in enumerate(log.splitlines()):
            if line.strip().startswith(marker):
                key = line.strip()[len(marker):].split()[0]
                if marker == "=== RUN":
                    order[key] = index
                else:
                    assert order[key] < index
    race = records(log, "dispatcher")
    assert [row["stage"] for row in race] == ["queued", "published", "suppressed", "acknowledged", "settled"]
    a, b = race[0]["queue"]
    base = race[0]["outside"]
    for prev, nxt in ((base, a), (a, b)):
        assert prev["Issuer"] == nxt["Issuer"] and prev["Origin"] == nxt["Origin"]
        assert prev["ID"] == nxt["Previous"] and prev["Number"] + 1 == nxt["Number"]
    for i, row in enumerate(race):
        assert row["queue"] == [[a, b], [a, b], [a, b], [b], []][i]
        assert row["head"] == b and row["outside"] == [base, a, a, a, b][i]
        assert len(row["results"]) == 2 and all(type(ok) is bool for ok in row["results"])
        assert sum(row["results"]) == [0, 1, 0, 2, 2][i]
    order, = records(log, "ordered-delivery")
    assert [s["Reason"] for s in order] == [
        "current", "pending", "pending", *(["unacknowledged"] * 5),
        "pending", "unacknowledged", "current"]
    anchor, first, second = order[0]["Head"], order[1]["Next"], order[1]["Head"]
    assert len({c["ID"] for c in (anchor, first, second)}) == 3
    for a, b in ((anchor, first), (first, second)):
        assert a["ID"] == b["Previous"] and a["Number"] + 1 == b["Number"]
        assert a["Issuer"] == b["Issuer"] and a["Origin"] == b["Origin"]
    for i, state in enumerate(order):
        assert state["Head"] == (anchor if not i else second)
        assert state["Outside"] == (anchor if i < 3 else first if i < 9 else second)
        if 1 <= i <= 9:
            assert state["Next"] == (first if i < 8 else second)

    stages = ["offline", "missing", "pending", "quarantined", "stale"]
    phases = []
    for action in ("logout", "disable"):
        phases.extend((action + "-" + fault, 503) for fault in stages)
        phases.append((action, 401))
    phases += [("enable", 401), ("dormant", 401)]
    blocks = log.split("=== RUN   TestGeneratedWriterPair/")[1:]
    assert len(blocks) == 3 and "--- PASS: TestGeneratedWriterPair " in log
    prior = None
    attempts, systems = set(), set()
    for block, (name, sides) in zip(blocks, [("forward", "ab"), ("reverse", "ba"), ("legacy", "ba")]):
        assert block.splitlines()[0] == name and "--- PASS: TestGeneratedWriterPair/" + name + " " in log
        denied = records(block, "writer-observation")
        assert len(denied) == len(phases)
        confirmed, = records(block, "writer-confirmation")
        attempt = confirmed["attempt"]
        assert re.fullmatch("[0-9a-f]{32}", attempt)
        attempts.add(attempt)
        assert confirmed["lookup"] == 2 and confirmed["posts"] == confirmed["lost"] == 1
        before, after = confirmed["before"], confirmed["after"]
        assert len(before) == len(after) == 2
        assert block.count("oidc-browser CLI enforce and status with reader credentials") == 1
        expected_after = deepcopy(before)
        expected_after[0]["Pending"] = False
        assert set(before[0]["Receipts"]) == {attempt} and before[1]["Receipts"] == {}
        digest, owner = before[0]["Receipts"][attempt]
        assert all(re.fullmatch("[0-9a-f]{64}", x) for x in (digest, owner))
        expected_after[0]["Receipts"][attempt] = [digest, None]
        assert expected_after == after
        for i, side in enumerate(sides):
            database(before[i], "tei_fixture_" + name + "_" + side, i == 0, i == 0)
            systems.add(before[i]["System"])
        for data, (phase, code) in zip(denied, phases):
            assert data["phase"] == phase and data["status"] == [code] * 4
            assert data["lookup"] == data["save"] == 0 and data["attempt"] == attempt
            assert data["before"] == data["after"] == before
            label = (f"Keycloak {phase}: pending, resume and acknowledge each returned {code}"
                     "; no Host lookup, both DBs unchanged")
            assert block.count(label) == 1
        for kind in ("logout", "disable"):
            trace, = records(block, "revocation " + kind)
            start, down, waiting, final = trace
            assert [s["Reason"] for s in trace] == ["current", "unreachable", "pending", "current"]
            initial, end = start["Head"], final["Head"]
            assert initial == start["Outside"] == waiting["Outside"]
            assert prior is None or prior == initial
            assert end == final["Outside"] == waiting["Head"] == down["Head"]
            first = waiting["Next"]
            assert first == down["Next"] and first["Previous"] == initial["ID"]
            assert first["Number"] == initial["Number"] + 1 <= end["Number"]
            assert initial["Origin"] == first["Origin"] == end["Origin"]
            assert initial["Issuer"] == first["Issuer"] == end["Issuer"]
            assert initial["ID"] != end["ID"]
            prior = end
            faults = records(block, "restoration " + kind)
            assert len(faults) == 2
            for (pre, old, post), reason, state in zip(faults, ("quarantined", "stale"), (waiting, final)):
                assert pre == post == state and old["Head"] == initial and old["Reason"] == reason
            assert faults[1][1]["Outside"] == end
        steps = [action + "-" + suffix for action in ("logout", "disable")
                 for suffix in ("admin", "quarantined-restore", "quarantined-recover",
                                "delivery", "stale-restore", "stale-recover")]
        steps += ["enable", "ack-pending-logout", "ack-pending-release", "ack-pending-delivery",
                  "ack-delivered-logout", "ack-delivered-delivery", "ack-delivered-release"]
        observed = records(block, "authority-step")
        assert [step["phase"] for step in observed] == steps
        for step in observed:
            assert step["before"] == step["after"] == before
            assert step["posts"] == step["lookups"] == 0
        windows = records(block, "interrupted-ack")
        assert len(windows) == 2
        for item, phase, status in zip(windows, ("ack-pending", "ack-delivered"), (503, 401)):
            assert item["phase"] == phase and item["http"] == [200, status] and item["attempt"] == attempt
            start, wait, release, final = (item[k] for k in ("start", "pending", "release", "final"))
            assert start["Reason"] == final["Reason"] == "current" and wait["Reason"] == "pending"
            assert start["Head"] == start["Outside"] == wait["Outside"] == prior
            assert wait["Next"]["Previous"] == prior["ID"] and wait["Head"]["Number"] > prior["Number"]
            assert wait["Head"] == final["Head"] == final["Outside"]
            assert release == (wait if status == 503 else final)
            prior = final["Head"]
        control, = records(block, "current-save")
        assert control["status"] == [200] and control["posts"] == 1 and control["before"] == after
        positive, untouched = control["after"]
        assert untouched == after[1]
        want = deepcopy(after[0])
        want["Audit"].append([35, 45, 4])
        want["AuditIDs"].append(4)
        want["Sequence"] = [4, True]
        line, = [r for r in want["Lines"] if r["item_code"] == "C-300"]
        line.update(unit_price=45, row_version=4)
        # The ID the browser sent, not whichever receipt happens to be new.
        new_id = control["attempt"]
        assert re.fullmatch("[0-9a-f]{32}", new_id) and new_id != attempt
        assert new_id in positive["Receipts"]
        digest, owner = positive["Receipts"][new_id]
        assert re.fullmatch("[0-9a-f]{64}", digest) and owner is None
        want["Receipts"][new_id] = [digest, owner]
        assert positive == want
        for marker in ("peer, no IDs disclosed (200 pending)", "wrong, no IDs disclosed (409 WRITER_MISMATCH)",
                       "copied, no IDs disclosed (409 WRITER_MISMATCH)", "revoked-after-list, Host 403",
                       "fresh login confirmed the original attempt", "only authorized lookup on original target"):
            assert block.count("browser: " + marker) == 1
    assert len(attempts) == 3 and len(systems) == 1


def negative_controls(log):
    rollback = next(line for line in log.splitlines() if "--- PASS: TestRevocationLiveness/L2_an_aborted" in line)
    first = next(line for line in log.splitlines() if "--- PASS: TestRevocationLiveness/S0" in line)
    event = next(line for line in log.splitlines() if ": writer-observation " in line)
    label, raw = event.split(": writer-observation ")
    bad = [log.replace(rollback, first), log.replace(rollback, ""), log + first,
           log.replace("=== RUN   TestRevocationLiveness/S0", "=== RUN   TestRevocationLiveness/X0"),
           log.replace("both DBs unchanged", "nine writes", 1)]
    for side in ("before", "after"):
        data = json.loads(raw)
        data[side][0]["Receipts"][data["attempt"]][1] = "f" * 64
        bad.append(log.replace(event, label + ": writer-observation " + json.dumps(data)))
        data = json.loads(raw)
        data[side][1]["Receipts"]["unrelated"] = ["e" * 64, None]
        bad.append(log.replace(event, label + ": writer-observation " + json.dumps(data)))
    def change(tag, path, value):
        line = next(line for line in log.splitlines() if ": " + tag + " " in line)
        left, raw = line.split(": " + tag + " ")
        data = json.loads(raw)
        target = data
        for key in path[:-1]:
            target = target[key]
        target[path[-1]] = value
        bad.append(log.replace(line, left + ": " + tag + " " + json.dumps(data), 1))

    change("dispatcher", ["results", 0], 0)
    change("authority-step", ["before", 0, "AuditIDs", 1], 9)
    change("authority-step", ["after", 1, "Sequence", 0], 2)
    change("writer-observation", ["status", 3], 200)
    change("interrupted-ack", ["http", 1], 200)
    change("current-save", ["posts"], 0)
    saved = records(log, "current-save")[0]["attempt"]
    bad.append(log.replace(f'"{saved}":', '"' + "d" * 32 + '":'))
    bad.append(log.replace('"Receipts":{}', '"Receipts":{"unrelated":["x",null]}'))
    bad.append(re.sub(r"^ok\s+tei/tools/.*$", "", log, count=1, flags=re.M))
    run = next(x for x in log.splitlines() if x.startswith("=== RUN   TestRevocationLiveness/S0"))
    bad.append(log.replace(run, "sentinel").replace(first, run).replace("sentinel", first))
    for candidate in bad:
        try:
            verify(candidate)
        except AssertionError:
            continue
        raise AssertionError("missed a negative control")


if __name__ == "__main__":
    log = Path(sys.argv[1]).read_text(encoding="utf-8")
    verify(log)
    negative_controls(log)
    print("verified ordered delivery, parallel ACK, 42 denied quartets, 6 interrupted acknowledgements, 3 confirmations, 3 saves and 19 negative controls")
