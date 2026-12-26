#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
base=$(cd -- "$(dirname -- "$0")" && pwd -P)
usage() {
    echo 'Home Labs | Debian 13 / Ubuntu 24.04 | VM baru'
    echo './install.sh --check PAKET KUNCI_PUBLIK SHA256_MANIFEST'
    echo 'sudo ./install.sh --install PAKET KUNCI_PUBLIK SHA256_MANIFEST'
}
fail() {
    echo "$1" >&2
    exit 1
}
if [[ ${1:-} == --help ]]; then usage; exit 0; fi
if [[ $# != 4 || ( $1 != --check && $1 != --install ) ]]; then usage; exit 2; fi
[[ $4 =~ ^[0-9a-f]{64}$ ]] || fail 'SHA-256 manifest tidak valid'
if [[ $1 == --install ]]; then
    [[ $EUID == 0 && -d /run/systemd/system ]] || fail 'Memerlukan root dan systemd aktif'
    source /etc/os-release
    case "$ID:$VERSION_ID" in
        debian:13|ubuntu:24.04) ;;
        *) fail 'Distribusi belum didukung' ;;
    esac
    for tool in systemd-creds systemd-analyze systemd-sysusers systemd-tmpfiles systemctl runuser curl lsblk flock; do
        command -v "$tool" >/dev/null || fail "Diperlukan: $tool"
    done
    exec 9>/run/homelabs-install.lock
    flock -n 9 || fail 'Installer sedang berjalan'
fi
work=$(mktemp -d /var/tmp/homelabs-install.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
image=$work/image
python3 -Es "$base/scripts/prepare_install.py" "$2" "$3" "$4" "$image"
echo 'Paket terverifikasi. Tiga binary dan konfigurasi dasar siap.'
if [[ $1 == --check ]]; then exit 0; fi
credential=/etc/credstore.encrypted/homelabs-totp
for path in "$credential" /var/lib/homelabs /var/lib/homelabs-volumes /etc/systemd/system/homelabs* /usr/local/bin/homelabs* /etc/sysusers.d/homelabs.conf /etc/tmpfiles.d/homelabs-volumes.conf; do
    [[ ! -e $path && ! -L $path ]] || fail "Instalasi dihentikan, sudah ada: $path"
done
while read -r type name rest; do
    if getent passwd "$name" >/dev/null || getent group "$name" >/dev/null; then
        fail "Akun atau grup sudah ada: $name"
    fi
done < "$image/etc/sysusers.d/homelabs.conf"
openssl rand 32 | systemd-creds encrypt --name=homelabs-totp - "$work/encrypted"
umask 022
trap 'echo "Instalasi belum selesai. Periksa layanan dan berkas sebelum pemulihan. Kunci dan data dipertahankan." >&2' ERR
install -Dm 0600 "$work/encrypted" "$credential"
install -Dm 0755 -t /usr/local/bin "$image"/usr/local/bin/*
while IFS= read -r -d '' file; do
    install -Dm 0644 "$file" "${file#"$image"}"
done < <(find "$image/etc" -type f -print0)
systemd-sysusers /etc/sysusers.d/homelabs.conf
systemd-tmpfiles --create /etc/tmpfiles.d/homelabs-volumes.conf
systemctl daemon-reload
systemd-analyze verify homelabs.service homelabs-worker@system.service
systemctl start homelabs-worker@system.service homelabs.service
runuser -u homelabs -- curl -fsS --retry 5 --retry-connrefused --max-time 5 --unix-socket /var/lib/homelabs/health.sock http://localhost/lab/bench/health
systemctl is-active --quiet homelabs-worker@system.service
systemctl enable homelabs-worker@system.service homelabs.service
echo 'Panel lokal aktif. Siapkan Nginx privat dan TLS sesuai deploy/reverse-proxy/README.md sebelum membuka Welcome.'
