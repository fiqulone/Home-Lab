import json
import os
import platform
import stat
import subprocess
from pathlib import Path


def active(unit):
    try:
        result = subprocess.run(["systemctl", "is-active", "--quiet", unit], timeout=5,
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        return result.returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


def present(path, private=False):
    try:
        info = Path(path).lstat()
        return stat.S_ISREG(info.st_mode) and info.st_size > 0 and (
            not private or (info.st_uid == 0 and info.st_mode & 0o077 == 0))
    except OSError:
        return False


def inspect():
    checks = {unit: active(unit) for unit in (
        "homelabs.service", "homelabs-worker@system.service", "homelabs-worker@database.service",
        "homelabs-worker@backup.service", "docker.service")}
    checks["proxy_service"] = active("homelabs-https.service") or active("nginx.service")
    checks["archive_mount"] = os.path.ismount("/mnt/homelabs-archive")
    checks["media_marker"] = checks["archive_mount"] and present("/mnt/homelabs-archive/media-id")
    checks["encrypted_archive_credential"] = present("/etc/credstore.encrypted/homelabs-archive", True)
    checks["tls_private_file"] = present("/etc/homelabs/tls/privkey.pem", True)
    checks["publisher_file"] = present("/etc/homelabs/releases/publisher.pem")
    try:
        result = subprocess.run(["openssl", "x509", "-in", "/etc/homelabs/tls/fullchain.pem",
                                 "-noout", "-checkend", "86400"], timeout=5, capture_output=True)
        checks["tls_expiry_over_24h"] = result.returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        checks["tls_expiry_over_24h"] = False
    return checks


if __name__ == "__main__":
    checks = inspect()
    print(json.dumps({"architecture": platform.machine(), "checks": checks,
                      "production_verified": False}, indent=2))
    raise SystemExit(0 if all(checks.values()) else 1)
