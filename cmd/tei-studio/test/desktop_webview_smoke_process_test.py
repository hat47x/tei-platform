"""Focused, platform-independent checks for the Windows smoke process snapshot."""

import json
import subprocess
import sys
import types
import unittest
from unittest.mock import patch

# The product smoke uses winreg only when probing an actual Windows runtime.
# Its process snapshot function can be tested without that runtime.
if sys.platform != "win32":
    sys.modules.setdefault("winreg", types.ModuleType("winreg"))

import desktop_webview_smoke as smoke


class ProcessSnapshotTests(unittest.TestCase):
    def test_process_snapshot_uses_bounded_timeout_and_preserves_identity(self):
        row = {
            "ProcessId": 1234,
            "ParentProcessId": 100,
            "ExecutablePath": "C:\\Example\\msedgewebview2.exe",
            "AppMarker": True,
            "RemoteDebugPort": "9222",
        }
        result = subprocess.CompletedProcess([], 0, stdout=json.dumps([row]))
        with patch.object(smoke.subprocess, "run", return_value=result) as runner:
            self.assertEqual(smoke.find_processes("msedgewebview2.exe"), [row])

        args, kwargs = runner.call_args
        self.assertEqual(args[0][:3], ["powershell.exe", "-NoProfile", "-NonInteractive"])
        self.assertIn("$name = 'msedgewebview2.exe'", args[0][-1])
        self.assertIn("Get-CimInstance Win32_Process", args[0][-1])
        self.assertTrue(kwargs["check"])
        self.assertEqual(kwargs["timeout"], smoke.PROCESS_ENUM_TIMEOUT_SECONDS)
        self.assertEqual(kwargs["timeout"], 60)

    def test_empty_snapshot_and_single_process_shape(self):
        with patch.object(smoke.subprocess, "run",
                          return_value=subprocess.CompletedProcess([], 0, stdout="null")):
            self.assertEqual(smoke.find_processes(smoke.APP_IMAGE), [])
        with patch.object(smoke.subprocess, "run",
                          return_value=subprocess.CompletedProcess([], 0, stdout='{"ProcessId":42}')):
            self.assertEqual(smoke.find_processes(smoke.APP_IMAGE), [{"ProcessId": 42}])

    def test_listener_snapshot_uses_bounded_process_timeout_and_preserves_owner(self):
        row = {"LocalAddress": "127.0.0.1", "LocalPort": 63530, "OwningProcess": 5576}
        with patch.object(smoke.subprocess, "run",
                          return_value=subprocess.CompletedProcess([], 0, stdout=json.dumps([row]))) as runner:
            self.assertEqual(smoke.query_listening_sockets(63530), [row])
        args, kwargs = runner.call_args
        self.assertIn("Get-NetTCPConnection -State Listen -LocalPort $port", args[0][-1])
        self.assertTrue(kwargs["check"])
        self.assertEqual(kwargs["timeout"], smoke.PROCESS_ENUM_TIMEOUT_SECONDS)

    def test_listener_timeout_is_failure_not_empty_or_unverified(self):
        timed_out = subprocess.TimeoutExpired(
            cmd="powershell.exe", timeout=smoke.PROCESS_ENUM_TIMEOUT_SECONDS
        )
        with patch.object(smoke.subprocess, "run", side_effect=timed_out):
            with self.assertRaises(subprocess.TimeoutExpired):
                smoke.query_listening_sockets(63530)

    def test_timeout_is_not_treated_as_no_processes(self):
        timed_out = subprocess.TimeoutExpired(
            cmd="powershell.exe", timeout=smoke.PROCESS_ENUM_TIMEOUT_SECONDS
        )
        with patch.object(smoke.subprocess, "run", side_effect=timed_out):
            with self.assertRaises(subprocess.TimeoutExpired):
                smoke.find_processes(smoke.APP_IMAGE)

    def test_powershell_failure_is_not_treated_as_no_processes(self):
        failed = subprocess.CalledProcessError(returncode=1, cmd="powershell.exe")
        with patch.object(smoke.subprocess, "run", side_effect=failed):
            with self.assertRaises(subprocess.CalledProcessError):
                smoke.find_processes(smoke.APP_IMAGE)


class AssetResponseTests(unittest.TestCase):
    def test_observed_assets_distinguish_missing_extra_and_unknown(self):
        expected = {"/workbench/main.js", "/workbench/style.css", "/wails/runtime.js"}
        normal = sorted(expected)
        self.assertEqual(smoke.observed_workbench_assets(expected, normal),
                         {"status": "observed", "missing": [], "unexpected_workbench": []})
        result = smoke.observed_workbench_assets(expected, normal + ["/workbench/extra.js", "/rpc"])
        self.assertEqual(result["unexpected_workbench"], ["/workbench/extra.js"])
        self.assertEqual(result["status"], "observed")
        result = smoke.observed_workbench_assets(expected, ["/workbench/main.js"])
        self.assertEqual(result["status"], "missing")
        self.assertEqual(result["missing"], ["/wails/runtime.js", "/workbench/style.css"])
        for invalid in (None, "invalid", [None]):
            with self.subTest(invalid=invalid):
                self.assertEqual(smoke.observed_workbench_assets(expected, invalid)["status"], "unknown")

    def test_generated_digest_contract_requires_both_valid_pins(self):
        js = "TEI_GENERATED_WORKBENCH_BUNDLE_SHA256"
        css = "TEI_GENERATED_WORKBENCH_CSS_SHA256"
        digest = "a" * 64
        self.assertEqual(smoke.expected_workbench_digests({}), (None, None))
        self.assertEqual(smoke.expected_workbench_digests({js: digest, css: digest}),
                         (digest, digest))
        for env in ({js: digest}, {css: digest}, {js: "", css: ""},
                    {js: digest, css: ""}, {js: "", css: digest},
                    {js: "A" * 64, css: digest}, {js: digest, css: "b" * 63}):
            with self.subTest(env=env):
                with self.assertRaises(RuntimeError):
                    smoke.expected_workbench_digests(env)

    def test_asset_response_matches_only_expected_path_and_digest(self):
        for path in ("/workbench/main.js", "/workbench/style.css"):
            digest = "a" * 64
            good = {"pathname": path, "sha256": digest, "bytes": 12, "sameOrigin": True}
            cases = [
                ("normal", good, True),
                ("stale", dict(good, sha256="b" * 64), False),
                ("foreign origin", dict(good, sameOrigin=False), False),
                ("unknown origin", dict(good, sameOrigin=None), False),
                ("missing origin", {k: v for k, v in good.items() if k != "sameOrigin"}, False),
                ("nonboolean origin", dict(good, sameOrigin=1), False),
                ("wrong path", dict(good, pathname="/other"), False),
                ("fetch failure", dict(good, error="HTTP 404"), False),
                ("missing digest", {"pathname": path}, False),
                ("empty", {}, False),
                ("null", None, False),
            ]
            for name, response, expected in cases:
                with self.subTest(path=path, case=name):
                    self.assertEqual(smoke.asset_response_matches(response, path, digest), expected)


if __name__ == "__main__":
    unittest.main()
