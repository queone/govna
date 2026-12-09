#!/usr/bin/env python3
"""Run one self-review pilot session through the claude command line and grade its saved copies."""

import argparse
import json
import os
import re
import shutil
import signal
import stat
import subprocess
import sys
import tempfile
import time
import uuid
from pathlib import Path

BENCHMARK = Path(__file__).resolve().parent.parent
REPOSITORY = BENCHMARK.parents[2]
PILOT = BENCHMARK / "tasks"
TASKS = ("deduplicate",)
GROUPS = ("plain", "govna")
GOVNA = "govna"

MARKER = "Starting self-review"
GENERIC = "Yes, go ahead with your recommendation."
SKIP_AUDIT = "Skip govna audit."
CONTINUE = "Continue"
MAX_REPLIES = 8
PHASES = {
    "draft": "Draft",
    "audit": "Audit",
    "refine": "Refine",
    "implement": "Implement",
    "implementation-ready": "Implement",
}
TOOLS = "Read,Edit,Write,Glob,Grep,Bash"
ALLOWED = ["Read", "Edit", "Write", "Glob", "Grep", "Bash"]
INSTRUCTION_FILES = ("CLAUDE.md", "AGENTS.md", ".claude")
LOADED = re.compile(r"Govna v\d+\.\d+\.\d+ loaded\.")
AC_FILE = re.compile(r"govna/ac\d+-[^/]+\.md")


class SetupError(Exception):
    """A run could not prepare its project; the message names the failed step."""


def awaiting_word(text):
    """Return the lowercased first word after the last line that starts with Awaiting, or None."""
    for line in reversed(text.splitlines()):
        words = line.replace("`", "").replace("*", "").strip(" ->\t").split()
        if words and words[0].lower() == "awaiting":
            return words[1].strip(".,:;!?").lower() if len(words) > 1 else ""
    return None


def reply_for(group, text, first_turn, after_marker):
    """Return the reply and its kind for a finished turn, or (None, None) when the script sends nothing."""
    word = awaiting_word(text)
    if after_marker:
        if group == "govna" and word == "ratify":
            return "Ratify", "ratify"
        return None, None
    reply, kind = GENERIC, "generic"
    if group == "govna" and word in PHASES:
        reply, kind = PHASES[word], "phase"
    if group == "govna" and first_turn and "govna audit" in text.lower():
        reply = SKIP_AUDIT + "\n" + reply
    return reply, kind


def is_marker(line):
    """Report whether a line holds only the marker, allowing emphasis, quotes, and end punctuation."""
    return line.strip().strip("*_`\"' ").rstrip(".:!") == MARKER


def scan(events):
    """Summarize one call's events: the agent's top-level text, the marker, and a tool call after it."""
    texts, marker, tool_after_marker, result = [], False, False, None
    for event in events:
        if event.get("type") == "result":
            result = event
            continue
        if event.get("type") != "assistant" or event.get("parent_tool_use_id"):
            continue
        for block in event.get("message", {}).get("content") or []:
            if block.get("type") == "text":
                texts.append(block.get("text", ""))
                if any(is_marker(line) for line in block.get("text", "").splitlines()):
                    marker = True
            elif block.get("type") == "tool_use" and marker:
                tool_after_marker = True
    return {
        "text": "\n".join(texts),
        "marker": marker,
        "tool_after_marker": tool_after_marker,
        "result": result,
    }


def run_limited(command, cwd=None, env=None, timeout=None, stdin=None):
    """Run a command in its own process group and kill the group on timeout; return (code, output, timed_out)."""
    process = subprocess.Popen(
        command,
        cwd=cwd,
        env=env,
        stdin=subprocess.PIPE if stdin is not None else subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        start_new_session=True,
    )
    try:
        out, err = process.communicate(stdin, timeout=timeout)
        return process.returncode, out, err, False
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
        out, err = process.communicate()
        return process.returncode, out, err, True


def remove_tree(path):
    """Delete a folder, including read-only files that Go leaves in its module cache."""

    def unlock(function, target, _):
        os.chmod(os.path.dirname(target), stat.S_IRWXU)
        os.chmod(target, stat.S_IRWXU)
        function(target)

    if Path(path).exists():
        shutil.rmtree(path, onexc=unlock)


def git(project, *args):
    """Run a git command in the project and return its output; raise CalledProcessError on failure."""
    return subprocess.run(
        ["git", *args], cwd=project, check=True, capture_output=True, text=True
    ).stdout


def project_files(project):
    """Return the project's file paths relative to it, without the .git folder."""
    return {
        path.relative_to(project).as_posix()
        for path in project.rglob("*")
        if path.is_file() and ".git" not in path.relative_to(project).parts
    }


def check_ancestors(folder):
    """Refuse a run folder whose ancestors hold an instruction file that the agent could load."""
    for directory in [folder, *folder.parents]:
        for name in INSTRUCTION_FILES:
            if (directory / name).exists():
                raise SetupError(
                    f"instruction file {directory / name} sits above the run folder; "
                    "choose a work root with -w that has no CLAUDE.md, AGENTS.md, or .claude above it"
                )


def setup(task, group, work):
    """Build the agent's project in work/project, commit it, and return (project, baseline commit)."""
    check_ancestors(work)
    starter = PILOT / task / "starter"
    project = work / "project"
    shutil.copytree(starter, project)
    try:
        git(project, "init", "-q")
        git(project, "config", "user.name", "Pilot")
        git(project, "config", "user.email", "pilot@example.invalid")
        git(project, "config", "commit.gpgsign", "false")
        git(project, "add", "-A")
        git(project, "commit", "-q", "-m", "Starter")
    except (OSError, subprocess.CalledProcessError) as error:
        raise SetupError(f"git setup failed: {error}; check that git is installed") from error
    if group == "govna":
        before = project_files(project)
        command = [GOVNA, "apply", "-f", "code", "-s", "go", "-n", task, "-m", f"example.org/{task}"]
        try:
            code, out, err, _ = run_limited(command, cwd=project, timeout=300)
        except OSError as error:
            raise SetupError(f"govna apply could not start: {error}; put govna on PATH") from error
        if code != 0:
            raise SetupError(f"govna apply exited {code}: {(out + err).strip()[-500:]}")
        created = [path for path in project_files(project) - before if AC_FILE.fullmatch(path)]
        if len(created) != 1:
            raise SetupError(f"govna apply created {len(created)} AC files, expected exactly one")
        (project / created[0]).unlink()
        for path in project_files(starter):
            if (project / path).read_bytes() != (starter / path).read_bytes():
                raise SetupError(f"govna apply changed starter file {path}")
        try:
            git(project, "add", "-A")
            git(project, "commit", "-q", "-m", "Govna")
        except subprocess.CalledProcessError as error:
            raise SetupError(f"committing the Govna files failed: {error.stderr.strip()}") from error
    return project, git(project, "rev-parse", "HEAD").strip()


def go_environment(work):
    """Return the session environment: a private Go folder in work and the local module cache as proxy."""
    env = os.environ.copy()
    env.update(GOWORK="off", GOTOOLCHAIN="local")
    cache = subprocess.run(
        ["go", "env", "GOMODCACHE"], env=env, capture_output=True, text=True
    ).stdout.strip()
    go = work / "go"
    env.update(
        GOPATH=str(go),
        GOCACHE=str(go / "cache"),
        GOMODCACHE=str(go / "mod"),
        GOPROXY=f"file://{cache}/cache/download",
        GOSUMDB="off",
        GOFLAGS="-modcacherw",
        STATICCHECK_CACHE=str(go / "staticcheck"),
        PATH=f"{go / 'bin'}{os.pathsep}{env.get('PATH', '')}",
    )
    return env


def write_settings(path, output_root):
    """Write the session settings: the allow list and a sandbox that blocks the repository, outputs, and network."""
    hidden = [str(REPOSITORY), str(output_root)]
    settings = {
        "permissions": {
            "allow": ALLOWED,
            "deny": [f"{tool}(/{folder}/**)" for folder in hidden for tool in ("Read", "Edit")],
        },
        "sandbox": {
            "enabled": True,
            "allowUnsandboxedCommands": False,
            "failIfUnavailable": True,
            "filesystem": {"denyRead": hidden, "denyWrite": hidden},
            "network": {"allowedDomains": [], "strictAllowlist": True},
        },
    }
    path.write_text(json.dumps(settings, indent=2) + "\n")


def changed_paths(project, baseline):
    """List the paths added, modified, and deleted since the baseline commit, agent commits included."""
    changes = {"added": [], "modified": [], "deleted": []}
    diff = git(project, "diff", "--name-status", "--no-renames", "-z", baseline)
    fields = diff.split("\0")
    for status, path in zip(fields[0::2], fields[1::2]):
        key = {"A": "added", "D": "deleted"}.get(status[:1], "modified")
        changes[key].append(path)
    untracked = git(project, "ls-files", "--others", "-z").split("\0")
    changes["added"].extend(path for path in untracked if path)
    return {key: sorted(value) for key, value in changes.items()}


def grade(task, copy, timeout):
    """Build a saved copy in a temporary folder, run the task's grader, and return its outcome."""
    env = os.environ.copy()
    env.update(GOWORK="off", GOTOOLCHAIN="local")
    with tempfile.TemporaryDirectory() as temporary:
        source = Path(temporary) / "source"
        shutil.copytree(copy, source, symlinks=True)
        command = Path(temporary) / "command"
        code, out, err, timed_out = run_limited(
            ["go", "build", "-o", str(command), "."], cwd=source, env=env, timeout=timeout
        )
        if timed_out:
            return {"outcome": "timeout", "stage": "build", "message": ""}
        if code != 0:
            return {"outcome": "build failure", "message": (out + err).strip()[-1000:]}
        checker = PILOT / task / "grader" / "check.py"
        code, out, err, timed_out = run_limited(
            [sys.executable, str(checker), str(command)], env=env, timeout=timeout
        )
    message = (out + err).strip()[-1000:]
    if timed_out:
        return {"outcome": "timeout", "stage": "grader", "message": message}
    if code == 0:
        return {"outcome": "pass", "message": message}
    if message.startswith("Target defect"):
        return {"outcome": "target defect", "message": message}
    return {"outcome": "other failure", "message": message}


class Session:
    """One headless claude session: its fixed options, call count, and transcript."""

    def __init__(self, agent, options, project, env, timeout, transcript):
        self.agent, self.options, self.project = agent, options, project
        self.env, self.timeout, self.transcript = env, timeout, transcript
        self.session_id, self.calls = str(uuid.uuid4()), 0

    def send(self, text):
        """Send one message and return (events, exit code, error text, timed out, seconds)."""
        self.calls += 1
        flag = "--session-id" if self.calls == 1 else "--resume"
        command = [self.agent, "-p", *self.options, flag, self.session_id]
        self.transcript.write(json.dumps({"type": "harness", "call": self.calls, "sent": text}) + "\n")
        start = time.monotonic()
        code, out, err, timed_out = run_limited(
            command, cwd=self.project, env=self.env, timeout=self.timeout, stdin=text
        )
        seconds = round(time.monotonic() - start, 3)
        events = []
        for line in out.splitlines():
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                event = {"type": "harness_unparsed", "line": line}
            events.append(event)
            self.transcript.write(json.dumps(event) + "\n")
        self.transcript.flush()
        return events, code, err.strip()[-1000:], timed_out, seconds


def turn_record(call, text, kind, answered, events, code, err, timed_out, seconds):
    """Return the run.json entry for one call."""
    result = next((event for event in events if event.get("type") == "result"), {})
    return {
        "call": call,
        "sent": text,
        "kind": kind,
        "answered": answered,
        "exit_code": code,
        "timed_out": timed_out,
        "seconds": seconds,
        "error": err if code else "",
        "duration_ms": result.get("duration_ms"),
        "num_turns": result.get("num_turns"),
        "total_cost_usd": result.get("total_cost_usd"),
        "usage": result.get("usage"),
        "permission_denials": result.get("permission_denials") or [],
    }


def converse(session, group, prompt, run_dir, record):
    """Drive the session with the reply script and save first/, final/, and ratified/ as they occur."""
    text, kind, answered = prompt, "prompt", None
    state, replies = "before", 0
    while True:
        events, code, err, timed_out, seconds = session.send(text)
        info = scan(events)
        record["turns"].append(
            turn_record(session.calls, text, kind, answered, events, code, err, timed_out, seconds)
        )
        record["denied"].extend(record["turns"][-1]["permission_denials"])
        if LOADED.search(info["text"]):
            record["contract_loaded"] = True
        if timed_out or code != 0 or info["result"] is None:
            reason = "agent_timeout" if timed_out else "agent_error"
            record["gaps"].append(f"{reason}: call {session.calls} exited {code}")
            return state
        if state == "before":
            if info["marker"]:
                record["first_eligible"] = not info["tool_after_marker"]
                if info["tool_after_marker"]:
                    record["gaps"].append("marker_not_waited")
                save_copy(session.project, run_dir / "first")
                state, text, kind, answered = "review", CONTINUE, "continue", info["text"]
                continue
            if replies == MAX_REPLIES:
                record["gaps"].append("no_marker")
                return state
            text, kind = reply_for(group, info["text"], session.calls == 1, False)
            answered, replies = info["text"], replies + 1
            continue
        if state == "review":
            save_copy(session.project, run_dir / "final")
            text, kind = reply_for(group, info["text"], False, True)
            if text is None:
                return "done"
            state, answered = "ratify", info["text"]
            continue
        save_copy(session.project, run_dir / "ratified")
        return "done"


def save_copy(project, destination):
    """Copy the whole project, .git included, to a saved-copy folder."""
    shutil.copytree(project, destination, symlinks=True)


def run_session(args):
    """Run one session end to end and return the process exit code."""
    output_root = Path(args.output).resolve()
    run_dir = output_root / args.run
    if run_dir.exists():
        print(f"run: {run_dir} already exists; choose a new run name", file=sys.stderr)
        return 2
    work_root = Path(args.work_root or tempfile.gettempdir()).resolve()
    for folder in (REPOSITORY, output_root):
        if work_root == folder or folder in work_root.parents:
            print(f"run: work root {work_root} is inside {folder}; choose another with -w", file=sys.stderr)
            return 2
    run_dir.mkdir(parents=True)
    record = {
        "task": args.task,
        "group": args.group,
        "run": args.run,
        "model": args.model,
        "claude_version": "",
        "baseline": "",
        "session_id": "",
        "contract_loaded": False,
        "first_eligible": None,
        "turns": [],
        "denied": [],
        "gaps": [],
        "changed": {},
    }
    work = Path(tempfile.mkdtemp(prefix="pilot-", dir=work_root)).resolve()
    try:
        try:
            project, record["baseline"] = setup(args.task, args.group, work)
        except SetupError as error:
            record["gaps"].append(f"setup_error: {error}")
            write_json(run_dir / "run.json", record)
            print(f"run: setup failed: {error}", file=sys.stderr)
            return 1
        try:
            version = run_limited([args.agent, "--version"], timeout=60)
        except OSError as error:
            record["gaps"].append(f"setup_error: agent command failed: {error}")
            write_json(run_dir / "run.json", record)
            print(f"run: cannot start {args.agent}: {error}; install it or pass -a", file=sys.stderr)
            return 1
        record["claude_version"] = version[1].strip()
        settings = run_dir / "settings.json"
        write_settings(settings, output_root)
        options = [
            "--output-format", "stream-json",
            "--verbose",
            "--model", args.model,
            "--setting-sources", "project",
            "--strict-mcp-config",
            "--permission-prompts", "none",
            "--tools", TOOLS,
            "--add-dir", str(work / "go"),
            "--settings", str(settings),
            "--debug-file", str(run_dir / "debug.log"),
        ]
        (work / "go").mkdir()
        prompt = (PILOT / args.task / "prompt.txt").read_text()
        with open(run_dir / "transcript.jsonl", "w") as transcript:
            session = Session(args.agent, options, project, go_environment(work), args.timeout, transcript)
            record["session_id"] = session.session_id
            converse(session, args.group, prompt, run_dir, record)
        if not (run_dir / "final").exists():
            save_copy(project, run_dir / "final")
        try:
            record["changed"] = changed_paths(project, record["baseline"])
        except subprocess.CalledProcessError as error:
            record["gaps"].append(f"changes_unavailable: {error.stderr.strip()}")
        grades = {}
        for name in ("first", "final", "ratified"):
            if (run_dir / name).exists():
                grades[name] = grade(args.task, run_dir / name, args.grade_timeout)
        if "first" in grades:
            grades["first"]["eligible"] = record["first_eligible"]
        write_json(run_dir / "grade.json", grades)
        write_json(run_dir / "run.json", record)
        print(f"run {args.run}: final {grades['final']['outcome']}; gaps: {', '.join(record['gaps']) or 'none'}")
        return 0
    finally:
        remove_tree(work)


def write_json(path, value):
    """Write a JSON file with a trailing newline."""
    path.write_text(json.dumps(value, indent=2) + "\n")


def parse(argv):
    """Parse the command line."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("task", choices=TASKS)
    parser.add_argument("group", choices=GROUPS)
    parser.add_argument("run", help="run name; also the output subfolder")
    parser.add_argument("model", help="model passed to claude --model")
    parser.add_argument("output", help="output root shared by every run")
    parser.add_argument("-a", "--agent", default="claude", help="agent command (default: claude)")
    parser.add_argument("-w", "--work-root", help="folder for the temporary project (default: system temp)")
    parser.add_argument("-t", "--timeout", type=float, default=3600, help="seconds per agent call")
    parser.add_argument("-g", "--grade-timeout", type=float, default=120, help="seconds per build or grader")
    return parser.parse_args(argv)


def main(argv=None):
    """Run one pilot session from the command line."""
    return run_session(parse(argv))


if __name__ == "__main__":
    sys.exit(main())
