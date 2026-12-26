import argparse
import os
import shutil
import tempfile
from pathlib import Path

from stage_release import stage


SYSTEMD = Path(__file__).resolve().parents[1] / "deploy/systemd"
CONFIG = {
    "volumes.tmpfiles": "etc/tmpfiles.d/homelabs-volumes.conf",
    "homelabs.conf": "etc/sysusers.d/homelabs.conf",
    "homelabs.service": "etc/systemd/system/homelabs.service",
    "homelabs-worker@.service": "etc/systemd/system/homelabs-worker@.service",
    "access.conf": "etc/systemd/system/homelabs.service.d/access.conf",
    "homelabs-worker@system.service.d/inventory.conf":
        "etc/systemd/system/homelabs-worker@system.service.d/inventory.conf",
}


def prepare_install(package, key, digest, destination):
    if os.path.lexists(destination):
        raise FileExistsError(destination)
    with tempfile.TemporaryDirectory(dir=destination.parent) as temp:
        root = Path(temp) / "image"
        binaries = root / "usr/local/bin"
        binaries.parent.mkdir(parents=True)
        stage(package, key, digest, binaries)
        binaries.chmod(0o755)
        for name, relative in CONFIG.items():
            source = SYSTEMD / name
            if source.is_symlink() or not source.is_file():
                raise ValueError(name)
            target = root / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(source, target)
            target.chmod(0o644)
        root.chmod(0o700)
        root.rename(destination)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("package", type=Path)
    parser.add_argument("key", type=Path)
    parser.add_argument("digest")
    parser.add_argument("destination", type=Path)
    args = parser.parse_args()
    if os.geteuid() == 0:
        for path in (args.package, args.key, args.destination.parent):
            info = path.lstat()
            if path.is_symlink() or info.st_uid != 0 or info.st_mode & 0o022:
                parser.error("Gunakan jalur milik root tanpa izin tulis grup atau publik")
    prepare_install(args.package, args.key, args.digest, args.destination)
