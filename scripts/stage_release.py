import argparse
import hashlib
import os
import platform
import shutil
import tempfile
from pathlib import Path

from verify_release import PROGRAMS, verify


def stage(root, key, expected, destination):
    arch = {"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(platform.machine())
    if not arch:
        raise ValueError("Arsitektur belum didukung")
    if destination.is_symlink() or destination.exists():
        raise FileExistsError(destination)
    verify(root, key, expected)
    manifest = (root / "SHA256SUMS").read_bytes()
    if hashlib.sha256(manifest).hexdigest() != expected:
        raise ValueError("Manifest berubah")
    with tempfile.TemporaryDirectory(dir=destination.parent) as work:
        prepared = Path(work) / "bin"
        prepared.mkdir(mode=0o700)
        for name in PROGRAMS:
            relative = f"linux-{arch}/{name}"
            output = prepared / name
            with (root / relative).open("rb") as source, output.open("xb") as target:
                shutil.copyfileobj(source, target)
                target.flush()
                os.fsync(target.fileno())
            with output.open("rb") as stream:
                digest = hashlib.file_digest(stream, "sha256").hexdigest()
            if f"{digest}  {relative}".encode() not in manifest.splitlines():
                raise ValueError("Salinan tidak cocok")
            output.chmod(0o755)
        if destination.exists() or destination.is_symlink():
            raise FileExistsError(destination)
        prepared.rename(destination)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("root", type=Path)
    parser.add_argument("public_key", type=Path)
    parser.add_argument("manifest_sha256")
    parser.add_argument("destination", type=Path)
    args = parser.parse_args()
    if os.geteuid() == 0:
        parser.error("Jalankan staging dengan akun non-root")
    stage(args.root, args.public_key, args.manifest_sha256, args.destination)
    print("Tiga binary siap diperiksa. Layanan aktif tetap berjalan.")
