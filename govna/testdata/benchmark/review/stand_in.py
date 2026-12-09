#!/usr/bin/env python3
"""Stand in for claude or codex in bench tests: log each call and print scripted output.

STAND_IN names a JSON file: {"log": PATH, "mode": MODE, "answer": TEXT, "pid_file": PATH}.
Each call logs its arguments, folder, stdin, settings file, and the folder's entries.
The first argument is the agent name. Modes:
  ok         print a completed result with the answer
  error      Claude: is_error true with subtype success; Codex: turn.failed
  commands   Codex: run one command inside the tree and one outside it
  sleep      start a child that sleeps, record its PID, then sleep
"""

import json
import os
import subprocess
import sys
import time
from pathlib import Path


def main():
    """Log the call and play the configured mode."""
    agent, args = sys.argv[1], sys.argv[2:]
    if args == ["--version"]:
        print(f"{agent} 0.0.0 (stand-in)")
        return
    plan = json.loads(Path(os.environ["STAND_IN"]).read_text())
    settings = json.loads(Path(args[args.index("--settings") + 1]).read_text()) if "--settings" in args else None
    cwd = Path.cwd()
    listing = sorted(path.relative_to(cwd).as_posix() for path in cwd.glob("*/*" if (cwd / "source").is_dir() else "*"))
    with open(plan["log"], "a") as handle:
        handle.write(json.dumps({"agent": agent, "argv": args, "cwd": os.getcwd(), "stdin": sys.stdin.read(),
                                 "memory_off": os.environ.get("CLAUDE_CODE_DISABLE_AUTO_MEMORY"),
                                 "settings": settings, "listing": listing,
                                 "top": sorted(path.name for path in cwd.iterdir())}) + "\n")
    mode, answer = plan["mode"], plan.get("answer", "No issues.")
    if mode == "sleep":
        child = subprocess.Popen(["sleep", "60"])
        Path(plan["pid_file"]).write_text(str(child.pid))
        time.sleep(60)
        return
    if agent == "claude":
        failed = mode == "error"
        print(json.dumps({"type": "result", "subtype": "success", "is_error": failed,
                          "result": "Credit limit reached" if failed else answer, "num_turns": 3,
                          "total_cost_usd": 0.25, "usage": {"input_tokens": 100, "cache_read_input_tokens": 40,
                                                            "output_tokens": 20},
                          "modelUsage": {"stand-in-model": {}}}))
        return
    events = [{"type": "thread.started"}, {"type": "turn.started"}]
    if mode == "commands":
        events += [
            {"type": "item.completed", "item": {"type": "command_execution",
                                                "command": "/bin/sh -lc 'cat govna/roles.md'"}},
            {"type": "item.completed", "item": {"type": "command_execution",
                                                "command": "/bin/sh -lc 'cat /etc/hosts'"}},
        ]
    if mode == "error":
        events.append({"type": "turn.failed", "error": {"message": "usage limit"}})
    else:
        events += [{"type": "item.completed", "item": {"type": "agent_message", "text": answer}},
                   {"type": "turn.completed", "usage": {"input_tokens": 200, "cached_input_tokens": 50,
                                                        "output_tokens": 30}}]
    for event in events:
        print(json.dumps(event))


if __name__ == "__main__":
    main()
