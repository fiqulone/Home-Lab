#!/bin/bash
set -euo pipefail
grep -qw homelabs.disposable=1 /proc/cmdline
[[ $(systemd-detect-virt --vm) == qemu || $(systemd-detect-virt --vm) == kvm ]]
cd /opt/installer-test
trap 'journalctl -b --no-pager -u homelabs.service -u homelabs-worker@system.service -u homelabs-firewall.service -u homelabs-https.service -n 30; echo INSTALL_TEST_FAILED; systemctl --no-block poweroff' ERR
digest=$(sha256sum package/SHA256SUMS | cut -d' ' -f1)
options=(--panel-only)
if grep -qw homelabs.full=1 /proc/cmdline; then
    ip link set eth0 up
    ip addr add 10.0.2.15/24 dev eth0
    ip route add default via 10.0.2.2
    echo 'nameserver 10.0.2.3' > /etc/resolv.conf
    ufw --force enable
    ufw allow from 192.168.10.0/24 to 192.168.10.2 port 19091 proto tcp comment manual
    mkdir -p /etc/homelabs/tls
    openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=homelabs.home.arpa -addext subjectAltName=DNS:homelabs.home.arpa -keyout /etc/homelabs/tls/privkey.pem -out /etc/homelabs/tls/fullchain.pem 2>/dev/null
    options=(--https --ufw)
fi
./install.sh --install package public.pem "$digest" "${options[@]}"
for unit in homelabs.service homelabs-worker@system.service; do
    systemctl is-active "$unit"
    systemctl is-enabled "$unit"
done
sha256sum /etc/credstore.encrypted/homelabs-totp > /run/credential.sha
if ./install.sh --install package public.pem "$digest" "${options[@]}"; then
    false
fi
sha256sum -c /run/credential.sha
systemctl restart homelabs.service
runuser -u homelabs -- curl -fsS --retry 5 --retry-delay 1 --retry-all-errors --unix-socket /var/lib/homelabs/health.sock http://localhost/lab/bench/health
if grep -qw homelabs.full=1 /proc/cmdline; then
    for unit in docker.service homelabs-ports.socket homelabs-deploy.socket homelabs-https.service homelabs-firewall.timer; do
        systemctl is-active "$unit"
    done
    curl -fsS --retry 5 --retry-connrefused --cacert /etc/homelabs/tls/fullchain.pem --resolve homelabs.home.arpa:8443:127.0.0.1 https://homelabs.home.arpa:8443/lab/access/setup | grep -q '"required":true'
    systemctl stop homelabs-firewall.timer
    python3 -I - <<'PY'
import runpy
fw = runpy.run_path('/usr/local/lib/homelabs/app_firewall.py')
status = lambda: fw['run']('ufw', 'status')
expected = {('demo', '192.168.10.2', 19090, '192.168.10.0/24')}
fw['reconcile'](status(), expected)
print(status())
assert fw['managed'](status()) == expected
PY
    systemctl start homelabs-firewall.service
    ufw status
    ufw status | grep -q manual
    if ufw status | grep -q homelabs:demo; then false; fi
else
    [[ ! -e /usr/sbin/nginx && ! -e /usr/bin/docker ]]
fi
echo INSTALL_TEST_PASSED
systemctl --no-block poweroff
