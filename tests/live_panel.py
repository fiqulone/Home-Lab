import base64
import hashlib
import json
import os
import secrets
import socket
import subprocess
import sys
import tempfile
from contextlib import contextmanager
from pathlib import Path

from proxy_test import configure


@contextmanager
def panel(binary, root, port):
    env = dict(os.environ, CREDENTIALS_DIRECTORY=str(root), RUNTIME_DIRECTORY=str(root / "homelabs-access"))
    command = [binary, "-access", "-state-dir", str(root / "state"), "-listen", f"127.0.0.1:{port}"]
    with subprocess.Popen(command, env=env, stderr=subprocess.PIPE) as process:
        try:
            if json.loads(process.stderr.readline())["msg"] != "panel started":
                raise RuntimeError("Panel gagal dimulai")
            yield
        finally:
            process.terminate()
            try:
                process.wait(timeout=15)
            except subprocess.TimeoutExpired:
                process.kill()
                raise
            if process.returncode:
                raise RuntimeError("Panel gagal berhenti")


def verify(binary, root, mode):
    runtime = root / "homelabs-access"
    runtime.mkdir()
    runtime.chmod(0o750)
    key = root / "homelabs-totp"
    key.write_bytes(secrets.token_bytes(32))
    key.chmod(0o400)
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        port = probe.getsockname()[1]
    configure(runtime, 8443, port)
    public = subprocess.check_output(["openssl", "pkey", "-in", runtime / "privkey.pem", "-pubout", "-outform", "DER"])
    pin = base64.b64encode(hashlib.sha256(public).digest()).decode()
    nginx = [os.getenv("NGINX_BIN", "nginx"), "-p", str(runtime), "-c", str(runtime / "nginx.conf"), "-e", "stderr"]
    script = Path(__file__).parent / "e2e/live.cjs"
    subprocess.run(nginx, check=True, timeout=10)
    try:
        for phase in (mode, "restart"):
            with panel(binary, root, port):
                subprocess.run(["node", script, phase, root / "state", pin], check=True, timeout=90)
    finally:
        subprocess.run([*nginx, "-s", "quit"], check=True, timeout=10)


if __name__ == "__main__":
    if os.geteuid() == 0:
        raise SystemExit("Gunakan akun uji non-root")
    for mode in ("enroll", "defer"):
        with tempfile.TemporaryDirectory() as directory:
            verify(Path(sys.argv[1]).resolve(), Path(directory), mode)
