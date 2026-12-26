import gzip
import hashlib
import http.client
import json
import os
import re
import socket
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path


def sample(pid):
    root = Path("/proc") / str(pid)
    fields = (root / "stat").read_text().rsplit(")", 1)[1].split()
    ticks = int(fields[11]) + int(fields[12])
    rss = int((root / "statm").read_text().split()[1])
    return time.monotonic(), ticks / os.sysconf("SC_CLK_TCK"), rss * os.sysconf("SC_PAGE_SIZE")


def usage(start, end):
    elapsed = end[0] - start[0]
    return {"seconds": round(elapsed, 3), "cpu_one_core_pct": round(100 * (end[1] - start[1]) / elapsed, 2),
            "end_rss_mib": round(end[2] / 1048576, 2)}


def measure(binary, state):
    with open(binary, "rb") as source:
        digest = hashlib.file_digest(source, "sha256").hexdigest()
    host_info = {"arch": os.uname().machine, "kernel": os.uname().release,
                 "available_cpus": len(os.sched_getaffinity(0)), "ticks_per_second": os.sysconf("SC_CLK_TCK")}
    timestamp = datetime.now(timezone.utc).isoformat()
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        host, port = probe.getsockname()

    def get(path):
        client = http.client.HTTPConnection(host, port, timeout=5)
        try:
            client.request("GET", path)
            response = client.getresponse()
            body = response.read()
            if response.status != 200 or not body:
                raise RuntimeError(f"Respons tidak valid: {path} ({response.status})")
            return body
        finally:
            client.close()

    def burst(count):
        result = []
        for _ in range(count):
            then = time.monotonic()
            if get("/") != html:
                raise RuntimeError("Isi HTML berubah selama pengukuran")
            result.append((time.monotonic() - then) * 1000)
        return result

    started = time.monotonic()
    with tempfile.TemporaryFile() as log, subprocess.Popen(
            [binary, "-listen", f"{host}:{port}", "-state-dir", state], stderr=log) as panel:
        try:
            while True:
                try:
                    html = get("/")
                    break
                except ConnectionRefusedError:
                    if panel.poll() is not None or time.monotonic() - started > 10:
                        raise
                    time.sleep(0.01)
            startup = time.monotonic() - started
            paths = set(re.findall(r'"(/assets/[^"]+\.(?:js|css))"', html.decode()))
            if not paths:
                raise RuntimeError("Aset awal tidak ditemukan")
            assets = [html, *map(get, sorted(paths))]
            idle = sample(panel.pid)
            time.sleep(5)
            load = sample(panel.pid)
            with ThreadPoolExecutor(max_workers=4) as pool:
                durations = sorted(ms for batch in pool.map(burst, [500] * 4) for ms in batch)
            end = sample(panel.pid)
            return {"binary_sha256": digest, "host": host_info, "start_utc": timestamp,
                    "requests_per_second": round(len(durations) / (end[0] - load[0]), 2),
                    "startup_first_html_ms": round(1000 * startup, 2), "entry_bytes": sum(map(len, assets)),
                    "entry_gzip_estimate": sum(len(gzip.compress(body)) for body in assets),
                    "idle": usage(idle, load), "load": usage(load, end), "requests": len(durations),
                    "latency_ms": {p: round(durations[len(durations) * p // 100 - 1], 3) for p in (50, 95, 99)}}
        finally:
            panel.terminate()
            try:
                panel.wait(timeout=12)
            except subprocess.TimeoutExpired:
                panel.kill()
                raise


if __name__ == "__main__":
    if os.geteuid() == 0:
        raise SystemExit("Jalankan sebagai akun uji non-root")
    with tempfile.TemporaryDirectory() as folder:
        print(json.dumps(measure(sys.argv[1], folder), indent=2))
