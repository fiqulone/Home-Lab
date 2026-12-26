import hashlib
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from io import StringIO
from pathlib import Path
from unittest.mock import patch

import build
from package_candidate import package


class CandidateTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.candidate = root / "candidate"
        self.enterContext(patch.object(build, "ROOT", root))
        self.enterContext(patch.object(sys, "argv", ["build.py", "--candidate", str(self.candidate)]))
        self.enterContext(redirect_stdout(StringIO()))
        self.enterContext(redirect_stderr(StringIO()))

    def compile_fixture(self, work, output, version=None):
        for arch in build.ARCHES:
            target = output / f"linux-{arch}"
            target.mkdir(parents=True)
            for program in build.PROGRAMS:
                (target / program).write_bytes(f"{arch}/{program}".encode())

    def test_manifest_and_existing_candidate(self):
        with patch.object(build, "build", side_effect=self.compile_fixture) as compiler:
            build.main()
            manifest = (self.candidate / "SHA256SUMS").read_text()
            self.assertEqual(len(manifest.splitlines()), 6)
            for line in manifest.splitlines():
                digest, name = line.split("  ")
                self.assertEqual(digest, hashlib.sha256((self.candidate / name).read_bytes()).hexdigest())
            with self.assertRaises(SystemExit):
                build.main()
            self.assertEqual(compiler.call_count, 2)
            self.assertEqual(manifest, (self.candidate / "SHA256SUMS").read_text())

    def test_reject_different_builds(self):
        def different(work, output, version):
            self.compile_fixture(work, output)
            (output / "linux-arm64/homelabs").write_text(output.name)

        with patch.object(build, "build", side_effect=different):
            with self.assertRaisesRegex(RuntimeError, "non-reproducible"):
                build.main()
        self.assertFalse(self.candidate.exists())

    def test_packaging(self):
        with patch.object(build, "build", side_effect=self.compile_fixture):
            build.main()
        target = self.candidate.parent / "first.tar"
        digest = package(self.candidate, target)
        (self.candidate / "unrelated").write_bytes(b"ignored")
        self.assertEqual(digest, package(self.candidate, target.with_name("second.tar")))
        with self.assertRaises(FileExistsError):
            package(self.candidate, target)
        (self.candidate / "linux-amd64/homelabs").write_bytes(b"changed")
        rejected = target.with_name("rejected.tar")
        with self.assertRaises(ValueError):
            package(self.candidate, rejected)
        self.assertFalse(rejected.exists())
