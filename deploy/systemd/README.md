# deploy/systemd

Untuk P06 gunakan [panduan registri Database Manager](../../backend/internal/modules/database/README.md) dan drop-in khusus profil database. Credential koneksi hanya diberikan kepada worker.

Untuk P05.04–08 ikuti [panduan deployment terbatas](DEPLOY.md). Unit ini bersifat opsional dan membutuhkan persetujuan image di mesin lokal.

Untuk pemeriksaan port P05.03, siapkan akun `homelabs-resume`, Docker CLI dan direktori konfigurasi kosong sesuai [panduan Docker](recovery/README.md). Grup Docker memiliki kewenangan setara root. Panel hanya boleh mengakses `/run/homelabs-ports.sock`. Pasang binary `homelabs-recovery` terbaru di `/usr/local/bin`, salin `homelabs-ports.socket` dan `homelabs-ports@.service` ke `/etc/systemd/system/`, jalankan `systemctl daemon-reload` dan `systemctl enable --now homelabs-ports.socket`. Perbarui konfigurasi Nginx. Setiap koneksi meminta satu daftar nomor port TCP tanpa argumen. Jika worker gagal atau jumlah container melebihi 512, validasi draf dengan port gagal.

Untuk penjelajahan folder P04 gunakan unit panel terbaru dengan grup tambahan `homelabs-files`, konfigurasi Nginx terbaru dan drop-in `homelabs-worker@files.service.d/list.conf`. Instal drop-in pada path yang sama di `/etc/systemd/system`, jalankan `systemctl daemon-reload`, aktifkan `homelabs-worker@files.service` dan mulai ulang panel. Worker membutuhkan metadata udev dan `lsblk`; `DevicePolicy=closed` tetap aktif.

Siapkan `HomeLabsFiles` secara manual pada volume yang sudah diverifikasi terpasang. Berikan akun `homelabs-files` akses baca dan traversal minimum. Jangan taruh kredensial atau cadangan privat di dalamnya. Pengguna panel memerlukan grant `volume:read` aktif. Panel tidak membuat direktori ini ketika disk hilang.

Untuk tulis, buat workspace baru mode `0700` milik `homelabs-files` pada mount ext4 yang dikelola [helper](recovery/README.md). Gunakan workspace khusus, tanpa penulis lain. Drop-in files mengecualikan `/mnt/homelabs` dari proteksi read-only systemd. Izin Unix tetap berlaku. Gunakan grant `upload` untuk unggah dan mkdir, `download` untuk unduh dan preview, keduanya untuk salin. Rename, move dan trash juga memerlukan `manage` dan verifikasi ulang lima menit. Lihat [batas kuota dan pemulihan](../../backend/internal/worker/files/README.md).

Konfigurasi dasar hanya menjalankan inventaris. Lihat [pemulihan volume](recovery/README.md) untuk mengaktifkan layanan mount dan pengelolaan dependensi container secara terpisah di VM uji.

Panel berjalan sebagai `homelabs` di `127.0.0.1:8080`. systemd membuat `/var/lib/homelabs` (0700). Hanya profil `system` yang diminta otomatis. Panel mendapat grup tambahan `homelabs-system` melalui unit, tanpa akses ke grup Docker. Setiap worker menggunakan akun tersendiri dan hanya menerima koneksi Unix. Profil saat ini hanya mendukung pemeriksaan kesiapan.

### Pemasangan di VM uji Linux

Periksa nama akun dan grup sebelum memasang. Gunakan host bersih dengan systemd dan `/usr/sbin/nologin`. `systemd-sysusers` tidak memperbaiki akun lama. Pastikan setiap akun memiliki UID terpisah, grup primer yang sesuai dan tidak memiliki grup istimewa.

Setelah [build](../README.md), dari root proyek sebagai administrator VM:

```sh
install -m 0755 backend/homelabs backend/homelabs-worker /usr/local/bin/
install -Dm 0644 deploy/systemd/homelabs.conf /etc/sysusers.d/homelabs.conf
systemd-sysusers /etc/sysusers.d/homelabs.conf
install -m 0644 deploy/systemd/*.service /etc/systemd/system/
install -Dm 0644 deploy/systemd/volumes.tmpfiles /etc/tmpfiles.d/homelabs-volumes.conf
systemd-tmpfiles --create /etc/tmpfiles.d/homelabs-volumes.conf
install -Dm 0644 deploy/systemd/homelabs-worker@system.service.d/inventory.conf /etc/systemd/system/homelabs-worker@system.service.d/inventory.conf
systemd-analyze verify homelabs.service homelabs-worker@system.service
systemctl daemon-reload
systemctl enable --now homelabs-worker@system.service
systemctl start homelabs.service
systemctl status homelabs.service homelabs-worker@system.service
runuser -u homelabs -- curl --fail --unix-socket /var/lib/homelabs/health.sock http://localhost/lab/bench/health
```

Profil system memerlukan util-linux (`/usr/bin/lsblk` dengan JSON), udev dan Linux dengan openat2. Drop-in memakai `Type=notify` dan `Before=docker.service` dengan timeout 8 detik. Aktifkan worker saat boot. Nama device host terlihat oleh worker system; `DevicePolicy=closed` dan capability kosong membatasi akses perangkat. Jangan menambahkan grup disk. Pastikan kontrol perangkat cgroup berfungsi pada VM. Drop-in akses panel memberi izin tulis metadata pada direktori setgid `homelabs:homelabs-system` (2750), terpisah dari SQLite. Saat upgrade, mulai ulang worker dan panel setelah memperbarui unit.

Worker memakai `/run/homelabs/<profil>` (0750) dan `worker.sock` (0660). Untuk memeriksa kesiapan dengan grup tambahan yang sama seperti unit panel:

```sh
systemd-run --wait --pipe --collect -p User=homelabs -p SupplementaryGroups=homelabs-system /usr/local/bin/homelabs-worker -profile system -check
```

Untuk menghentikan uji, jalankan `systemctl stop homelabs.service homelabs-worker@system.service`. Data panel tetap tersimpan. Unit tidak diaktifkan otomatis saat boot oleh langkah di atas. Profil lain memerlukan peninjauan izin dan grup tambahan yang sesuai.

### Mengaktifkan MFA di VM uji

Gunakan systemd dengan `systemd-creds` dan `LoadCredentialEncrypted`. Sinkronkan jam mesin dan autentikator. Untuk [Welcome di browser](../../README.md), siapkan credential dan akses HTTPS terlebih dahulu lalu jalankan layanan tanpa `-setup-admin`. Pendaftaran TOTP berlangsung langsung di browser. Hentikan `homelabs.service` sebelum setup, pendaftaran atau pemulihan lewat CLI. Jalankan CLI dari terminal privat yang tidak merekam layar.

Buat credential acak 32 byte **sekali** pada host baru. Jangan menimpa credential yang sudah ada. Simpan material pemulihan kunci OS secara terpisah dengan prosedur backup terenkripsi.

```sh
install -d -m 0700 /etc/credstore.encrypted
test ! -e /etc/credstore.encrypted/homelabs-totp && openssl rand 32 | systemd-creds encrypt --name=homelabs-totp - /etc/credstore.encrypted/homelabs-totp
```

Ganti `pemilik` dengan nama akun yang telah dibuat. Gunakan `-recover-mfa` sebagai pengganti `-enroll-mfa` untuk mengganti autentikator dengan kata sandi dan salah satu kode pemulihan.

```sh
systemd-run --pty --wait --collect -p User=homelabs -p Group=homelabs -p LoadCredentialEncrypted=homelabs-totp:/etc/credstore.encrypted/homelabs-totp /usr/local/bin/homelabs -state-dir /var/lib/homelabs -enroll-mfa pemilik
```

Masukkan seed langsung ke autentikator, konfirmasi kode enam digit, lalu simpan delapan kode cadangan di tempat aman. Tunggu kode berikutnya untuk login. Pemulihan mengganti semua kode sebelumnya dan membatalkan semua sesi.

Pasang drop-in setelah credential siap:

```sh
install -Dm 0644 deploy/systemd/access.conf /etc/systemd/system/homelabs.service.d/access.conf
systemctl daemon-reload
systemd-analyze verify homelabs.service
systemctl start homelabs.service
```

systemd menyediakan `CREDENTIALS_DIRECTORY` dan `RUNTIME_DIRECTORY`. Direktori `/run/homelabs-access` harus dimiliki `homelabs:homelabs` dengan mode 0750. Berikan akses grup `homelabs` hanya kepada worker Nginx khusus yang dipercaya untuk meneruskan identitas jaringan. Jangan memberi grup tersebut ke server web bersama. Direktori state panel tetap 0700 dan tidak boleh dibaca oleh proxy.
