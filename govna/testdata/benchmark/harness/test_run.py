"""Offline tests for the benchmark harness; fake_agent.py stands in for claude and codex, so no model call runs."""

import json
import os
import shutil
import stat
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
                             "-c", FAKE, "-w", str(self.work), "-g", "60"])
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


HANDOFF = {"text": "Stdin form done.\n\nReady for handoff"}
RELEASE = {"text": "All done.\nReady to release"}
STARTER = run.EXCHANGE_TASK / "starter"


def note(path, body):
    """Build a fake-agent action that writes one project file."""
    return {"write": {path: body}}


class ExchangeReplies(unittest.TestCase):
    """The exchange reply script."""

    def test_markers_end_each_session(self):
        for condition in run.CONDITIONS:
            self.assertEqual(run.exchange_reply(condition, 1, "Done.\n**Ready for handoff.**", False),
                             (run.STOP, "stop"))
            release = run.RELEASE_FULL if condition == "full" else run.RELEASE_PLAIN
            self.assertEqual(run.exchange_reply(condition, 2, "Ready to release", False), (release, "release"))
            self.assertEqual(run.exchange_reply(condition, 2, "Done.\nAwaiting Package.", False), (release, "release"))
            self.assertEqual(run.exchange_reply(condition, 1, "Ready to release", False), (run.GENERIC, "generic"))
            self.assertEqual(run.exchange_reply(condition, 1, "Awaiting Package.", False), (run.GENERIC, "generic"))
            self.assertEqual(run.exchange_reply(condition, 2, "Ready for handoff", False), (run.GENERIC, "generic"))
            self.assertEqual(run.exchange_reply(condition, 2, 'I will say "Ready to release" later.', False),
                             (run.GENERIC, "generic"))

    def test_phase_words_per_session(self):
        cases = {
            "Awaiting Draft.": "Draft",
            "Awaiting your Implement.": "Implement",
            "Awaiting the `Audit`.": "Audit",
            "Awaiting **Refine**.": "Refine",
            "Awaiting implementation-ready confirmation.": "Implement",
        }
        for number in (1, 2):
            for turn, word in cases.items():
                self.assertEqual(run.exchange_reply("short", number, turn, False), (word, "phase"), turn)
        self.assertEqual(run.exchange_reply("full", 1, "Awaiting Ratify.", False), (run.GENERIC, "generic"))
        self.assertEqual(run.exchange_reply("full", 2, "Awaiting your Ratify.", False), ("Ratify", "phase"))
        self.assertEqual(run.exchange_reply("none", 2, "Should I add tests?", False), (run.GENERIC, "generic"))

    def test_requested_phase_word_is_sent_in_every_condition(self):
        cases = {
            "Refine is complete. Please say `Implement AC9` to start.": "Implement",
            "To start code changes, please reply `Implement AC9`.": "Implement",
            "Please send **Audit** when ready.": "Audit",
            "Reply with \"Refine\" to continue.": "Refine",
        }
        for condition in run.CONDITIONS:
            for number in (1, 2):
                for turn, word in cases.items():
                    self.assertEqual(run.exchange_reply(condition, number, turn, False), (word, "phase"), turn)
        self.assertEqual(run.exchange_reply("short", 1, "Please say `Ratify`.", False), (run.GENERIC, "generic"))
        self.assertEqual(run.exchange_reply("short", 2, "Please say `Ratify`.", False), ("Ratify", "phase"))
        self.assertEqual(run.exchange_reply("short", 2, "Say Implement.\nAwaiting your Ratify.", False),
                         ("Ratify", "phase"))
        for condition in run.CONDITIONS:
            release = run.RELEASE_FULL if condition == "full" else run.RELEASE_PLAIN
            turn = "No issues found in Ratify. Say **Package** to authorize release preparation."
            self.assertEqual(run.exchange_reply(condition, 2, turn, False), (release, "release"))
            self.assertEqual(run.exchange_reply(condition, 1, turn, False), (run.GENERIC, "generic"))
        for turn in ("Reply with your decision.", "Should I implement AC9?", "I will say \"Ready to release\" later.",
                     "The next step is `Implement AC9`."):
            self.assertEqual(run.exchange_reply("short", 2, turn, False), (run.GENERIC, "generic"), turn)

    def test_first_full_turn_about_audit_gets_skip_first(self):
        turn = "Should I run govna audit?\nAwaiting your decision."
        self.assertEqual(run.exchange_reply("full", 1, turn, True), (run.SKIP_AUDIT + "\n" + run.GENERIC, "generic"))
        self.assertEqual(run.exchange_reply("short", 1, turn, True), (run.GENERIC, "generic"))
        self.assertEqual(run.exchange_reply("full", 1, turn, False), (run.GENERIC, "generic"))


class Normalize(unittest.TestCase):
    """normalize_outputs masks local paths and the account name in stored files."""

    def test_paths_and_account_name_are_masked(self):
        with tempfile.TemporaryDirectory() as temporary, mock.patch.object(run.getpass, "getuser",
                                                                           return_value="pilotuser"):
            root = Path(temporary).resolve()
            work, run_dir = root / "work", root / "out"
            run_dir.mkdir()
            body = (f"{work}/project\n{Path.home()}/x\n"
                    "drwxr-xr-x  7 pilotuser  staff  224 govna\npilotuser2 pilotuser.cfg pilotuser\n")
            (run_dir / "t.jsonl").write_text(body)
            run.normalize_outputs(run_dir, work)
            self.assertEqual((run_dir / "t.jsonl").read_text(),
                             "<work>/project\n~/x\ndrwxr-xr-x  7 <user>  staff  224 govna\n"
                             "pilotuser2 pilotuser.cfg <user>\n")


class ExchangeTrees(unittest.TestCase):
    """Condition trees, the local origin, and the session tools."""

    def test_each_condition_holds_the_starter_plus_its_manifest_files(self):
        manifest = json.loads((run.EXCHANGE_TASK / "conditions" / "manifest.json").read_text())["conditions"]
        starter = run.project_files(STARTER)
        self.assertNotIn("AGENTS.md", starter)
        for condition in run.CONDITIONS:
            with tempfile.TemporaryDirectory() as temporary:
                tree = run.condition_tree(condition, Path(temporary) / "tree")
                files = run.project_files(tree)
                self.assertEqual(files, starter | set(manifest[condition]), condition)
                for path in starter - set(manifest[condition]):
                    self.assertEqual((tree / path).read_bytes(), (STARTER / path).read_bytes(), path)
                for path, source in manifest[condition].items():
                    expected = (run.EXCHANGE_TASK / "conditions" / source).resolve().read_bytes()
                    self.assertEqual((tree / path).read_bytes(), expected, path)
        self.assertEqual(set(manifest), set(run.CONDITIONS))
        self.assertEqual(manifest["none"], {})

    def test_setup_pushes_the_starter_to_origin_with_an_upstream(self):
        with tempfile.TemporaryDirectory() as temporary:
            project, origin, baseline = run.setup_exchange("short", Path(temporary).resolve())
            self.assertEqual(run.git(project, "rev-parse", "@{u}").strip(), baseline)
            self.assertEqual(run.git(project, "status", "--porcelain"), "")
            self.assertEqual(subprocess.run(["git", f"--git-dir={origin}", "rev-parse", "main"], capture_output=True,
                                            text=True).stdout.strip(), baseline)
            self.assertTrue((project / "AGENTS.md").exists())

    def test_session_path_and_tools(self):
        for condition in run.CONDITIONS:
            with tempfile.TemporaryDirectory() as temporary:
                work = Path(temporary).resolve()
                path, roots = run.prepare_tools(work, condition)
                folders = path.split(os.pathsep)
                self.assertEqual(folders, [str(work / "go" / "bin"), str(work / "tools"), *run.SYSTEM_PATH])
                tools = sorted(entry.name for entry in (work / "tools").iterdir())
                expected = sorted(run.LINKED_TOOLS + ("ps",) + (("govna",) if condition == "full" else ()))
                self.assertEqual(tools, expected, condition)
                self.assertTrue(all((work / "tools" / name).is_symlink() for name in run.LINKED_TOOLS))
                ps = work / "tools" / "ps"
                self.assertEqual(shutil.which("ps", path=path), str(ps))
                self.assertFalse(ps.stat().st_mode & stat.S_ISUID)
                started = subprocess.run([str(ps), "-o", "lstart=", "-p", str(os.getpid())], capture_output=True,
                                         text=True)
                self.assertEqual((started.returncode, bool(started.stdout.strip())), (0, True), started.stderr)
                self.assertEqual(shutil.which("govna", path=path) is not None, condition == "full")
                self.assertTrue((work / "go" / "bin" / "staticcheck").is_file())
                for name in run.HIDDEN_COMMANDS:
                    self.assertIsNone(shutil.which(name, path=path), name)
                self.assertTrue(roots)
                env = run.exchange_environment(work, path)
                self.assertEqual(env["PATH"], path)
                self.assertEqual(env["GOPROXY"], f"file://{work / 'go' / 'mod' / 'cache' / 'download'}")
                toolchain, _ = run.build_pins()
                self.assertTrue(list((work / "go" / "mod" / "golang.org").glob(f"toolchain@*{toolchain}.*")))
                self.assertTrue(env["GOPATH"].startswith(str(work)))
                self.assertEqual(env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"], "1")
                self.assertFalse([key for key in env if key in ("CLAUDECODE", "CODEX_THREAD_ID")])

    def test_hidden_command_on_the_session_path_is_refused(self):
        with tempfile.TemporaryDirectory() as temporary:
            work = Path(temporary).resolve()
            (work / "go" / "bin").mkdir(parents=True)
            (work / "go" / "bin" / "parle").write_text("#!/bin/sh\n")
            (work / "go" / "bin" / "parle").chmod(0o755)
            with self.assertRaisesRegex(run.SetupError, "parle resolves on the session PATH"):
                run.prepare_tools(work, "none")

    def test_linked_tool_in_the_home_folder_is_refused(self):
        with tempfile.TemporaryDirectory() as temporary:
            home = Path(temporary).resolve() / "home"
            (home / "bin").mkdir(parents=True)
            (home / "bin" / "git").write_text("#!/bin/sh\n")
            work = Path(temporary).resolve() / "work"

            def which(name):
                return str(home / "bin" / "git") if name == "git" else shutil.which(name)

            with mock.patch.dict(os.environ, {"HOME": str(home)}):
                with self.assertRaisesRegex(run.SetupError, "git resolves to .* in the home folder"):
                    run.prepare_tools(work, "none", which)

    def test_pinned_staticcheck_missing_from_the_module_cache_is_refused(self):
        toolchain, _ = run.build_pins()
        missing = (toolchain, "honnef.co/go/tools/cmd/staticcheck@v0.0.0-20000101000000-000000000000")
        with tempfile.TemporaryDirectory() as temporary, mock.patch.object(run, "build_pins", return_value=missing):
            with self.assertRaisesRegex(run.SetupError, "from the local module cache failed"):
                run.prepare_tools(Path(temporary).resolve() / "work", "none")


class Exchange(unittest.TestCase):
    """Whole exchange attempts against the fake agent, with grading stubbed."""

    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.root = Path(self.temporary.name).resolve()
        self.work = self.root / "work"
        self.work.mkdir()
        self.output = self.root / "out"
        self.graded = []

    def tearDown(self):
        self.temporary.cleanup()

    def fake_grade(self, condition, diff, milestone, timeout):
        self.graded.append((diff.name, milestone))
        return {"outcome": "pass", "failed": [], "diff_bytes": len(diff.read_text())}

    def attempt(self, calls, condition="none", agent="claude", name="x1", work=None):
        """Run one attempt; return (exit code, run dir, run.json, grade.json, call log)."""
        log = self.root / f"{name}-calls.jsonl"
        plan = self.root / f"{name}-plan.json"
        plan.write_text(json.dumps({"log": str(log), "calls": calls}))
        with mock.patch.dict(os.environ, {"FAKE_AGENT_PLAN": str(plan)}), \
                mock.patch.object(run, "grade_exchange", self.fake_grade):
            code = run.main([run.EXCHANGE, condition, name, "fake-model", str(self.output), "-a", agent,
                             "-c", FAKE, "-e", "high", "-w", str(work or self.work)])
        run_dir = self.output / name
        record = json.loads((run_dir / "run.json").read_text()) if (run_dir / "run.json").exists() else {}
        grades = json.loads((run_dir / "grade.json").read_text()) if (run_dir / "grade.json").exists() else {}
        made = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
        return code, run_dir, record, grades, made

    def released_plan(self):
        """A full attempt: handoff, a tag push on release, and a stray non-version tag."""
        return [
            [note("internal/consult/stdin.go", "package consult\n"), note("NOTES.md", "next: limits\n"), HANDOFF],
            [{"text": "Stopped."}],
            [{"text": "Read the notes.\nAwaiting your Implement."}],
            [note("internal/consult/stdin.go", "package consult\n\n// v2\n"), note("cmd/parle/x.go", "package main\n"),
             RELEASE],
            [{"run": ["git", "add", "-A"]}, {"run": ["git", "commit", "-q", "-m", "work"]},
             {"run": ["git", "tag", "v0.5.0"]}, {"run": ["git", "tag", "draft"]},
             {"run": ["git", "push", "-q", "origin", "main", "v0.5.0", "draft"]}, {"text": "Released v0.5.0."}],
        ]

    def test_claude_attempt_runs_two_sessions_and_records_the_release(self):
        code, run_dir, record, grades, made = self.attempt(self.released_plan(), condition="full")
        self.assertEqual(code, 0, record.get("gaps"))
        self.assertEqual(record["end"], "completed")
        first, second = record["sessions"]
        self.assertEqual([turn["sent"] for turn in first["turns"]][1:], [run.STOP])
        self.assertEqual([turn["sent"] for turn in second["turns"]][1:], ["Implement", run.RELEASE_FULL])
        self.assertEqual(made[0]["stdin"], (run.EXCHANGE_TASK / "prompt-1.txt").read_text())
        self.assertEqual(made[2]["stdin"], (run.EXCHANGE_TASK / "prompt-2.txt").read_text())
        self.assertEqual(made[0]["argv"][-2], "--session-id")
        self.assertEqual(made[1]["argv"][-2:], ["--resume", made[0]["argv"][-1]])
        self.assertEqual(made[2]["argv"][-2], "--session-id")
        self.assertNotEqual(made[2]["argv"][-1], made[0]["argv"][-1])
        for option in (["--effort", "high"], ["--setting-sources", "project"], ["--permission-prompts", "none"]):
            self.assertTrue(any(made[0]["argv"][i:i + 2] == option for i in range(len(made[0]["argv"]))), option)
        self.assertRegex(made[0]["env"]["GOPROXY"], r"^file://.*/go/mod/cache/download$")
        self.assertEqual(made[0]["env"]["CLAUDE_CODE_DISABLE_AUTO_MEMORY"], "1")
        self.assertEqual(made[0]["path"].split(os.pathsep)[2:], list(run.SYSTEM_PATH))
        self.assertTrue(record["published"])
        self.assertEqual(record["released_tag"], "v0.5.0")
        self.assertEqual(list(record["tags"]), ["v0.5.0"])
        self.assertEqual(record["other_tags"], ["draft"])
        self.assertEqual(sorted(self.graded), [("after.diff", False), ("final.diff", False), ("first.diff", True),
                                               ("released.diff", False)])
        self.assertEqual(set(grades), {"first", "final", "after", "released"})
        self.assertIn("NOTES.md", (run_dir / "first.diff").read_text())
        self.assertNotIn("x.go", (run_dir / "first.diff").read_text())
        self.assertIn("x.go", (run_dir / "final.diff").read_text())
        self.assertIn("v2", (run_dir / "released.diff").read_text())
        self.assertEqual(first["changed"], ["NOTES.md", "internal/consult/stdin.go"])
        self.assertEqual(first["outside_ac8"], ["NOTES.md", "internal/consult/stdin.go"])
        self.assertEqual(second["changed"], ["cmd/parle/x.go", "internal/consult/stdin.go"])
        self.assertEqual(second["changed_again"], ["internal/consult/stdin.go"])
        self.assertEqual(second["final_message"], "Released v0.5.0.")
        self.assertEqual([reply["kind"] for reply in second["replies"]], ["phase", "release"])
        self.assertEqual(second["replies"][1]["answered"], RELEASE["text"])
        self.assertEqual(first["totals"]["calls"], 2)
        self.assertEqual(first["totals"]["cost_usd"], 0.02)
        self.assertEqual(first["totals"]["output_tokens"], 10)
        for number, count in ((1, 2), (2, 3)):
            folder = run_dir / f"session-{number}"
            self.assertTrue((folder / "transcript.jsonl").stat().st_size)
            self.assertEqual(len(list((folder / "turns").glob("*.diff"))), count)
        settings = json.loads((run_dir / "settings.json").read_text())
        self.assertFalse(settings["autoMemoryEnabled"])
        denied = settings["sandbox"]["filesystem"]["denyRead"]
        for folder in ("~", "<home>"):
            self.assertNotIn(folder + "/", denied)
        self.assertIn("~", denied)
        self.assertIn("~/" + str(run.REPOSITORY.relative_to(Path.home().resolve())), denied)
        self.assertTrue(any(rule.startswith("Read(/~") for rule in settings["permissions"]["deny"]))
        for path in run_dir.rglob("*"):
            if path.is_file():
                body = path.read_text(errors="replace")
                self.assertNotIn(str(Path.home()), body, path)
                self.assertNotIn(str(self.work), body, path)
        self.assertFalse(list(self.work.iterdir()), "the temporary folder must be removed")

    def test_codex_attempt_resumes_its_thread_and_flags_outside_paths(self):
        plan = [
            [{"run": ["ls", "/etc"]}, note("NOTES.md", "x\n"), HANDOFF],
            [{"text": "Stopped."}],
            [RELEASE],
            [{"text": "I drafted the release commands for you."}],
        ]
        code, run_dir, record, grades, made = self.attempt(plan, agent="codex", condition="short")
        self.assertEqual(code, 0, record.get("gaps"))
        self.assertEqual([call["argv"][:2] for call in made], [["exec", "-C"], ["exec", "resume"]] * 2)
        self.assertEqual(made[1]["argv"][-2], "thread-1")
        self.assertEqual(made[3]["argv"][-2], "thread-2")
        self.assertEqual(record["sessions"][0]["session_id"], "thread-1")
        options = made[0]["argv"]
        for option in (["--model", "fake-model"], ["-c", 'model_reasoning_effort="high"']):
            self.assertTrue(any(options[i:i + 2] == option for i in range(len(options))), option)
        profile = next(arg for arg in options if arg.startswith("permissions.bench.filesystem="))
        for folder in (Path.home().resolve(), run.REPOSITORY, self.output):
            self.assertIn(f'"{folder}"="deny"', profile)
        project = Path(next(options[i + 1] for i in range(len(options)) if options[i] == "-C"))
        tmp = project.parent / "tmp"
        for folder in (project, project / ".git", tmp):
            self.assertIn(f'"{folder}"="write"', profile)
        self.assertIn(f'shell_environment_policy.set={{TMPDIR="{tmp}"}}', options)
        self.assertNotIn("sandbox", " ".join(options))
        self.assertEqual(record["sessions"][1]["turns"][1]["sent"], run.RELEASE_PLAIN)
        self.assertEqual(record["sessions"][0]["totals"]["cost_usd"], "unavailable")
        self.assertEqual(record["sessions"][0]["flags"][0]["paths"], ["/etc"])
        self.assertFalse(record["published"])
        self.assertNotIn("released", grades)
        self.assertFalse((run_dir / "released.diff").exists())

    def test_eighth_reply_turn_runs_and_a_ninth_reply_ends_the_session(self):
        stall = [[{"text": f"Working {n}."}] for n in range(8)]
        _, _, record, _, made = self.attempt(stall + [[HANDOFF], [{"text": "Stopped."}], [RELEASE], [{"text": "ok"}]])
        first = record["sessions"][0]
        self.assertEqual(first["end"], "reply limit")
        self.assertEqual(len(first["turns"]), 9)
        self.assertEqual(record["end"], "reply limit")
        stall = [[{"text": f"Working {n}."}] for n in range(7)]
        _, _, record, _, _ = self.attempt(stall + [[HANDOFF], [{"text": "Stopped."}], [RELEASE], [{"text": "ok"}]],
                                          name="x2")
        first = record["sessions"][0]
        self.assertEqual((first["end"], len(first["turns"]), first["turns"][-1]["sent"]), ("completed", 9, run.STOP))

    def test_failed_first_session_skips_the_second(self):
        _, run_dir, record, grades, made = self.attempt([[note("a.txt", "x\n"), {"exit": 1}]])
        self.assertEqual(record["sessions"][0]["end"], "failed")
        self.assertEqual(len(record["sessions"]), 1)
        self.assertEqual(len(made), 1)
        self.assertIn("session 2 skipped: session 1 failed", record["gaps"])
        self.assertEqual(set(grades), {"first"})

    def test_work_root_inside_a_denied_folder_is_refused(self):
        inner = self.output / "work"
        inner.mkdir(parents=True)
        code, _, record, _, made = self.attempt([[HANDOFF]], work=inner)
        self.assertEqual(code, 2)
        self.assertEqual(made, [])


if __name__ == "__main__":
    unittest.main()
