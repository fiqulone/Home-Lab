import http.client
import json
import os
import re
import secrets
import socket
import subprocess
import sys
import tempfile
from http.cookies import SimpleCookie
from pathlib import Path

from setup_test import panel_command, run


def otp(seed, at):
    return subprocess.check_output(
        ["oathtool", "--totp", "-b", "-N", at, "-"], input=seed + b"\n", timeout=5
    ).strip()


def request(path, endpoint, cookies, body=None, csrf=None):
    host = "homelabs.home.arpa:8443"
    client = http.client.HTTPConnection(host, timeout=5)
    client.sock = socket.socket(socket.AF_UNIX)
    client.sock.settimeout(5)
    client.sock.connect(str(path))
    headers = {
        "X-Real-IP": "127.0.0.1", "X-Forwarded-Proto": "https", "Origin": "https://" + host,
        "Content-Type": "application/json", "Cookie": cookies.output(header="", sep=";").strip(),
    }
    if csrf:
        headers["X-CSRF-Token"] = csrf
    client.request("GET" if body is None else "POST", endpoint,
                   None if body is None else json.dumps(body), headers)
    response = client.getresponse()
    for key, value in response.getheaders():
        if key.lower() == "set-cookie":
            parsed = SimpleCookie(value)
            for name, item in parsed.items():
                if item.value:
                    cookies[name] = item.value
                else:
                    cookies.pop(name, None)
    data = json.load(response)
    client.close()
    assert response.status == 200, (endpoint, response.status)
    if endpoint == "/lab/access/mfa/verify":
        return response.getheader("X-CSRF-Token")
    return data["data"]


def verify(binary, root):
    state = root / "state"
    credential = root / "credentials"
    runtime = root / "homelabs-access"
    credential.mkdir(mode=0o700)
    runtime.mkdir()
    runtime.chmod(0o750)
    key = credential / "homelabs-totp"
    key.write_bytes(secrets.token_bytes(32))
    key.chmod(0o400)
    os.environ.update(CREDENTIALS_DIRECTORY=str(credential), RUNTIME_DIRECTORY=str(runtime))
    password = secrets.token_urlsafe(32).encode()
    assert run(binary, str(state), [password, password]) == 0
    seeds = []

    def confirm(transcript):
        seeds.append(re.findall(rb"(?m)^([A-Z2-7]{32})\r?$", transcript)[-1])
        return otp(seeds[-1], "now")

    output = bytearray()
    assert run(binary, str(state), [password, confirm], mode="-enroll-mfa", capture=output) == 0
    codes = re.findall(rb"(?m)^([A-Z2-7]{26})\r?$", output)
    assert len(codes) == 8
    replacement = credential / "homelabs-totp-next"
    replacement.write_bytes(secrets.token_bytes(32))
    replacement.chmod(0o400)
    subprocess.run(panel_command(binary, "-state-dir", str(state), "-rotate-key"), check=True, timeout=10)
    replacement.replace(key)
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        port = probe.getsockname()[1]
    command = panel_command(binary, "-state-dir", str(state), "-access", "-listen", f"127.0.0.1:{port}")
    with subprocess.Popen(command, stderr=subprocess.PIPE) as server:
        try:
            assert json.loads(server.stderr.readline())["msg"] == "panel started"
            path = runtime / "access.sock"
            cookies = SimpleCookie()
            data = request(path, "/lab/access/login", cookies, {"username": "owner", "password": password.decode()})
            assert data["mfaRequired"] and "__Host-session" not in cookies
            csrf = request(path, "/lab/access/mfa/verify", cookies, {"code": otp(seeds[0], "now + 30 seconds").decode()})
            assert csrf
            assert request(path, "/lab/access/me", cookies)["role"] == "administrator"
            assert len(request(path, "/lab/passes", cookies)) == 1
            activity = request(path, "/lab/journal/events", cookies)
            assert activity["totp"] and activity["recoveryCount"] == 8
            assert activity["events"][0]["action"] == "session.start"
            assert request(path, "/lab/runs", cookies) == []
            assert request(path, "/lab/bench/online-kits", cookies) == []
            snapshot = request(path, "/lab/vitals/current", cookies)
            assert snapshot["ram"]["total"] > 0 and snapshot["storage"]["total"] > 0
            assert len(request(path, "/lab/vitals/history", cookies)) >= 1
            request(path, "/lab/access/logout", cookies, {}, csrf)
            assert not cookies
            server.terminate()
            assert server.wait(timeout=12) == 0
            logs = server.stderr.read()
            assert all(value not in logs for value in [password, *seeds, *codes])
        finally:
            if server.poll() is None:
                server.kill()


if __name__ == "__main__":
    if os.geteuid() == 0:
        raise RuntimeError("run as a non-root test account")
    with tempfile.TemporaryDirectory() as directory:
        verify(os.path.abspath(sys.argv[1]), Path(directory))
