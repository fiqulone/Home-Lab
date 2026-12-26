import hashlib
import subprocess
import tempfile
import unittest
from pathlib import Path

from verify_release import ARCHES, PROGRAMS, verify
from stage_release import stage
from prepare_install import prepare_install


class ReleaseTest(unittest.TestCase):
    def test_signed_fixture(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            secret = root / "private.pem"
            public = root / "public.pem"
            manifest = root / "SHA256SUMS"
            signature = root / "SHA256SUMS.sig"
            subprocess.run(["openssl", "genpkey", "-algorithm", "ED25519", "-out", secret], check=True)
            subprocess.run(["openssl", "pkey", "-in", secret, "-pubout", "-out", public], check=True)
            lines = []
            for arch in ARCHES:
                directory = root / f"linux-{arch}"
                directory.mkdir()
                for name in PROGRAMS:
                    binary = directory / name
                    binary.write_bytes(f"{arch}-{name}".encode())
                    lines.append(f"{hashlib.sha256(binary.read_bytes()).hexdigest()}  {binary.relative_to(root)}\n")
            manifest.write_text("".join(lines))
            expected = hashlib.sha256(manifest.read_bytes()).hexdigest()
            subprocess.run(["openssl", "pkeyutl", "-sign", "-inkey", secret, "-rawin", "-in", manifest,
                            "-out", signature], check=True)
            verify(root, public, expected)
            installer = Path(__file__).resolve().parents[1] / "install.sh"
            subprocess.run([installer, "--check", root, public, expected], check=True)
            image = root / "image"
            prepare_install(root, public, expected, image)
            self.assertEqual((image / "usr/local/bin/homelabs").stat().st_mode & 0o777, 0o755)
            self.assertIn("-access", (image / "etc/systemd/system/homelabs.service.d/access.conf").read_text())
            with self.assertRaises(FileExistsError):
                prepare_install(root, public, expected, image)
            target = root / "staged"
            stage(root, public, expected, target)
            self.assertEqual({p.name for p in target.iterdir()}, set(PROGRAMS))
            with self.assertRaises(FileExistsError):
                stage(root, public, expected, target)
            with self.assertRaises(ValueError):
                verify(root, public, "0" * 64)
            binary.write_bytes(b"changed")
            rejected = subprocess.run([installer, "--check", root, public, expected], capture_output=True)
            self.assertNotEqual(rejected.returncode, 0)
            with self.assertRaises(ValueError):
                prepare_install(root, public, expected, root / "bad-image")
            self.assertFalse((root / "bad-image").exists())
            with self.assertRaises(ValueError):
                stage(root, public, expected, root / "rejected")
            self.assertFalse((root / "rejected").exists())
            with self.assertRaises(ValueError):
                verify(root, public, expected)
            signature.write_bytes(bytes(64))
            with self.assertRaises(subprocess.CalledProcessError):
                verify(root, public, expected)
