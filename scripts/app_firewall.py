import datetime
import ipaddress
import json
import os
import re
import stat
import subprocess
from pathlib import Path


PRIVATE = tuple(map(ipaddress.ip_network, ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"]))
RULE = re.compile(r"([\d.]+)\s+(\d+)/tcp\s+ALLOW(?: IN)?\s+([\d./]+)\s+#\s+homelabs:([a-z][a-z0-9-]{0,47})")


def run(*args):
    return subprocess.check_output(args, text=True, timeout=10, env={"PATH": "/usr/sbin:/usr/bin:/sbin:/bin",
                                   "LC_ALL": "C", "DOCKER_HOST": "unix:///run/docker.sock"})


def scope(name, address, port, source):
    ip = ipaddress.IPv4Address(address)
    network = ipaddress.IPv4Network(source)
    if not re.fullmatch("[a-z][a-z0-9-]{0,47}", name) or not 1024 <= port <= 65535 or port in (8080, 8443):
        raise ValueError("Aplikasi atau port tidak valid")
    if not any(ip in block and network.subnet_of(block) for block in PRIVATE) or network.prefixlen < 16:
        raise ValueError("Gunakan alamat dan subnet LAN privat /16 atau lebih kecil")
    return name, str(ip), port, str(network) if network.prefixlen < 32 else str(network.network_address)


def desired(rules, containers, now):
    result = set()
    for app in rules:
        if not app.get("LAN") or app.get("Reviewed") is not True:
            continue
        if datetime.datetime.fromisoformat(app["Until"]) <= now:
            continue
        rule = scope(app["Name"], app["LAN"], app["Port"], app["Source"])
        name, _, port, _ = rule
        for item in containers:
            revision = item["Config"]["Labels"].get("homelabs.revision", "")
            if not re.fullmatch("[A-Z2-7]{26}", revision) or item["Name"] != f"/hl-{name}-{revision}":
                continue
            if item["Config"]["Image"] != "docker.io/library/adminer@" + app["Digest"]:
                continue
            if item["State"].get("Health", {}).get("Status") != "healthy" or not item["State"]["Running"]:
                continue
            bindings = item["HostConfig"]["PortBindings"]
            if bindings == {"8080/tcp": [{"HostIp": "127.0.0.1", "HostPort": str(port)}]}:
                result.add(rule)
    return result


def managed(status):
    return {scope(name, ip, int(port), source) for line in status.splitlines()
            if (match := RULE.fullmatch(line.strip())) for ip, port, source, name in [match.groups()]}


def reconcile(status, wanted):
    if not status.startswith("Status: active"):
        raise RuntimeError("UFW tidak aktif")
    existing = managed(status)
    for delete, changes in ((True, existing - wanted), (False, wanted - existing)):
        for name, ip, port, source in sorted(changes):
            if not delete and any(line.split("#")[0].split()[:2] == [ip, f"{port}/tcp"]
                                  and line.split("#")[0].split()[-1] == source for line in status.splitlines()):
                continue
            args = ["allow", "proto", "tcp", "from", source, "to", ip, "port", str(port)]
            if delete:
                run("ufw", "delete", *args)
            else:
                run("ufw", *args, "comment", "homelabs:" + name)


def load():
    path = Path("/etc/homelabs/deploy.json")
    if not path.exists():
        return set()
    for entry in (path.parent, path):
        info = entry.lstat()
        if info.st_uid != 0 or info.st_mode & 0o022 or entry.is_symlink():
            raise ValueError("Izin konfigurasi tidak aman")
    if not stat.S_ISREG(info.st_mode) or info.st_size > 65536:
        raise ValueError("Konfigurasi tidak valid")
    rules = json.loads(path.read_text())
    ids = run("docker", "ps", "-q", "--no-trunc", "--filter", "label=homelabs.revision").split()
    if len(ids) > 128 or any(not re.fullmatch("[a-f0-9]{64}", value) for value in ids):
        raise ValueError("Inventaris tidak valid")
    containers = json.loads(run("docker", "inspect", "--type=container", *ids)) if ids else []
    return desired(rules, containers, datetime.datetime.now(datetime.UTC))


if __name__ == "__main__":
    if os.geteuid() != 0:
        raise SystemExit("Memerlukan layanan sistem")
    wanted = set()
    try:
        wanted = load()
    finally:
        reconcile(run("ufw", "status"), wanted)
