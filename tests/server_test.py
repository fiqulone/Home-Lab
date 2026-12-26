import http.client
import json
import os
import socket
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path


def verify(binary, directory):
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        host, port = probe.getsockname()
    command = [binary, "-listen", f"{host}:{port}", "-state-dir", directory]
    if emulator := os.getenv("TEST_EMULATOR"):
        command.insert(0, emulator)
    path = Path(directory, "health.sock")
    with subprocess.Popen(command, stderr=subprocess.PIPE, text=True) as panel:
        try:
            assert json.loads(panel.stderr.readline())["msg"] == "panel started"
            assert path.stat().st_mode & 0o777 == 0o600
            public = http_client(host, port)
            assert public.status == 404
            assert json.load(public)["error"]["requestId"] == public.getheader("X-Request-ID")
            with socket.socket(socket.AF_UNIX) as local:
                local.settimeout(5)
                local.connect(str(path))
                request = b"GET /lab/bench/health HTTP/1.1\r\nHost: localhost\r\n\r\n"
                local.sendall(request)
                response = http_response(local)
                assert response.status == 200
                assert json.load(response) == {"data": {"status": "ok"}}
                with sqlite3.connect(Path(directory, "panel.db")) as db:
                    db.execute("BEGIN EXCLUSIVE")
                    local.sendall(request)
                    local.settimeout(0.15)
                    try:
                        local.recv(1, socket.MSG_PEEK)
                        raise AssertionError("database check did not block")
                    except TimeoutError:
                        pass
                    local.settimeout(5)
                    panel.terminate()
                    assert http_response(local).status == 503
            assert panel.wait(timeout=12) == 0
            assert not path.exists()
            logs = panel.stderr.read()
            assert "private-value" not in logs
            assert json.loads(logs.splitlines()[-1])["msg"] == "panel stopped"
        finally:
            if panel.poll() is None:
                panel.kill()
    verify_restart(command, Path(directory, "panel.db"))


def verify_restart(command, database):
    with subprocess.Popen(command, stderr=subprocess.PIPE, text=True) as panel:
        try:
            assert json.loads(panel.stderr.readline())["msg"] == "panel started"
            with sqlite3.connect(database) as db:
                db.execute("""
                    INSERT INTO jobs(id, actor, profile, request_key, state, progress, created_at, updated_at)
                    VALUES ('crashed', 'fixture', 'system', 'crash', 'running', 20, datetime('now'), datetime('now'))
                """)
            panel.kill()
            assert panel.wait(timeout=5) == -9
        finally:
            if panel.poll() is None:
                panel.kill()
    with sqlite3.connect(database) as db:
        db.execute("""
            INSERT INTO jobs(id, actor, profile, kind, request_key, state, progress, created_at, updated_at)
            VALUES ('deploy', 'fixture', 'docker', 'application.deploy', 'deploy/once', 'running', 65, datetime('now'), datetime('now'))
        """)
        db.execute("INSERT INTO deployments VALUES ('deploy','expired','demo',?)", (b'{}',))
        db.execute("""
            INSERT INTO jobs(id, actor, profile, request_key, state, progress, created_at, updated_at)
            VALUES ('restart', 'fixture', 'system', 'once', 'running', 35, datetime('now'), datetime('now'))
        """)
    with subprocess.Popen(command, stderr=subprocess.PIPE, text=True) as panel:
        try:
            assert json.loads(panel.stderr.readline())["msg"] == "panel started"
            with sqlite3.connect(database) as db:
                assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
                assert db.execute("SELECT state,progress FROM jobs WHERE id='crashed'").fetchone() == ("interrupted",20)
                assert db.execute("""
                    SELECT state, progress, sequence FROM jobs WHERE id='restart'
                """).fetchone() == ("interrupted", 35, 2)
                assert db.execute("""
                    SELECT state, progress, sequence FROM jobs WHERE id='deploy'
                """).fetchone() == ("interrupted", 65, 2)
                assert db.execute("""
                    SELECT action FROM audit_events WHERE event_ref='deploy'
                """).fetchone() == ("application.interrupted",)
                assert db.execute("""
                    SELECT state FROM job_events WHERE job_id='restart' ORDER BY sequence
                """).fetchall() == [("running",), ("interrupted",)]
            panel.terminate()
            assert panel.wait(timeout=12) == 0
        finally:
            if panel.poll() is None:
                panel.kill()


def http_client(host, port):
    client = http.client.HTTPConnection(host, port, timeout=5)
    client.request("GET", "/lab/bench/health?q=private-value", headers={"Connection": "close"})
    return client.getresponse()


def http_response(sock):
    response = http.client.HTTPResponse(sock)
    response.begin()
    return response


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        verify(os.path.abspath(sys.argv[1]), directory)
