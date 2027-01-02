"""Validate the synthetic --freshness log before packaging any hashes."""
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
    assert log.count("--- PASS: TestRevocationLiveness/") == 10
    assert "--- PASS: TestRevocationIsolation " in log
    assert "--- PASS: TestRevocationDelivery " in log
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
        assert [dict(before[0], Pending=False), before[1]] == after
        for i, side in enumerate(sides):
            database(before[i], "tei_fixture_" + name + "_" + side, i == 0, i == 0)
            systems.add(before[i]["System"])
        for data, (phase, code) in zip(denied, phases):
            assert data["phase"] == phase and data["status"] == [code] * 3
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
        for marker in ("peer, no IDs disclosed (200 pending)", "wrong, no IDs disclosed (409 WRITER_MISMATCH)",
                       "copied, no IDs disclosed (409 WRITER_MISMATCH)", "revoked-after-list, Host 403",
                       "fresh login confirmed the original attempt", "only authorized lookup on original target"):
            assert block.count("browser: " + marker) == 1
    assert len(attempts) == 3 and len(systems) == 1


if __name__ == "__main__":
    verify(Path(sys.argv[1]).read_text(encoding="utf-8"))
    print("verified ordered delivery, 42 denied triples and 3 confirmations")
