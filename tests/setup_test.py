import errno
import fcntl
import os
import pty
import secrets
import select
import signal
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path


def panel_command(binary, *args):
    emulator = os.getenv("TEST_EMULATOR")
    return [emulator, binary, *args] if emulator else [binary, *args]


def run(binary, directory, answers, interrupt=False, mode="-setup-admin", capture=None):
    command = panel_command(binary, "-state-dir", directory, mode, "Owner")
    pid, fd = pty.fork()
    if pid == 0:
        os.execv(command[0], command)
    transcript = bytearray()
    try:
        sent = 0
        while True:
            if not select.select([fd], [], [], 10)[0]:
                raise TimeoutError("setup did not finish")
            try:
                data = os.read(fd, 2048)
            except OSError as exc:
                if exc.errno != errno.EIO:
                    raise
                break
            if not data:
                break
            transcript.extend(data)
            if transcript.endswith(b": "):
                if interrupt:
                    os.kill(pid, signal.SIGINT)
                    interrupt = False
                    continue
                assert sent < len(answers)
                answer = answers[sent]
                if callable(answer):
                    answer = answer(bytes(transcript))
                os.write(fd, answer + b"\n")
                sent += 1
        assert sent == len(answers)
        assert not interrupt
        assert all(secret not in transcript for secret in answers if not callable(secret))
        if capture is not None:
            capture.extend(transcript)
    except BaseException:
        os.kill(pid, signal.SIGKILL)
        raise
    finally:
        os.close(fd)
        status = os.waitpid(pid, 0)[1]
    return os.waitstatus_to_exitcode(status)


def verify(binary):
    if os.geteuid() == 0:
        raise RuntimeError("run as a non-root test account")
    with tempfile.TemporaryDirectory() as directory:
        command = panel_command(binary, "-state-dir", directory, "-setup-admin", "Owner")
        result = subprocess.run(command, start_new_session=True, stdin=subprocess.DEVNULL,
                                capture_output=True, timeout=5)
        assert result.returncode == 1
        assert not Path(directory, "panel.db").exists()
        assert run(binary, directory, [], interrupt=True) == 1
        handle = os.open(directory, os.O_DIRECTORY)
        try:
            fcntl.flock(handle, fcntl.LOCK_EX)
            assert run(binary, directory, []) == 1
        finally:
            os.close(handle)
        secret = secrets.token_urlsafe(32).encode()
        assert run(binary, directory, [secret, secrets.token_urlsafe(32).encode()]) == 1
        assert run(binary, directory, [secret, secret]) == 0
        assert run(binary, directory, []) == 1
        path = Path(directory, "panel.db")
        assert secret not in path.read_bytes()
        with sqlite3.connect(path) as db:
            rows = db.execute("""
                SELECT username, role, password_algorithm, password_version, memory_kib,
                       iterations, parallelism, length(salt), length(password_hash), mfa_enabled
                FROM users JOIN initial_setup ON users.id=initial_setup.administrator_id
            """).fetchall()
            assert rows == [("owner", "administrator", "argon2id", 19, 65536, 3, 2, 16, 32, 0)]


if __name__ == "__main__":
    verify(os.path.abspath(sys.argv[1]))
