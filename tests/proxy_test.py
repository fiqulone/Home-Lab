import http.client
import http.server
import os
import socket
import socketserver
import ssl
import subprocess
import tempfile
import threading
from pathlib import Path


HOST = "homelabs.home.arpa"
CONFIG = Path(__file__).resolve().parents[1] / "deploy/reverse-proxy/homelabs.conf"
RELEASE = threading.Event()


class Upstream(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.headers.get("Upgrade") == "websocket":
            self.send_response(101)
            self.send_header("Upgrade", "websocket")
            self.send_header("Connection", "upgrade")
            self.end_headers()
            self.close_connection = True
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Connection", "close")
        self.send_header("Seen-IP", self.headers["X-Forwarded-For"])
        self.send_header("Backend", "access" if self.connection.family == socket.AF_UNIX else "panel")
        self.end_headers()
        self.wfile.write(b"data: first\n\n")
        self.wfile.flush()
        RELEASE.wait(5)
        self.wfile.write(b"data: last\n\n")


def configure(root, port, upstream):
    subprocess.run([
        "openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256",
        "-nodes", "-days", "1", "-subj", f"/CN={HOST}", "-addext", f"subjectAltName=DNS:{HOST}",
        "-keyout", "privkey.pem", "-out", "fullchain.pem",
    ], cwd=root, check=True, stderr=subprocess.DEVNULL)
    config = CONFIG.read_text().replace("/etc/homelabs/tls", str(root))
    config = config.replace(":8443", f":{port}").replace(":8080", f":{upstream}")
    config = config.replace("/run/homelabs-access/access.sock", str(root / "access.sock"))
    paths = "".join(f"{name}_temp_path {root}/{name};\n" for name in
                    ["client_body", "proxy", "fastcgi", "uwsgi", "scgi"])
    (root / "nginx.conf").write_text(
        f"pid {root}/nginx.pid;\nerror_log stderr;\nevents {{}}\nhttp {{\n{paths}{config}\n}}"
    )


def verify(root, port):
    context = ssl.create_default_context(cafile=str(root / "fullchain.pem"))
    host = f"{HOST}:{port}"
    for name, version in [(HOST, ssl.TLSVersion.TLSv1_2), ("other.home.arpa", ssl.TLSVersion.TLSv1_3)]:
        rejected = ssl.create_default_context(cafile=str(root / "fullchain.pem"))
        rejected.maximum_version = version
        rejected.check_hostname = False
        with socket.create_connection(("127.0.0.1", port), timeout=2) as raw:
            try:
                with rejected.wrap_socket(raw, server_hostname=name):
                    raise AssertionError("unexpected TLS handshake")
            except ssl.SSLError:
                pass

    def request(path, **headers):
        conn = http.client.HTTPSConnection(HOST, port, context=context, timeout=2)
        raw = socket.create_connection(("127.0.0.1", port), timeout=2)
        conn.sock = context.wrap_socket(raw, server_hostname=HOST)
        assert conn.sock.version() == "TLSv1.3"
        conn.request("GET", path, headers={"Host": host, "Connection": "close", **headers})
        return conn.getresponse()

    assert request("/", Host="other.home.arpa").status == 421
    assert request("/", Origin="https://other.home.arpa").status == 403
    with request("/lab/signals", **{"X-Forwarded-For": "192.0.2.1"}) as response:
        assert response.status == 200
        assert response.getheader("Seen-IP") == "127.0.0.1"
        assert response.getheader("Backend") == "access"
        assert response.getheader("Strict-Transport-Security") == "max-age=31536000"
        assert response.readline() == b"data: first\n"
        RELEASE.set()
        assert response.read() == b"\ndata: last\n\n"
    headers = {"Upgrade": "websocket", "Connection": "Upgrade", "Origin": f"https://{host}"}
    assert request("/lab/console/sessions/abc/ws", **headers).status == 101
    with request("/lab/signals", **headers) as response:
        assert response.status == 200
        response.read()
    with request("/") as response:
        assert response.getheader("Backend") == "panel"
        response.read()
    for path in ["/lab/access/me", "/lab/passes", "/lab/runs", "/lab/journal/events", "/lab/vitals/current",
                 "/lab/vitals/history", "/lab/signals", "/lab/bench/online-kits", "/lab/shelves/devices", "/lab/shelves/volumes",
                 "/lab/shelves/abcd/entries", "/lab/shelves/abcd/download", "/lab/shelves/abcd/preview",
                 "/lab/shelves/abcd/upload", "/lab/shelves/abcd/operations", "/lab/kits/catalog",
                 "/lab/access/setup", "/lab/access/setup/start", "/lab/access/setup/confirm", "/lab/build/validate",
                 "/lab/shield/totp/enroll", "/lab/shield/totp/confirm", "/lab/build/port-suggestions",
                 "/lab/kits/installed", "/lab/build/runs", "/lab/kits/demo/redeploy", "/lab/capsules/demo/actions",
                 "/lab/capsules", "/lab/capsules/demo", "/lab/capsules/demo/logs",
                 "/lab/archive/repositories", "/lab/archive/repositories/safe/verify",
                 "/lab/console/targets",
                 "/lab/controls", "/lab/controls/updates", "/lab/links/interfaces", "/lab/links/status",
                 "/lab/console/sessions", "/lab/console/sessions/ABCDEFGHIJKLMNOPQRSTUVWXYZ",
                 "/lab/archive/runs", "/lab/archive/restore-runs", "/lab/archive/guard",
                 "/lab/archive/schedules/safe", "/lab/archive/snapshots",
                 "/lab/vaults/connections", "/lab/vaults/discover", "/lab/vaults/demo/objects",
                 "/lab/vaults/demo/credentials/reveal", "/lab/vaults/demo/restore", "/lab/vaults/demo/query"]:
        with request(path) as response:
            assert response.getheader("Backend") == "access"
            response.read()


def run():
    with tempfile.TemporaryDirectory() as directory, socket.socket() as probe:
        root = Path(directory)
        probe.bind(("127.0.0.1", 0))
        port = probe.getsockname()[1]
        with (http.server.ThreadingHTTPServer(("127.0.0.1", 0), Upstream) as server,
              socketserver.ThreadingUnixStreamServer(str(root / "access.sock"), Upstream) as access):
            if os.geteuid() == 0:
                root.chmod(0o711)
                os.chown(root / "access.sock", 65534, -1)
            configure(root, port, server.server_port)
            probe.close()
            args = [os.getenv("NGINX_BIN", "nginx"), "-p", directory, "-c", str(root / "nginx.conf"), "-e", "stderr"]
            subprocess.run([*args, "-t"], check=True)
            threading.Thread(target=server.serve_forever, daemon=True).start()
            threading.Thread(target=access.serve_forever, daemon=True).start()
            subprocess.run(args, check=True, timeout=5)
            try:
                verify(root, port)
            finally:
                RELEASE.set()
                subprocess.run([*args, "-s", "quit"], check=True, timeout=5)
                server.shutdown()
                access.shutdown()


if __name__ == "__main__":
    run()
