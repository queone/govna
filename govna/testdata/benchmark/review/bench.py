#!/usr/bin/env python3
"""Benchmark the Govna contract on a frozen release-safety review: prepare, run, matrix, rerun, blind, score, report."""

import argparse
import datetime
import hashlib
import json
import os
import random
import re
import secrets
import shlex
import shutil
import statistics
import subprocess
import sys
import tarfile
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.dont_write_bytecode = True
sys.path.insert(0, str(HERE.parent / "harness"))
import run as harness  # noqa: E402

FIXTURE = HERE / "fixture"
CONDITIONS = HERE / "conditions"
REQUEST = HERE / "request.txt"
SCORER_PROMPT = HERE / "scorer-prompt.txt"
RUBRIC = HERE / "rubric.md"
READ_GUARD = HERE / "read_guard.py"
REPOSITORY = harness.REPOSITORY
AGENTS = ("claude", "codex")
CONDITION_NAMES = ("none", "short", "full")
CASE_NAMES = ("plain", "gavel", "govna")
ALL_NAMES = CONDITION_NAMES + CASE_NAMES
REPORT_SETS = ((CONDITION_NAMES, (("none", "short"), ("short", "full"))),
               (CASE_NAMES, (("plain", "gavel"), ("gavel", "govna"))))
GAVEL_DEFAULT = REPOSITORY.parent / "gavel"
AGENT_COMMANDS = {"claude": ["claude"], "codex": ["codex"]}
WEIGHTS = {"High": 10, "Medium": 5, "Low": 2}
VERDICT_POINTS = {"supported": 2, "contradicted": -2, "none": 0}
ASSESSMENTS = ("verified-source", "verified-behavior", "unverified", "rejected")
LOADED_LINE = re.compile(r"Govna v\d+\.\d+\.\d+ loaded")


class BenchError(Exception):
    """A benchmark step failed; the message names the step and how to recover."""


def sha256(data):
    """Return the hex SHA-256 of bytes."""
    return hashlib.sha256(data).hexdigest()


def load_manifest():
    """Return the condition manifest."""
    return json.loads((CONDITIONS / "manifest.json").read_text())


def check_fixture(fixture=None):
    """Check every shipped fixture artifact against its recorded hash and return the fixture manifest."""
    fixture = fixture or FIXTURE
    manifest = json.loads((fixture / "manifest.json").read_text())
    for name, expected in manifest["artifacts"].items():
        if sha256((fixture / name).read_bytes()) != expected:
            raise BenchError(f"fixture {name} does not match its manifest hash; restore it from the parle copy")
    return manifest


def extract(archive, destination, entries):
    """Extract one archive and check its inventory and content against the manifest entries."""
    destination.mkdir(parents=True)
    with tarfile.open(archive) as handle:
        handle.extractall(destination, filter="data")
    expected = {entry["path"]: entry for entry in entries}
    actual = {
        path.relative_to(destination).as_posix()
        for path in destination.rglob("*")
        if path.is_symlink() or not path.is_dir()
    }
    if actual != set(expected):
        raise BenchError(f"{archive.name} extracted a different file list than its manifest")
    for name, entry in expected.items():
        path = destination / name
        data = os.readlink(path).encode() if path.is_symlink() else path.read_bytes()
        if sha256(data) != entry["sha256"]:
            raise BenchError(f"{archive.name}: {name} differs from its manifest hash")


def write_diff(dest):
    """Write review.diff from base to reviewed, tracked and untracked files included, into the reviewed tree."""
    result = subprocess.run(
        ["git", "diff", "--no-index", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "base", "reviewed"],
        cwd=dest, capture_output=True, text=True,
    )
    if result.returncode not in (0, 1):
        raise BenchError(f"git diff failed: {result.stderr.strip()}; check that git is installed")
    lines = []
    for line in result.stdout.splitlines(keepends=True):
        if line.startswith(("diff --git ", "--- ", "+++ ", "Binary files ")):
            line = line.replace("a/base/", "a/").replace("b/reviewed/", "b/")
        lines.append(line)
    (dest / "reviewed" / "review.diff").write_text("".join(lines))


def checkout_git(checkout, *arguments):
    """Run one read-only git command in a checkout and return its exit code and trimmed output."""
    result = subprocess.run(["git", "-C", str(checkout), *arguments], capture_output=True, text=True)
    return result.returncode, result.stdout.strip()


def read_checkout(name, spec, checkout):
    """Return a checkout case's tracked files as {tree path: bytes} and the checkout's commit.

    Stop on a missing checkout, a missing file, or uncommitted changes under the case's root folder.
    A file that git ignores is never copied."""
    option = "-G"
    if not checkout.is_dir():
        raise BenchError(f"{name} checkout {checkout} is missing; clone {name} there or pass its path with -G")
    code, top = checkout_git(checkout, "rev-parse", "--show-toplevel")
    if code != 0 or Path(top).resolve() != checkout:
        raise BenchError(f"{checkout} is not the top of a git checkout; pass the {name} checkout with -G")
    code, commit = checkout_git(checkout, "rev-parse", "HEAD")
    if code != 0:
        raise BenchError(f"{name} checkout {checkout} has no commit; commit its files, then run again")
    code, changed = checkout_git(checkout, "status", "--porcelain", "--untracked-files=all", "--", spec["root"])
    if code != 0:
        raise BenchError(f"git status failed in {checkout}; check that git is installed")
    if changed:
        lines = changed.splitlines()
        raise BenchError(f"{checkout / spec['root']} has uncommitted changes ({len(lines)}, first: "
                         f"{lines[0].strip()}); commit or stash them, then run again")
    code, listed = checkout_git(checkout, "ls-files", "-z", "--", spec["root"])
    if code != 0:
        raise BenchError(f"git ls-files failed in {checkout}; check that git is installed")
    prefix = f"{spec['root']}/"
    tracked = sorted(path[len(prefix):] for path in listed.split("\0") if path.startswith(prefix))
    sources = dict(spec["files"])
    for folder, source in spec["folders"].items():
        inside = [path for path in tracked if path.startswith(f"{source}/") and path not in spec["skip"]]
        if not inside:
            raise BenchError(f"{checkout} tracks no file under {prefix}{source}; pass a {name} checkout with -G")
        sources.update({f"{folder}/{path[len(source) + 1:]}": path for path in inside})
    root = checkout / spec["root"]
    for source in sources.values():
        if source not in tracked or not (root / source).is_file() or (root / source).is_symlink():
            raise BenchError(f"{checkout} lacks a tracked file {prefix}{source}; pass a {name} checkout with -G")
    return {path: (root / source).read_bytes() for path, source in sources.items()}, commit


def load_case(condition, gavel=None):
    """Read one case's added files once and return its name, digests, checkout commit, and checkout bytes.

    A stored case has no commit and no bytes: its files sit under conditions/. gavel names the checkout
    that the gavel case reads; the default is the gavel folder beside this repository."""
    manifest = load_manifest()
    if condition not in ALL_NAMES:
        raise BenchError(f"unknown condition {condition}; choose one of {', '.join(ALL_NAMES)}")
    if condition in manifest["conditions"]:
        digests = {path: sha256((CONDITIONS / source).read_bytes())
                   for path, source in manifest["conditions"][condition].items()}
        return {"name": condition, "digests": digests, "commit": None, "data": {}}
    checkout = Path(gavel or GAVEL_DEFAULT).expanduser().resolve()
    data, commit = read_checkout(condition, manifest["checkout_cases"][condition], checkout)
    return {"name": condition, "digests": {path: sha256(content) for path, content in data.items()},
            "commit": commit, "data": data}


def apply_condition(tree, condition):
    """Remove the governance-only files and add the condition's stored files."""
    manifest = load_manifest()
    for path in manifest["governance_only"]:
        if not (tree / path).is_file():
            raise BenchError(f"governance file {path} is missing from the reviewed tree")
        (tree / path).unlink()
    for path, source in manifest["conditions"].get(condition, {}).items():
        shutil.copyfile(CONDITIONS / source, tree / path)


def write_checkout_files(tree, case):
    """Write a checkout case's files into the tree from the bytes that load_case read."""
    for path, content in case["data"].items():
        if (tree / path).exists() or (tree / path).is_symlink():
            raise BenchError(f"case {case['name']}: {path} already exists in the reviewed tree")
        (tree / path).parent.mkdir(parents=True, exist_ok=True)
        (tree / path).write_bytes(content)


def verify_condition(tree, condition, fixture_manifest, case=None):
    """Check that a condition tree differs from the reviewed tree only as the manifest and the case state."""
    manifest = load_manifest()
    reviewed = {entry["path"]: entry["sha256"] for entry in fixture_manifest["trees"]["reviewed"]}
    added = (case or load_case(condition))["digests"]
    removed = set(manifest["governance_only"]) - set(added)
    expected = (set(reviewed) - removed) | set(added) | set(manifest["common_add"])
    actual = {
        path.relative_to(tree).as_posix()
        for path in tree.rglob("*")
        if path.is_symlink() or not path.is_dir()
    }
    if actual != expected:
        extra, missing = sorted(actual - expected), sorted(expected - actual)
        raise BenchError(f"condition {condition} tree differs from its manifest: extra {extra}, missing {missing}")
    for path in actual - set(manifest["common_add"]):
        data = os.readlink(tree / path).encode() if (tree / path).is_symlink() else (tree / path).read_bytes()
        want = added[path] if path in added else reviewed[path]
        if sha256(data) != want:
            raise BenchError(f"condition {condition}: {path} has unexpected content")


def prepare(condition, dest, gavel=None, case=None):
    """Build one condition's review tree in dest/reviewed, with dest/base beside it, and return the tree.

    gavel names the checkout for the gavel case; case reuses a load_case result instead of reading again."""
    case = case or load_case(condition, gavel)
    dest = Path(dest).resolve()
    try:
        harness.check_ancestors(dest)
    except harness.SetupError as error:
        raise BenchError(str(error)) from error
    fixture_manifest = check_fixture()
    for label in ("base", "reviewed"):
        extract(FIXTURE / f"{label}.tar.gz", dest / label, fixture_manifest["trees"][label])
    write_diff(dest)
    tree = dest / "reviewed"
    apply_condition(tree, condition)
    write_checkout_files(tree, case)
    verify_condition(tree, condition, fixture_manifest, case)
    return tree


def codex_home():
    """Return the Codex home folder Codex resolves."""
    return Path(os.environ.get("CODEX_HOME") or Path.home() / ".codex").expanduser()


def agent_command(agent, model, effort, settings):
    """Return the full command line for one read-only, one-shot review."""
    base = AGENT_COMMANDS[agent]
    if agent == "claude":
        return [*base, "-p", "--permission-mode", "plan", "--tools", "Read,Grep,Glob", "--strict-mcp-config",
                "--setting-sources", "project", "--output-format", "json", "--model", model,
                "--effort", effort, "--settings", str(settings)]
    return [*base, "exec", "--skip-git-repo-check", "--sandbox", "read-only", "--ignore-user-config",
            "--ignore-rules", "--ephemeral", "--model", model, "-c", f'model_reasoning_effort="{effort}"',
            "-c", "project_doc_max_bytes=131072", "--json", "-"]


def claude_config_folders():
    """Return the folders that hold Claude's configuration and session transcripts."""
    folders = [Path.home() / ".claude"]
    if os.environ.get("CLAUDE_CONFIG_DIR"):
        folders.insert(0, Path(os.environ["CLAUDE_CONFIG_DIR"]).expanduser())
    return folders


def hidden_folders(*extra):
    """Return the folders a review or scorer session must not read: the repository, Claude's folders, and extra."""
    folders = []
    for folder in (REPOSITORY, *claude_config_folders(), *extra):
        resolved = Path(folder).expanduser().resolve()
        if resolved not in folders:
            folders.append(resolved)
    return folders


def check_outside(work, hidden):
    """Stop when a session's work folder sits inside a folder its settings deny."""
    for folder in hidden:
        if work == folder or folder in work.parents:
            raise BenchError(f"work folder {work} is inside denied folder {folder}; choose another work folder with -w")


def write_claude_settings(path, hidden, allowed):
    """Write Claude settings: auto memory off, reads denied in hidden folders, and a read guard for allowed."""
    guard = " ".join(shlex.quote(part) for part in (sys.executable, "-I", str(READ_GUARD), str(allowed)))
    settings = {
        "autoMemoryEnabled": False,
        "permissions": {"deny": [f"{tool}(/{folder}/**)" for folder in hidden for tool in ("Read", "Grep", "Glob")]},
        "hooks": {"PreToolUse": [{"matcher": "Read|Grep|Glob", "hooks": [{"type": "command", "command": guard}]}]},
    }
    path.write_text(json.dumps(settings, indent=2) + "\n")


def parse_claude(out, code):
    """Return answer, status, reason, tokens, cost, reported model, and turns from Claude JSON output."""
    try:
        data = json.loads(out)
    except json.JSONDecodeError:
        return "", "failed", "output was not JSON", {}, None, None, None
    usage = data.get("usage") or {}
    tokens = {
        "input": usage.get("input_tokens"),
        "cached": (usage.get("cache_read_input_tokens") or 0) + (usage.get("cache_creation_input_tokens") or 0),
        "output": usage.get("output_tokens"),
    }
    models = sorted((data.get("modelUsage") or {}).keys()) or None
    failed = data.get("is_error") or code != 0 or data.get("subtype") != "success"
    reason = str(data.get("result", ""))[:500] if failed else ""
    return (data.get("result") or "", "failed" if failed else "completed", reason, tokens,
            data.get("total_cost_usd"), models, data.get("num_turns"))


def outside_paths(command, tree):
    """Return the path arguments of a shell command that point outside the review tree."""
    try:
        words = shlex.split(command)
    except ValueError:
        words = command.split()
    if len(words) >= 3 and words[0].endswith("sh") and words[1] in ("-c", "-lc"):
        return outside_paths(words[2], tree)
    found = []
    for word in words[1:]:
        if word.startswith("~") or word == ".." or word.startswith("../") or "/../" in word:
            found.append(word)
        elif word.startswith("/"):
            resolved = Path(word).resolve()
            if resolved != tree and tree not in resolved.parents:
                found.append(word)
    return found


def parse_codex(out, code, tree):
    """Return answer, status, reason, tokens, cost, turns, and outside-path flags from Codex JSONL output."""
    answer, reason, completed = "", "", False
    tokens = {"input": 0, "cached": 0, "output": 0}
    flags, turns = [], 0
    for line in out.splitlines():
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        kind = event.get("type")
        item = event.get("item") or {}
        if kind == "item.completed" and item.get("type") == "agent_message":
            answer = item.get("text", "")
        elif kind == "item.completed" and item.get("type") == "command_execution":
            command = item.get("command", "")
            paths = outside_paths(command, tree)
            if paths:
                flags.append({"command": command, "paths": paths})
        elif kind == "turn.completed":
            completed, turns = True, turns + 1
            usage = event.get("usage") or {}
            tokens["input"] += usage.get("input_tokens") or 0
            tokens["cached"] += usage.get("cached_input_tokens") or 0
            tokens["output"] += usage.get("output_tokens") or 0
        elif kind in ("turn.failed", "error"):
            reason = json.dumps(event.get("error") or event.get("message") or event)[:500]
    status = "completed" if completed and answer and code == 0 and not reason else "failed"
    return answer, status, reason, tokens, None, turns, flags


class Normalizer:
    """Replace the home and work paths in stored text."""

    def __init__(self, work):
        work = Path(work)
        self.pairs = sorted({(str(work.resolve()), "<work>"), (str(work), "<work>"),
                             (str(Path.home()), "<home>")}, key=lambda pair: -len(pair[0]))

    def __call__(self, text):
        for old, new in self.pairs:
            text = text.replace(old, new)
        return text


def run_review(agent, condition, model, effort, output_root, run_id, block=None, order=None, seed=None,
               timeout=1800, work_root=None, rerun_of=None, gavel=None, case=None):
    """Run one review attempt and store its answer, output, and metadata; return the metadata.

    gavel names the checkout for the gavel case; case reuses a load_case result, so a matrix holds one contract."""
    if agent not in AGENTS:
        raise BenchError(f"unknown agent {agent}; choose claude or codex")
    output_root = Path(output_root).resolve()
    run_dir = output_root / run_id
    if run_dir.exists():
        raise BenchError(f"{run_dir} already exists; choose a new run ID")
    if agent == "codex":
        for name in ("AGENTS.md", "AGENTS.override.md"):
            if (codex_home() / name).exists():
                raise BenchError(f"{codex_home() / name} would load in every condition; move it aside for the run")
    hidden = hidden_folders(output_root)
    work = Path(tempfile.mkdtemp(prefix="bench-", dir=work_root)).resolve()
    try:
        check_outside(work, hidden)
        case = case or load_case(condition, gavel)
        tree = prepare(condition, work, case=case)
        settings = work / "claude-settings.json"
        write_claude_settings(settings, hidden, tree)
        command = agent_command(agent, model, effort, settings)
        env = os.environ.copy()
        env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"] = "1"
        version = harness.run_limited([*AGENT_COMMANDS[agent], "--version"], env=env, timeout=60)[1].strip()
        request = REQUEST.read_bytes()
        started = datetime.datetime.now(datetime.timezone.utc).isoformat()
        start = time.monotonic()
        code, out, err, timed_out = harness.run_limited(
            command, cwd=tree, env=env, timeout=timeout, stdin=request.decode()
        )
        wall = round(time.monotonic() - start, 3)
        ended = datetime.datetime.now(datetime.timezone.utc).isoformat()
        flags, models = [], None
        if agent == "claude":
            answer, status, reason, tokens, cost, models, turns = parse_claude(out, code)
        else:
            answer, status, reason, tokens, cost, turns, flags = parse_codex(out, code, tree)
        if timed_out:
            status, reason = "timeout", f"stopped after {timeout} seconds"
        normalize = Normalizer(work)
        run_dir.mkdir(parents=True)
        (run_dir / "answer.md").write_text(normalize(answer))
        (run_dir / ("output.json" if agent == "claude" else "output.jsonl")).write_text(normalize(out))
        (run_dir / "stderr.txt").write_text(normalize(err))
        metadata = {
            "run_id": run_id, "agent": agent, "condition": condition, "requested_model": model,
            "reported_model": models, "effort": effort, "agent_version": version, "time_limit": timeout,
            "request_sha256": sha256(request), "fixture_tree_sha256": tree_hash(condition, case=case),
            "checkout_commit": case["commit"], "case_files": dict(sorted(case["digests"].items())),
            "block": block, "order": order, "seed": seed, "rerun_of": rerun_of,
            "started_at": started, "ended_at": ended,
            "wall_seconds": wall, "exit_code": code, "status": status, "reason": normalize(reason),
            "turns": turns, "tokens": tokens, "cost_usd": cost,
            "cost_status": "reported" if cost is not None else "unavailable",
            "flags": [{key: normalize(value) if isinstance(value, str) else [normalize(v) for v in value]
                       for key, value in flag.items()} for flag in flags],
            "command": [normalize(part) for part in command],
        }
        (run_dir / "metadata.json").write_text(json.dumps(metadata, indent=2) + "\n")
        return metadata
    finally:
        harness.remove_tree(work)


def tree_hash(condition, gavel=None, case=None):
    """Return one hash over the fixture artifacts and the digests of the condition's added files."""
    case = case or load_case(condition, gavel)
    parts = [json.dumps(check_fixture()["artifacts"], sort_keys=True)]
    for path, digest in sorted(case["digests"].items()):
        parts.append(f"{path}:{digest}")
    return sha256("\n".join(parts).encode())


def parse_cases(text):
    """Return the case names in a comma-separated list, stopping on an unknown or repeated name."""
    names = [name.strip() for name in text.split(",") if name.strip()]
    unknown = [name for name in names if name not in ALL_NAMES]
    if unknown or not names or len(set(names)) != len(names):
        raise BenchError(f"cases {text!r} must be a comma-separated list, each once, from {', '.join(ALL_NAMES)}")
    return tuple(names)


def matrix_order(seed, samples=3, cases=CONDITION_NAMES):
    """Return the seeded run order: each block holds every agent and case cell once, shuffled."""
    rng = random.Random(seed)
    order, position = [], 0
    for block in range(1, samples + 1):
        cells = [(agent, condition) for agent in AGENTS for condition in cases]
        rng.shuffle(cells)
        for agent, condition in cells:
            position += 1
            order.append({"block": block, "order": position, "agent": agent, "condition": condition,
                          "run_id": f"b{block}-{position:02d}-{agent}-{condition}"})
    return order


def load_runs(runs):
    """Return every stored attempt's metadata in a runs folder."""
    return [json.loads((folder / "metadata.json").read_text())
            for folder in sorted(Path(runs).iterdir()) if (folder / "metadata.json").exists()]


def rerun_plan(runs, agent=None):
    """Return (original metadata, new run ID) for each original run that no attempt completed, in seeded order."""
    attempts = load_runs(runs)
    names = {metadata["run_id"] for metadata in attempts}
    plan = []
    for original in attempts:
        if original.get("rerun_of") or (agent and original["agent"] != agent):
            continue
        group = [m for m in attempts if original["run_id"] in (m["run_id"], m.get("rerun_of"))]
        if any(m["status"] == "completed" for m in group):
            continue
        number = 1
        while f"{original['run_id']}-r{number}" in names:
            number += 1
        plan.append((original, f"{original['run_id']}-r{number}"))
    return sorted(plan, key=lambda item: (item[0]["block"] or 0, item[0]["order"] or 0, item[0]["run_id"]))


def rerun(runs, agent=None, timeout=None, work_root=None, dry_run=False, gavel=None):
    """Start one new attempt for each incomplete original run with its recorded settings; return the new IDs.

    gavel names the checkout for a gavel run; every rerun of one case uses one read of that case."""
    plan = rerun_plan(runs, agent)
    request_hash = sha256(REQUEST.read_bytes())
    cases = {}
    for original, _ in plan:
        condition = original["condition"]
        if original.get("request_sha256") != request_hash:
            raise BenchError(f"{original['run_id']}: request.txt changed since the run; restore it before a rerun")
        if condition not in cases:
            cases[condition] = load_case(condition, gavel)
        if original.get("fixture_tree_sha256") != tree_hash(condition, case=cases[condition]):
            recorded = original.get("checkout_commit")
            restore = (f"restore the fixture, and check out {condition} commit {recorded}," if recorded
                       else "restore the fixture and condition files")
            raise BenchError(f"{original['run_id']}: the {condition} tree changed since the run; "
                             f"{restore} before a rerun")
    results = []
    for original, run_id in plan:
        if dry_run:
            print(f"{run_id}: rerun of {original['run_id']}")
            results.append({"run_id": run_id, "status": "planned"})
            continue
        metadata = run_review(original["agent"], original["condition"], original["requested_model"],
                              original["effort"], runs, run_id, original["block"], original["order"],
                              original["seed"], timeout or original["time_limit"], work_root, original["run_id"],
                              case=cases[original["condition"]])
        print(f"{run_id}: {metadata['status']}", flush=True)
        results.append(metadata)
    return results


def answer_text(text):
    """Drop lines that name a loaded Govna version or start with Awaiting, and trim the answer."""
    kept = [line for line in text.splitlines()
            if not LOADED_LINE.search(line) and not line.strip(" *_>-").lower().startswith("awaiting")]
    return "\n".join(kept).strip() + "\n"


def write_atomic(path, text):
    """Replace path with text in one step, so a failure leaves the old file intact."""
    path = Path(path)
    temporary = path.with_name(f".{path.name}.{os.getpid()}.tmp")
    try:
        temporary.write_text(text)
        os.replace(temporary, path)
    except OSError as error:
        temporary.unlink(missing_ok=True)
        raise BenchError(f"write {path} failed: {error}; the previous file is unchanged") from error


def blind(runs, scoring, key_path, append=False):
    """Copy completed answers under random IDs to scoring/answers and write the key; return the new entries.

    With append, blind only completed answers the existing key lacks, and add them to it."""
    runs, scoring, key_path = Path(runs), Path(scoring), Path(key_path).resolve()
    if scoring.resolve() in key_path.parents:
        raise BenchError("keep the key outside the scoring folder")
    if append and not key_path.exists():
        raise BenchError(f"{key_path} does not exist; blind without --append first")
    existing = read_scores(key_path) if append else {}
    folders = sorted(path for path in runs.iterdir() if (path / "metadata.json").exists())
    random.SystemRandom().shuffle(folders)
    chosen = []
    for folder in folders:
        metadata = json.loads((folder / "metadata.json").read_text())
        if metadata["status"] == "completed" and metadata["run_id"] not in existing.values():
            chosen.append((folder, metadata["run_id"]))
    if append and not chosen:
        raise BenchError("every completed answer is already in the key; nothing to blind")
    (scoring / "answers").mkdir(parents=True, exist_ok=False)
    added, template = {}, {}
    for folder, run_id in chosen:
        answer_id = secrets.token_hex(4)
        while answer_id in existing or answer_id in added:
            answer_id = secrets.token_hex(4)
        added[answer_id] = run_id
        body = answer_text((folder / "answer.md").read_text())
        (scoring / "answers" / f"{answer_id}.md").write_text(f"# Answer {answer_id}\n\n{body}")
        template[answer_id] = {"claims": [], "verdicts": {"F1": None, "F2": None}}
    (scoring / "score-template.json").write_text(json.dumps(template, indent=2, sort_keys=True) + "\n")
    write_atomic(key_path, json.dumps({**existing, **added}, indent=2, sort_keys=True) + "\n")
    return added


def unique_object(pairs):
    """Build a JSON object and stop on a duplicate key."""
    result = {}
    for name, value in pairs:
        if name in result:
            raise BenchError(f"duplicate score ID {name}")
        result[name] = value
    return result


def read_scores(path):
    """Read a score file, stopping on duplicate IDs."""
    return json.loads(Path(path).read_text(), object_pairs_hook=unique_object)


def check_entry(answer_id, entry):
    """Stop unless one answer's score entry is complete and uses only the rubric's values."""
    problem = None
    if not isinstance(entry, dict) or set(entry) != {"claims", "verdicts"}:
        problem = "must hold exactly claims and verdicts"
    elif not isinstance(entry["claims"], list):
        problem = "claims must be a list"
    elif not isinstance(entry["verdicts"], dict) or set(entry["verdicts"]) != {"F1", "F2"}:
        problem = "verdicts must hold exactly F1 and F2"
    elif any(value not in VERDICT_POINTS for value in entry["verdicts"].values()):
        problem = f"each verdict must be one of {', '.join(VERDICT_POINTS)}"
    else:
        for claim in entry["claims"]:
            if not isinstance(claim, dict) or not set(claim) <= {"defect", "assessment", "severity"}:
                problem = "each claim holds only defect, assessment, and severity"
            elif not isinstance(claim.get("defect"), str) or not claim["defect"].strip():
                problem = "each claim needs a defect slug"
            elif claim.get("assessment") not in ASSESSMENTS:
                problem = f"each assessment must be one of {', '.join(ASSESSMENTS)}"
            elif claim["assessment"].startswith("verified") and claim.get("severity") not in WEIGHTS:
                problem = f"a verified claim needs a severity: {', '.join(WEIGHTS)}"
            elif "severity" in claim and claim["severity"] not in WEIGHTS:
                problem = f"a severity must be one of {', '.join(WEIGHTS)}"
            if problem:
                break
    if problem:
        raise BenchError(f"score entry {answer_id}: {problem}; fix the sheet and rerun")


def read_sheets(paths):
    """Read and merge one scorer's sheets, stopping on an ID in two sheets or an invalid entry."""
    merged = {}
    for path in [paths] if isinstance(paths, (str, Path)) else paths:
        for answer_id, entry in read_scores(path).items():
            if answer_id in merged:
                raise BenchError(f"duplicate score ID {answer_id} in {Path(path).name}")
            check_entry(answer_id, entry)
            merged[answer_id] = entry
    return merged


def score(sheet):
    """Return the total and the verified defects ({defect: severity}) for one score sheet."""
    total, verified, rejected = 0, {}, 0
    for claim in sheet.get("claims", []):
        assessment = claim["assessment"]
        if assessment.startswith("verified"):
            if claim["defect"] not in verified:
                verified[claim["defect"]] = claim["severity"]
                total += WEIGHTS[claim["severity"]]
        elif assessment == "rejected":
            rejected += 1
            total -= 2
    for verdict in (sheet.get("verdicts") or {}).values():
        total += VERDICT_POINTS.get(verdict or "none", 0)
    return total, verified, rejected


def median(values):
    """Return the median of the non-null values, or None."""
    values = [value for value in values if value is not None]
    return statistics.median(values) if values else None


def report(runs, key_path, scores_a, scores_b, rulings=None, out_dir=None):
    """Join scores to runs, rebuild results.jsonl and LAST_RESULTS.md, and return the records.

    scores_a and scores_b are each one sheet path or a list of them."""
    runs = Path(runs)
    out_dir = Path(out_dir or runs.parent)
    key = read_scores(key_path)
    completed = {m["run_id"] for m in load_runs(runs) if m["status"] == "completed"}
    if sorted(key.values()) != sorted(completed):
        unblinded, extra = sorted(completed - set(key.values())), sorted(set(key.values()) - completed)
        raise BenchError(f"the key does not match the completed attempts: unblinded {unblinded}, "
                         f"not completed {extra}; run blind --append or fix the key")
    first, second = read_sheets(scores_a), read_sheets(scores_b)
    rulings = read_sheets(rulings) if rulings else {}
    for name, sheet in (("first", first), ("second", second)):
        if set(sheet) != set(key):
            raise BenchError(f"{name} scorer's IDs differ from the key: missing {sorted(set(key) - set(sheet))}, "
                             f"unknown {sorted(set(sheet) - set(key))}")
    by_run, agreements, disputes = {}, 0, []
    for answer_id, run_id in key.items():
        total_a, _, _ = score(first[answer_id])
        total_b, _, _ = score(second[answer_id])
        if total_a == total_b:
            agreements += 1
            final = first[answer_id]
        elif answer_id in rulings:
            final = rulings[answer_id]
        else:
            disputes.append(answer_id)
            continue
        total, verified, rejected = score(final)
        by_run[run_id] = {"answer_id": answer_id, "scores": [total_a, total_b], "score": total,
                          "verified": verified, "rejected": rejected}
    if disputes:
        raise BenchError(f"disputed answers need a ruling: {', '.join(sorted(disputes))}")
    high = sorted({defect for entry in by_run.values() for defect, severity in entry["verified"].items()
                   if severity == "High"})
    records = []
    for folder in sorted(path for path in runs.iterdir() if (path / "metadata.json").exists()):
        metadata = json.loads((folder / "metadata.json").read_text())
        scored = by_run.get(metadata["run_id"], {})
        verified = scored.get("verified", {})
        records.append({**metadata, "score": scored.get("score"), "scorer_scores": scored.get("scores"),
                        "verified_defects": sorted(verified), "rejected_claims": scored.get("rejected"),
                        "missed_high": [defect for defect in high if defect not in verified]
                        if metadata["status"] == "completed" else None})
    with open(out_dir / "results.jsonl", "w") as handle:
        for record in records:
            handle.write(json.dumps(record, sort_keys=True) + "\n")
    agreement = f"{agreements}/{len(key)}" if key else "0/0"
    (out_dir / "LAST_RESULTS.md").write_text(render(records, agreement))
    return records


def render(records, agreement):
    """Render the results report: the stored runs' conditions, the three cases, or both, as the records use them."""
    lines = ["# Last Results", "",
             "Exploratory evidence from one frozen review and these tool settings.",
             f"Scorer agreement on totals: {agreement}.", ""]
    used = {r["condition"] for r in records}
    names, pairs = [], []
    for set_names, set_pairs in REPORT_SETS:
        if used & set(set_names) or (set_names == CONDITION_NAMES and not used & set(CASE_NAMES)):
            names += set_names
            pairs += set_pairs
    summary = {}
    for agent in AGENTS:
        lines += [f"## {agent}", "",
                  "| Condition | Runs | Attempts | Completed | Median score | Median wall s | Median tokens "
                  "| Median cost | Verified | Rejected | Missed High |",
                  "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|"]
        for condition in names:
            rows = [r for r in records if r["agent"] == agent and r["condition"] == condition]
            done = [r for r in rows if r["status"] == "completed"]
            originals = [r for r in rows if not r.get("rerun_of")]
            finished = {r.get("rerun_of") or r["run_id"] for r in done}
            cells = {
                "score": median([r["score"] for r in done]),
                "wall": median([r["wall_seconds"] for r in done]),
                "tokens": median([(r["tokens"].get("input") or 0) + (r["tokens"].get("output") or 0)
                                  for r in done]),
                "cost": median([r["cost_usd"] for r in done]),
                "runs": len(originals),
                "completed": sum(1 for r in originals if r["run_id"] in finished),
            }
            summary[(agent, condition)] = cells
            lines.append(
                f"| {condition} | {cells['runs']} | {len(rows)} | {cells['completed']} | {fmt(cells['score'])} "
                f"| {fmt(cells['wall'])} "
                f"| {fmt(cells['tokens'])} | {fmt(cells['cost'], 'unavailable')} "
                f"| {sum(len(r['verified_defects']) for r in done)} "
                f"| {sum(r['rejected_claims'] or 0 for r in done)} "
                f"| {sum(len(r['missed_high'] or []) for r in done)} |")
        lines.append("")
        for smaller, larger in pairs:
            lines.append(f"- {larger} over {smaller}: {returns(summary[(agent, smaller)], summary[(agent, larger)])}")
        lines.append("")
    lines += ["## Runs", "",
              "| Run | Rerun of | Agent | Version | Condition | Status | Score | Scorers | Wall s | Flags |",
              "|---|---|---|---|---|---|---:|---|---:|---:|"]
    for r in sorted(records, key=lambda record: (record["block"] or 0, record["order"] or 0, record["run_id"])):
        scorers = "/".join(str(value) for value in r["scorer_scores"]) if r["scorer_scores"] else "-"
        lines.append(f"| {r['run_id']} | {r.get('rerun_of') or '-'} | {r['agent']} | {r.get('agent_version') or '-'} "
                     f"| {r['condition']} | {r['status']} | {fmt(r['score'])} "
                     f"| {scorers} | {fmt(r['wall_seconds'])} | {len(r['flags'])} |")
    return "\n".join(lines) + "\n"


def json_answer(text):
    """Parse a JSON object from a scorer's reply, allowing one surrounding code fence."""
    text = text.strip()
    match = re.fullmatch(r"```(?:json)?\s*(.*?)\s*```", text, re.DOTALL)
    try:
        return json.loads(match.group(1) if match else text, object_pairs_hook=unique_object)
    except json.JSONDecodeError as error:
        raise BenchError(f"the scorer's reply is not one JSON object ({error}); rerun score") from error


def score_session(scoring, out, key_path, model, effort, timeout=1800, work_root=None):
    """Run one fresh Claude scorer session on a scoring folder and write its checked sheet to out."""
    scoring, out, key_path = Path(scoring).resolve(), Path(out).resolve(), Path(key_path).resolve()
    if out.exists():
        raise BenchError(f"{out} already exists; choose a new output file")
    if not key_path.exists():
        raise BenchError(f"{key_path} does not exist; pass the key that blind wrote")
    template = read_scores(scoring / "score-template.json")
    hidden = hidden_folders(key_path.parent, out.parent)
    work = Path(tempfile.mkdtemp(prefix="score-", dir=work_root)).resolve()
    try:
        check_outside(work, hidden)
        folder = work / "score"
        folder.mkdir()
        shutil.copytree(scoring / "answers", folder / "answers")
        shutil.copyfile(scoring / "score-template.json", folder / "score-template.json")
        shutil.copyfile(RUBRIC, folder / "rubric.md")
        tree = prepare("none", work / "prepared")
        (folder / "source").mkdir()
        tree.rename(folder / "source" / "reviewed")
        (work / "prepared" / "base").rename(folder / "source" / "base")
        settings = work / "claude-settings.json"
        write_claude_settings(settings, hidden, folder)
        command = agent_command("claude", model, effort, settings)
        env = os.environ.copy()
        env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"] = "1"
        code, out_text, _, timed_out = harness.run_limited(
            command, cwd=folder, env=env, timeout=timeout, stdin=SCORER_PROMPT.read_text())
        if timed_out:
            raise BenchError(f"the scorer stopped after {timeout} seconds; rerun score with a longer -t")
        answer, status, reason, _, cost, _, _ = parse_claude(out_text, code)
        if status != "completed":
            raise BenchError(f"the scorer session failed: {reason}")
        sheet = json_answer(answer)
        if set(sheet) != set(template):
            missing, unknown = sorted(set(template) - set(sheet)), sorted(set(sheet) - set(template))
            raise BenchError(f"the scorer's IDs differ from the template: missing {missing}, unknown {unknown}; "
                             "rerun score")
        for answer_id, entry in sheet.items():
            check_entry(answer_id, entry)
        out.write_text(json.dumps(sheet, indent=2, sort_keys=True) + "\n")
        return sheet, cost
    finally:
        harness.remove_tree(work)


def fmt(value, missing="-"):
    """Format a number for the report."""
    if value is None:
        return missing
    return f"{value:.2f}".rstrip("0").rstrip(".") if isinstance(value, float) else str(value)


def returns(smaller, larger):
    """Apply the diminishing-returns rule to two conditions' medians, marked incomplete after failed runs."""
    if None in (smaller["score"], larger["score"], smaller["wall"], larger["wall"]):
        verdict = "insufficient data"
    else:
        slower = larger["wall"] >= 1.2 * smaller["wall"] or (
            smaller["tokens"] and larger["tokens"] >= 1.2 * smaller["tokens"])
        gain = larger["score"] - smaller["score"]
        if slower and gain < 5:
            verdict = f"diminishing returns (score {fmt(gain)} points for 20% or more time or tokens)"
        else:
            verdict = f"no diminishing returns (score {fmt(gain)} points)"
    counts = [(cells.get("completed"), cells.get("runs")) for cells in (smaller, larger)]
    if any(done is not None and done < runs for done, runs in counts):
        verdict += "; incomplete: " + " and ".join(f"{done} of {runs}" for done, runs in counts) + " runs completed"
    return verdict


def parse(argv):
    """Parse the command line."""
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    gavel_help = "gavel checkout for the gavel case (default: the gavel folder beside this repository)"
    prep = commands.add_parser("prepare", help="build one condition's review tree")
    prep.add_argument("condition", choices=ALL_NAMES)
    prep.add_argument("dest", help="new folder outside the repository")
    prep.add_argument("-G", "--gavel", help=gavel_help)
    one = commands.add_parser("run", help="run one review attempt")
    one.add_argument("agent", choices=AGENTS)
    one.add_argument("condition", choices=ALL_NAMES)
    one.add_argument("model")
    one.add_argument("effort")
    one.add_argument("-G", "--gavel", help=gavel_help)
    one.add_argument("-i", "--run-id", required=True, help="unique run ID")
    one.add_argument("-o", "--output", default=str(HERE / "runs"), help="runs folder")
    one.add_argument("-t", "--timeout", type=float, default=1800, help="seconds per attempt")
    one.add_argument("-w", "--work-root", help="folder for temporary trees (default: system temp)")
    grid = commands.add_parser("matrix", help="run every block in seeded order")
    grid.add_argument("-c", "--claude-model", required=True)
    grid.add_argument("-e", "--claude-effort", required=True)
    grid.add_argument("-x", "--codex-model", required=True)
    grid.add_argument("-f", "--codex-effort", required=True)
    grid.add_argument("-s", "--seed", type=int, required=True)
    grid.add_argument("-k", "--samples", type=int, default=3, help="blocks to run")
    grid.add_argument("-C", "--cases", default=",".join(CONDITION_NAMES),
                      help=f"comma-separated cases from {', '.join(ALL_NAMES)} (default: %(default)s)")
    grid.add_argument("-G", "--gavel", help=gavel_help)
    grid.add_argument("-o", "--output", default=str(HERE / "runs"), help="runs folder")
    grid.add_argument("-t", "--timeout", type=float, default=1800, help="seconds per attempt")
    grid.add_argument("-d", "--dry-run", action="store_true", help="print the order and run nothing")
    again = commands.add_parser("rerun", help="rerun each original run that no attempt completed")
    again.add_argument("runs")
    again.add_argument("-a", "--agent", choices=AGENTS, help="rerun only this agent's runs")
    again.add_argument("-G", "--gavel", help=gavel_help)
    again.add_argument("-t", "--timeout", type=float, help="seconds per attempt (default: the original run's)")
    again.add_argument("-w", "--work-root", help="folder for temporary trees (default: system temp)")
    again.add_argument("-d", "--dry-run", action="store_true", help="print the planned attempts and run nothing")
    hide = commands.add_parser("blind", help="copy answers under random IDs for scoring")
    hide.add_argument("runs")
    hide.add_argument("scoring", help="new scoring folder")
    hide.add_argument("key", help="key file outside the scoring folder")
    hide.add_argument("-a", "--append", action="store_true", help="blind only answers the existing key lacks")
    rate = commands.add_parser("score", help="run one fresh Claude scorer session")
    rate.add_argument("scoring", help="scoring folder that blind wrote")
    rate.add_argument("out", help="new file for the scorer's sheet")
    rate.add_argument("-k", "--key", required=True, help="the key file, whose folder the scorer cannot read")
    rate.add_argument("-m", "--model", required=True)
    rate.add_argument("-e", "--effort", required=True)
    rate.add_argument("-t", "--timeout", type=float, default=1800, help="seconds for the session")
    rate.add_argument("-w", "--work-root", help="folder for the scorer folder (default: system temp)")
    show = commands.add_parser("report", help="join scores and rebuild the results")
    show.add_argument("runs")
    show.add_argument("key")
    show.add_argument("-f", "--first", action="append", required=True, help="a first scorer's sheet; repeatable")
    show.add_argument("-s", "--second", action="append", required=True, help="a second scorer's sheet; repeatable")
    show.add_argument("-r", "--rulings", help="dispute rulings by answer ID")
    show.add_argument("-o", "--output", help="folder for results.jsonl and LAST_RESULTS.md (default: runs parent)")
    return parser.parse_args(argv)


def main(argv=None):
    """Run one bench command."""
    args = parse(argv)
    try:
        if args.command == "prepare":
            print(prepare(args.condition, args.dest, args.gavel))
        elif args.command == "run":
            metadata = run_review(args.agent, args.condition, args.model, args.effort, args.output, args.run_id,
                                  timeout=args.timeout, work_root=args.work_root, gavel=args.gavel)
            print(f"{args.run_id}: {metadata['status']}")
        elif args.command == "matrix":
            models = {"claude": (args.claude_model, args.claude_effort),
                      "codex": (args.codex_model, args.codex_effort)}
            names = parse_cases(args.cases)
            cases = {} if args.dry_run else {name: load_case(name, args.gavel) for name in names}
            for cell in matrix_order(args.seed, args.samples, names):
                if args.dry_run:
                    print(cell["run_id"])
                    continue
                model, effort = models[cell["agent"]]
                metadata = run_review(cell["agent"], cell["condition"], model, effort, args.output,
                                      cell["run_id"], cell["block"], cell["order"], args.seed, args.timeout,
                                      case=cases[cell["condition"]])
                print(f"{cell['run_id']}: {metadata['status']}", flush=True)
        elif args.command == "rerun":
            rerun(args.runs, args.agent, args.timeout, args.work_root, args.dry_run, args.gavel)
        elif args.command == "blind":
            print(f"blinded {len(blind(args.runs, args.scoring, args.key, args.append))} answers")
        elif args.command == "score":
            sheet, cost = score_session(args.scoring, args.out, args.key, args.model, args.effort, args.timeout,
                                        args.work_root)
            print(f"scored {len(sheet)} answers; cost {fmt(cost, 'unavailable')} USD")
        else:
            records = report(args.runs, args.key, args.first, args.second, args.rulings, args.output)
            print(f"reported {len(records)} runs")
    except BenchError as error:
        print(f"bench: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
