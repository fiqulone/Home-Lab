#!/bin/bash
set -euo pipefail
grep -qw homelabs.disposable=1 /proc/cmdline
[[ $(systemd-detect-virt --vm) == qemu || $(systemd-detect-virt --vm) == kvm ]]
cd /opt/installer-test
trap 'journalctl -b --no-pager -u homelabs.service -u homelabs-worker@system.service -u homelabs-firewall.service -u homelabs-https.service -n 30; echo INSTALL_TEST_FAILED; systemctl --no-block poweroff' ERR
digest=$(sha256sum package/SHA256SUMS | cut -d' ' -f1)
options=(--panel-only)
if grep -qw homelabs.recheck=1 /proc/cmdline; then
    sha256sum -c credential.sha
    for unit in homelabs-worker@system.service homelabs.service; do
        systemctl is-enabled "$unit"
        systemctl is-active "$unit"
    done
    runuser -u homelabs -- curl -fsS --retry 5 --retry-all-errors --retry-delay 1 --unix-socket /var/lib/homelabs/health.sock http://localhost/lab/bench/health
    if grep -qw homelabs.full=1 /proc/cmdline; then
        curl -fsS --retry 6 --retry-delay 1 --retry-all-errors --cacert /etc/homelabs/tls/fullchain.pem --resolve homelabs.home.arpa:8443:127.0.0.1 https://homelabs.home.arpa:8443/lab/access/setup | grep -q '"required":true'
        ufw status | grep -q manual
        if ufw status | grep -q homelabs:demo; then false; fi
        systemctl is-active homelabs-firewall.timer
    fi
    echo REBOOT_TEST_PASSED
    systemctl --no-block poweroff
    exit 0
fi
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
sha256sum /etc/credstore.encrypted/homelabs-totp > credential.sha
if ./install.sh --install package public.pem "$digest" "${options[@]}"; then
    false
fi
sha256sum -c credential.sha
systemctl restart homelabs.service
runuser -u homelabs -- curl -fsS --retry 5 --retry-delay 1 --retry-all-errors --unix-socket /var/lib/homelabs/health.sock http://localhost/lab/bench/health
if grep -qw homelabs.full=1 /proc/cmdline; then
    for unit in docker.service homelabs-ports.socket homelabs-deploy.socket homelabs-https.service homelabs-firewall.timer; do
        systemctl is-active "$unit"
    done
    curl -fsS --retry 5 --retry-connrefused --cacert /etc/homelabs/tls/fullchain.pem --resolve homelabs.home.arpa:8443:127.0.0.1 https://homelabs.home.arpa:8443/lab/access/setup | grep -q '"required":true'
    systemctl stop homelabs-firewall.timer
    for subnet in 10 11; do
        ip netns add "client$subnet"
        ip link add "lan$subnet" type veth peer name eth1 netns "client$subnet"
        ip addr add "192.168.$subnet.2/24" dev "lan$subnet"
        ip link set "lan$subnet" up
        ip -n "client$subnet" addr add "192.168.$subnet.3/24" dev eth1
        ip -n "client$subnet" link set eth1 up
        ip -n "client$subnet" route add default via "192.168.$subnet.2"
    done
    mkdir /run/lan-test
    echo test-ok >/run/lan-test/index.html
    python3 -m http.server 19090 --bind 192.168.10.2 --directory /run/lan-test &
    listener=$!
    probe() {
        ip netns exec "client$1" curl -fs --max-time 2 http://192.168.10.2:19090/ | grep -qx test-ok
    }
    curl -fsS --retry 3 --retry-connrefused http://192.168.10.2:19090/ | grep -qx test-ok
    if probe 10; then false; fi
    echo 'LAN before allow: blocked'
    python3 -I - <<'PY'
import runpy
fw = runpy.run_path('/usr/local/lib/homelabs/app_firewall.py')
status = lambda: fw['run']('ufw', 'status')
expected = {('demo', '192.168.10.2', 19090, '192.168.10.0/24')}
fw['reconcile'](status(), expected)
print(status())
assert fw['managed'](status()) == expected
PY
    probe 10
    if probe 11; then false; fi
    echo 'LAN approved subnet: allowed; other subnet: blocked'
    systemctl start homelabs-firewall.service
    ufw status
    ufw status | grep -q manual
    if ufw status | grep -q homelabs:demo; then false; fi
    if probe 10; then false; fi
    curl -fsS http://192.168.10.2:19090/ | grep -qx test-ok
    kill "$listener"
    echo 'LAN after removal: blocked; local listener verified'
else
    [[ ! -e /usr/sbin/nginx && ! -e /usr/bin/docker ]]
fi
echo INSTALL_TEST_PASSED
systemctl --no-block poweroff
