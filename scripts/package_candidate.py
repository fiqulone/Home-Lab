import argparse
import hashlib
import io
import tarfile
import tempfile
from pathlib import Path

from verify_release import ARCHES, PROGRAMS


def add(archive, name, source, size, mode):
    entry = tarfile.TarInfo(name)
    entry.size = size
    entry.mode = mode
    archive.addfile(entry, source)


def package(root, output):
    manifest = root / "SHA256SUMS"
    if manifest.is_symlink() or not manifest.is_file() or manifest.stat().st_size > 4096:
        raise ValueError("Manifest tidak valid")
    raw = manifest.read_bytes()
    lines = []
    with tempfile.TemporaryDirectory(dir=output.parent) as work:
        bundle = Path(work) / "candidate.tar"
        with tarfile.open(bundle, "w", format=tarfile.USTAR_FORMAT) as archive:
            add(archive, "SHA256SUMS", io.BytesIO(raw), len(raw), 0o644)
            for arch in ARCHES:
                directory = root / f"linux-{arch}"
                if directory.is_symlink() or not directory.is_dir():
                    raise ValueError("Direktori tidak valid")
                for program in PROGRAMS:
                    binary = directory / program
                    if binary.is_symlink() or not binary.is_file():
                        raise ValueError("Binary tidak valid")
                    name = binary.relative_to(root).as_posix()
                    with binary.open("rb") as stream:
                        add(archive, name, stream, binary.stat().st_size, 0o755)
        with tarfile.open(bundle, "r:") as archive:
            for member in archive:
                if member.name == "SHA256SUMS":
                    continue
                with archive.extractfile(member) as stream:
                    digest = hashlib.file_digest(stream, "sha256").hexdigest()
                lines.append(f"{digest}  {member.name}\n")
        if "".join(lines).encode() != raw:
            raise ValueError("Isi arsip berbeda dari manifest")
        with bundle.open("rb") as stream:
            checksum = hashlib.file_digest(stream, "sha256").hexdigest()
        output.hardlink_to(bundle)
        return checksum


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("candidate", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    print(f"{package(args.candidate, args.output)}  {args.output.name}")
