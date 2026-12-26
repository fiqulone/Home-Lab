# tests

Tes integrasi Linux dijalankan dari root proyek setelah build. Gunakan akun non-root.

Untuk menguji kandidat hasil build lokal tepercaya, pastikan akun uji dapat membaca direktori sumber dan kandidat. Gunakan VM terisolasi, pastikan port loopback 8443 kosong dan siapkan [prasyarat browser](e2e/README.md).

```sh
python3 tests/candidate_test.py dist/p09-rc1 --live --qemu-aarch64 /usr/bin/qemu-aarch64
```

Perintah ini mencocokkan binary panel dengan manifest, menjalankan setup, autentikasi dan pemulihan server pada arsitektur asli serta ARM64 emulasi, lalu browser HTTPS dan benchmark native. Tanpa `--live` pengujian browser dilewati. Hilangkan `--qemu-aarch64` untuk menguji arsitektur asli saja. Pemeriksaan checksum internal tidak memverifikasi penerbit. Untuk paket dari luar, verifikasi tanda tangan terlebih dahulu sesuai [panduan rilis](../docs/RELEASE.md).

```sh
python3 tests/setup_test.py dist/linux-amd64/homelabs
python3 tests/access_test.py dist/linux-amd64/homelabs
python3 tests/server_test.py dist/linux-amd64/homelabs
python3 tests/proxy_test.py
```

`setup_test.py` menggunakan terminal semu, direktori sementara dan kata sandi acak. Tes memeriksa penolakan tanpa terminal, interupsi, kunci direktori, konfirmasi, pembuatan satu akun, parameter Argon2id serta tidak adanya kata sandi mentah dalam transkrip dan database.

`access_test.py` memerlukan `oathtool` dan menguji akun sementara melalui terminal semu serta socket Unix. Kunci uji dibuat di direktori sementara. `server_test.py` menguji health, shutdown dan pemulihan job setelah restart. Tetapkan `TEST_EMULATOR` ke lokasi `qemu-aarch64` saat memakai binary ARM64 pada AMD64. `proxy_test.py` memerlukan OpenSSL dan Nginx.

Untuk menguji ketiga skenario panel ARM64 dari mesin AMD64, jalankan sebagai akun uji non-root:

```sh
export TEST_EMULATOR="$(command -v qemu-aarch64)"
python3 tests/setup_test.py dist/linux-arm64/homelabs
python3 tests/access_test.py dist/linux-arm64/homelabs
python3 tests/server_test.py dist/linux-arm64/homelabs
unset TEST_EMULATOR
```

Sesuaikan lokasi binary dengan kandidat yang diperiksa. QEMU user mode memakai kernel host. Pengujian ini memeriksa fungsi panel dan tidak mengukur kinerja perangkat ARM64.

### Inventaris P03

`go -C backend test ./internal/worker/system ./internal/modules/sessions ./internal/httpapi` memeriksa perubahan nomor perangkat, konflik UUID, izin, transaksi audit, inotify dan timer. Untuk pemindaian host Linux read-only dengan util-linux, jalankan `HOMELABS_TEST_LSBLK=1 go -C backend test -count=1 -v ./internal/worker/system` sebagai akun non-root. Uji ini tidak mencabut perangkat atau me-reboot host.

### Pemulihan P03 di VM

Skenario tambahan P04: buat `broker.test` dengan `CGO_ENABLED=0 go -C backend test -c -o /lokasi/uji/broker.test ./internal/platform/broker`. Letakkan salinan `homelabs-worker` dan `homelabs-recovery` AMD64 di direktori uji yang sama. Jalankan `python3 tests/recovery_vm.py /lokasi/uji/homelabs-recovery files`. Guest mengisi metadata udev sintetis berdasarkan nomor disk QEMU. Akun panel dan worker berbeda. Dua pengujian memeriksa operasi file melalui broker dan penolakan bind mount `/etc` guest.

`python3 tests/recovery_vm.py dist/linux-amd64/homelabs-recovery` membangun initramfs sementara dan menjalankan QEMU tanpa NIC, tanpa akses disk fisik dan tanpa Docker socket host. Jalankan di Linux AMD64 dengan kernel Debian dan modul yang sesuai di `/boot` dan `/lib/modules`, RAM untuk guest 1536 MiB, ruang sementara 2 GiB, Python 3, cpio, kmod, util-linux, e2fsprogs, BusyBox statis, QEMU system x86, SeaBIOS, Docker CLI, dockerd, docker-init, containerd dan runc. Gunakan KVM bila tersedia. Variabel `VM_PREFIX` dapat menunjuk ke direktori ekstraksi paket Debian dengan `usr/bin`, `usr/sbin`, `usr/share` dan `usr/lib/x86_64-linux-gnu`. Periksa asal paket sebelum menggunakannya. Jangan menjalankan `recovery_init.sh` langsung; skrip ini hanya untuk PID 1 guest.

Skenario `start` membuat file penghalang dan memeriksa bahwa isinya dipertahankan. Disk ext4 tanpa partisi dan disk ext4 dengan partisi dipasang, lalu payload disimpan. `reboot` memulai ulang guest memakai image yang sama dengan urutan SCSI terbalik dan membandingkan nomor perangkat dan payload. `missing` memeriksa kegagalan tulis ke direktori kosong. `late` memasukkan disk lewat QMP setelah 120 detik. `power` mematikan paksa proses QEMU ketika filesystem masih mounted. `dirty` memeriksa `needs_check` tanpa perbaikan. `docker` membuat image lokal sementara dari BusyBox, menjalankan Docker dengan jaringan dinonaktifkan, memeriksa dependensi dua volume, restart satu kali dan start setelah berhenti.

Argumen tambahan memilih subset sesuai urutan tetap. Jalankan `start` sebelum `reboot` atau `late`, dan `power` sebelum `dirty` dalam satu pemanggilan agar image tetap sama. Uji memakai pemanggilan helper langsung di guest. Urutan unit systemd diverifikasi terpisah, tidak disimulasikan oleh initramfs.

### Regresi pemulihan dan rilis

#### Installer Debian 13

Untuk Ubuntu 24.04 gunakan `noble`, mirror Ubuntu dan keyring arsip Ubuntu tepercaya pada langkah debootstrap. Kedua profil AMD64 memakai kernel host uji. Profil lengkap menjalankan wizard lewat terminal semu, memeriksa port 80 dan memakai container lokal tanpa hak istimewa. Hasil inspect Docker dipakai untuk nama, label, port dan health. Hanya referensi image diganti di memori setelah memastikan image uji asli ditolak.

Untuk Debian ARM64, gunakan partisi root ext4 tersendiri dari image Debian 13 nocloud ARM64 yang checksum-nya telah diperiksa, beserta kernel dan initrd dari `/boot` image tersebut. Jalankan `python3 tests/installer_vm.py "$EXT4" "$STAGE" "$PUBLIC" "$INITRD" --arm-kernel "$KERNEL"`. Memerlukan `debugfs`, `tar` dan `qemu-system-aarch64` atau variabel `ARM_QEMU`. Uji memodifikasi salinan sementara, mematikan wizard firstboot guest dan memakai profil panel tanpa jaringan.

Latihan rollback: `PYTHONPATH=scripts python3 tests/update_trial.py "$OLD" "$NEW"` sebagai akun uji non-root dengan dua direktori kandidat berbeda. Pengujian membuat tanda tangan sementara, menjalankan kandidat, memicu kegagalan dan memeriksa tiga hash serta isi database saat pemulihan.

Gunakan mesin uji Linux AMD64 dengan QEMU, `debootstrap`, `mkfs.ext4`, kernel dan initrd generik yang mendukung virtio-blk/ext4. Jangan gunakan initrd berisi kunci atau konfigurasi rahasia. Jalankan sebagai root di mesin uji dengan setidaknya 10 GiB ruang sementara. `STAGE` berisi paket lengkap bertanda tangan uji dan `PUBLIC` kunci publiknya. Kunci privat tidak disalin.

```sh
debootstrap --variant=minbase --include=systemd-sysv,udev,dbus,python3,openssl,curl,ca-certificates,ufw,kmod,iproute2 trixie "$BASE" https://deb.debian.org/debian
python3 tests/installer_vm.py "$BASE" "$STAGE" "$PUBLIC" "$INITRD"
python3 tests/installer_vm.py "$BASE" "$STAGE" "$PUBLIC" "$INITRD" --full
```

Gunakan direktori baru untuk `BASE`. Uji pertama tanpa jaringan. Uji `--full` memberikan akses keluar NAT QEMU, tanpa penerusan port. Hanya gunakan paket tepercaya. Guest membuat sertifikat sementara dan mengaktifkan UFW, memeriksa instalasi ulang, restart, akses HTTPS, aturan uji dan pemeliharaan aturan manual. Target firewall untuk penambahan aturan disediakan oleh fixture. Dua klien dengan network namespace terpisah menguji koneksi sebelum dan sesudah perubahan izin. Kedua mode melakukan boot kedua dengan disk yang sama dan memeriksa layanan serta hash credential tanpa menjalankan installer ulang. Pastikan `INSTALL_TEST_PASSED` dan `REBOOT_TEST_PASSED` tercetak. Jangan menjalankan `installer_guest.sh` di host.

Untuk menguji SQLite melalui socket worker di QEMU, tetapkan `WORK` ke direktori sementara absolut berisi `homelabs-worker` dan `homelabs-recovery` AMD64 dari kandidat yang sama:

```sh
CGO_ENABLED=0 go -C backend test -c -o "$WORK/broker.test" ./internal/platform/broker
python3 tests/recovery_vm.py "$WORK/homelabs-recovery" database files
```

Guest menjalankan klien broker sebagai `homelabs` dan worker sebagai `homelabs-database`. Uji membuat workspace, menyimpan baris, memulihkan salinan terpisah, memulai ulang worker dan membaca kedua database lagi. Direktori dan kunci sementara hanya ada di guest. Proses HTTP panel serta browser tidak terlibat dalam skenario ini.

Untuk P07.07 dan P09.05, letakkan `archive.test` di samping binary `homelabs-recovery` sesuai [prosedur latihan](../backend/internal/modules/backup/README.md). Jalankan `python3 tests/recovery_vm.py "$WORK/homelabs-recovery" archive power dirty`. Disk kedua diisi sampai ENOSPC hanya dalam VM sementara. Periksa dua baris `DRILL`, `TestFullMedia`, hasil verifikasi SHA-256, `power CUT` dan `dirty PASS`. Jangan menjalankan perintah pengisian disk pada host.

`server_test.py` menghentikan paksa proses panel anak pada state uji sementara untuk menguji status job setelah crash. `go -C backend test -count=1 ./internal/platform/sqlite` mencakup pemulihan snapshot, migrasi gagal dan percobaan ulang. Jalankan `TestProbe` di `./internal/platform/broker` sebagai akun non-root untuk menguji socket tidak tersedia dan pemulihan broker.

Lihat [uji browser](e2e/README.md), [pengukuran lokal](performance/README.md) dan [prosedur rilis](../docs/RELEASE.md).

