import argparse
import json
import os
import shutil
import sqlite3
import subprocess
import time
from pathlib import Path

from stage_release import stage


def integrity(path):
    db = sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)
    try:
        if db.execute("PRAGMA integrity_check").fetchall() != [("ok",)]:
            raise ValueError("Snapshot tidak konsisten")
    finally:
        db.close()


def event(work, phase):
    with (work / "history.jsonl").open("a", encoding="utf-8") as stream:
        stream.write(json.dumps({"at": int(time.time()), "phase": phase}) + "\n")
        stream.flush()
        os.fsync(stream.fileno())
    print(phase, flush=True)


def checkpoint(work, installed, state):
    result = subprocess.check_output([installed / "homelabs", "-state-dir", state, "-backup-panel"],
                                     text=True, timeout=60)
    snapshot = Path(result.strip())
    if snapshot.parent != state or snapshot.is_symlink() or not snapshot.name.startswith("panel-"):
        raise ValueError("Snapshot tidak valid")
    integrity(snapshot)
    shutil.copyfile(snapshot, work / "snapshot.db")
    integrity(work / "snapshot.db")
    event(work, "snapshot_verified")


def health(binary, state):
    with subprocess.Popen([binary, "-state-dir", state, "-listen", "127.0.0.1:18084"],
                          stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL) as process:
        try:
            result = subprocess.check_output(["curl", "-fsS", "--retry", "5", "--retry-all-errors",
                                              "--retry-delay", "1", "--unix-socket", state / "health.sock",
                                              "http://localhost/lab/bench/health"], timeout=15,
                                             stderr=subprocess.DEVNULL)
            if process.poll() is not None or json.loads(result)["data"]["status"] != "ok":
                raise RuntimeError("Health gagal")
        finally:
            process.terminate()
            try:
                process.wait(timeout=15)
            except subprocess.TimeoutExpired:
                process.kill()
                raise
    if process.returncode != 0:
        raise RuntimeError("Shutdown gagal")
    integrity(state / "panel.db")


def trial(work, installed, candidate, state, check=health):
    checkpoint(work, installed, state)
    previous = work / "previous"
    installed.rename(previous)
    try:
        candidate.rename(installed)
        event(work, "candidate_started")
        check(installed / "homelabs", state)
        event(work, "candidate_verified")
    except Exception:
        if installed.exists():
            installed.rename(work / "failed-binaries")
        previous.rename(installed)
        state.rename(work / "failed-state")
        state.mkdir(mode=0o700)
        shutil.copyfile(work / "snapshot.db", state / "panel.db")
        integrity(state / "panel.db")
        health(installed / "homelabs", state)
        event(work, "rollback_verified")
        raise


def rehearse(old, new, key, old_hash, new_hash, work):
    work.mkdir(mode=0o700)
    installed = work / "installed"
    candidate = work / "candidate"
    state = work / "state"
    state.mkdir(mode=0o700)
    stage(old, key, old_hash, installed)
    stage(new, key, new_hash, candidate)
    event(work, "packages_verified")
    health(installed / "homelabs", state)
    trial(work, installed, candidate, state)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("old", type=Path)
    parser.add_argument("new", type=Path)
    parser.add_argument("key", type=Path)
    parser.add_argument("old_hash")
    parser.add_argument("new_hash")
    parser.add_argument("work", type=Path)
    args = parser.parse_args()
    if os.geteuid() == 0:
        parser.error("Gunakan akun uji non-root")
    os.umask(0o077)
    rehearse(args.old, args.new, args.key, args.old_hash, args.new_hash, args.work.absolute())
