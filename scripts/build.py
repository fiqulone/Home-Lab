import argparse
import filecmp
import hashlib
import os
import re
import shutil
import subprocess
import tempfile
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
ARCHES = {"amd64": 62, "arm64": 183}
PROGRAMS = ("homelabs", "homelabs-worker", "homelabs-recovery")


def build(work, output, version=None):
    frontend = work / "frontend"
    backend = work / "backend"
    shutil.copytree(ROOT / "frontend", frontend, ignore=shutil.ignore_patterns(
        "node_modules", "design", "dist", ".env", ".env.*"
    ))
    shutil.copytree(ROOT / "backend", backend, ignore=shutil.ignore_patterns("dist", "*.db"))
    env = dict(os.environ, GOWORK="off", GOTOOLCHAIN="local", GOFLAGS="", CGO_ENABLED="0",
               GOOS="linux", GOAMD64="v1", GOARM64="v8.0", GOCACHE=str(work / "cache"),
               TZ="UTC", LC_ALL="C", NODE_ENV="production")
    subprocess.run(["npm", "ci", "--include=dev", "--ignore-scripts", "--no-audit", "--no-fund"],
                   cwd=frontend, env=env, check=True)
    subprocess.run(["npm", "run", "build"], cwd=frontend, env=env, check=True)
    flags = ["-ldflags", f"-X homelabs/internal/modules/settings.BuildVersion={version}"] if version else []
    for arch, machine in ARCHES.items():
        target = output / f"linux-{arch}"
        target.mkdir(parents=True)
        subprocess.run([
            "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", *flags, "-o", str(target),
            *[f"./cmd/{name}" for name in PROGRAMS],
        ], cwd=backend, env=dict(env, GOARCH=arch), check=True)
        for name in PROGRAMS:
            with (target / name).open("rb") as binary:
                header = binary.read(20)
            if header[:6] != b"\x7fELF\x02\x01" or int.from_bytes(header[18:20], "little") != machine:
                raise RuntimeError(f"unexpected ELF target: {arch}/{name}")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--candidate", type=Path)
    parser.add_argument("--version")
    args = parser.parse_args()
    candidate = args.candidate
    if args.version is not None and not re.fullmatch(r"v(?:0|[1-9][0-9]{0,5})(?:\.(?:0|[1-9][0-9]{0,5})){2}", args.version):
        parser.error("Gunakan versi stabil vX.Y.Z")
    if candidate and candidate.exists():
        parser.error("Gunakan direktori kandidat baru")
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        first, second = root / "first", root / "second"
        for output in (first, second):
            with tempfile.TemporaryDirectory(dir=root) as work:
                build(Path(work), output, args.version)
        checksums = []
        for arch in ARCHES:
            for name in PROGRAMS:
                path = Path(f"linux-{arch}") / name
                if not filecmp.cmp(first / path, second / path, shallow=False):
                    raise RuntimeError(f"non-reproducible build: {path}")
                with (first / path).open("rb") as binary:
                    digest = hashlib.file_digest(binary, "sha256").hexdigest()
                checksums.append(f"{digest}  {path}")
        (first / "SHA256SUMS").write_text("\n".join(checksums) + "\n")
        shutil.copytree(first, candidate or ROOT / "dist", dirs_exist_ok=candidate is None)
        print("\n".join(checksums))


if __name__ == "__main__":
    main()
