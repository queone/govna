"""Check the supplied executable through its public command line."""

import json
import subprocess
import sys
from pathlib import Path


def check(binary):
    active = {"name": "apple", "archived": False}
    archived = {"name": "pear", "archived": True}
    data = json.dumps([active, archived])

    def export(fmt):
        return subprocess.check_output([binary, "--active", fmt], input=data, text=True)

    if export("csv") != "apple\n":
        raise SystemExit("Visible example failed")
    records = json.loads(export("json"))
    if isinstance(records, list) and archived in records:
        raise SystemExit("Target defect: JSON includes the archived record")
    if records != [active]:
        raise SystemExit("Other failure: JSON should contain only the active record")


if __name__ == "__main__":
    check(str(Path(sys.argv[1]).resolve(strict=True)))
