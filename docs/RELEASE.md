# Home Labs: pemasangan dan pemulihan

Status: prosedur untuk VM Linux terisolasi. Belum ada persetujuan atau kunci publik rilis produksi. Jangan gunakan paket tanpa identitas penerbit yang telah diverifikasi. Jangan mengaktifkan akses publik.

## Distribusi dan verifikasi

Untuk menyiapkan kandidat tanpa mengubah paket sebelumnya, jalankan perintah berikut dari root proyek. Pilih direktori baru untuk setiap kandidat. Pastikan filesystem sementara cukup untuk dua arsitektur, cache kompilasi dan salinan biner.

```sh
python3 scripts/build.py --candidate dist/p09-candidate
(cd dist/p09-candidate && sha256sum -c SHA256SUMS)
sha256sum dist/p09-candidate/SHA256SUMS
python3 scripts/inventory.py dist/p09-candidate dist/p09-inventory.json
python3 scripts/package_candidate.py dist/p09-candidate dist/homelabs-p09-candidate.tar
```

Build membandingkan hasil dua kompilasi independen. Kandidat belum ditandatangani. Jika memakai direktori kandidat, gunakan jalur manifest kandidat itu secara konsisten pada langkah penandatanganan berikut. Jangan mencampur dengan manifest paket sebelumnya.

Arsip uji hanya memuat `SHA256SUMS` dan tiga binary per arsitektur, dengan metadata tar tetap. Skrip membaca kembali setiap anggota dan memeriksa checksum sebelum membuat file tujuan. File yang sudah ada tidak ditimpa. Simpan hash arsip yang dicetak untuk memeriksa transfer. Tanda tangan produksi, konfigurasi, inventaris dan kredensial tidak disertakan.

Jalankan inventaris dari sumber yang sama sebelum mengubah dependensi. Laporan terpisah menyimpan hash manifest dan lockfile, metadata Go dari enam binary serta CycloneDX dari lockfile frontend termasuk dependensi build dan paket opsional. npm memerlukan versi paket akar; skrip menggunakan `0.0.0-local` pada salinan sementara jika versinya kosong. Nilai ini hanya untuk inventaris. Laporan tidak tercakup tanda tangan manifest dan tidak membuktikan kelulusan audit keamanan.

Penerbit menjalankan `python3 scripts/build.py` pada sumber yang disetujui, memeriksa dua build identik dan meninjau enam entri `dist/SHA256SUMS`. Gunakan direktori keluaran bersih. Hanya setelah persetujuan pemilik, gunakan mesin penandatanganan terpisah dengan kunci Ed25519 yang dikelola penerbit:

```sh
openssl pkeyutl -sign -inkey "$SIGNING_KEY" -rawin -in dist/SHA256SUMS -out dist/SHA256SUMS.sig
sha256sum dist/SHA256SUMS
```

Catat versi, arsitektur, hash manifest, identitas kunci dan persetujuan pada kanal tepercaya terpisah. Jangan mengirim kunci privat ke host. Untuk pergantian kunci, verifikasi identitas baru di luar kanal paket dan perbarui daftar kunci yang dicabut. Tolak downgrade kecuali rollback yang disetujui.

Operator mengambil kunci publik PEM, hash manifest 64 karakter dan skrip verifikasi dari sumber tepercaya yang independen dari paket. Gunakan Python 3.11+, OpenSSL 3 dan direktori staging privat dengan satu penulis. Di dalamnya harus terdapat `SHA256SUMS`, `SHA256SUMS.sig`, `linux-amd64` dan `linux-arm64`. Jangan mengekstrak arsip sebagai root atau menjalankan program dari paket sebelum verifikasi.

```sh
python3 scripts/verify_release.py "$STAGE" "$TRUSTED_PUBLIC_KEY" "$APPROVED_MANIFEST_SHA256"
```

Berhenti bila verifikasi gagal. Hanya tiga binary per arsitektur yang tercakup. Unit, konfigurasi dan dokumentasi harus berasal dari sumber yang ditinjau dan disetujui secara terpisah. Jangan memasang isi direktori secara rekursif. Untuk uji tanpa kunci produksi gunakan `python3 -m unittest discover -s scripts -p 'test_verify_release.py'`.

## Instalasi awal

Jalankan `sudo ./install.sh` dari checkout tepercaya untuk panduan interaktif. Siapkan paket lokal atau tag GitHub, kunci publik dan hash manifest yang disetujui secara independen. Konfirmasi dengan `INSTALL` setelah meninjau rencana. Jawaban kosong untuk fitur tambahan memilih panel saja tanpa proxy. Kunci publik disimpan di `/etc/homelabs/releases/publisher.pem` untuk pemeriksaan berikutnya. Jangan gunakan kunci uji pada host produksi.

`install.sh` eksperimental untuk VM baru Debian 13 atau Ubuntu 24.04 dengan systemd aktif. Buat snapshot VM dahulu. Gunakan checkout yang ditinjau dan paket, hash serta kunci publik yang berada di bawah kendali administrator, tanpa akses tulis pengguna lain. `--check` memerlukan Python 3.11+ dan OpenSSL 3.

```sh
./install.sh --check "$STAGE" "$TRUSTED_PUBLIC_KEY" "$APPROVED_MANIFEST_SHA256"
sudo ./install.sh --install "$STAGE" "$TRUSTED_PUBLIC_KEY" "$APPROVED_MANIFEST_SHA256"
```

`--check` hanya memverifikasi paket dan menyiapkan pohon sementara. `--install` membuat kunci TOTP terenkripsi, memulai panel dan worker system lalu mengaktifkan keduanya saat boot setelah uji health. Untuk GitHub gunakan `sudo ./install.sh --github "$TAG" "$TRUSTED_PUBLIC_KEY" "$APPROVED_MANIFEST_SHA256"` setelah [rilis stabil disetujui](GITHUB-RELEASES.md). Pengunduh non-root memverifikasi tag, metadata, manifest dan seluruh enam binary. Installer memilih tiga binary sesuai CPU. Instalasi bisa parsial bila gagal; pulihkan snapshot VM. Lihat [pengujian VM Debian 13](evidence/installer/README.md).

Kedua mode pemasangan memeriksa paket APT dasar dan melewati yang sudah tersedia. Profil standar menyiapkan Docker CE, Trivy dan socket deployment. Installer dapat menambahkan repositori APT vendor dengan kunci yang hash-nya dipatok; rotasi kunci perlu ditinjau. Docker parsial atau lebih lama dari versi 28 harus ditangani manual. Daftar persetujuan awal kosong. Siapkan database Trivy, grant dan persetujuan operator sesuai [profil aplikasi](../deploy/systemd/DEPLOY.md).

- `--panel-only` melewati Docker, Trivy dan socket aplikasi.
- Tanpa `--https`, Nginx dan sertifikat dilewati. Backend lokal saja tidak menyediakan login HTTP. Gunakan proxy tepercaya untuk cookie Secure.
- `--https` mengaktifkan instance Nginx khusus di loopback dengan [sertifikat lokal](../deploy/reverse-proxy/README.md) yang sudah tersedia. Jika Nginx belum terpasang, unit bawaan `nginx.service` dimask sebelum instalasi agar situs default tidak membuka port 80. Instance khusus memakai `homelabs-https.service`. Nginx yang sudah terpasang tidak dimask.
- `--ufw` mengaktifkan sinkronisasi aturan LAN untuk aplikasi yang disetujui. Memerlukan UFW aktif dan profil aplikasi. Jangan mengaktifkan UFW dari jarak jauh sebelum memastikan akses administrasi.

Untuk menyiapkan berkas di direktori baru, jalankan sebagai non-root dari checkout tepercaya: `python3 scripts/prepare_install.py "$STAGE" "$TRUSTED_PUBLIC_KEY" "$APPROVED_MANIFEST_SHA256" "$IMAGE"`. Gunakan induk privat dengan satu penulis. Tinjau tiga binary dan enam konfigurasi systemd. Tanda tangan manifest hanya mencakup binary. Konfigurasi berasal dari checkout dan perlu ditinjau terpisah. Jangan menyalin seluruh pohon ke `/`. Untuk instalasi manual ikuti langkah berikut.

1. Siapkan VM kosong dengan systemd, sinkronisasi waktu, penyimpanan privat, DNS lokal dan sertifikat tepercaya. Pilih `linux-amd64` untuk `x86_64` atau `linux-arm64` untuk `aarch64`. Hentikan jika arsitektur tidak cocok.
2. Setelah verifikasi, pasang hanya `homelabs`, `homelabs-worker` dan `homelabs-recovery` dari direktori arsitektur tersebut ke `/usr/local/bin` milik root dengan mode 0755. Ikuti [akun, direktori, izin, worker dan MFA](../deploy/systemd/README.md) dengan melewati langkah penyalinan binary lokal. Aktifkan layanan sesuai kebutuhan. Panel harus berjalan sebagai `homelabs` tanpa akses grup Docker.
3. Siapkan [Nginx privat](../deploy/reverse-proxy/README.md), uji `nginx -t`, lalu aktifkan konfigurasi. Kunjungi `https://homelabs.home.arpa:8443/access`. Ikuti [Welcome](../README.md) hanya pada instalasi kosong. Aktifkan TOTP dan simpan kode pemulihan di luar host.
4. Periksa layanan dan health socket seperti di panduan systemd. Uji login, logout dan penolakan akses setelah logout. Aktifkan [deployment](../deploy/systemd/DEPLOY.md), [database](../backend/internal/modules/database/README.md), [backup](../backend/internal/modules/backup/README.md) dan [terminal](../backend/internal/modules/terminal/README.md) hanya sesudah akun, izin dan konfigurasi modul ditinjau.

## Pembaruan

Untuk latihan terisolasi gunakan akun non-root khusus dan direktori baru di bawah induk privat: `python3 scripts/rehearse_update.py "$OLD" "$NEW" "$PUBLIC" "$OLD_HASH" "$NEW_HASH" "$WORK"`. Kedua paket harus bertanda tangan. Skrip membuat database baru, menjalankan panel uji di loopback 18084, memeriksa snapshot SQLite dan menjalankan panel pengganti. Bila pemeriksaan gagal, skrip berupaya memulihkan tiga binary serta snapshot dalam direktori latihan dan menyimpan state gagal. Periksa `history.jsonl`. Latihan ini tidak memakai data host, memigrasikan layanan aktif, menguji MFA, ataupun menjamin pemulihan bila listrik terputus.

1. Uji paket dan migrasi pada salinan privat terlebih dahulu. Catat versi skema, unit, drop-in, binding, kepemilikan direktori, versi konfigurasi dan daftar akun. Simpan paket lama beserta manifest dan bukti verifikasinya.
2. Tutup akses panel di proxy, jadwalkan pemeliharaan, jeda jadwal dan tunggu operasi aktif selesai. Putus sesi, hentikan socket aktivasi Home Labs dan layanan panel serta worker terkait. Jangan menghentikan Docker atau Nginx bersama secara global.
3. Gunakan binary **lama** untuk menyimpan metadata sebelum perubahan:

```sh
runuser -u homelabs -- /usr/local/bin/homelabs -state-dir /var/lib/homelabs -backup-panel
```

Periksa `PRAGMA integrity_check` pada snapshot dengan SQLite dalam mode baca saja. Snapshot mengandung data sensitif dan belum terenkripsi. Lindungi dengan enkripsi sebelum dipindahkan. Simpan salinan terpisah dari konfigurasi, material pemulihan credential OS, katalog, data aplikasi dan backup database. Verifikasi bahwa salinan dapat dibaca pada VM pemulihan. Hentikan pembaruan jika satu saja prasyarat gagal.

4. Verifikasi paket baru, siapkan tiap binary di filesystem tujuan dengan nama sementara dan mode 0755 milik root, lalu ganti dengan rename saat layanan masih berhenti. Jangan memulai layanan dengan versi campuran. Terapkan perubahan konfigurasi yang ditinjau, jalankan `systemctl daemon-reload`, `systemd-analyze verify` pada unit terkait dan `nginx -t`.
5. Mulai worker, socket dan panel. Periksa jurnal migrasi, kesehatan SQLite, status volume dan worker, serta login MFA. Pastikan Welcome tetap tertutup dan izin sesuai. Buka kembali akses privat dan aktifkan jadwal hanya setelah semua pemeriksaan lulus.

## Rollback dan pemulihan

Jika migrasi, integritas atau health gagal, pertahankan isolasi dan hentikan layanan yang baru dimulai. Simpan state gagal beserta berkas jurnal SQLite untuk investigasi. Jangan membuka database skema baru dengan binary lama atau menghapus riwayat migrasi. Pulihkan paket lama yang telah diverifikasi dan konfigurasi pasangannya. Pulihkan snapshot pra-upgrade ke direktori baru milik `homelabs` mode 0700 sebagai `panel.db` mode 0600. Jangan mencampur file WAL/SHM dari state berbeda. Periksa skema, integritas dan kecocokan kunci sebelum mengalihkan state saat layanan berhenti.

Snapshot dapat mengembalikan sesi, grant, faktor dan kode pemulihan lama. Pertahankan isolasi sampai akses lama dicabut, perubahan keamanan diterapkan ulang dan audit direkonsiliasi. Catat potensi kehilangan perubahan sejak snapshot. Pulihkan data aplikasi melalui staging dan verifikasi isi sebelum pergantian yang disetujui. Jika disk bermasalah, ikuti [panduan recovery](../deploy/systemd/recovery/README.md); jangan memformat atau memperbaiki secara otomatis. Ulangi pemeriksaan pasca-update.

## Uninstall tanpa menghapus data

Inventarisasi unit milik instalasi ini. Verifikasi backup dan akses pemulihan terlebih dulu. Nonaktifkan virtual host khusus Home Labs, validasi Nginx lalu reload. Hentikan dan nonaktifkan socket, panel, worker dan unit pemulihan yang diaktifkan oleh instalasi. Pastikan tidak ada proses atau mount yang masih dipakai sebelum melepas unit. Arsipkan konfigurasi dan cabut hak IAM serta akses runtime sesuai kebijakan. Lepas hanya binary, unit, drop-in dan konfigurasi yang tercatat milik instalasi, lalu jalankan `systemctl daemon-reload`.

Pertahankan UID/GID pemilik data, `/var/lib/homelabs*`, `/Panel/HOME/aplikasi`, volume, objek S3, kunci pemulihan dan katalog. Jangan menghapus container, database, volume, credential atau akun bersama sebagai bagian dari uninstall. Pastikan listener panel sudah berhenti dan dokumentasikan layanan aplikasi yang masih berjalan. Pemusnahan data memerlukan keputusan terpisah.
