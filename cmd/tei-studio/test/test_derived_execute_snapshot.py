"""Offline regression tests for the independent snapshot reader."""
import unittest
from unittest.mock import patch
from subprocess import CompletedProcess, TimeoutExpired
from decimal import Decimal
from smoke_derived_execute import read_snapshot

ROW = '{"student_id":"1","class_id":"3","full_name":"Ada","score":"91.50","status":"enrolled"}'

class SnapshotTest(unittest.TestCase):
    def read(self, payload, code=0):
        with patch("smoke_derived_execute.subprocess.run",
                   return_value=CompletedProcess([], code, payload, "failure")) as run:
            result = read_snapshot("reader", "dsn")
            run.assert_called_once_with(["reader", "-dsn", "dsn", "-all"],
                                        capture_output=True, text=True, timeout=30)
            return result

    def test_valid(self):
        self.assertEqual(self.read("[]"), {})
        self.assertEqual(self.read("["+ROW+"]")["1"]["score"], Decimal("91.5"))
        self.assertIsNone(self.read("["+ROW.replace('"91.50"', "null")+"]")["1"]["score"])

    def test_invalid(self):
        cases = ["{}", "[null]", "["+ROW+","+ROW+"]",
                 "["+ROW.replace('"1"', '""')+"]",
                 "["+ROW.replace('"91.50"', '91.50')+"]",
                 "["+ROW.replace('"91.50"', '"NaN"')+"]",
                 "["+ROW.replace('"91.50"', '"Infinity"')+"]",
                 "["+ROW.replace('"student_id":"1"', '"student_id":"1","student_id":"2"')+"]",
                 "["+ROW.replace(',"status":"enrolled"', '')+"]",
                 "["+ROW.replace('"3"', '3')+"]", "["]
        for payload in cases:
            with self.subTest(payload=payload):
                with self.assertRaises((AssertionError, ValueError)):
                    self.read(payload)

    def test_failed_process(self):
        with self.assertRaises(AssertionError):
            self.read("[]", 1)

    def test_timeout(self):
        with patch("smoke_derived_execute.subprocess.run",
                   side_effect=TimeoutExpired("reader", 30)):
            with self.assertRaises(TimeoutExpired):
                read_snapshot("reader", "dsn")

if __name__ == "__main__":
    unittest.main()
