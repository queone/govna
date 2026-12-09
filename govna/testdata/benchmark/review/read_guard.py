#!/usr/bin/env python3
"""Claude PreToolUse hook: allow Read, Grep, and Glob only inside one folder.

Usage: read_guard.py ALLOWED_FOLDER, with the tool call as JSON on stdin.
Exit 0 allows the call. Exit 2 blocks it and names the path on stderr.
Any error blocks the call, so the guard fails closed.
"""

import json
import os
import sys

WILDCARDS = "*?[{"


def static_prefix(pattern):
    """Return the part of a glob pattern before its first wildcard, cut back to a whole path segment."""
    cut = min((pattern.index(char) for char in WILDCARDS if char in pattern), default=len(pattern))
    head = pattern[:cut]
    return head if cut == len(pattern) else head[: head.rfind("/") + 1]


def inside(path, root):
    """Report whether path resolves to root or a place below it, with symbolic links followed."""
    resolved = os.path.realpath(path)
    return resolved == root or resolved.startswith(root + os.sep)


def blocked(call, root):
    """Return the first path or pattern in a tool call that leaves root, or None."""
    data = call.get("tool_input") or {}
    base = os.path.realpath(os.path.join(call.get("cwd") or root, os.path.expanduser(data.get("path") or ".")))
    for key in ("file_path", "path"):
        value = data.get(key)
        if value is not None and not inside(os.path.join(call.get("cwd") or root, os.path.expanduser(value)), root):
            return value
    for key in ("pattern", "glob") if call.get("tool_name") == "Glob" else ("glob",):
        value = data.get(key)
        if not value:
            continue
        expanded = os.path.expanduser(value)
        if ".." in expanded.split("/"):
            return value
        if not inside(os.path.join(base, static_prefix(expanded)), root):
            return value
    return None


def main():
    """Read the tool call and allow or block it."""
    try:
        root = os.path.realpath(sys.argv[1])
        call = json.load(sys.stdin)
        found = blocked(call, root)
    except Exception as error:  # noqa: BLE001 - any failure must block the call
        print(f"read guard failed ({error}); the call is blocked", file=sys.stderr)
        return 2
    if found is not None:
        print(f"blocked: {found} is outside the folder this session may read", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
