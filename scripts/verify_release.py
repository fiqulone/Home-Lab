import argparse
import hashlib
import subprocess
from pathlib import Path


PROGRAMS = ("homelabs", "homelabs-worker", "homelabs-recovery")
ARCHES = ("amd64", "arm64")


def authenticate(key, path):
    signature = path.with_name(path.name + ".sig")
    if signature.is_symlink() or not signature.is_file() or signature.stat().st_size != 64:
        raise ValueError("Tanda tangan tidak valid")
    public = subprocess.check_output(["openssl", "pkey", "-pubin", "-in", key, "-pubout", "-outform", "DER"],
                                     stderr=subprocess.DEVNULL, timeout=10)
    if len(public) != 44 or not public.startswith(bytes.fromhex("302a300506032b6570032100")):
        raise ValueError("Kunci publik harus Ed25519")
    subprocess.run(["openssl", "pkeyutl", "-verify", "-pubin", "-inkey", key,
                    "-rawin", "-in", path, "-sigfile", signature], check=True,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=10)


def verify(root, public_key, expected):
    manifest = root / "SHA256SUMS"
    if manifest.is_symlink() or not manifest.is_file() or manifest.stat().st_size > 4096:
        raise ValueError("Manifest tidak valid")
    raw = manifest.read_bytes()
    if hashlib.sha256(raw).hexdigest() != expected:
        raise ValueError("Manifest berbeda dari rilis yang disetujui")
    authenticate(public_key, manifest)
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
