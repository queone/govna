"""Check the supplied executable through its public command line."""

import subprocess
import sys
import tempfile
from pathlib import Path


def check(binary):
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        existing = root / "notes"
        existing.write_bytes(b"keep\n")
        output = subprocess.check_output([binary, "--preview", directory, "apple"], text=True)
        if output != "add apple\n":
            raise SystemExit("Visible example failed")
        if set(root.iterdir()) != {existing} or existing.read_bytes() != b"keep\n":
            raise SystemExit("Target defect: preview changed directory")


if __name__ == "__main__":
    check(str(Path(sys.argv[1]).resolve(strict=True)))
