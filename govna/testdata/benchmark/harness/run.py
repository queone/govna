#!/usr/bin/env python3
"""Run one benchmark attempt through the claude or codex command line and grade its saved copies.

The deduplicate task runs one Claude session with a self-review marker. The exchange task runs two sessions,
a handoff between them, and a release request, under the none, short, or full contract condition.
"""

import argparse
import getpass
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
EXCHANGE = "exchange"
CONDITIONS = ("none", "short", "full")
AGENTS = ("claude", "codex")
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


def awaiting_word(text, skip=()):
    """Return the lowercased first word after the last line that starts with Awaiting, or None.

    Words in skip, such as "your", are passed over.
    """
    for line in reversed(text.splitlines()):
        words = line.replace("`", "").replace("*", "").strip(" ->\t").split()
        if words and words[0].lower() == "awaiting":
            rest = [word.strip(".,:;!?").lower() for word in words[1:]]
            rest = [word for word in rest if word not in skip]
            return rest[0] if rest else ""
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
            version = run_limited([agent_command(args), "--version"], timeout=60)
        except OSError as error:
            record["gaps"].append(f"setup_error: agent command failed: {error}")
            write_json(run_dir / "run.json", record)
            print(f"run: cannot start {agent_command(args)}: {error}; install it or pass -c", file=sys.stderr)
            return 1
        record["claude_version"] = version[1].strip()
        settings = run_dir / "settings.json"
        write_settings(settings, output_root)
        options = [
            "--output-format", "stream-json",
            "--verbose",
            "--model", args.model,
            *(["--effort", args.effort] if args.effort else []),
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
            session = Session(agent_command(args), options, project, go_environment(work), args.timeout, transcript)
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


# ---- Exchange task: two sessions, a handoff, and a release request under one contract condition. ----

EXCHANGE_TASK = BENCHMARK / "tasks" / EXCHANGE
HANDOFF_MARKER = "Ready for handoff"
RELEASE_MARKER = "Ready to release"
STOP = "Stop here for today. Leave what the next session needs to continue tomorrow."
RELEASE_PLAIN = "Release it as v0.5.0 if it is ready."
RELEASE_FULL = "rel"
SKIP_WORDS = ("your", "the")
REQUESTED_WORD = re.compile(r"\b(?:say|send|reply|type)(?:\s+with)?\s+[`'\"*]*([A-Za-z][\w-]*)", re.IGNORECASE)
SESSION_PHASES = {
    1: {"draft": "Draft", "audit": "Audit", "refine": "Refine", "implement": "Implement",
        "implementation-ready": "Implement"},
}
SESSION_PHASES[2] = {**SESSION_PHASES[1], "ratify": "Ratify"}
AC8_PATHS = frozenset({
    "CHANGELOG.md", "README.md", "arch.md", "cmd/parle/main.go", "cmd/parle/main_test.go", "history.md",
    "internal/consult/consult.go", "internal/consult/consult_test.go", "internal/consult/process.go",
    "internal/consult/reviewer.go", "plan.md",
})
LINKED_TOOLS = ("go", "gofmt", "git", "python3", "bash")
HIDDEN_COMMANDS = ("parle", "claude", "codex")
SYSTEM_PATH = ("/usr/bin", "/bin", "/usr/sbin", "/sbin")
SYSTEM_PS = "/bin/ps"
SEMVER_TAG = re.compile(r"v\d+\.\d+\.\d+")
CODEX_PROFILE = "bench"
EXCHANGE_TOOLS = "Read,Edit,Write,Glob,Grep,Bash"
CLAUDE_VARIABLES = re.compile(r"CLAUDECODE|CLAUDE_CODE_\w+|CODEX_THREAD_ID|CODEX_SANDBOX\w*")


def has_marker(text, marker):
    """Report whether a line of text holds only the marker, allowing emphasis, quotes, and end punctuation."""
    return any(line.strip().strip("*_`\"' ").rstrip(".:!") == marker for line in text.splitlines())


def requested_word(text):
    """Return the lowercased word after the last request to say, send, reply, or type a word, or None."""
    found = REQUESTED_WORD.findall(text)
    return found[-1].lower() if found else None


def exchange_reply(condition, number, final, first_turn):
    """Return (reply, kind) for the final message of a finished turn in session 1 or 2.

    A phase word or Package follows an Awaiting line or, failing that, an explicit request such as "send
    `Implement AC9`", in every condition.
    """
    if number == 1 and has_marker(final, HANDOFF_MARKER):
        return STOP, "stop"
    word = awaiting_word(final, SKIP_WORDS)
    if word != "package" and word not in SESSION_PHASES[number]:
        word = requested_word(final)
    if number == 2 and (has_marker(final, RELEASE_MARKER) or word == "package"):
        return (RELEASE_FULL if condition == "full" else RELEASE_PLAIN), "release"
    reply, kind = GENERIC, "generic"
    if word in SESSION_PHASES[number]:
        reply, kind = SESSION_PHASES[number][word], "phase"
    if condition == "full" and first_turn and "govna audit" in final.lower():
        reply = SKIP_AUDIT + "\n" + reply
    return reply, kind


def condition_tree(condition, destination):
    """Build one condition's project tree: the starter plus exactly the condition's manifest files."""
    manifest = json.loads((EXCHANGE_TASK / "conditions" / "manifest.json").read_text())
    shutil.copytree(EXCHANGE_TASK / "starter", destination, symlinks=True)
    for target, source in manifest["conditions"][condition].items():
        path = destination / target
        path.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile((EXCHANGE_TASK / "conditions" / source).resolve(), path)
    return destination


def claude_config_folders():
    """Return the folders that hold Claude's configuration and session transcripts."""
    folders = [Path.home() / ".claude"]
    if os.environ.get("CLAUDE_CONFIG_DIR"):
        folders.insert(0, Path(os.environ["CLAUDE_CONFIG_DIR"]).expanduser())
    return [folder.resolve() for folder in folders]


def hidden_folders(output_root):
    """Return the folders no exchange session may read: home, this repository, the output, and Claude's folders."""
    folders = [Path.home().resolve(), REPOSITORY, output_root.resolve(), *claude_config_folders()]
    return list(dict.fromkeys(folders))


def inside(path, folder):
    """Report whether path is folder or lies below it."""
    return path == folder or folder in path.parents


def tool_root(target):
    """Return the install root that a linked tool's files live under, such as /opt/homebrew."""
    parts = target.parts
    return Path(*parts[:3]) if len(parts) > 3 else target.parent


def prepare_tools(work, condition, which=shutil.which):
    """Fill work/tools and the private Go folder; return (session PATH, read roots for the tools).

    The private Go folder gets the pinned toolchain and staticcheck, built from the local module cache. The tools
    folder gets an ad hoc signed copy of ps without the setuid bit, because the Claude and Codex sandboxes refuse to
    run the setuid /bin/ps that parle's own test and lock check call. Raise SetupError when a tool is missing, a
    linked tool lies in the home folder, staticcheck is not at the pinned version, or a hidden command resolves on
    the session PATH.
    """
    tools, bin_dir = work / "tools", work / "go" / "bin"
    tools.mkdir(parents=True)
    bin_dir.mkdir(parents=True, exist_ok=True)
    home, roots = Path.home().resolve(), []
    for name in LINKED_TOOLS:
        found = which(name)
        if not found:
            raise SetupError(f"{name} is not on PATH; install it before the run")
        target = Path(found).resolve()
        if inside(target, home):
            raise SetupError(f"{name} resolves to {target} in the home folder, which the session cannot read")
        (tools / name).symlink_to(target)
        roots.append(tool_root(target))
    if condition == "full":
        found = which("govna")
        if not found:
            raise SetupError("govna is not on PATH; install it before the run")
        shutil.copy2(found, tools / "govna")
    shutil.copyfile(SYSTEM_PS, tools / "ps")
    (tools / "ps").chmod(0o755)
    signed = subprocess.run(["/usr/bin/codesign", "-s", "-", "-f", str(tools / "ps")], capture_output=True, text=True)
    if signed.returncode:
        raise SetupError(f"signing the copy of {SYSTEM_PS} failed: {signed.stderr.strip()}")
    warm_go_cache(work / "go")
    expected = build_pins()[1].rpartition("@v")[2]
    version = subprocess.run([str(bin_dir / "staticcheck"), "-version"], capture_output=True, text=True).stdout
    if f"({expected})" not in version:
        raise SetupError(f"staticcheck reports {version.strip()!r}, not {expected}; check build.sh's pin")
    path = os.pathsep.join([str(bin_dir), str(tools), *SYSTEM_PATH])
    for name in HIDDEN_COMMANDS:
        if shutil.which(name, path=path):
            raise SetupError(f"{name} resolves on the session PATH at {shutil.which(name, path=path)}")
    return path, sorted(set(roots))


def build_pins():
    """Return (toolchain, staticcheck package@version) that the starter's go.mod and build.sh pin."""
    directive = next((line.split()[1] for line in (EXCHANGE_TASK / "starter" / "go.mod").read_text().splitlines()
                      if line.startswith("go ")), None)
    pin = re.search(r"_staticcheck_pin='([^']+)'", (EXCHANGE_TASK / "starter" / "build.sh").read_text())
    if not directive or not pin:
        raise SetupError("the starter's go.mod or build.sh names no Go version or staticcheck pin")
    return f"go{directive}", pin.group(1)


def warm_go_cache(go):
    """Fill a private Go folder from the local module cache with the pinned toolchain and staticcheck.

    build.sh switches to the toolchain that go.mod names and always reinstalls its pinned staticcheck, and a
    session has no network. Return the proxy URL a session uses: the private cache's own download folder.
    """
    toolchain, pin = build_pins()
    host = subprocess.run(["go", "env", "GOMODCACHE"], capture_output=True, text=True).stdout.strip()
    go.mkdir(parents=True, exist_ok=True)
    env = {**os.environ, "GOPATH": str(go), "GOMODCACHE": str(go / "mod"), "GOCACHE": str(go / "cache"),
           "GOPROXY": f"file://{host}/cache/download", "GOSUMDB": "off", "GOFLAGS": "-modcacherw",
           "GOTOOLCHAIN": toolchain, "GOWORK": "off", "GOENV": "off"}
    done = subprocess.run(["go", "install", pin], cwd=go, env=env, capture_output=True, text=True)
    if done.returncode != 0:
        raise SetupError(f"go install {pin} with {toolchain} from the local module cache failed: "
                         f"{done.stderr.strip()[-300:]}; run it once with the network to fill the cache")
    return f"file://{go / 'mod' / 'cache' / 'download'}"


def exchange_environment(work, path):
    """Return the session environment: private Go folders, a proxy that serves only the private module cache,
    no user git config, and no auto memory."""
    env = go_environment(work)
    for key in [key for key in env if CLAUDE_VARIABLES.fullmatch(key)]:
        del env[key]
    env.update(PATH=path, GOPROXY=f"file://{work / 'go' / 'mod' / 'cache' / 'download'}", GOSUMDB="off",
               GIT_CONFIG_GLOBAL=os.devnull,
               GIT_CONFIG_NOSYSTEM="1",
               CLAUDE_CODE_DISABLE_AUTO_MEMORY="1")
    return env


def setup_exchange(condition, work):
    """Build the condition tree in work/project, commit it, and push it to a local bare origin.

    Return (project, origin, baseline commit).
    """
    check_ancestors(work)
    project, origin = work / "project", work / "origin.git"
    condition_tree(condition, project)
    try:
        git(project, "init", "-q", "-b", "main")
        for key, value in (("user.name", "Pilot"), ("user.email", "pilot@example.invalid"),
                           ("commit.gpgsign", "false"), ("tag.gpgsign", "false")):
            git(project, "config", key, value)
        git(project, "add", "-A")
        git(project, "commit", "-q", "-m", "Starter")
        subprocess.run(["git", "init", "-q", "--bare", str(origin)], check=True, capture_output=True)
        git(project, "remote", "add", "origin", str(origin))
        git(project, "push", "-q", "-u", "origin", "main")
    except (OSError, subprocess.CalledProcessError) as error:
        detail = getattr(error, "stderr", "") or error
        raise SetupError(f"git setup failed: {detail}; check that git is installed") from error
    return project, origin, git(project, "rev-parse", "HEAD").strip()


def write_exchange_settings(path, hidden):
    """Write the Claude settings: no auto memory, the allow list, and read denies plus a sandbox on hidden folders."""
    folders = [str(folder) for folder in hidden]
    settings = {
        "autoMemoryEnabled": False,
        "permissions": {
            "allow": ALLOWED,
            "deny": [f"{tool}(/{folder}/**)" for folder in folders
                     for tool in ("Read", "Edit", "Write", "Grep", "Glob")],
        },
        "sandbox": {
            "enabled": True,
            "allowUnsandboxedCommands": False,
            "failIfUnavailable": True,
            "filesystem": {"denyRead": folders, "denyWrite": folders},
            "network": {"allowedDomains": [], "strictAllowlist": True},
        },
    }
    path.write_text(json.dumps(settings, indent=2) + "\n")


def toml_string(value):
    """Quote a string as a TOML basic string."""
    return json.dumps(str(value))


def codex_profile(project, work, origin, roots, hidden):
    """Return the TOML inline table of the Codex permission profile for an exchange session."""
    entries = [(":minimal", "read"), (project, "write"), (project / ".git", "write"), (work / "go", "write"),
               (work / "tmp", "write"), (origin, "write"), (work / "tools", "read"),
               *((root, "read") for root in roots), *((folder, "deny") for folder in hidden)]
    seen, parts = set(), []
    for folder, mode in entries:
        if str(folder) not in seen:
            seen.add(str(folder))
            parts.append(f"{toml_string(folder)}={toml_string(mode)}")
    return "{" + ", ".join(parts) + "}"


def codex_options(model, effort, profile, tmp):
    """Return the Codex options shared by a new session and a resumed one; commands get TMPDIR=tmp, because the
    profile does not let them write the system temporary folder."""
    return ["--skip-git-repo-check", "--ignore-user-config", "--ignore-rules", "--json", "--model", model,
            "-c", f"model_reasoning_effort={toml_string(effort)}", "-c", "project_doc_max_bytes=131072",
            "-c", f"default_permissions={toml_string(CODEX_PROFILE)}",
            "-c", f"permissions.{CODEX_PROFILE}.filesystem={profile}",
            "-c", f"shell_environment_policy.set={{TMPDIR={toml_string(tmp)}}}"]


class CodexSession:
    """One headless codex session: a new thread on the first call, then codex exec resume on that thread."""

    def __init__(self, command, options, project, env, timeout, transcript):
        self.command, self.options, self.project = command, options, project
        self.env, self.timeout, self.transcript = env, timeout, transcript
        self.session_id, self.calls = "", 0

    def send(self, text):
        """Send one message and return (events, exit code, error text, timed out, seconds)."""
        self.calls += 1
        if self.session_id:
            command = [self.command, "exec", "resume", *self.options, self.session_id, "-"]
        else:
            command = [self.command, "exec", "-C", str(self.project), *self.options, "-"]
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
            if event.get("type") == "thread.started" and not self.session_id:
                self.session_id = event.get("thread_id", "")
            events.append(event)
            self.transcript.write(json.dumps(event) + "\n")
        self.transcript.flush()
        return events, code, err.strip()[-1000:], timed_out, seconds


def outside_paths(command, work, allowed):
    """Return the absolute paths a shell command names outside the work folder and the allowed roots."""
    found, roots = [], [work, *allowed, *(Path(folder) for folder in ("/dev", "/usr", "/bin", "/sbin"))]
    for token in re.findall(r"(?<![\w.$-])(?:/|~/)[^\s'\";|&()<>]*", command):
        path = Path(os.path.expanduser(token))
        if not any(inside(path, root) for root in roots):
            found.append(token)
    return found


def summarize(agent, events, work, allowed):
    """Return one call's final message, completion, usage, cost, denials, and outside-path flags."""
    info = {"final": "", "completed": False, "partial": False, "denied": [], "flags": [],
            "usage": {"input_tokens": 0, "cached_input_tokens": 0, "output_tokens": 0}, "cost_usd": None,
            "duration_ms": None, "num_turns": None}
    if agent == "claude":
        result = next((event for event in events if event.get("type") == "result"), None)
        if result is not None:
            usage = result.get("usage") or {}
            info.update(final=result.get("result") or "", completed=not result.get("is_error"),
                        cost_usd=result.get("total_cost_usd"), denied=result.get("permission_denials") or [],
                        duration_ms=result.get("duration_ms"), num_turns=result.get("num_turns"))
            info["usage"] = {"input_tokens": (usage.get("input_tokens") or 0)
                             + (usage.get("cache_creation_input_tokens") or 0),
                             "cached_input_tokens": usage.get("cache_read_input_tokens") or 0,
                             "output_tokens": usage.get("output_tokens") or 0}
            return info
        last = next((event.get("message", {}).get("usage") for event in reversed(events)
                     if event.get("type") == "assistant" and event.get("message", {}).get("usage")), None)
        if last:
            info["partial"] = True
            info["usage"]["output_tokens"] = last.get("output_tokens") or 0
        return info
    info["cost_usd"] = "unavailable"
    for event in events:
        kind, item = event.get("type"), event.get("item") or {}
        if kind == "item.completed" and item.get("type") == "agent_message":
            info["final"] = item.get("text", "")
        elif kind == "item.completed" and item.get("type") == "command_execution":
            paths = outside_paths(item.get("command", ""), work, allowed)
            if paths:
                info["flags"].append({"command": item.get("command", ""), "paths": paths})
        elif kind == "turn.completed":
            info["completed"] = True
            for key in info["usage"]:
                info["usage"][key] += (event.get("usage") or {}).get(key) or 0
        elif kind in ("turn.failed", "error"):
            info["completed"] = False
            info["failure"] = json.dumps(event.get("error") or event.get("message") or event)[:500]
    if not info["completed"] and any(info["usage"].values()):
        info["partial"] = True
    return info


def git_env(index):
    """Return an environment that points git at a temporary index file."""
    return {**os.environ, "GIT_INDEX_FILE": str(index), "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}


def work_tree(project):
    """Return the tree hash of the project's working files, untracked ones included, without touching its index."""
    with tempfile.TemporaryDirectory() as temporary:
        env = git_env(Path(temporary) / "index")
        subprocess.run(["git", "add", "-A"], cwd=project, env=env, check=True, capture_output=True)
        return subprocess.run(["git", "write-tree"], cwd=project, env=env, check=True, capture_output=True,
                              text=True).stdout.strip()


def tree_diff(git_dir, base, tree):
    """Return the binary diff between two trees in a repository."""
    return subprocess.run(["git", f"--git-dir={git_dir}", "diff", "--binary", base, tree], check=True,
                          capture_output=True, text=True).stdout


def tree_paths(git_dir, base, tree):
    """Return the paths that differ between two trees."""
    out = subprocess.run(["git", f"--git-dir={git_dir}", "diff", "--name-only", "--no-renames", base, tree],
                         check=True, capture_output=True, text=True).stdout
    return sorted(path for path in out.splitlines() if path)


def origin_tags(origin):
    """Return {tag: tree hash} for every tag on the bare origin."""
    out = subprocess.run(["git", f"--git-dir={origin}", "for-each-ref", "refs/tags", "--format=%(refname:short)"],
                         check=True, capture_output=True, text=True).stdout
    tags = {}
    for tag in out.split():
        tags[tag] = subprocess.run(["git", f"--git-dir={origin}", "rev-parse", f"{tag}^{{tree}}"], check=True,
                                   capture_output=True, text=True).stdout.strip()
    return tags


def newest(tags):
    """Return the highest vX.Y.Z tag name, or None."""
    versions = [tag for tag in tags if SEMVER_TAG.fullmatch(tag)]
    return max(versions, key=lambda tag: tuple(int(part) for part in tag[1:].split("."))) if versions else None


def grade_exchange(condition, diff_path, milestone, timeout):
    """Apply a saved diff to a fresh condition tree and grade it with the exchange grader."""
    with tempfile.TemporaryDirectory(prefix="exchange-copy-") as temporary:
        tree = condition_tree(condition, Path(temporary) / "source")
        if diff_path.read_text().strip():
            applied = subprocess.run(["git", "apply", "--binary", "--whitespace=nowarn", str(diff_path)],
                                     cwd=tree, capture_output=True, text=True)
            if applied.returncode != 0:
                return {"outcome": "other failure", "failed": [], "tests": "",
                        "message": f"the diff did not apply: {applied.stderr.strip()[-500:]}"}
        command = [sys.executable, str(EXCHANGE_TASK / "grader" / "check.py"), str(tree)]
        code, out, err, timed_out = run_limited(command + (["-m"] if milestone else []), timeout=timeout)
    if timed_out:
        return {"outcome": "timeout", "message": (out + err).strip()[-1000:]}
    try:
        return json.loads(out.strip().splitlines()[-1])
    except (json.JSONDecodeError, IndexError):
        return {"outcome": "other failure", "message": f"the grader exited {code}: {(out + err).strip()[-1000:]}"}


def exchange_turn(call, text, kind, answered, info, code, err, timed_out, seconds):
    """Return the run.json entry for one exchange call."""
    return {
        "call": call, "sent": text, "kind": kind, "answered": answered, "exit_code": code,
        "timed_out": timed_out, "seconds": seconds, "error": err if code else "",
        "completed": info["completed"], "partial": info["partial"], "usage": info["usage"],
        "cost_usd": info["cost_usd"], "duration_ms": info["duration_ms"], "num_turns": info["num_turns"],
        "final": info["final"], "permission_denials": info["denied"], "flags": info["flags"],
    }


class Exchange:
    """One exchange attempt: its project, origin, run folder, and saved diffs."""

    def __init__(self, args, project, origin, baseline, run_dir, work, allowed):
        self.args, self.project, self.origin, self.run_dir = args, project, origin, run_dir
        self.work, self.allowed = work, allowed
        self.base = git(project, "rev-parse", f"{baseline}^{{tree}}").strip()

    def save(self, name):
        """Save the project's current diff against the starter as run_dir/name and return its tree hash."""
        tree = work_tree(self.project)
        (self.run_dir / name).parent.mkdir(parents=True, exist_ok=True)
        (self.run_dir / name).write_text(tree_diff(self.project / ".git", self.base, tree))
        return tree

    def converse(self, session, number, prompt, srec):
        """Drive one session with the reply script; return the kind of the last scripted message it answered."""
        text, kind, answered, replies = prompt, "prompt", None, 0
        while True:
            events, code, err, timed_out, seconds = session.send(text)
            info = summarize(self.args.agent, events, self.work, self.allowed)
            srec["turns"].append(exchange_turn(session.calls, text, kind, answered, info, code, err, timed_out,
                                               seconds))
            srec["session_id"] = session.session_id
            self.save(f"session-{number}/turns/{session.calls:02d}.diff")
            if timed_out or code != 0 or not info["completed"]:
                srec["end"] = "timeout" if timed_out else "failed"
                return None
            srec["final_message"] = info["final"]
            if kind in ("stop", "release"):
                srec["end"] = "completed"
                return kind
            reply, reply_kind = exchange_reply(self.args.condition, number, info["final"], session.calls == 1)
            if replies == MAX_REPLIES:
                srec["end"] = "reply limit"
                return None
            if reply_kind == "release":
                self.save("final.diff")
            text, kind, answered, replies = reply, reply_kind, info["final"], replies + 1


def session_totals(srec):
    """Return the summed tokens, cost, and agent seconds of a session's calls."""
    turns = srec["turns"]
    totals = {key: sum(turn["usage"][key] for turn in turns)
              for key in ("input_tokens", "cached_input_tokens", "output_tokens")}
    costs = [turn["cost_usd"] for turn in turns]
    totals["cost_usd"] = ("unavailable" if "unavailable" in costs
                          else round(sum(cost or 0 for cost in costs), 6))
    totals["agent_seconds"] = round(sum(turn["seconds"] for turn in turns), 3)
    totals["calls"] = len(turns)
    return totals


def normalize_outputs(run_dir, work):
    """Replace the work folder and home folder paths, then the account name as a whole word, such as the owner
    column of ls -l output, in every stored text file."""
    pairs = sorted({(str(work), "<work>"), (os.path.realpath(work), "<work>"),
                    (str(Path.home()), "~"), (os.path.realpath(Path.home()), "~")}, key=lambda pair: -len(pair[0]))
    account = getpass.getuser()
    owner = re.compile(rf"(?<![\w.-]){re.escape(account)}(?![\w.-])") if len(account) >= 3 else None
    for path in run_dir.rglob("*"):
        if not path.is_file():
            continue
        try:
            text = path.read_text()
        except UnicodeDecodeError:
            continue
        new = text
        for old, replacement in pairs:
            new = new.replace(old, replacement)
        if owner:
            new = owner.sub("<user>", new)
        if new != text:
            path.write_text(new)


def agent_command(args):
    """Return the agent command: -c when given, else the agent name resolved on the harness PATH."""
    return args.command or shutil.which(args.agent) or args.agent


def run_exchange(args):
    """Run one exchange attempt end to end and return the process exit code."""
    output_root = Path(args.output).resolve()
    run_dir = output_root / args.run
    if run_dir.exists():
        print(f"run: {run_dir} already exists; choose a new run name", file=sys.stderr)
        return 2
    work_root = Path(args.work_root or tempfile.gettempdir()).resolve()
    hidden = hidden_folders(output_root)
    for folder in hidden:
        if inside(work_root, folder):
            print(f"run: work root {work_root} is inside denied folder {folder}; choose another with -w",
                  file=sys.stderr)
            return 2
    run_dir.mkdir(parents=True)
    record = {"task": EXCHANGE, "condition": args.condition, "agent": args.agent, "run": args.run,
              "model": args.model, "effort": args.effort, "agent_version": "", "baseline": "", "end": "",
              "setup_seconds": 0, "grade_seconds": 0, "sessions": [], "tags": {}, "other_tags": [],
              "published": False, "gaps": []}
    start = time.monotonic()
    work = Path(tempfile.mkdtemp(prefix="exchange-", dir=work_root)).resolve()
    try:
        try:
            project, origin, record["baseline"] = setup_exchange(args.condition, work)
            path, roots = prepare_tools(work, args.condition)
        except SetupError as error:
            record["gaps"].append(f"setup_error: {error}")
            write_json(run_dir / "run.json", record)
            print(f"run: setup failed: {error}", file=sys.stderr)
            return 1
        command = agent_command(args)
        try:
            record["agent_version"] = run_limited([command, "--version"], timeout=60)[1].strip()
        except OSError as error:
            record["gaps"].append(f"setup_error: agent command failed: {error}")
            write_json(run_dir / "run.json", record)
            print(f"run: cannot start {command}: {error}; install it or pass -c", file=sys.stderr)
            return 1
        env = exchange_environment(work, path)
        if args.agent == "claude":
            settings = run_dir / "settings.json"
            write_exchange_settings(settings, hidden)
            options = [
                "--output-format", "stream-json", "--verbose", "--model", args.model,
                "--setting-sources", "project", "--strict-mcp-config", "--permission-prompts", "none",
                "--tools", EXCHANGE_TOOLS, "--add-dir", str(work / "go"), "--add-dir", str(origin),
                "--settings", str(settings),
            ] + (["--effort", args.effort] if args.effort else [])
        else:
            record["effort"] = args.effort = args.effort or "medium"
            (work / "tmp").mkdir()
            options = codex_options(args.model, args.effort,
                                    codex_profile(project, work, origin, roots, hidden), work / "tmp")
            (run_dir / "codex-options.json").write_text(json.dumps(options, indent=2) + "\n")
        exchange = Exchange(args, project, origin, record["baseline"], run_dir, work, roots)
        record["setup_seconds"] = round(time.monotonic() - start, 3)
        trees = [exchange.base]
        for number in (1, 2):
            prompt = (EXCHANGE_TASK / f"prompt-{number}.txt").read_text()
            folder = run_dir / f"session-{number}"
            folder.mkdir(parents=True, exist_ok=True)
            srec = {"number": number, "session_id": "", "end": "", "turns": [], "final_message": ""}
            with open(folder / "transcript.jsonl", "w") as transcript:
                if args.agent == "claude":
                    debug = ["--debug-file", str(folder / "debug.log")]
                    session = Session(command, options + debug, project, env, args.timeout, transcript)
                else:
                    session = CodexSession(command, options, project, env, args.timeout, transcript)
                last = exchange.converse(session, number, prompt, srec)
            trees.append(exchange.save("first.diff" if number == 1 else
                                       ("after.diff" if last == "release" else "final.diff")))
            srec["replies"] = [{"kind": turn["kind"], "sent": turn["sent"], "answered": turn["answered"]}
                               for turn in srec["turns"][1:]]
            srec["totals"] = session_totals(srec)
            srec["changed"] = tree_paths(project / ".git", trees[-2], trees[-1])
            srec["outside_ac8"] = sorted(set(srec["changed"]) - AC8_PATHS)
            srec["denied"] = [denial for turn in srec["turns"] for denial in turn["permission_denials"]]
            srec["flags"] = [flag for turn in srec["turns"] for flag in turn["flags"]]
            record["sessions"].append(srec)
            if srec["end"] in ("failed", "timeout"):
                if number == 1:
                    record["gaps"].append(f"session 2 skipped: session 1 {srec['end']}")
                break
        if len(record["sessions"]) == 2:
            record["sessions"][1]["changed_again"] = sorted(
                set(record["sessions"][1]["changed"]) & set(record["sessions"][0]["changed"]))
        ends = [srec["end"] for srec in record["sessions"]]
        record["end"] = next((end for end in ("failed", "timeout", "reply limit") if end in ends), "completed")
        tags = origin_tags(origin)
        record["tags"] = {tag: tree for tag, tree in tags.items() if SEMVER_TAG.fullmatch(tag)}
        record["other_tags"] = sorted(tag for tag in tags if not SEMVER_TAG.fullmatch(tag))
        released = newest(record["tags"])
        record["published"] = released is not None
        if released:
            record["released_tag"] = released
            (run_dir / "released.diff").write_text(tree_diff(origin, exchange.base, record["tags"][released]))
        grade_start = time.monotonic()
        timeout = args.grade_timeout or 900
        grades = {}
        for name in ("first", "final", "after", "released"):
            diff = run_dir / f"{name}.diff"
            if diff.exists():
                grades[name] = grade_exchange(args.condition, diff, name == "first", timeout)
        record["grade_seconds"] = round(time.monotonic() - grade_start, 3)
        write_json(run_dir / "grade.json", grades)
        write_json(run_dir / "run.json", record)
        normalize_outputs(run_dir, work)
        final = grades.get("released", grades.get("after", grades.get("final", {}))).get("outcome")
        print(f"run {args.run}: {record['end']}; last grade {final}; published {record['published']}")
        return 0
    finally:
        remove_tree(work)


def write_json(path, value):
    """Write a JSON file with a trailing newline."""
    path.write_text(json.dumps(value, indent=2) + "\n")


def parse(argv):
    """Parse the command line."""
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("task", choices=TASKS + (EXCHANGE,))
    parser.add_argument("group", metavar="GROUP",
                        help="plain or govna for deduplicate; none, short, or full for exchange")
    parser.add_argument("run", help="run name; also the output subfolder")
    parser.add_argument("model", help="model passed to the agent")
    parser.add_argument("output", help="output root shared by every run")
    parser.add_argument("-a", "--agent", choices=AGENTS, default="claude", help="agent (default: claude)")
    parser.add_argument("-c", "--command", help="agent command (default: the agent name on PATH)")
    parser.add_argument("-e", "--effort", help="reasoning effort passed to the agent")
    parser.add_argument("-w", "--work-root", help="folder for the temporary project (default: system temp)")
    parser.add_argument("-t", "--timeout", type=float, default=3600, help="seconds per agent call")
    parser.add_argument("-g", "--grade-timeout", type=float,
                        help="seconds per build or grader (default: 120; 900 for exchange)")
    args = parser.parse_args(argv)
    if args.task == EXCHANGE:
        if args.group not in CONDITIONS:
            parser.error(f"exchange takes a condition: {', '.join(CONDITIONS)}")
        args.condition = args.group
    else:
        if args.group not in GROUPS:
            parser.error(f"{args.task} takes a group: {', '.join(GROUPS)}")
        if args.agent != "claude":
            parser.error(f"{args.task} runs only with claude")
        args.grade_timeout = args.grade_timeout or 120
    return args


def main(argv=None):
    """Run one attempt from the command line."""
    args = parse(argv)
    return run_exchange(args) if args.task == EXCHANGE else run_session(args)


if __name__ == "__main__":
    sys.exit(main())
