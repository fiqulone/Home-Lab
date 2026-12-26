import argparse
import hashlib
import json
import os
import re
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

from verify_release import ARCHES, PROGRAMS, verify


DEFAULT_REPOSITORY = "fiqulone/Home-Lab"
HOSTS = {"github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com"}
VERSION = re.compile(r"v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})")
REPOSITORY = re.compile(r"[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_-][A-Za-z0-9_.-]{0,99}")


def version(value):
    match = VERSION.fullmatch(value)
    if not match:
        raise ValueError("Versi harus vX.Y.Z")
    return tuple(map(int, match.groups()))


class GitHubRedirect(urllib.request.HTTPRedirectHandler):
    max_redirections = 4

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        url = urllib.parse.urlsplit(newurl)
        if url.scheme != "https" or url.netloc not in HOSTS:
            raise ValueError("Tujuan pengalihan ditolak")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def download(url, target, limit):
    opener = urllib.request.build_opener(GitHubRedirect())
    request = urllib.request.Request(url, headers={"User-Agent": "HomeLabs-Release/1"})
    deadline = time.monotonic() + 180
    with opener.open(request, timeout=20) as response, target.open("xb") as output:
        if response.status != 200:
            raise ValueError("Respons GitHub tidak lengkap")
        total = 0
        while chunk := response.read(min(65536, limit - total + 1)):
            total += len(chunk)
            if total > limit or time.monotonic() > deadline:
                raise ValueError("Batas unduhan terlampaui")
            output.write(chunk)
        if not total:
            raise ValueError("Aset kosong")


def authenticate(key, path):
    signature = path.with_name(path.name + ".sig")
    if signature.stat().st_size != 64:
        raise ValueError("Ukuran tanda tangan tidak valid")
    public = subprocess.check_output(["openssl", "pkey", "-pubin", "-in", key, "-pubout", "-outform", "DER"],
                                     stderr=subprocess.DEVNULL, timeout=10)
    if len(public) != 44 or not public.startswith(bytes.fromhex("302a300506032b6570032100")):
        raise ValueError("Kunci publik harus Ed25519")
    subprocess.run(["openssl", "pkeyutl", "-verify", "-pubin", "-inkey", key,
                    "-rawin", "-in", path, "-sigfile", signature], check=True,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=10)


def announcement(root, key, current):
    path = root / "release.json"
    authenticate(key, path)
    release = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(release, dict) or set(release) != {"version", "notes", "expiresAt", "manifestSHA256"}:
        raise ValueError("Format pengumuman tidak valid")
    now = int(time.time())
    if not isinstance(release["expiresAt"], int) or not now < release["expiresAt"] <= now + 30 * 86400:
        raise ValueError("Masa berlaku pengumuman tidak valid")
    if not isinstance(release["notes"], str) or len(release["notes"].encode()) > 4096:
        raise ValueError("Catatan rilis tidak valid")
    if not re.fullmatch("[0-9a-f]{64}", release["manifestSHA256"]):
        raise ValueError("Hash manifest tidak valid")
    if version(release["version"]) <= version(current):
        raise ValueError("Rilis bukan pembaruan untuk versi terpasang")
    return release


def fetch(repository, current, key, destination, metadata_only=False, *, initial=None):
    if not REPOSITORY.fullmatch(repository):
        raise ValueError("Repositori harus OWNER/REPO")
    version(current)
    if destination.exists() or destination.is_symlink():
        raise FileExistsError(destination)
    base = f"https://github.com/{repository}/releases"
    with tempfile.TemporaryDirectory(dir=destination.parent) as folder:
        root = Path(folder) / "release"
        root.mkdir(mode=0o700)
        source = "latest/download"
        if initial:
            version(initial[0])
            source = f"download/{initial[0]}"
        for name, limit in (("release.json", 8192), ("release.json.sig", 64)):
            download(f"{base}/{source}/{name}", root / name, limit)
        release = announcement(root, key, current)
        if initial and (release["version"], release["manifestSHA256"]) != initial:
            raise ValueError("Tag atau manifest belum disetujui")
        if not metadata_only:
            tagged = f"{base}/download/{release['version']}"
            manifest = root / "SHA256SUMS"
            download(f"{tagged}/SHA256SUMS", manifest, 4096)
            if hashlib.sha256(manifest.read_bytes()).hexdigest() != release["manifestSHA256"]:
                raise ValueError("Manifest tidak sesuai pengumuman")
            download(f"{tagged}/SHA256SUMS.sig", root / "SHA256SUMS.sig", 64)
            authenticate(key, manifest)
            for arch in ARCHES:
                directory = root / f"linux-{arch}"
                directory.mkdir()
                for program in PROGRAMS:
                    download(f"{tagged}/{program}-linux-{arch}", directory / program, 96 * 1024 * 1024)
            verify(root, key, release["manifestSHA256"])
            announcement(root, key, current)
        root.rename(destination)
        return release


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("repository", nargs="?", default=DEFAULT_REPOSITORY)
    parser.add_argument("current")
    parser.add_argument("public_key", type=Path)
    parser.add_argument("destination", type=Path)
    parser.add_argument("--metadata-only", action="store_true")
    args = parser.parse_args()
    if os.geteuid() == 0:
        parser.error("Gunakan akun unduhan non-root")
    try:
        result = fetch(args.repository, args.current, args.public_key, args.destination, args.metadata_only)
    except urllib.error.HTTPError as error:
        if error.code == 404:
            raise SystemExit("Rilis atau aset GitHub belum tersedia (HTTP 404).") from None
        raise SystemExit(f"GitHub: HTTP {error.code}") from None
    except (OSError, ValueError, TypeError, subprocess.SubprocessError, urllib.error.URLError) as error:
        raise SystemExit(f"Pembaruan tidak disiapkan: {type(error).__name__}") from None
    print(result["version"], result["manifestSHA256"])
