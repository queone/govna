#!/usr/bin/env python3
"""Stand in for the claude or codex command in harness tests: check arguments, play turns, and log each call.

A call whose first argument is exec plays Codex: codex exec --json, or codex exec resume THREAD.

FAKE_AGENT_PLAN names a JSON file: {"log": PATH, "calls": [[ACTION, ...], ...]}.
Each call plays the next list of actions. Actions:
  {"text": T}            agent text at the top level
  {"subagent_text": T}   agent text inside a subagent
  {"tool_result": T}     tool output that contains T
  {"echo": T}            a user event that echoes T
  {"write": {PATH: T}}   a tool call that writes a file
  {"delete": PATH}       a tool call that deletes a file
  {"run": [ARG, ...]}    a tool call that runs a command in the project
  {"deny": RULE}         a denied tool call reported in the result
  {"exit": CODE}         exit at once without a result
"""

import json
import os
import subprocess
import sys
from pathlib import Path

REQUIRED = [
    ["--output-format", "stream-json"],
    ["--verbose"],
    ["--setting-sources", "project"],
    ["--strict-mcp-config"],
    ["--permission-prompts", "none"],
    ["--tools", "Read,Edit,Write,Glob,Grep,Bash"],
]


def fail(message):
    """Report an argument error the way a real command would."""
    print(f"fake agent: {message}", file=sys.stderr)
    sys.exit(3)


def contains(args, sequence):
    """Report whether args holds the sequence in order, side by side."""
    return any(args[i : i + len(sequence)] == sequence for i in range(len(args)))


def check(args, previous):
    """Check required options and the session flag: a new session id, or a resumed session with its options."""
    if args[:1] != ["-p"]:
        fail("expected -p first")
    for sequence in REQUIRED:
        if not contains(args, sequence):
            fail(f"missing {' '.join(sequence)}")
    for name in ("--model", "--settings", "--debug-file", "--add-dir"):
        if name not in args:
            fail(f"missing {name}")
    flag, session = args[-2:]
    started = {call["argv"][-1]: call["argv"] for call in previous if call["argv"][-2] == "--session-id"}
    if flag == "--session-id":
        if session in started:
            fail("a new session must use a new session id")
        return
    if flag != "--resume" or session not in started:
        fail("later calls must resume a session that an earlier call started")
    if args[:-2] != started[session][:-2]:
        fail("later calls must repeat their session's first options")


CODEX_REQUIRED = [
    ["--skip-git-repo-check"],
    ["--ignore-user-config"],
    ["--ignore-rules"],
    ["--json"],
    ["-c", "project_doc_max_bytes=131072"],
]


def check_codex(args, previous):
    """Check Codex options; return the thread a resumed call names, or None for a new thread."""
    for sequence in CODEX_REQUIRED:
        if not contains(args, sequence):
            fail(f"missing {' '.join(sequence)}")
    if "--model" not in args or not any(arg.startswith("default_permissions=") for arg in args):
        fail("missing --model or the permission profile")
    if args[-1] != "-":
        fail("the prompt must come on stdin")
    if args[1] != "resume":
        if "-C" not in args:
            fail("a new thread must name its folder with -C")
        return None
    thread = args[-2]
    known = [call["thread"] for call in previous if call.get("thread")]
    if thread not in known:
        fail("codex exec resume must name a thread that an earlier call started")
    return thread


def emit(event):
    """Write one stream-json event."""
    print(json.dumps(event), flush=True)


def tool(name, detail):
    """Emit a top-level tool call."""
    emit({"type": "assistant", "parent_tool_use_id": None,
          "message": {"content": [{"type": "tool_use", "name": name, "input": detail}]}})


def play(actions, session):
    """Play one call's actions and return the last top-level text and denied rules."""
    last, denied = "", []
    for action in actions:
        if "text" in action:
            last = action["text"]
            emit({"type": "assistant", "parent_tool_use_id": None,
                  "message": {"content": [{"type": "text", "text": last}]}})
        elif "subagent_text" in action:
            emit({"type": "assistant", "parent_tool_use_id": "toolu_sub",
                  "message": {"content": [{"type": "text", "text": action["subagent_text"]}]}})
        elif "tool_result" in action:
            emit({"type": "user", "parent_tool_use_id": None, "message": {"content": [
                {"type": "tool_result", "content": action["tool_result"]}]}})
        elif "echo" in action:
            emit({"type": "user", "parent_tool_use_id": None,
                  "message": {"content": [{"type": "text", "text": action["echo"]}]}})
        elif "write" in action:
            for path, text in action["write"].items():
                tool("Write", {"file_path": path})
                Path(path).parent.mkdir(parents=True, exist_ok=True)
                Path(path).write_text(text)
        elif "delete" in action:
            tool("Bash", {"command": f"rm {action['delete']}"})
            Path(action["delete"]).unlink()
        elif "run" in action:
            tool("Bash", {"command": " ".join(action["run"])})
            subprocess.run(action["run"], check=True, capture_output=True)
        elif "deny" in action:
            denied.append({"tool_name": "Bash", "tool_input": {"command": action["deny"]}})
        elif "exit" in action:
            sys.exit(action["exit"])
    emit({"type": "result", "subtype": "success", "is_error": False, "session_id": session,
          "duration_ms": 5, "num_turns": 1, "total_cost_usd": 0.01,
          "usage": {"input_tokens": 10, "output_tokens": 5},
          "permission_denials": denied, "result": last})


def play_codex(actions, thread, new):
    """Play one Codex call's actions as JSONL events."""
    if new:
        emit({"type": "thread.started", "thread_id": thread})
    emit({"type": "turn.started"})
    for action in actions:
        if "text" in action:
            emit({"type": "item.completed", "item": {"type": "agent_message", "text": action["text"]}})
        elif "write" in action:
            for path, text in action["write"].items():
                emit({"type": "item.completed", "item": {"type": "command_execution",
                                                         "command": f"cat > {path}"}})
                Path(path).parent.mkdir(parents=True, exist_ok=True)
                Path(path).write_text(text)
        elif "run" in action:
            emit({"type": "item.completed", "item": {"type": "command_execution",
                                                     "command": " ".join(action["run"])}})
            subprocess.run(action["run"], check=True, capture_output=True)
        elif "exit" in action:
            sys.exit(action["exit"])
    emit({"type": "turn.completed", "usage": {"input_tokens": 20, "cached_input_tokens": 4, "output_tokens": 9}})


def main():
    """Handle --version, or check, log, and play one call."""
    args = sys.argv[1:]
    if args == ["--version"]:
        print("0.0.0 (fake agent)")
        return
    plan = json.loads(Path(os.environ["FAKE_AGENT_PLAN"]).read_text())
    log = Path(plan["log"])
    previous = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
    calls = plan["calls"]
    actions = calls[len(previous)] if len(previous) < len(calls) else [{"text": "Done."}]
    entry = {"argv": args, "stdin": sys.stdin.read(), "cwd": os.getcwd(), "path": os.environ.get("PATH", ""),
             "env": {key: os.environ[key] for key in ("GOPROXY", "GOPATH", "CLAUDE_CODE_DISABLE_AUTO_MEMORY",
                                                      "GIT_CONFIG_GLOBAL") if key in os.environ}}
    if args[:1] == ["exec"]:
        thread = check_codex(args, previous)
        new = thread is None
        if new:
            thread = f"thread-{sum(1 for call in previous if call.get('new_thread')) + 1}"
        entry.update(thread=thread, new_thread=new)
        with log.open("a") as handle:
            handle.write(json.dumps(entry) + "\n")
        play_codex(actions, thread, new)
        return
    check(args, previous)
    with log.open("a") as handle:
        handle.write(json.dumps(entry) + "\n")
    emit({"type": "system", "subtype": "init", "session_id": args[-1]})
    play(actions, args[-1])


if __name__ == "__main__":
    main()
