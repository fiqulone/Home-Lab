#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
export LC_ALL=C
umask 077
base=$(cd -- "$(dirname -- "$0")" && pwd -P)
usage() {
    echo 'Home Labs | Debian 13 / Ubuntu 24.04 | VM baru'
    echo 'sudo ./install.sh                       Panduan interaktif'
    echo './install.sh --check PAKET KUNCI_PUBLIK SHA256_MANIFEST'
    echo 'sudo ./install.sh --install PAKET KUNCI_PUBLIK SHA256_MANIFEST [--https] [--panel-only] [--ufw]'
    echo 'sudo ./install.sh --github TAG KUNCI_PUBLIK SHA256_MANIFEST [--https] [--panel-only] [--ufw]'
    echo 'Default: Docker dan Trivy, tanpa Nginx. --https membutuhkan sertifikat lokal yang sudah tersedia.'
}
fail() {
    echo "$1" >&2
    exit 1
}
repository() {
    local name=$1 url=$2 hash=$3 source=$4
    local key=/etc/apt/keyrings/homelabs-$name.asc list=/etc/apt/sources.list.d/homelabs-$name.list
    [[ ! -e $key && ! -L $key && ! -e $list && ! -L $list ]] || fail "Tinjau sumber APT $name yang sudah ada"
    curl --proto '=https' --fail --silent --show-error --max-time 30 --max-filesize 65536 "$url" -o "$work/$name.asc"
    echo "$hash  $work/$name.asc" | sha256sum -c -
    install -Dm 0644 "$work/$name.asc" "$key"
    echo "deb [arch=$arch signed-by=$key] $source" > "$list"
    chmod 0644 "$list"
}
if [[ ${1:-} == --help ]]; then usage; exit 0; fi
if [[ $# == 0 ]]; then
    [[ -t 0 ]] || fail 'Gunakan terminal interaktif atau parameter --install / --github'
    [[ $EUID == 0 ]] || fail 'Jalankan sudo ./install.sh pada VM baru'
    echo 'Home Labs · Instalasi awal'
    echo '1. Paket lokal bertanda tangan'
    echo '2. GitHub Releases · fiqulone/Home-Lab'
    read -r -p 'Sumber [1/2]: ' choice
    case "$choice" in
        1) mode=--install; read -r -p 'Direktori paket: ' source_path ;;
        2) mode=--github; read -r -p 'Tag stabil yang disetujui (vX.Y.Z): ' source_path ;;
        *) fail 'Pilihan sumber tidak valid' ;;
    esac
    read -r -p 'Lokasi kunci publik penerbit (PEM): ' publisher
    read -r -p 'SHA-256 manifest yang disetujui: ' approved
    [[ -f $publisher && ! -L $publisher ]] || fail 'Kunci publik tidak ditemukan'
    flags=()
    read -r -p 'Pasang dukungan aplikasi Docker dan Trivy? [y/N] ' answer
    if [[ $answer == [yY] ]]; then
        read -r -p 'Kelola port LAN melalui UFW aktif? [y/N] ' answer
        if [[ $answer == [yY] ]]; then flags+=(--ufw); fi
    else
        flags+=(--panel-only)
    fi
    echo 'Login browser memerlukan proxy HTTPS. Opsi ini memakai sertifikat lokal yang sudah disiapkan.'
    read -r -p 'Pasang proxy Nginx HTTPS privat? [y/N] ' answer
    if [[ $answer == [yY] ]]; then flags+=(--https); fi
    set -- "$mode" "$source_path" "$publisher" "$approved" "${flags[@]}"
    printf 'Rencana: %q ' "$0"
    printf '%q ' "$@"
    echo
    read -r -p 'Ketik INSTALL untuk menerapkan perubahan: ' answer
    [[ $answer == INSTALL ]] || fail 'Instalasi dibatalkan'
fi
if [[ $# -lt 4 || ( $1 != --check && $1 != --install && $1 != --github ) ]]; then usage; exit 2; fi
case $(uname -m) in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) fail 'CPU tidak didukung' ;;
esac
echo "Home Labs · Linux $arch"
https=no
apps=yes
firewall=no
for option in "${@:5}"; do
    case $option in
        --https) https=yes ;;
        --panel-only) apps=no ;;
        --ufw) firewall=yes ;;
        *) fail "Opsi tidak dikenal: $option" ;;
    esac
done
[[ $4 =~ ^[0-9a-f]{64}$ ]] || fail 'SHA-256 manifest tidak valid'
if [[ $1 == --github ]]; then
    [[ $2 =~ ^v(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$ ]] || fail 'Tag rilis tidak valid'
else
    [[ -d $2 && ! -L $2 ]] || fail 'Direktori paket tidak valid'
fi
[[ -f $3 && ! -L $3 ]] || fail 'Kunci publik tidak ditemukan'
work=$(mktemp -d /var/tmp/homelabs-install.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
credential=/etc/credstore.encrypted/homelabs-totp
if [[ $1 != --check ]]; then
    [[ $EUID == 0 && -d /run/systemd/system ]] || fail 'Memerlukan root dan systemd aktif'
    source /etc/os-release
    case "$ID:$VERSION_ID" in
        debian:13|ubuntu:24.04) ;;
        *) fail 'Distribusi belum didukung' ;;
    esac
    for tool in systemd-creds systemd-analyze systemd-sysusers systemd-tmpfiles systemctl runuser lsblk flock; do
        command -v "$tool" >/dev/null || fail "Diperlukan: $tool"
    done
    exec 9>/run/homelabs-install.lock
    flock -n 9 || fail 'Installer sedang berjalan'
    for path in "$credential" /var/lib/homelabs /var/lib/homelabs-volumes /etc/systemd/system/homelabs* /usr/local/bin/homelabs* /etc/sysusers.d/homelabs.conf /etc/tmpfiles.d/homelabs-volumes.conf /usr/local/lib/homelabs/app_firewall.py; do
        [[ ! -e $path && ! -L $path ]] || fail "Instalasi dihentikan, sudah ada: $path"
    done
    while read -r type name rest; do
        if getent passwd "$name" >/dev/null || getent group "$name" >/dev/null; then
            fail "Akun atau grup sudah ada: $name"
        fi
    done < "$base/deploy/systemd/homelabs.conf"
    if [[ $apps == yes ]]; then
        for path in /Panel /var/cache/homelabs-trivy /etc/homelabs/docker-empty /etc/homelabs/deploy.json; do
            [[ ! -e $path && ! -L $path ]] || fail "Periksa jalur aplikasi lama: $path"
        done
    fi
    if [[ -e /etc/homelabs || -L /etc/homelabs ]]; then
        [[ ! -L /etc/homelabs && $(stat -c %u:%a /etc/homelabs) == 0:755 ]] || fail 'Periksa /etc/homelabs (root 0755)'
    fi
    [[ ! -e /etc/homelabs/releases && ! -L /etc/homelabs/releases ]] || fail 'Direktori rilis sudah ada'
    if [[ $https == yes ]]; then
        [[ -s /etc/homelabs/tls/fullchain.pem && -s /etc/homelabs/tls/privkey.pem ]] || fail 'Siapkan sertifikat dan kunci lokal terlebih dahulu'
        [[ $(stat -c %u:%a /etc/homelabs/tls/privkey.pem) == 0:600 ]] || fail 'Izin kunci TLS harus root:0600'
        [[ ! -e /etc/homelabs/proxy.conf && ! -e /etc/homelabs/nginx.conf ]] || fail 'Konfigurasi HTTPS sudah ada'
    fi
    packages=()
    for pkg in ca-certificates curl openssl python3 udev; do
        if [[ $(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null || true) != 'install ok installed' ]]; then packages+=("$pkg"); fi
    done
    if [[ $firewall == yes ]]; then
        [[ $apps == yes ]] || fail '--ufw memerlukan profil aplikasi'
        ufw status | grep -q '^Status: active' || fail 'Aktifkan UFW terlebih dahulu dengan akses SSH yang aman'
    fi
    if (( ${#packages[@]} )); then
        echo "Paket yang belum tersedia: ${packages[*]}"
        apt-get update
        apt-get -y --no-remove --no-install-recommends install "${packages[@]}"
    fi
fi
image=$work/image
package=$2
openssl pkey -pubin -in "$3" -pubout -out "$work/publisher.pem"
if [[ $1 == --github ]]; then
    package=$work/package
    chmod 0711 "$work"
    install -d -o nobody -m 0700 "$work/fetch"
    install -m 0644 "$work/publisher.pem" "$work/public.pem"
    install -m 0644 "$base"/scripts/{initial_release,github_release,verify_release}.py "$work/"
    runuser -u nobody -- python3 -Es "$work/initial_release.py" "$2" "$work/public.pem" "$4" "$work/fetch/package"
    chmod 0700 "$work"
    [[ -d $work/fetch/package && ! -L $work/fetch/package ]] || fail 'Unduhan tidak valid'
    mv "$work/fetch/package" "$package"
    chown root:root "$package"
fi
python3 -Es "$base/scripts/prepare_install.py" "$package" "$work/publisher.pem" "$4" "$image"
echo 'Paket terverifikasi. Tiga binary dan konfigurasi dasar siap.'
if [[ $1 == --check ]]; then exit 0; fi
umask 022
packages=()
if [[ $apps == yes ]]; then
    if ! command -v dockerd >/dev/null && ! command -v docker >/dev/null; then
        if ! apt-cache policy docker-ce | grep -Eq 'Candidate: [0-9]'; then
            repository docker "https://download.docker.com/linux/$ID/gpg" 1500c1f56fa9e26b9b8f42452a553675796ade0807cdce11975eb98170b3a570 "https://download.docker.com/linux/$ID $VERSION_CODENAME stable"
        fi
        packages+=(docker-ce docker-ce-cli containerd.io)
    elif ! command -v dockerd >/dev/null || ! command -v docker >/dev/null; then
        fail 'Docker terpasang sebagian. Periksa daemon dan CLI sebelum melanjutkan.'
    fi
    if [[ ! -x /usr/bin/trivy ]]; then
        if ! apt-cache policy trivy | grep -Eq 'Candidate: [0-9]'; then
            repository trivy https://aquasecurity.github.io/trivy-repo/deb/public.key 067f4782e5f2a736710c5256a9695c3ccb4731727a6118da8d8f532be97ecb39 'https://aquasecurity.github.io/trivy-repo/deb generic main'
        fi
        packages+=(trivy)
    fi
fi
new_nginx=no
if [[ $https == yes && ! -x /usr/sbin/nginx ]]; then
    [[ ! -e /etc/nginx && ! -L /etc/nginx ]] || fail 'Tinjau konfigurasi Nginx yang sudah ada'
    [[ ! -e /etc/systemd/system/nginx.service.d && ! -L /etc/systemd/system/nginx.service.d ]] || fail 'Tinjau drop-in Nginx yang sudah ada'
    [[ ! -e /etc/systemd/system/nginx.service && ! -L /etc/systemd/system/nginx.service ]] || fail 'Tinjau unit Nginx yang sudah ada'
    install -d /etc/systemd/system/nginx.service.d
    printf '[Unit]\nConditionPathExists=!/\n' >/etc/systemd/system/nginx.service.d/installation.conf
    systemctl daemon-reload
    new_nginx=yes
    packages+=(nginx)
fi
if (( ${#packages[@]} )); then
    apt-get update
    apt-get -y --no-remove --no-install-recommends install "${packages[@]}"
fi
if [[ $new_nginx == yes ]]; then
    systemctl disable nginx.service
    systemctl mask nginx.service
    rm /etc/systemd/system/nginx.service.d/installation.conf
    rmdir /etc/systemd/system/nginx.service.d
    systemctl daemon-reload
fi
if [[ $apps == yes ]]; then
    systemctl is-active --quiet docker.service || systemctl start docker.service
    engine=$(docker -H unix:///run/docker.sock version --format '{{.Server.Version}}')
    [[ ${engine%%.*} =~ ^[0-9]+$ && ${engine%%.*} -ge 28 ]] || fail 'Docker Engine minimal 28 diperlukan'
    /usr/bin/trivy --version
fi
umask 077
openssl rand 32 | systemd-creds encrypt --name=homelabs-totp - "$work/encrypted"
umask 022
trap 'echo "Instalasi belum selesai. Periksa layanan dan berkas sebelum pemulihan. Kunci dan data dipertahankan." >&2' ERR
install -Dm 0600 "$work/encrypted" "$credential"
install -Dm 0644 "$work/publisher.pem" /etc/homelabs/releases/publisher.pem
install -Dm 0755 -t /usr/local/bin "$image"/usr/local/bin/*
while IFS= read -r -d '' file; do
    install -Dm 0644 "$file" "${file#"$image"}"
done < <(find "$image/etc" -type f -print0)
systemd-sysusers /etc/sysusers.d/homelabs.conf
systemd-tmpfiles --create /etc/tmpfiles.d/homelabs-volumes.conf
if [[ $apps == yes ]]; then
    install -d -m 0755 /Panel /Panel/HOME /etc/homelabs /etc/homelabs/docker-empty
    install -d -o homelabs-deploy -g homelabs-deploy -m 0700 /Panel/HOME/aplikasi /var/cache/homelabs-trivy
    echo '[]' > "$work/deploy.json"
    install -m 0640 -g homelabs-deploy "$work/deploy.json" /etc/homelabs/deploy.json
    install -m 0644 "$base"/deploy/systemd/homelabs-{deploy,ports}{.socket,@.service} /etc/systemd/system/
fi
if [[ $https == yes ]]; then
    install -m 0644 "$base/deploy/systemd/homelabs-https.service" /etc/systemd/system/
    install -m 0644 "$base/deploy/reverse-proxy/homelabs.conf" /etc/homelabs/proxy.conf
    install -m 0644 "$base/deploy/reverse-proxy/standalone.conf" /etc/homelabs/nginx.conf
    install -d -m 0755 /run/homelabs-nginx
    nginx -t -c /etc/homelabs/nginx.conf
fi
if [[ $firewall == yes ]]; then
    install -Dm 0644 "$base/scripts/app_firewall.py" /usr/local/lib/homelabs/app_firewall.py
    install -m 0644 "$base"/deploy/systemd/homelabs-firewall.{service,timer} /etc/systemd/system/
fi
systemctl daemon-reload
systemd-analyze verify homelabs.service homelabs-worker@system.service
systemctl start homelabs-worker@system.service homelabs.service
runuser -u homelabs -- curl -fsS --retry 5 --retry-delay 1 --retry-all-errors --max-time 5 --unix-socket /var/lib/homelabs/health.sock http://localhost/lab/bench/health
systemctl is-active --quiet homelabs-worker@system.service
systemctl enable homelabs-worker@system.service homelabs.service
if [[ $apps == yes ]]; then
    systemctl enable --now homelabs-ports.socket homelabs-deploy.socket
    echo 'Siapkan database Trivy, persetujuan image dan grant sesuai deploy/systemd/DEPLOY.md.'
fi
if [[ $firewall == yes ]]; then systemctl enable --now homelabs-firewall.timer; fi
if [[ $https == yes ]]; then
    systemctl enable --now homelabs-https.service
    echo 'Panel privat: https://homelabs.home.arpa:8443/access'
else
    echo 'Backend lokal aktif. Login membutuhkan proxy HTTPS tepercaya. Lihat deploy/reverse-proxy/README.md.'
fi
