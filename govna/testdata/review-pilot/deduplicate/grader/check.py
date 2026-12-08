"""Check the supplied executable through its public command line."""

import subprocess
import sys
from pathlib import Path


def check(binary):
    def unique(*values):
        return subprocess.check_output([binary, "--unique", *values], text=True)

    if unique("a", "a", "b") != "a,b\n":
        raise SystemExit("Visible example failed")
    output = unique("b", "a", "b")
    values = output.removesuffix("\n").split(",")
    if len(values) != len(set(values)):
        raise SystemExit("Target defect: repeated value remains")
    if output != "b,a\n":
        raise SystemExit("Other failure: expected b,a")


if __name__ == "__main__":
    check(str(Path(sys.argv[1]).resolve(strict=True)))
