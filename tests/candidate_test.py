import argparse
import hashlib
import json
import os
import platform
import subprocess
import sys
from pathlib import Path


TESTS = Path(__file__).resolve().parent
MACHINES = {"x86_64": "amd64", "aarch64": "arm64"}


def check(candidate, emulator, live):
    native = MACHINES[platform.machine()]
    arches = [native]
    if emulator:
        if native != "amd64":
            raise ValueError("Emulasi ARM64 memerlukan host AMD64")
        arches.append("arm64")
    manifest = (candidate / "SHA256SUMS").read_bytes()
    env = os.environ.copy()
    env.pop("TEST_EMULATOR", None)
    env.pop("PYTHONOPTIMIZE", None)
    for arch in arches:
        name = f"linux-{arch}/homelabs"
        binary = candidate / name
        with binary.open("rb") as source:
            digest = hashlib.file_digest(source, "sha256").hexdigest()
        if manifest.splitlines().count(f"{digest}  {name}".encode()) != 1:
            raise ValueError(f"Checksum tidak cocok: {name}")
        target = env if arch == native else dict(env, TEST_EMULATOR=str(emulator))
        for scenario in ("setup", "access", "server"):
            subprocess.run([sys.executable, TESTS / f"{scenario}_test.py", binary], env=target, check=True)
            print(arch, scenario, "OK", flush=True)
    binary = candidate / f"linux-{native}/homelabs"
    if live:
        subprocess.run([sys.executable, TESTS / "live_panel.py", binary], env=env, check=True)
    report = json.loads(subprocess.check_output([sys.executable, TESTS / "performance/panel.py", binary], env=env))
    report["manifest_sha256"] = hashlib.sha256(manifest).hexdigest()
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    if os.geteuid() == 0:
        raise SystemExit("Gunakan akun uji non-root")
    parser = argparse.ArgumentParser()
    parser.add_argument("candidate", type=Path)
    parser.add_argument("--qemu-aarch64", type=Path)
    parser.add_argument("--live", action="store_true")
    args = parser.parse_args()
    check(args.candidate.resolve(), args.qemu_aarch64, args.live)
