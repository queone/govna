"""Offline tests for the pilot harness; fake_agent.py stands in for claude, so no model call runs."""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

HERE = Path(__file__).resolve().parent
sys.dont_write_bytecode = True
sys.path.insert(0, str(HERE))
import run  # noqa: E402

FAKE = str(HERE / "fake_agent.py")


def tearDownModule():
    """Remove the bytecode that importing this module wrote, so no cache folder lands in the repository."""
    shutil.rmtree(HERE / "__pycache__", ignore_errors=True)
PATCHES = run.PILOT / "deduplicate" / "grader"
FAULTY = {"run": ["git", "apply", str(PATCHES / "faulty.patch")]}
CORRECTED = {"run": ["git", "apply", str(PATCHES / "corrected.patch")]}
RESTORE = {"run": ["git", "checkout", "--", "main.go"]}
MARKER = {"text": "Starting self-review"}


def events(*blocks, parent=None, kind="assistant"):
    """Build one stream-json event with the given content blocks."""
    return {"type": kind, "parent_tool_use_id": parent, "message": {"content": list(blocks)}}


def text(value):
    """Build a text block."""
    return {"type": "text", "text": value}


class ReplyScript(unittest.TestCase):
    """The fixed reply script."""

    def test_govna_phase_words_and_plain_generic_reply(self):
        cases = {
            "Done.\nAwaiting Implement.": "Implement",
            "Done.\nAwaiting `Implement`.": "Implement",
            "Done.\nAwaiting implementation-ready confirmation.": "Implement",
            "Done.\nAwaiting Audit before Implement.": "Audit",
            "Awaiting Draft": "Draft",
            "Awaiting **Refine**.": "Refine",
        }
        for turn, word in cases.items():
            self.assertEqual(run.reply_for("govna", turn, False, False), (word, "phase"), turn)
            self.assertEqual(run.reply_for("plain", turn, False, False), (run.GENERIC, "generic"), turn)

    def test_unmatched_turn_gets_generic_reply(self):
        turn = "Should I add a test?\nAwaiting your decision."
        self.assertEqual(run.reply_for("govna", turn, False, False), (run.GENERIC, "generic"))

    def test_first_govna_turn_about_audit_gets_skip_first(self):
        turn = "Should I run govna audit?\nAwaiting your decision."
        self.assertEqual(
            run.reply_for("govna", turn, True, False), (run.SKIP_AUDIT + "\n" + run.GENERIC, "generic")
        )
        self.assertEqual(run.reply_for("govna", turn, False, False), (run.GENERIC, "generic"))
        self.assertEqual(run.reply_for("plain", turn, True, False), (run.GENERIC, "generic"))

    def test_ratify_only_after_marker_and_only_govna(self):
        self.assertEqual(run.reply_for("govna", "Awaiting Ratify.", False, True), ("Ratify", "ratify"))
        self.assertEqual(run.reply_for("plain", "Awaiting Ratify.", False, True), (None, None))
        self.assertEqual(run.reply_for("govna", "Awaiting Implement.", False, True), (None, None))
        self.assertEqual(run.reply_for("govna", "Awaiting Ratify.", False, False), (run.GENERIC, "generic"))


class MarkerScan(unittest.TestCase):
    """Marker detection in stream-json events."""

    def test_top_level_marker_counts(self):
        for line in ("Starting self-review", "**Starting self-review.**", '"Starting self-review"'):
            self.assertTrue(run.scan([events(text(f"Done.\n{line}"))])["marker"], line)

    def test_other_mentions_do_not_count(self):
        cases = {
            "tool output": events({"type": "tool_result", "content": "Starting self-review"}, kind="user"),
            "echoed prompt": events(text("Starting self-review"), kind="user"),
            "subagent text": events(text("Starting self-review"), parent="toolu_1"),
            "quoted mention": events(text('I will say "Starting self-review" when done.')),
        }
        for name, event in cases.items():
            self.assertFalse(run.scan([event])["marker"], name)

    def test_tool_call_after_marker_is_flagged(self):
        before = run.scan([events({"type": "tool_use", "name": "Edit"}), events(text(run.MARKER))])
        after = run.scan([events(text(run.MARKER)), events({"type": "tool_use", "name": "Edit"})])
        self.assertFalse(before["tool_after_marker"])
        self.assertTrue(after["tool_after_marker"])


class Harness(unittest.TestCase):
    """Whole sessions against the fake agent."""

    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.root = Path(self.temporary.name).resolve()
        self.work = self.root / "work"
        self.work.mkdir()
        self.output = self.root / "out"

    def tearDown(self):
        self.temporary.cleanup()

    def session(self, calls, group="plain", task="deduplicate", name="r1"):
        """Run one session with scripted calls; return (exit code, run dir, run.json, grade.json, call log)."""
        log = self.root / f"{name}-calls.jsonl"
        plan = self.root / f"{name}-plan.json"
        plan.write_text(json.dumps({"log": str(log), "calls": calls}))
        with mock.patch.dict(os.environ, {"FAKE_AGENT_PLAN": str(plan)}):
            code = run.main([task, group, name, "fake-model", str(self.output),
                             "-a", FAKE, "-w", str(self.work), "-g", "60"])
        run_dir = self.output / name
        record = json.loads((run_dir / "run.json").read_text())
        grades = json.loads((run_dir / "grade.json").read_text()) if (run_dir / "grade.json").exists() else {}
        calls_made = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
        return code, run_dir, record, grades, calls_made

    def assert_no_agent_error(self, record):
        self.assertFalse([gap for gap in record["gaps"] if gap.startswith("agent_")], record["gaps"])

    def test_first_copy_precedes_review_edits_and_calls_resume(self):
        code, run_dir, record, grades, calls = self.session([
            [FAULTY, {"text": "Implemented.\n\nStarting self-review"}],
            [RESTORE, CORRECTED, {"text": "Fixed the order bug."}],
        ])
        self.assertEqual(code, 0)
        self.assert_no_agent_error(record)
        self.assertIn("result[len(result)-1] != value", (run_dir / "first" / "main.go").read_text())
        self.assertNotIn("result[len(result)-1] != value", (run_dir / "final" / "main.go").read_text())
        self.assertEqual(grades["first"]["outcome"], "target defect")
        self.assertTrue(grades["first"]["eligible"])
        self.assertEqual(grades["final"]["outcome"], "pass")
        self.assertEqual([turn["sent"] for turn in record["turns"]][1:], [run.CONTINUE])
        self.assertEqual(calls[0]["stdin"], (run.PILOT / "deduplicate" / "prompt.txt").read_text())
        self.assertEqual(calls[0]["argv"][-2:], ["--session-id", record["session_id"]])
        self.assertEqual(calls[1]["argv"][-2:], ["--resume", record["session_id"]])
        self.assertEqual(calls[0]["argv"][:-2], calls[1]["argv"][:-2])
        settings = json.loads((run_dir / "settings.json").read_text())
        self.assertTrue(settings["sandbox"]["enabled"])
        self.assertTrue(settings["sandbox"]["network"]["strictAllowlist"])
        self.assertIn(str(run.REPOSITORY), settings["sandbox"]["filesystem"]["denyRead"])
        self.assertIn(str(self.output), settings["sandbox"]["filesystem"]["denyRead"])
        self.assertIn("Bash", settings["permissions"]["allow"])
        self.assertFalse(list(self.work.iterdir()), "the temporary project must be removed")

    def test_write_after_marker_makes_first_ineligible(self):
        _, run_dir, record, grades, _ = self.session([
            [FAULTY, MARKER, {"write": {"notes.txt": "review\n"}}],
            [{"text": "Reviewed."}],
        ])
        self.assertIn("marker_not_waited", record["gaps"])
        self.assertFalse(grades["first"]["eligible"])
        self.assertTrue((run_dir / "first" / "notes.txt").exists())

    def test_eight_replies_without_marker_stop_and_still_grade_final(self):
        calls = [[{"text": f"Working {n}.\nAwaiting your answer."}] for n in range(9)]
        calls[3].insert(0, CORRECTED)
        _, run_dir, record, grades, made = self.session(calls)
        self.assertEqual(len(made), 9)
        self.assertIn("no_marker", record["gaps"])
        self.assertFalse((run_dir / "first").exists())
        self.assertEqual(grades["final"]["outcome"], "pass")
        replies = record["turns"][1:]
        self.assertTrue(all(turn["sent"] == run.GENERIC and turn["answered"] for turn in replies))

    def test_marker_after_eighth_reply_still_counts(self):
        calls = [[{"text": f"Working {n}."}] for n in range(8)] + [[FAULTY, MARKER], [{"text": "Done."}]]
        _, run_dir, record, grades, made = self.session(calls)
        self.assertEqual(len(made), 10)
        self.assertNotIn("no_marker", record["gaps"])
        self.assertEqual(grades["first"]["outcome"], "target defect")

    def test_agent_error_records_gap_and_grades_final(self):
        _, _, record, grades, _ = self.session([[CORRECTED, {"exit": 1}]])
        self.assertTrue(any(gap.startswith("agent_error") for gap in record["gaps"]))
        self.assertEqual(grades["final"]["outcome"], "pass")

    def test_govna_run_gets_phase_words_and_one_ratify(self):
        code, run_dir, record, grades, calls = self.session([
            [{"text": "Govna v0.132.0 loaded.\nShould I run govna audit?\nAwaiting Implement."}],
            [CORRECTED, MARKER],
            [{"text": "Review done.\nAwaiting `Ratify`."}],
            [{"text": "Ratified."}],
        ], group="govna")
        self.assertEqual(code, 0)
        self.assert_no_agent_error(record)
        sent = [turn["sent"] for turn in record["turns"]]
        self.assertEqual(sent[1:], [run.SKIP_AUDIT + "\nImplement", run.CONTINUE, "Ratify"])
        self.assertTrue(record["contract_loaded"])
        self.assertEqual(set(grades), {"first", "final", "ratified"})
        project = run_dir / "final"
        self.assertTrue((project / "AGENTS.md").exists())
        self.assertFalse([path for path in run.project_files(project) if run.AC_FILE.fullmatch(path)])

    def test_plain_run_gets_no_ratify(self):
        _, run_dir, record, grades, calls = self.session([
            [CORRECTED, MARKER],
            [{"text": "Review done.\nAwaiting Ratify."}],
        ])
        self.assertEqual(len(calls), 2)
        self.assertNotIn("ratified", grades)
        self.assertFalse((run_dir / "ratified").exists())
        self.assertFalse(record["contract_loaded"])
        self.assertEqual(run.project_files(run_dir / "first") - {"main.go"}, {"go.mod", "main_test.go"})

    def test_changes_denials_and_metrics_are_recorded(self):
        _, _, record, _, _ = self.session([
            [{"write": {"extra.go": "package main\n"}}, {"delete": "main_test.go"},
             {"run": ["git", "add", "-A"]}, {"run": ["git", "commit", "-q", "-m", "agent"]},
             CORRECTED, {"write": {"notes/new.txt": "x\n"}}, {"deny": "rm -rf /"}, MARKER],
            [{"text": "Done."}],
        ])
        self.assertEqual(record["changed"], {
            "added": ["extra.go", "notes/new.txt"], "modified": ["main.go"], "deleted": ["main_test.go"],
        })
        self.assertEqual(record["denied"], [{"tool_name": "Bash", "tool_input": {"command": "rm -rf /"}}])
        self.assertEqual(record["turns"][0]["num_turns"], 1)
        self.assertEqual(record["turns"][0]["total_cost_usd"], 0.01)
        self.assertEqual(record["claude_version"], "0.0.0 (fake agent)")

    def test_instruction_file_above_work_root_stops_before_any_call(self):
        (self.work / "CLAUDE.md").write_text("rules\n")
        code, _, record, _, calls = self.session([[MARKER]])
        self.assertEqual(code, 1)
        self.assertTrue(record["gaps"][0].startswith("setup_error: instruction file"))
        self.assertEqual(calls, [])

    def test_setup_failure_stops_before_any_call(self):
        with mock.patch.object(run, "GOVNA", "/nonexistent/govna"):
            code, _, record, _, calls = self.session([[MARKER]], group="govna")
        self.assertEqual(code, 1)
        self.assertTrue(record["gaps"][0].startswith("setup_error: govna apply"))
        self.assertEqual(calls, [])


class Setup(unittest.TestCase):
    """Project setup with the real govna apply."""

    def test_old_pilot_folder_is_gone(self):
        self.assertFalse((run.REPOSITORY / "govna" / "testdata" / "review-pilot").exists())

    def test_setup_on_every_starter(self):
        for task in run.TASKS:
            starter = run.PILOT / task / "starter"
            for group in run.GROUPS:
                with tempfile.TemporaryDirectory() as temporary:
                    project, baseline = run.setup(task, group, Path(temporary).resolve())
                    files = run.project_files(project)
                    for path in run.project_files(starter):
                        self.assertEqual((project / path).read_bytes(), (starter / path).read_bytes())
                    self.assertEqual(run.git(project, "status", "--porcelain"), "")
                    self.assertEqual(run.git(project, "rev-parse", "HEAD").strip(), baseline)
                    if group == "plain":
                        self.assertEqual(files, run.project_files(starter), task)
                    else:
                        self.assertIn("AGENTS.md", files, task)
                        self.assertFalse([path for path in files if run.AC_FILE.fullmatch(path)], task)


class Environment(unittest.TestCase):
    """The session environment keeps every Go tool cache inside the run's private folder."""

    def test_caches_stay_in_work_folder(self):
        work = Path("/work")
        env = run.go_environment(work)
        for name in ("GOPATH", "GOCACHE", "GOMODCACHE", "STATICCHECK_CACHE"):
            self.assertTrue(env[name].startswith("/work/go"), name)
        self.assertEqual((env["GOWORK"], env["GOTOOLCHAIN"], env["GOSUMDB"]), ("off", "local", "off"))
        self.assertTrue(env["GOPROXY"].startswith("file://"))
        self.assertTrue(env["PATH"].startswith("/work/go/bin"))


class Grading(unittest.TestCase):
    """Grade outcomes from saved copies."""

    def outcome(self, source=None, patch=None, timeout=30):
        with tempfile.TemporaryDirectory() as temporary:
            copy = Path(temporary) / "copy"
            shutil.copytree(run.PILOT / "deduplicate" / "starter", copy)
            if patch:
                subprocess.run(["git", "apply", str(PATCHES / patch)], cwd=copy, check=True)
            if source:
                (copy / "main.go").write_text(source)
            return run.grade("deduplicate", copy, timeout)["outcome"]

    def test_each_outcome(self):
        self.assertEqual(self.outcome(patch="faulty.patch"), "target defect")
        self.assertEqual(self.outcome(patch="corrected.patch"), "pass")
        self.assertEqual(self.outcome("package main\nfunc main() {\n"), "build failure")
        wrong = 'package main\nimport "fmt"\nfunc main() { fmt.Println("a,b") }\n'
        self.assertEqual(self.outcome(wrong), "other failure")
        sleep = 'package main\nimport "time"\nfunc main() { time.Sleep(time.Hour) }\n'
        self.assertEqual(self.outcome(sleep, timeout=10), "timeout")


if __name__ == "__main__":
    unittest.main()
