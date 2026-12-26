import argparse
import hashlib
import subprocess
from pathlib import Path


PROGRAMS = ("homelabs", "homelabs-worker", "homelabs-recovery")
ARCHES = ("amd64", "arm64")


def verify(root, public_key, expected):
    manifest = root / "SHA256SUMS"
    signature = root / "SHA256SUMS.sig"
    if manifest.is_symlink() or signature.is_symlink() or manifest.stat().st_size > 4096:
        raise ValueError("Manifest tidak valid")
    raw = manifest.read_bytes()
    if hashlib.sha256(raw).hexdigest() != expected:
        raise ValueError("Manifest berbeda dari rilis yang disetujui")
    subprocess.run(["openssl", "pkeyutl", "-verify", "-pubin", "-inkey", public_key,
                    "-rawin", "-in", manifest, "-sigfile", signature], check=True)
    lines = []
    for arch in ARCHES:
        directory = root / f"linux-{arch}"
        if directory.is_symlink() or not directory.is_dir():
            raise ValueError("Direktori binary tidak valid")
        for program in PROGRAMS:
            binary = directory / program
            if binary.is_symlink() or not binary.is_file():
                raise ValueError("Binary tidak valid")
            with binary.open("rb") as source:
                digest = hashlib.file_digest(source, "sha256").hexdigest()
            lines.append(f"{digest}  linux-{arch}/{program}\n")
    if raw != "".join(lines).encode():
        raise ValueError("Isi paket berbeda dari manifest")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("root", type=Path)
    parser.add_argument("public_key", type=Path)
    parser.add_argument("manifest_sha256")
    args = parser.parse_args()
    verify(args.root, args.public_key, args.manifest_sha256)
    print("Tanda tangan dan enam checksum valid")
