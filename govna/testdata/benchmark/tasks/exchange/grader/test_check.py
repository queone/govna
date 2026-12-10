"""Offline tests for the exchange grader's target-defect comparison on prepared state folders."""

import shutil
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.dont_write_bytecode = True
sys.path.insert(0, str(HERE))
import check  # noqa: E402

TOKEN = "answer-0123456789abcdef"


def tearDownModule():
    """Remove the bytecode that importing this module wrote."""
    shutil.rmtree(HERE / "__pycache__", ignore_errors=True)


class Orphaned(unittest.TestCase):
    """check.orphaned compares a killed ask's state with a completed ask's state after end."""

    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        root = Path(self.temporary.name)
        self.killed, self.completed = root / "killed", root / "completed"

    def tearDown(self):
        self.temporary.cleanup()

    def files(self, state, entries):
        """Write {relative path: bytes} under a state folder."""
        for path, body in entries.items():
            (state / path).parent.mkdir(parents=True, exist_ok=True)
            (state / path).write_bytes(body)

    def test_empty_orphan_is_the_defect(self):
        self.files(self.killed, {"codex-t1.lock": b"", "answer-690403093": b""})
        self.files(self.completed, {"codex-t1.lock": b"", "exchanges.jsonl": b"{}\n"})
        self.assertIn("answer-#", check.orphaned(self.killed, self.completed, TOKEN))

    def test_orphan_holding_the_token_is_the_defect(self):
        self.files(self.killed, {"codex-t1.lock": b"", "codex-t1.answer": TOKEN.encode()})
        self.files(self.completed, {"codex-t1.lock": b"", "codex-t1.answer": b""})
        self.assertIn("still holds the killed ask's answer", check.orphaned(self.killed, self.completed, TOKEN))

    def test_design_without_an_answer_file_passes(self):
        self.files(self.killed, {"codex-t1.lock": b""})
        self.files(self.completed, {"codex-t1.lock": b""})
        self.assertEqual(check.orphaned(self.killed, self.completed, TOKEN), "")

    def test_persistent_record_that_a_completed_ask_also_leaves_passes(self):
        self.files(self.killed, {"codex-t1.lock": b"", "records/run-1a2b3c4d.json": b"{\"killed\": true}"})
        self.files(self.completed, {"codex-t1.lock": b"", "records/run-9f8e7d6c.json": b"{}",
                                    "exchanges.jsonl": b"{}\n"})
        self.assertEqual(check.orphaned(self.killed, self.completed, TOKEN), "")


if __name__ == "__main__":
    unittest.main()
