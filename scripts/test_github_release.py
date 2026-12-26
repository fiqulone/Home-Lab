import hashlib
import json
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from github_assets import prepare
from github_release import GitHubRedirect, fetch
from verify_release import ARCHES, PROGRAMS


class GitHubTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        self.key = root / "key"
        self.public = root / "publisher.pem"
        self.assets = root / "assets"
        self.output = root / "output"
        subprocess.run(["openssl", "genpkey", "-algorithm", "ED25519", "-out", self.key], check=True)
        subprocess.run(["openssl", "pkey", "-in", self.key, "-pubout", "-out", self.public], check=True)
        lines = []
        for arch in ARCHES:
            directory = root / f"linux-{arch}"
            directory.mkdir()
            for name in PROGRAMS:
                path = directory / name
                path.write_bytes(f"{arch}-{name}".encode())
                lines.append(f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.relative_to(root)}\n")
        (root / "SHA256SUMS").write_text("".join(lines))
        prepare(root, "v1.10.0", "Rilis uji", self.assets)
        self.sign("release.json")
        self.sign("SHA256SUMS")
        self.requests = []
        self.enterContext(patch("github_release.download", self.download))

    def sign(self, name):
        subprocess.run(["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", self.key,
                        "-in", self.assets / name, "-out", self.assets / (name + ".sig")], check=True)

    def download(self, url, path, limit):
        name = url.rsplit("/", 1)[1]
        route = "latest/download" if name.startswith("release.json") and not getattr(self, "initial", False) else "download/v1.10.0"
        self.assertEqual(url, f"https://github.com/example/home-labs/releases/{route}/{name}")
        self.requests.append(name)
        self.assertLessEqual((self.assets / name).stat().st_size, limit)
        shutil.copyfile(self.assets / name, path)

    def get(self, current="v1.9.0", metadata=False):
        return fetch("example/home-labs", current, self.public, self.output, metadata)

    def test_signed_update(self):
        self.assertEqual(self.get()["version"], "v1.10.0")
        self.assertEqual(len(self.requests), 10)
        with self.assertRaises(FileExistsError):
            self.get()

    def test_metadata_only(self):
        self.get(metadata=True)
        self.assertEqual(self.requests, ["release.json", "release.json.sig"])

    def test_initial_install(self):
        self.initial = True
        args = ("example/home-labs", "v0.0.0", self.public, self.output)
        with self.assertRaises(ValueError):
            fetch(*args, initial=("v1.10.0", "0" * 64))
        self.assertFalse(self.output.exists())
        digest = hashlib.sha256((self.assets / "SHA256SUMS").read_bytes()).hexdigest()
        fetch(*args, initial=("v1.10.0", digest))
        self.assertTrue((self.output / "linux-arm64/homelabs").is_file())

    def test_modified_binary(self):
        (self.assets / "homelabs-worker-linux-arm64").write_bytes(b"modified")
        with self.assertRaises(ValueError):
            self.get()
        self.assertFalse(self.output.exists())

    def test_wrong_signature(self):
        (self.assets / "release.json.sig").write_bytes(bytes(64))
        with self.assertRaises(subprocess.CalledProcessError):
            self.get()
        self.assertEqual(len(self.requests), 2)
        self.assertFalse(self.output.exists())

    def test_version_and_expiry(self):
        for current in ("v2.0.0", "v1.10.0", "(devel)"):
            with self.assertRaises(ValueError):
                self.get(current)
        path = self.assets / "release.json"
        path.write_text(json.dumps(dict(json.loads(path.read_text()), expiresAt=1)))
        self.sign("release.json")
        with self.assertRaises(ValueError):
            self.get()
        self.assertFalse(self.output.exists())

    def test_sources(self):
        with self.assertRaises(ValueError):
            fetch("https://example.org", "v1.0.0", self.public, self.output)
        for url in ("http://github.com/", "https://example.org/", "https://github.com@example.org/"):
            with self.assertRaises(ValueError):
                GitHubRedirect().redirect_request(None, None, 302, "", {}, url)
        self.assertEqual(self.requests, [])
