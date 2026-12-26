import concurrent.futures
import json
import re
import urllib.request
from pathlib import Path


TARGET = Path(__file__).resolve().parents[1] / "backend/internal/modules/applications/catalog.json"
ROWS = [
    ("Media", "layar-rumah", "Layar Rumah", "", ""),
    ("Media", "qucloud", "Qucloud", "", ""),
    ("Berkas", "nextcloud", "Nextcloud", "nextcloud/server", "library/nextcloud:32.0.15-apache"),
    ("Berkas", "syncthing", "Syncthing", "syncthing/syncthing", "syncthing/syncthing:2.2.0"),
    ("Berkas", "paperless-ngx", "Paperless-ngx", "paperless-ngx/paperless-ngx", "paperlessngx/paperless-ngx:3.6.3"),
    ("Berkas", "filebrowser-quantum", "FileBrowser Quantum", "gtsteffaniak/filebrowser", ""),
    ("Jaringan", "cloudflare-tunnel", "Cloudflare Tunnel", "cloudflare/cloudflared", "cloudflare/cloudflared:2026.12.2"),
    ("Jaringan", "adguard-home", "AdGuard Home", "AdguardTeam/AdGuardHome", "adguard/adguardhome:v1.0.3"),
    ("Jaringan", "uptime-kuma", "Uptime Kuma", "louislam/uptime-kuma", "louislam/uptime-kuma:2.5.13"),
    ("Jaringan", "tailscale", "Tailscale", "tailscale/tailscale", "tailscale/tailscale:v1.106.6"),
    ("Jaringan", "network-server", "Network Server", "", ""),
    ("Jaringan", "vpn-manager", "VPN Manager", "", ""),
    ("Jaringan", "nginx-proxy-manager", "Nginx Proxy Manager", "NginxProxyManager/nginx-proxy-manager", "jc21/nginx-proxy-manager:2.17.1"),
    ("Jaringan", "pi-hole", "Pi-hole", "pi-hole/pi-hole", "pihole/pihole:2026.12.0"),
    ("Unduhan", "aria2-ariang", "Aria2 + AriaNg", "aria2/aria2 mayswind/AriaNg", ""),
    ("Unduhan", "qbittorrent", "qBittorrent", "qbittorrent/qBittorrent", ""),
    ("Unduhan", "jdownloader-2", "JDownloader 2", "", ""),
    ("Database", "mariadb", "MariaDB", "MariaDB/server", "library/mariadb:12.3.4"),
    ("Database", "mysql", "MySQL", "mysql/mysql-server", "library/mysql:26.10.0.1"),
    ("Database", "postgresql", "PostgreSQL", "postgres/postgres", "library/postgres:19.0"),
    ("Database", "redis", "Redis", "redis/redis", "library/redis:8.12.2"),
    ("Database", "mongodb", "MongoDB", "mongodb/mongo", "library/mongo:9.0.9-resolute"),
    ("Database", "adminer", "Adminer", "vrana/adminer", "library/adminer:6.3.2"),
    ("Database", "phpmyadmin", "phpMyAdmin", "phpmyadmin/phpmyadmin", "library/phpmyadmin:5.2.3-apache"),
    ("Database", "pgadmin-4", "pgAdmin 4", "pgadmin-org/pgadmin4", "dpage/pgadmin4:9.20.0"),
    ("Rumah", "home-assistant", "Home Assistant", "home-assistant/core", "homeassistant/home-assistant:2026.12.1"),
    ("Keamanan", "vaultwarden", "Vaultwarden", "dani-garcia/vaultwarden", "vaultwarden/server:1.38.0"),
]


def get(url):
    with urllib.request.urlopen(url, timeout=15) as response:
        return json.load(response)


def resolve(row):
    category, key, name, sources, image = row
    item = dict(id=key, name=name, category=category, sources=[], status="unresolved")
    for repo in sources.split():
        project = get("https://api.github.com/repos/" + repo)
        license_id = (project.get("license") or {}).get("spdx_id")
        item["sources"].append(dict(url="https://github.com/" + repo,
                                    license=license_id if license_id != "NOASSERTION" else None))
    if image:
        repository, tag = image.split(":")
        url = f"https://hub.docker.com/v2/repositories/{repository}/tags/{tag}"
        result = get(url)
        if result["name"] != tag or not re.fullmatch("sha256:[a-f0-9]{64}", result["digest"]):
            raise ValueError(image)
        arches = sorted({a["architecture"] for a in result["images"]
                         if a["os"] == "linux" and a["architecture"] in ("amd64", "arm64")})
        if not arches:
            raise ValueError(image)
        item.update(status="observed", registry=url, image="docker.io/" + repository, version=tag,
                    digest=result["digest"], architectures=arches)
    return item


if __name__ == "__main__":
    with concurrent.futures.ThreadPoolExecutor(4) as pool:
        items = list(pool.map(resolve, ROWS))
    TARGET.write_text(json.dumps(items, indent=2) + "\n", encoding="utf-8")
