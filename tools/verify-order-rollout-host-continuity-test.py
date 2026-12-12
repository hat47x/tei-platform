"""Exercise the receipt gate without touching Docker."""
import importlib.util
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("verify", Path(__file__).with_name("verify-order-rollout-host-continuity.py"))
verify = importlib.util.module_from_spec(spec)
spec.loader.exec_module(verify)


class ReceiptTest(unittest.TestCase):
    def test_parent_pass_does_not_hide_missing_or_skipped_child(self):
        for child in ("renewal", "heartbeat"):
            name = "TestPostgresStage2LeaseFailureFailsCall/" + child
            events = [{"Test": t, "Action": "pass"} for t in verify.EXPECTED_DB_TESTS if t != name]
            self.assertEqual(verify.summarize(events)[1], [name])
            events.insert(0, {"Test": name, "Action": "skip"})
            results, missing = verify.summarize(events)
            self.assertEqual(results[name], "skip")
            self.assertEqual(missing, [name])

    def test_stale_receipt_is_not_reused(self):
        with tempfile.TemporaryDirectory() as out, patch.object(verify.sys, "argv", ["verify", "--out", out]), \
                patch.object(verify, "git_state", return_value=("head", True)), patch.object(verify, "run") as run:
            chain = Path(out) / "chain.json"
            chain.write_text("previous")
            with self.assertRaisesRegex(SystemExit, "empty receipt directory"):
                verify.main()
            run.assert_not_called()
            self.assertEqual(chain.read_text(), "previous")

    def test_collision_never_removes_existing_container(self):
        with tempfile.TemporaryDirectory() as out, patch.object(verify.sys, "argv", ["verify", "--out", out]), \
                patch.object(verify, "git_state", return_value=("head", True)), \
                patch.object(verify, "run", side_effect=subprocess.CalledProcessError(125, "docker")), \
                patch.object(subprocess, "run") as commands:
            with self.assertRaises(subprocess.CalledProcessError):
                verify.main()
            commands.assert_not_called()

    def test_remove_only_own_id_on_startup_failure(self):
        with tempfile.TemporaryDirectory() as out, patch.object(verify.sys, "argv", ["verify", "--out", out]), \
                patch.object(verify, "git_state", return_value=("head", True)), \
                patch.object(verify, "run", return_value="created-id"), \
                patch.object(verify, "wait_ready", side_effect=SystemExit("not ready")), \
                patch.object(subprocess, "run") as commands:
            with self.assertRaisesRegex(SystemExit, "not ready"):
                verify.main()
            commands.assert_called_once_with(["docker", "rm", "-f", "-v", "created-id"], capture_output=True)


if __name__ == "__main__":
    unittest.main()
