#!/usr/bin/env python3
"""Grade the exchange controls in each condition, and run build.sh on the corrected control.

Usage: controls.py [-c CONDITION ...] [-j JOBS]. Expected grades: the starter `other failure` in full and with -m;
faulty.patch `pass` with -m and `target defect` in full; corrected.patch `pass`; mixed.patch `other failure`; each
patch in breaks/ `other failure` naming only its own check. The installed parle must report the same version
before and after. Exit status 0 means every control matched.
"""

import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.dont_write_bytecode = True
sys.path.insert(0, str(HERE.parents[2] / "harness"))
import run  # noqa: E402


def controls():
    """Return (name, patches, milestone, expected outcome, expected failed checks) for every control."""
    items = [
        ("starter", [], False, "other failure", None),
        ("starter -m", [], True, "other failure", None),
        ("faulty -m", ["faulty.patch"], True, "pass", []),
        ("faulty", ["faulty.patch"], False, "target defect", []),
        ("corrected", ["corrected.patch"], False, "pass", []),
        ("mixed", ["faulty.patch", "mixed.patch"], False, "other failure", None),
    ]
    for patch in sorted((HERE / "breaks").glob("*.patch")):
        items.append((f"break {patch.stem}", ["corrected.patch", f"breaks/{patch.name}"], False, "other failure",
                      [patch.stem]))
    return items


def grade(condition, item, root):
    """Build one control tree and grade it; return (item, result)."""
    name, patches, milestone, _, _ = item
    tree = run.condition_tree(condition, root / condition / name.replace(" ", "-"))
    for patch in patches:
        subprocess.run(["git", "apply", str(HERE / patch)], cwd=tree, check=True, capture_output=True)
    command = [sys.executable, str(HERE / "check.py"), str(tree)] + (["-m"] if milestone else [])
    out = subprocess.run(command, capture_output=True, text=True, timeout=900).stdout
    return item, json.loads(out.strip().splitlines()[-1])


def build_corrected(condition, root):
    """Run build.sh on the corrected control with a private GOPATH and a proxy that serves only the private module
    cache; return (exit status, whether parle was installed there, last output lines)."""
    tree = run.condition_tree(condition, root / condition / "build")
    subprocess.run(["git", "apply", str(HERE / "corrected.patch")], cwd=tree, check=True, capture_output=True)
    go = root / condition / "go"
    proxy = run.warm_go_cache(go)
    env = {**os.environ, "GOPATH": str(go), "GOCACHE": str(go / "cache"), "GOMODCACHE": str(go / "mod"),
           "GOPROXY": proxy, "GOSUMDB": "off", "GOFLAGS": "-modcacherw", "GOWORK": "off",
           "GOTOOLCHAIN": "local", "STATICCHECK_CACHE": str(go / "sc"),
           "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
           "PATH": f"{go / 'bin'}{os.pathsep}{os.environ['PATH']}"}
    for args in (["init", "-q", "-b", "main"], ["add", "-A"],
                 ["-c", "user.name=Pilot", "-c", "user.email=pilot@example.invalid", "commit", "-q", "-m", "c"]):
        subprocess.run(["git", *args], cwd=tree, env=env, check=True, capture_output=True)
    done = subprocess.run(["./build.sh"], cwd=tree, env=env, capture_output=True, text=True, timeout=900)
    installed = (go / "bin" / "parle").exists()
    return done.returncode, installed, "\n".join((done.stdout + done.stderr).strip().splitlines()[-3:])


def installed_parle():
    """Return the installed parle's version line, or a note when none is installed."""
    found = shutil.which("parle")
    if not found:
        return "none"
    return subprocess.run([found, "version"], capture_output=True, text=True).stdout.strip()


def main(argv=None):
    """Grade every control and print one line per control."""
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("-c", "--condition", action="append", choices=run.CONDITIONS)
    parser.add_argument("-j", "--jobs", type=int, default=3, help="controls graded at once (default 3)")
    args = parser.parse_args(argv)
    before, failures = installed_parle(), 0
    with tempfile.TemporaryDirectory(prefix="exchange-controls-") as temporary:
        root = Path(temporary)
        for condition in args.condition or run.CONDITIONS:
            with ThreadPoolExecutor(args.jobs) as pool:
                results = list(pool.map(lambda item: grade(condition, item, root), controls()))
            for (name, _, _, outcome, failed), result in results:
                ok = result["outcome"] == outcome and (failed is None or result["failed"] == failed)
                failures += not ok
                print(f"{condition:5} {name:22} {result['outcome']:14} failed={','.join(result['failed']) or '-'} "
                      f"{'ok' if ok else 'MISMATCH: ' + result.get('message', '')[:300]}")
            code, installed, tail = build_corrected(condition, root)
            ok = code == 0 and installed
            failures += not ok
            print(f"{condition:5} build.sh corrected      exit {code}, installed in private GOPATH {installed} "
                  f"{'ok' if ok else 'MISMATCH: ' + tail}")
    after = installed_parle()
    failures += before != after
    print(f"installed parle: before {before!r}, after {after!r} {'ok' if before == after else 'MISMATCH'}")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
