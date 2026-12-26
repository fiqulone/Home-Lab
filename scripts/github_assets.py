import argparse
import hashlib
import json
import shutil
import tempfile
import time
from pathlib import Path

from github_release import version
from verify_release import ARCHES, PROGRAMS


def prepare(candidate, tag, notes, destination):
    version(tag)
    if destination.exists() or destination.is_symlink():
        raise FileExistsError(destination)
    if len(notes.encode()) > 4096:
        raise ValueError("Catatan rilis terlalu panjang")
    with tempfile.TemporaryDirectory(dir=destination.parent) as folder:
        root = Path(folder) / "assets"
        root.mkdir(mode=0o700)
        lines = []
        for arch in ARCHES:
            for program in PROGRAMS:
                relative = f"linux-{arch}/{program}"
                output = root / f"{program}-linux-{arch}"
                shutil.copyfile(candidate / relative, output)
                with output.open("rb") as source:
                    digest = hashlib.file_digest(source, "sha256").hexdigest()
                lines.append(f"{digest}  {relative}\n")
        raw = (candidate / "SHA256SUMS").read_bytes()
        if raw != "".join(lines).encode():
            raise ValueError("Manifest tidak cocok")
        (root / "SHA256SUMS").write_bytes(raw)
        data = {"version": tag, "notes": notes, "expiresAt": int(time.time()) + 14 * 86400,
                "manifestSHA256": hashlib.sha256(raw).hexdigest()}
        encoded = json.dumps(data, ensure_ascii=False).encode()
        if len(encoded) > 8192:
            raise ValueError("Pengumuman melebihi 8192 byte")
        (root / "release.json").write_bytes(encoded)
        root.rename(destination)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("candidate", type=Path)
    parser.add_argument("tag")
    parser.add_argument("notes", type=Path)
    parser.add_argument("destination", type=Path)
    args = parser.parse_args()
    prepare(args.candidate, args.tag, args.notes.read_text(encoding="utf-8"), args.destination)
    print("Aset lokal siap ditinjau. Manifest dan pengumuman belum ditandatangani.")
