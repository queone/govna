#!/usr/bin/env python3
"""Stand in for the claude command in harness tests: check arguments, play scripted turns, and log each call.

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
    """Check required options, one session flag, and the same session and options as the first call."""
    if args[:1] != ["-p"]:
        fail("expected -p first")
    for sequence in REQUIRED:
        if not contains(args, sequence):
            fail(f"missing {' '.join(sequence)}")
    for name in ("--model", "--settings", "--debug-file", "--add-dir"):
        if name not in args:
            fail(f"missing {name}")
    flag, session = args[-2:]
    if not previous:
        if flag != "--session-id":
            fail("first call must use --session-id")
        return
    first = previous[0]["argv"]
    if flag != "--resume" or session != first[-1]:
        fail("later calls must resume the first session")
    if args[:-2] != first[:-2]:
        fail("later calls must repeat the first call's options")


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


def main():
    """Handle --version, or check, log, and play one call."""
    args = sys.argv[1:]
    if args == ["--version"]:
        print("0.0.0 (fake agent)")
        return
    plan = json.loads(Path(os.environ["FAKE_AGENT_PLAN"]).read_text())
    log = Path(plan["log"])
    previous = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
    check(args, previous)
    with log.open("a") as handle:
        handle.write(json.dumps({"argv": args, "stdin": sys.stdin.read(), "cwd": os.getcwd()}) + "\n")
    emit({"type": "system", "subtype": "init", "session_id": args[-1]})
    calls = plan["calls"]
    play(calls[len(previous)] if len(previous) < len(calls) else [{"text": "Done."}], args[-1])


if __name__ == "__main__":
    main()
