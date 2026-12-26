#!/bin/sh
[ "$$" = 1 ] && [ -f /ids ] && [ -f /bin/recover ] || exit 2
export PATH=/bin:/usr/bin:/usr/sbin
/bin/busybox --install -s /bin
if [ ! -f /moved ]; then
    mkdir /newroot
    mount -t tmpfs tmpfs /newroot || exit 1
    cp -a /bin /usr /etc /lib* /var /init /ids /modules /dev /proc /sys /run /mnt /tmp /newroot/ || exit 1
    touch /newroot/moved
    exec switch_root /newroot /init
fi
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t devtmpfs devtmpfs /dev
mkdir -p /dev/pts /dev/shm /run/homelabs-recovery /run/homelabs-resume
mount -t devpts devpts /dev/pts
mount -t tmpfs tmpfs /dev/shm
mount -t cgroup2 none /sys/fs/cgroup
for module in /modules/*; do insmod "$module"; done
echo 'root:x:0:0:root:/root:/bin/sh' >/etc/passwd
echo 'homelabs:x:1000:1000:panel:/:/bin/sh' >>/etc/passwd
echo 'runner:x:1001:1000:runner:/:/bin/sh' >>/etc/passwd
echo 'root:x:0:' >/etc/group
echo 'docker:x:1000:homelabs' >>/etc/group
chown 1000:1000 /var/lib/homelabs-volumes/approved.json
chown 1001:1000 /run/homelabs-resume
chmod 640 /var/lib/homelabs-volumes/approved.json
. /ids
first=/mnt/homelabs/$A
second=/mnt/homelabs/$B
report=/run/homelabs-recovery/result.json
mountpoint(){
    grep -q " $2 " /proc/self/mountinfo
}
fail(){
    cat "$report" /tmp/docker.log 2>/dev/null | tail -15
    echo
    echo FAIL
    poweroff -f
}
test_container(){
    ln -s /run /var/run
    mkdir -p /var/lib/docker /tmp/image/bin /tmp/image/data /tmp/image/other /etc/docker
    mount -t tmpfs tmpfs /var/lib/docker
    cp /bin/busybox /tmp/image/bin/
    dockerd --userland-proxy=false --storage-driver=vfs --bridge=none --iptables=false --ip6tables=false --ip-forward=false --ip-masq=false >/tmp/docker.log 2>&1 &
    daemon=$!
    for n in $(seq 1 20); do
        if docker info >/dev/null 2>&1; then break; fi
        kill -0 "$daemon"
        sleep 1
    done
    tar -C /tmp/image -cf - . | docker import - local:test
    reserved=$(docker create -p 127.0.0.1:16543:5432/tcp local:test /bin/busybox true)
    su runner -c '/bin/recover ports' | grep -q '16543'
    docker rm "$reserved"
    [ "$(su runner -c '/bin/recover ports')" = '[]' ]
    if [ -x /bin/deploy.test ]; then
        mkdir -p /Panel/HOME/aplikasi
        chown 1001:1000 /Panel/HOME/aplikasi
        ip link set lo up
        chmod 1777 /tmp
        su runner -c 'HL_GUEST_TEST=deploy /bin/deploy.test -test.run ^TestGuestDeploy$ -test.v'
    fi
    id=$(docker create --user 65534:65534 --cap-drop ALL --network none --restart no --label homelabs.recovery=managed -v "$first:/data:ro" -v "$second:/other:ro" local:test /bin/busybox sleep 600)
    printf '{"volumes":{"%s":67108864,"%s":67108864},"containers":{"%s":["%s","%s"]}}\n' "$A" "$B" "$id" "$A" "$B" >/etc/homelabs/recovery.json
    umount "$first"
    mv /var/lib/homelabs-volumes/approved.json /tmp/registry
    echo '[]' >/var/lib/homelabs-volumes/approved.json
    chown 1000:1000 /var/lib/homelabs-volumes/approved.json
    recover recovery
    su runner -c '/bin/recover resume'
    [ "$(docker inspect --format '{{.State.Status}}' "$id")" = created ]
    docker start "$id"
    before=$(docker inspect --format '{{.State.StartedAt}}' "$id")
    mv /tmp/registry /var/lib/homelabs-volumes/approved.json
    recover recovery
    su runner -c '/bin/recover resume'
    after=$(docker inspect --format '{{.State.StartedAt}}' "$id")
    [ "$before" != "$after" ]
    su runner -c '/bin/recover resume'
    [ "$after" = "$(docker inspect --format '{{.State.StartedAt}}' "$id")" ]
    docker stop -t 1 "$id"
    su runner -c '/bin/recover resume'
    [ "$(docker inspect --format '{{.State.Status}}' "$id")" = running ]
    docker rm -f "$id"
    kill "$daemon"
    wait "$daemon" || true
}
set -e
trap fail EXIT
mount -t ext4 /dev/vda /mnt
sleep 1
case "$test" in
    start|reboot)
        echo ATTACH
        sleep 2
        ;;
esac
lsblk --properties-by blkid -b -o NAME,TYPE,UUID,FSTYPE,SIZE
mkdir -p /mnt/homelabs
if [ "$test" = start ]; then
    mkdir "$first"
    echo keep >"$first/keep"
    recover recovery
    grep -q blocked "$report"
    grep -q keep "$first/keep"
    rm "$first/keep"
fi
recover recovery
cat "$report"
echo
mountpoint -q "$second"
case "$test" in
    missing|late)
        grep -q missing "$report"
        if touch "$first/unsafe"; then exit 1; fi
        if [ "$test" = late ]; then
            sleep 120
            echo ATTACH
            sleep 2
            recover recovery
            mountpoint -q "$first"
            grep -q payload "$first/data"
        fi
        ;;
    dirty)
        grep -q needs_check "$report"
        if mountpoint -q "$first"; then exit 1; fi
        ;;
    *)
        mountpoint -q "$first"
        case "$test" in
            start)
                echo payload >"$first/data"
                echo other >"$second/data"
                awk -v p="$first" '$5==p {print $3}' /proc/self/mountinfo >/mnt/original
                ;;
            reboot)
                grep -q payload "$first/data"
                grep -q other "$second/data"
                [ "$(cat /mnt/original)" != "$(awk -v p="$first" '$5==p {print $3}' /proc/self/mountinfo)" ]
                ;;
            database)
                echo 'homelabs-database:x:1003:1003:database:/:/bin/sh' >>/etc/passwd
                echo 'homelabs-database:x:1003:homelabs' >>/etc/group
                mkdir -p /run/homelabs/database /run/credentials /var/lib/homelabs-vaults
                chmod 750 /run/homelabs/database
                chmod 700 /run/credentials /var/lib/homelabs-vaults
                echo '[{"id":"demo","engine":"sqlite"}]' >/run/credentials/homelabs-vaults
                dd if=/dev/urandom of=/run/credentials/homelabs-vault-key bs=32 count=1
                chmod 400 /run/credentials/*
                chown -R 1003:1003 /run/homelabs/database /run/credentials /var/lib/homelabs-vaults
                for phase in create restart; do
                    su homelabs-database -c 'export CREDENTIALS_DIRECTORY=/run/credentials; exec /bin/worker -profile database' &
                    worker=$!
                    for n in $(seq 1 10); do
                        if [ -S /run/homelabs/database/worker.sock ]; then break; fi
                        sleep 1
                    done
                    su homelabs -c "HOMELABS_VM_DATABASE=$phase /bin/broker.test -test.run ^TestDatabaseVM\$ -test.v" >/tmp/database.log || { cat /tmp/database.log; exit 1; }
                    grep "SQLite source=2 restored=1 duplicate restore denied $phase" /tmp/database.log
                    grep 'PASS: TestDatabaseVM' /tmp/database.log
                    kill -TERM "$worker"
                    wait "$worker"
                    [ ! -S /run/homelabs/database/worker.sock ]
                done
                if su homelabs -c 'ls /var/lib/homelabs-vaults'; then exit 1; fi
                if su homelabs -c 'test -r /run/credentials/homelabs-vault-key'; then exit 1; fi
                echo 'Panel access to worker data and key denied'
                ;;
            files)
                echo 'homelabs-files:x:1002:1002:files:/:/bin/sh' >>/etc/passwd
                echo 'homelabs-files:x:1002:homelabs' >>/etc/group
                mkdir -p /run/udev/data /run/homelabs/files "$first/HomeLabsFiles"
                chown 1002:1002 /run/homelabs/files "$first/HomeLabsFiles"
                chmod 750 /run/homelabs/files
                number=$(awk -v p="$first" '$5==p {print $3}' /proc/self/mountinfo)
                printf 'E:ID_FS_UUID=%s\nE:ID_FS_UUID_ENC=%s\nE:ID_FS_TYPE=ext4\n' "$A" "$A" >"/run/udev/data/b$number"
                su homelabs-files -c 'exec /bin/worker -profile files' &
                sleep 1
                su homelabs-files -c '/usr/bin/lsblk -o NAME,UUID,FSTYPE'
                su homelabs -c 'HOMELABS_VM_FILES=1 /bin/broker.test -test.run TestFilesVM -test.v' >/tmp/change.log || { cat /tmp/change.log; exit 1; }
                grep 'PASS: TestFilesVM' /tmp/change.log
                mkdir "$first/HomeLabsFiles/bind"
                mount -o bind /etc "$first/HomeLabsFiles/bind"
                su homelabs -c 'HOMELABS_VM_FILES=bind /bin/broker.test -test.run TestFilesVM -test.v' >/tmp/bind.log || { cat /tmp/bind.log; exit 1; }
                grep 'PASS: TestFilesVM' /tmp/bind.log
                umount "$first/HomeLabsFiles/bind"
                ;;
            archive)
                mkdir "$first/drill" "$second/copies" /mnt/homelabs-archive
                chown 1001:1000 "$first/drill" "$second/copies"
                chmod 700 "$first/drill" "$second/copies"
                chmod 755 "$first" "$second"
                echo drill >"$second/media-id"
                mount -o bind "$second" /mnt/homelabs-archive
                su runner -c "TMPDIR=$first/drill HOMELABS_VM_ARCHIVE=1 /bin/archive.test -test.run TestIsolatedRestore -test.v" >/tmp/archive.log || { cat /tmp/archive.log; exit 1; }
                grep 'PASS: TestIsolatedRestore' /tmp/archive.log
                grep 'DRILL local=false' /tmp/archive.log
                grep 'DRILL local=true' /tmp/archive.log
                if su homelabs -c 'ls /mnt/homelabs-archive/copies'; then exit 1; fi
                sha256sum "$second"/copies/*.age >/tmp/archive.sha256
                if su runner -c 'dd if=/dev/zero of=/mnt/homelabs-archive/copies/fill bs=4096 count=16384' 2>/tmp/full.log; then exit 1; fi
                grep 'No space left on device' /tmp/full.log
                su runner -c "TMPDIR=$first/drill HOMELABS_VM_ARCHIVE=1 /bin/archive.test -test.run '^TestFullMedia$' -test.v" >/tmp/full-test.log || { cat /tmp/full-test.log; exit 1; }
                grep 'PASS: TestFullMedia' /tmp/full-test.log
                rm "$second/copies/fill"
                sha256sum -c /tmp/archive.sha256
                umount /mnt/homelabs-archive
                ;;
            docker) test_container ;;
            power)
                umount "$second"
                echo pending >"$first/pending"
                sync
                echo CUT
                sleep 10
                exit 1
                ;;
        esac
        ;;
esac
sync
if mountpoint -q "$first"; then umount "$first"; fi
umount "$second"
umount /mnt
trap - EXIT
echo PASS
poweroff -f
