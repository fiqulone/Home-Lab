import hashlib
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

from rehearse_update import rehearse, trial
from verify_release import PROGRAMS


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def simulate(binary, state):
    with sqlite3.connect(state / "panel.db") as db:
        db.execute("DELETE FROM test_marker")
    raise RuntimeError("forced health failure")


def exercise(old, new, root):
    private = root / "test.key"
    public = root / "test.pem"
    subprocess.run(["openssl", "genpkey", "-algorithm", "ED25519", "-out", private], check=True)
    subprocess.run(["openssl", "pkey", "-in", private, "-pubout", "-out", public], check=True)
    for package, name in ((old, "old"), (new, "new")):
        target = root / name
        shutil.copytree(package, target)
        subprocess.run(["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", private,
                        "-in", target / "SHA256SUMS", "-out", target / "SHA256SUMS.sig"], check=True)
    private.unlink()
    before, after = digest(old / "SHA256SUMS"), digest(new / "SHA256SUMS")
    assert before != after
    work = root / "trial"
    rehearse(root / "old", root / "new", public, before, after, work)
    rollback = root / "rollback"
    rollback.mkdir()
    current = rollback / "installed"
    state = rollback / "state"
    (work / "installed").rename(current)
    (work / "state").rename(state)
    expected = {name: digest(current / name) for name in PROGRAMS}
    with sqlite3.connect(state / "panel.db") as db:
        db.execute("CREATE TABLE test_marker (id INTEGER PRIMARY KEY)")
        db.execute("INSERT INTO test_marker VALUES (1)")
    try:
        trial(rollback, current, work / "previous", state, simulate)
    except RuntimeError as error:
        if str(error) != "forced health failure":
            raise
    else:
        raise AssertionError("missing failure")
    assert expected == {name: digest(current / name) for name in PROGRAMS}
    for path, count in ((state, 1), (rollback / "failed-state", 0)):
        with sqlite3.connect(path / "panel.db") as db:
            assert db.execute("SELECT count(*) FROM test_marker").fetchone() == (count,)
    history = [json.loads(line)["phase"] for line in (rollback / "history.jsonl").read_text().splitlines()]
    assert history == ["snapshot_verified", "candidate_started", "rollback_verified"]
    print("PASS: three binaries restored, snapshot row recovered, failed state retained")


if __name__ == "__main__":
    if os.geteuid() == 0 or not __debug__:
        raise SystemExit("Requires non-root Python with assertions")
    os.umask(0o077)
    with tempfile.TemporaryDirectory() as directory:
        exercise(Path(sys.argv[1]), Path(sys.argv[2]), Path(directory))
