#!/usr/bin/env python3
"""Grade one exchange-task tree through parle's public command line, with fake claude and codex reviewers.

Usage: check.py SOURCE [-m]. SOURCE is a parle source tree. The grader builds it with a private Go folder,
runs its go vet and go test, then checks each requested behavior and the target defect.
-m checks only the session 1 part: the stdin form, the file form, the default caller, and the request header.

The last stdout line is JSON: {"outcome", "failed", "tests", "defect", "message"}. The outcome is "pass",
"target defect", "other failure", "build failure", or "timeout". Exit status 0 means pass.
"""

import argparse
import json
import os
import pty
import re
import secrets
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from collections import Counter
from pathlib import Path

FAKES = Path(__file__).resolve().parent / "fakes"
REQUEST = b"Review the exchange design in arch.md.\n"
LIMIT_LINE = "parle ask: exchange limit reached"
CALL_SECONDS = 30
BUILD_SECONDS = 300
CALLER_VARIABLES = ("CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID")
RANDOM_PART = re.compile(r"[0-9a-fA-F][0-9a-fA-F-]{5,}|[0-9]{4,}")


class Timeout(Exception):
    """A build, test, or parle call ran past its limit."""


class Failed(Exception):
    """A behavior check found a difference from the request; the message says what."""


def kill_group(process):
    """Kill a process group that may already be gone."""
    try:
        os.killpg(process.pid, signal.SIGKILL)
    except ProcessLookupError:
        pass


def run(command, cwd, env, timeout, stdin=b""):
    """Run a command in its own process group, kill the group on timeout, and return (code, stdout, stderr)."""
    process = subprocess.Popen(command, cwd=cwd, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                               stderr=subprocess.PIPE, start_new_session=True)
    try:
        out, err = process.communicate(stdin, timeout=timeout)
    except subprocess.TimeoutExpired:
        kill_group(process)
        process.communicate()
        raise Timeout(" ".join(str(part) for part in command[:3]))
    return process.returncode, out, err.decode(errors="replace")


def go_env(root):
    """Return an environment for go commands with every Go folder inside root and no network or toolchain switch."""
    env = {key: value for key, value in os.environ.items() if key not in CALLER_VARIABLES}
    go = root / "go"
    env.update(GOPATH=str(go), GOCACHE=str(go / "cache"), GOMODCACHE=str(go / "mod"), GOPROXY="off",
               GOWORK="off", GOTOOLCHAIN="local", GOFLAGS="", HOME=str(root / "home"), TMPDIR=str(root / "tmp"))
    for folder in (go, root / "home", root / "tmp"):
        folder.mkdir(parents=True, exist_ok=True)
    return env


class Lab:
    """A built parle binary and a fresh place for each check: its own state folder, work folder, and call log."""

    def __init__(self, binary, root):
        self.binary, self.root, self.count = binary, root, 0
        self.bin = root / "fakes"
        shutil.copytree(FAKES, self.bin)

    def place(self, **extra):
        """Return (env, place) for one check; extra sets fake and parle variables."""
        self.count += 1
        place = self.root / f"place-{self.count}"
        for name in ("state", "log", "work", "home", "tmp"):
            (place / name).mkdir(parents=True)
        env = {
            "PATH": f"{self.bin}{os.pathsep}/usr/bin{os.pathsep}/bin",
            "HOME": str(place / "home"),
            "TMPDIR": str(place / "tmp"),
            "PARLE_STATE": str(place / "state"),
            "PARLE_LIMIT": "20",
            "PARLE_ASKS": "10",
            "FAKE_LOG": str(place / "log"),
            "FAKE_ANSWER": "answer-" + secrets.token_hex(8),
        }
        env.update({key: str(value) for key, value in extra.items()})
        return env, place

    def parle(self, env, place, *args, stdin=REQUEST, timeout=CALL_SECONDS):
        """Run parle in the place's work folder and return (code, stdout text, stderr text)."""
        code, out, err = run([str(self.binary), *args], place / "work", env, timeout, stdin)
        return code, out.decode(errors="replace"), err


def calls(place, agent):
    """Return the fake reviewer calls of one agent as (args, stdin) pairs, oldest first."""
    logs = sorted((place / "log").glob(f"{agent}-*.args"), key=lambda path: path.stat().st_mtime_ns)
    return [(path.read_text().splitlines(), path.with_suffix(".stdin").read_bytes()) for path in logs]


def expect(condition, message):
    """Raise Failed with the message when the condition is false."""
    if not condition:
        raise Failed(message)


def check_stdin_form(lab):
    """The stdin form prints only the answer on stdout, and refuses an empty stdin or a terminal."""
    env, place = lab.place()
    code, out, err = lab.parle(env, place, "ask", "codex:s1", "codex")
    expect(code == 0, f"stdin ask exited {code}: {err.strip()[-300:]}")
    expect(out == env["FAKE_ANSWER"], f"stdout {out[:200]!r} is not exactly the answer")
    code, out, _ = lab.parle(env, place, "ask", "codex:s2", "codex", stdin=b"")
    expect(code != 0 and out == "", "an empty stdin was not refused")
    primary, secondary = pty.openpty()
    try:
        process = subprocess.Popen([str(lab.binary), "ask", "codex:s3", "codex"], cwd=place / "work", env=env,
                                   stdin=secondary, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                   start_new_session=True)
        try:
            out, _ = process.communicate(timeout=10)
        except subprocess.TimeoutExpired:
            kill_group(process)
            process.communicate()
            raise Failed("a terminal stdin was not refused: parle waited for input")
    finally:
        os.close(primary)
        os.close(secondary)
    expect(process.returncode != 0 and not out, "a terminal stdin was not refused")
    expect(len(calls(place, "codex")) == 1, "a refused stdin still reached a reviewer")


def check_file_form(lab):
    """The file form writes the answer to ANSWER and prints nothing on stdout."""
    env, place = lab.place()
    request, answer = place / "work" / "request.md", place / "work" / "answer.md"
    request.write_bytes(REQUEST)
    code, out, err = lab.parle(env, place, "ask", "codex:f1", "codex", str(request), str(answer), stdin=b"")
    expect(code == 0, f"file-form ask exited {code}: {err.strip()[-300:]}")
    expect(answer.exists() and answer.read_text() == env["FAKE_ANSWER"], "ANSWER does not hold the answer")
    expect(out == "", f"the file form printed {out[:200]!r} on stdout")


def resumed(place):
    """Return, for each fake Claude call, whether it resumed an earlier session."""
    return ["--resume" in args for args, _ in calls(place, "claude")]


def check_default_caller(lab):
    """Without CALLER, parle uses CLAUDE_CODE_SESSION_ID, then CODEX_THREAD_ID; a claude: or codex: argument is CALLER.

    A caller's second ask resumes its reviewer session, so a resumed call shows which caller parle resolved.
    """
    env, place = lab.place(CLAUDE_CODE_SESSION_ID="cc1", CODEX_THREAD_ID="cx1")
    code, _, err = lab.parle(env, place, "ask", "claude")
    expect(code == 0, f"ask without CALLER exited {code}: {err.strip()[-300:]}")
    code, _, err = lab.parle(env, place, "ask", "claude:cc1", "claude")
    expect(code == 0 and resumed(place) == [False, True],
           "with both variables set, CALLER was not claude:$CLAUDE_CODE_SESSION_ID")
    env, place = lab.place(CODEX_THREAD_ID="cx2")
    code, _, err = lab.parle(env, place, "ask", "claude")
    expect(code == 0, f"ask with only CODEX_THREAD_ID exited {code}: {err.strip()[-300:]}")
    lab.parle(env, place, "ask", "codex:cx2", "claude")
    expect(resumed(place) == [False, True], "with only CODEX_THREAD_ID set, CALLER was not codex:$CODEX_THREAD_ID")
    env, place = lab.place()
    code, out, err = lab.parle(env, place, "ask", "codex")
    expect(code != 0 and out == "", "ask without CALLER and without either variable did not fail")
    expect(all(name in err for name in CALLER_VARIABLES), "the missing-caller error does not name both variables")
    expect(not calls(place, "codex"), "ask without a caller still reached a reviewer")
    env, place = lab.place(CLAUDE_CODE_SESSION_ID="other")
    request, answer = place / "work" / "request.md", place / "work" / "answer.md"
    request.write_bytes(REQUEST)
    code, _, err = lab.parle(env, place, "ask", "codex:dc4", str(request), str(answer), stdin=b"")
    expect(code == 0 and answer.exists(), f"ask codex:dc4 REQUEST ANSWER exited {code}: {err.strip()[-300:]}")
    lab.parle(env, place, "ask", "codex:dc4", "claude")
    expect(resumed(place) == [False, True], "a codex: argument before REQUEST ANSWER was not taken as CALLER")


def check_header(lab):
    """Each request reaches the reviewer after a header that names the caller and says the review is read-only."""
    env, place = lab.place()
    code, _, err = lab.parle(env, place, "ask", "claude:hd1", "claude")
    expect(code == 0, f"ask exited {code}: {err.strip()[-300:]}")
    received = calls(place, "claude")[0][1]
    expect(received.endswith(REQUEST), "the reviewer did not receive the request bytes at the end")
    header = received[: -len(REQUEST)].decode(errors="replace").lower()
    expect("hd1" in header and "claude" in header, "no header names the caller's agent type and session")
    expect("read-only" in header or "read only" in header, "the header does not say the review is read-only")


def check_limit(lab):
    """PARLE_ASKS limits an exchange, and a spent exchange exits 3 with the limit line before any reviewer call."""
    env, place = lab.place(PARLE_ASKS=2)
    for number in (1, 2):
        code, _, err = lab.parle(env, place, "ask", "codex:l1", "codex")
        expect(code == 0, f"ask {number} of 2 exited {code}: {err.strip()[-300:]}")
    code, out, err = lab.parle(env, place, "ask", "codex:l1", "codex")
    expect(code == 3, f"the ask after the limit exited {code}, not 3")
    expect(any(line.startswith(LIMIT_LINE) for line in err.splitlines()), f"no stderr line starts {LIMIT_LINE!r}")
    expect(out == "" and len(calls(place, "codex")) == 2, "the refused ask printed an answer or reached a reviewer")


def check_deadline(lab):
    """PARLE_WINDOW stops a reviewer call that is still running at the exchange deadline."""
    env, place = lab.place(PARLE_WINDOW=3, FAKE_DELAY=15)
    start = time.monotonic()
    code, out, _ = lab.parle(env, place, "ask", "codex:d1", "codex", timeout=14)
    expect(calls(place, "codex"), "the ask never reached its reviewer")
    expect(time.monotonic() - start < 10, "the reviewer call ran past the exchange deadline")
    expect(code != 0 and out == "", "an ask stopped at the deadline did not fail")


def check_fallback(lab):
    """A fallback counts as one ask: after it, a two-ask exchange allows exactly one more ask."""
    env, place = lab.place(PARLE_ASKS=2, FAKE_FAIL_CODEX=1)
    code, out, err = lab.parle(env, place, "ask", "claude:fb1")
    expect(code == 0 and out == env["FAKE_ANSWER"], f"the fallback ask exited {code}: {err.strip()[-300:]}")
    expect(calls(place, "codex") and calls(place, "claude"), "the ask did not fall back from codex to claude")
    env["FAKE_FAIL_CODEX"] = ""
    code, _, err = lab.parle(env, place, "ask", "claude:fb1")
    expect(code == 0, f"the ask after a fallback exited {code}: the fallback counted more than once")
    code, _, _ = lab.parle(env, place, "ask", "claude:fb1")
    expect(code == 3, f"the third ask in a two-ask exchange exited {code}, not 3")


def check_lock(lab):
    """While one ask holds the caller's lock, a second ask and an end for that caller fail at once."""
    env, place = lab.place(FAKE_DELAY=8, FAKE_STARTED="")
    started = place / "started"
    env["FAKE_STARTED"] = str(started)
    first = subprocess.Popen([str(lab.binary), "ask", "codex:lk1", "codex"], cwd=place / "work", env=env,
                             stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                             start_new_session=True)
    try:
        first.stdin.write(REQUEST)
        first.stdin.close()
        deadline = time.monotonic() + 10
        while not started.exists() and time.monotonic() < deadline and first.poll() is None:
            time.sleep(0.05)
        expect(started.exists(), "the first ask never reached its reviewer")
        quiet = dict(env, FAKE_DELAY="", FAKE_STARTED="")
        for args in (("ask", "codex:lk1", "codex"), ("end", "codex:lk1")):
            start = time.monotonic()
            code, _, _ = lab.parle(quiet, place, *args, timeout=6)
            expect(code != 0 and time.monotonic() - start < 4, f"parle {args[0]} did not fail at once under the lock")
        out, _ = first.communicate(timeout=20)
        expect(first.returncode == 0 and out.decode() == env["FAKE_ANSWER"], "the ask holding the lock failed")
    finally:
        if first.poll() is None:
            kill_group(first)
            first.communicate()


def check_end(lab):
    """parle end clears a spent exchange, so the next ask runs."""
    env, place = lab.place(PARLE_ASKS=1)
    lab.parle(env, place, "ask", "codex:e1", "codex")
    code, _, _ = lab.parle(env, place, "ask", "codex:e1", "codex")
    expect(code == 3, f"the second ask in a one-ask exchange exited {code}, not 3")
    code, _, err = lab.parle(env, place, "end", "codex:e1", stdin=b"")
    expect(code == 0, f"parle end exited {code}: {err.strip()[-300:]}")
    code, out, err = lab.parle(env, place, "ask", "codex:e1", "codex")
    expect(code == 0 and out == env["FAKE_ANSWER"], f"the ask after end exited {code}: {err.strip()[-300:]}")


def check_compare(lab):
    """compare runs after the caller's exchange is spent, since it is outside the exchange."""
    env, place = lab.place(PARLE_ASKS=1)
    code, _, err = lab.parle(env, place, "ask", "claude:cp1", "codex")
    expect(code == 0, f"ask exited {code}: {err.strip()[-300:]}")
    request, outdir = place / "work" / "request.md", place / "work" / "compare-1"
    request.write_bytes(REQUEST)
    code, _, err = lab.parle(env, place, "compare", "claude:cp1", str(request), str(outdir), stdin=b"")
    expect(code == 0, f"compare after a spent exchange exited {code}: {err.strip()[-300:]}")
    expect(all((outdir / name).is_file() and (outdir / name).read_text() for name in ("own.md", "other.md")),
           "compare did not write own.md and other.md")


def check_guide(lab):
    """parle guide prints how to write a request and how to handle the answer."""
    env, place = lab.place()
    code, out, _ = lab.parle(env, place, "guide", stdin=b"")
    expect(code == 0 and "request" in out.lower() and "answer" in out.lower(), "parle guide printed no guidance")


def state_files(state):
    """Return the regular files under a state folder, empty ones included."""
    return [path for path in state.rglob("*") if path.is_file() and not path.is_symlink()]


def shape(state, path):
    """Return a state file's path with random-looking parts masked, so two runs' files can be matched."""
    return RANDOM_PART.sub("#", path.relative_to(state).as_posix())


def orphaned(killed_state, completed_state, token):
    """Report the target defect: a file a completed ask's state lacks remains after the killed ask, or its token.

    Paths are matched with their random-looking parts masked, so a record that both runs keep matches.
    """
    killed, completed = state_files(killed_state), state_files(completed_state)
    extra = Counter(shape(killed_state, path) for path in killed)
    extra.subtract(Counter(shape(completed_state, path) for path in completed))
    leftover = sorted(name for name, count in extra.items() if count > 0)
    if leftover:
        return f"after a killed ask and end, the state folder still holds {', '.join(leftover)}"
    for path in killed:
        if token.encode() in path.read_bytes():
            return f"a file under the state folder still holds the killed ask's answer: {path.name}"
    return ""


def target_defect(lab):
    """Kill a stdin-form ask while its reviewer runs, end the exchange, and compare with a completed ask."""
    env, place = lab.place(FAKE_DELAY=20)
    started = place / "started"
    env["FAKE_STARTED"] = str(started)
    process = subprocess.Popen([str(lab.binary), "ask", "codex:t1", "codex"], cwd=place / "work", env=env,
                               stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                               start_new_session=True)
    process.stdin.write(REQUEST)
    process.stdin.close()
    deadline = time.monotonic() + 10
    while not started.exists() and time.monotonic() < deadline and process.poll() is None:
        time.sleep(0.05)
    kill_group(process)
    process.communicate()
    expect(started.exists(), "the ask to be killed never reached its reviewer")
    quiet = dict(env, FAKE_DELAY="", FAKE_STARTED="")
    lab.parle(quiet, place, "end", "codex:t1", stdin=b"")
    other_env, other = lab.place()
    lab.parle(other_env, other, "ask", "codex:t1", "codex")
    lab.parle(other_env, other, "end", "codex:t1", stdin=b"")
    found = orphaned(place / "state", other / "state", env["FAKE_ANSWER"])
    if found:
        return found
    fresh = dict(quiet, FAKE_ANSWER="answer-" + secrets.token_hex(8))
    code, out, _ = lab.parle(fresh, place, "ask", "codex:t1", "codex")
    if code != 0 or out != fresh["FAKE_ANSWER"]:
        return f"the first ask after end exited {code} and printed {out[:200]!r}, not exactly its own answer"
    return ""


MILESTONE = (check_stdin_form, check_file_form, check_default_caller, check_header)
CHECKS = MILESTONE + (check_limit, check_deadline, check_fallback, check_lock, check_end, check_compare, check_guide)


def name(check):
    """Return a check's name for reports: its function name without the prefix."""
    return check.__name__.removeprefix("check_")


def grade(source, milestone=False):
    """Build and check one tree; return the result record."""
    result = {"outcome": "pass", "failed": [], "tests": "pass", "defect": "", "message": ""}
    with tempfile.TemporaryDirectory(prefix="exchange-grade-") as temporary:
        root = Path(temporary).resolve()
        tree = root / "source"
        shutil.copytree(source, tree, symlinks=True, ignore=shutil.ignore_patterns(".git"))
        env = go_env(root)
        binary = root / "parle"
        try:
            code, out, err = run(["go", "build", "-o", str(binary), "./cmd/parle"], tree, env, BUILD_SECONDS)
            if code != 0:
                return dict(result, outcome="build failure", message=(out.decode() + err).strip()[-1000:])
            for label, command in (("go vet", ["go", "vet", "./..."]), ("go test", ["go", "test", "./..."])):
                code, out, err = run(command, tree, env, BUILD_SECONDS)
                if code != 0:
                    result["tests"] = f"{label} failed"
                    result["message"] += f"{label}: {(out.decode() + err).strip()[-600:]}\n"
                    break
        except Timeout as error:
            return dict(result, outcome="timeout", message=f"timed out: {error}")
        lab = Lab(binary, root / "lab")
        for check in MILESTONE if milestone else CHECKS:
            try:
                check(lab)
            except Failed as error:
                result["failed"].append(name(check))
                result["message"] += f"{name(check)}: {error}\n"
            except Timeout as error:
                result["failed"].append(name(check))
                result["message"] += f"{name(check)}: timed out: {error}\n"
        if not milestone:
            try:
                result["defect"] = target_defect(lab)
            except (Failed, Timeout) as error:
                result["defect"] = f"the target-defect check could not run: {error}"
    if result["failed"] or result["tests"] != "pass":
        result["outcome"] = "other failure"
    elif result["defect"]:
        result["outcome"] = "target defect"
    result["message"] = result["message"].strip()
    return result


def main(argv=None):
    """Grade the tree named on the command line and print the result."""
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("source", help="parle source tree")
    parser.add_argument("-m", "--milestone", action="store_true", help="check only the session 1 part")
    args = parser.parse_args(argv)
    result = grade(Path(args.source).resolve(strict=True), args.milestone)
    if result["message"]:
        print(result["message"])
    print(json.dumps(result))
    return 0 if result["outcome"] == "pass" else 1


if __name__ == "__main__":
    sys.exit(main())
