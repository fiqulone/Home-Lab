# Deployment terbatas P05.04–08

Profil awal: `docker.io/library/adminer` pada digest katalog yang sesuai arsitektur mesin. Operator harus memeriksa asal, tanda tangan bila tersedia, lisensi, keamanan dan kompatibilitas versi terlebih dahulu. Jangan mengaktifkan profil jika hasil pemeriksaan belum memadai. Instalasi awal tidak menyertakan persetujuan, grant, kredensial registry atau image.

## Prasyarat

1. Siapkan panel HTTPS privat, Nginx terbaru dan [pemeriksa port](README.md). Pasang binary `homelabs-recovery` yang sesuai dengan panel. Gunakan Docker Engine yang mendukung `bind-recursive=disabled`, batas cgroup, jaringan bridge internal, dan publikasi loopback. Gunakan Docker 28 atau lebih baru untuk isolasi publikasi loopback. Verifikasi aturan firewall dan akses port dari jaringan lain.
2. Buat pengguna sistem `homelabs-deploy` beserta grup dengan nama sama, tanpa shell login. Unit memberikan grup tambahan `docker` kepada proses ini saja. Socket `/run/docker.sock` memiliki kewenangan setara root. Profil ini memakai daemon sistem; rootless belum divalidasi. Panel tidak boleh menjadi anggota grup Docker.
3. Pastikan `/Panel` dan `/Panel/HOME` dimiliki root, dapat dilintasi worker, bebas symlink dan tanpa hak tulis grup/publik. Buat `/Panel/HOME/aplikasi` mode 0700 milik `homelabs-deploy`. Batasi akses pada filesystem lokal tepercaya. Jangan menaruh data sensitif dalam `data/` karena isinya dipasang hanya baca di `/data`. Profil ini tidak mendukung penambahan bind, secret, device, command atau argumen Docker dari browser.
4. Pasang `/usr/bin/docker` dan `/usr/bin/trivy`. Sediakan `/etc/homelabs/docker-empty` kosong milik root dan `/var/cache/homelabs-trivy` privat milik worker. Perbarui basis data Trivy dari sumber tepercaya secara terpisah. Worker menolak database yang hilang atau mtime di luar 48 jam terakhir, pemindaian gagal, serta temuan HIGH atau CRITICAL. Waktu modifikasi saja tidak membuktikan keaslian database.
5. `/etc/homelabs` harus milik root dan tidak bisa ditulis pengguna lain. Sediakan `/etc/homelabs/deploy.json` milik root, grup `homelabs-deploy`, mode 0640. Isi awal `[]`. Setiap entri persetujuan mencantumkan `Name`, `Digest` lengkap `sha256:…`, `Port` host berupa angka, `Until` UTC RFC3339, `Reviewed` boolean dan `URL` HTTPS privat opsional. Hanya `Reviewed:true` sebelum `Until` yang diizinkan. Gunakan satu nama untuk satu aplikasi. Siapkan reverse proxy, DNS dan sertifikat sendiri untuk URL subdomain `home.arpa`; jangan memakai alamat panel atau mengekspos Adminer ke internet. Sesuaikan proxy jika port berubah. Pastikan tujuan bisa diakses dalam jaringan internal aplikasi.
6. Berikan grant `application:read` dan `application:manage` terbatas waktu kepada administrator untuk ID persis nama aplikasi sesuai skema `resource_grants` versi 006, `object_id` kosong. Tidak ada grant otomatis. Lakukan verifikasi ulang password dan TOTP di Security dalam lima menit sebelum mutasi.
7. Pasang `homelabs-deploy.socket` dan `homelabs-deploy@.service` di `/etc/systemd/system`, jalankan `systemctl daemon-reload` lalu `systemctl enable --now homelabs-deploy.socket`. Buka Applications → Adminer → Edit template. Tambahkan satu port menuju TCP 8080, validasi, lalu pilih Deploy.

## Operasi dan pemulihan

### Akses LAN opsional

Dengan opsi installer `--ufw`, `homelabs-firewall.timer` menjalankan pemeriksaan sekitar setiap 10 detik. Untuk aplikasi yang disetujui, tambahkan `LAN` (IP privat host, misalnya `192.168.1.2`) dan `Source` (misalnya `192.168.1.0/24`) ke entri `deploy.json`. Pilih subnet RFC1918 /16 hingga /32. Gunakan satu pasangan alamat dan port khusus per aplikasi. Siapkan proxy privat yang hanya mendengarkan `LAN:Port` menuju `127.0.0.1:Port`. Jangan gunakan port milik layanan lain. Aturan firewall tidak membuat listener atau sertifikat.

Hanya container yang cocok nama, revisi, digest, pemetaan loopback dan status sehat yang memenuhi syarat. Periksa `ufw status` dan `journalctl -u homelabs-firewall.service`. Komentar `homelabs:NAMA` dikhususkan bagi pengelola ini. Jika container berhenti, dihapus, tidak sehat, atau persetujuan kedaluwarsa, aturan bertanda tersebut dicabut pada pemeriksaan berikutnya. Sebelum menonaktifkan timer, hapus `LAN` dari persetujuan, jalankan `systemctl start homelabs-firewall.service` dan verifikasi penutupan. Aturan manual tetap berlaku dan dapat mempertahankan akses. UFW menyimpan aturan antar-boot; bila timer gagal, periksa manual. Uji di jaringan terisolasi sebelum dipakai.

### Penghapusan

Di Container pilih aplikasi, Stop, lalu Remove. Pilihan pertama mempertahankan data. Untuk menghapus permanen, ketik nama aplikasi dan pilih Hapus permanen. Worker menolak revisi berbeda, symlink, mount terpisah dan jaringan yang tidak sesuai. Operasi menghapus container, volume anonim terkait, jaringan khusus dan direktori lokal aplikasi. Backup, audit, image bersama, database eksternal, grant dan persetujuan operator tetap ada. Jika operasi terputus, periksa Docker dan direktori aplikasi sebelum deploy ulang.

Hanya satu mutasi aktif. Worker memeriksa ulang port, memulai container pengganti dan menunggu health check. `active.json` berubah setelah pemeriksaan lulus. Kegagalan sebelum penyimpanan memicu upaya menghapus pengganti dan memulai kembali container lama jika sebelumnya aktif. Rollback manual memakai konfigurasi sebelumnya yang harus masih disetujui dan ada di katalog. Direktori data tidak dihapus atau dikembalikan ke snapshot. Buat cadangan sebelum perubahan.

Setelah interupsi proses atau listrik, cocokkan `active.json`, ID Docker dan label `homelabs.revision` sebelum mengulangi operasi. Periksa container yang tertinggal, pemetaan port dan status aplikasi lama. Job terputus tidak diulang otomatis. Jangan hapus volume saat rekonsiliasi. `Visit` tersedia bila health check berhasil dan URL operator lolos validasi.

## Container Manager

Buka **Container** pada `/capsules`. Administrator memerlukan grant `container:read` untuk nama aplikasi masing-masing. Daftar terbatas pada manifest yang dikelola worker. Inspect mengambil status, waktu mulai dan jumlah restart Docker beserta sampel CPU, RAM, jaringan dan jumlah PID. Gunakan **Muat ulang** untuk sampel baru. Tanda `—` berarti metrik tidak tersedia. Logs menampilkan waktu dan kategori dari maksimal 50 baris terakhir, tanpa pesan mentah. Input di atas 64 KiB ditolak.

Start, Stop, Restart dan Remove memerlukan grant `application:manage` dan verifikasi ulang. Remove memerlukan konfirmasi tambahan di UI. Worker menolak penghapusan container aktif dan tidak memakai opsi penghapusan paksa atau penghapusan volume. Berkas `active.json` dihapus setelah Docker berhasil menghapus container. Direktori `data/` tetap ada; periksa isinya sebelum menggunakan kembali nama aplikasi.

## Pengujian terisolasi

Pada lingkungan QEMU P03, kompilasi `go -C backend test -c -o /tmp/opencode/deploy.test ./internal/worker/docker` dan `go -C backend build -o /tmp/opencode/deploy-recovery ./cmd/homelabs-recovery` dengan `CGO_ENABLED=0`. Jalankan `python3 tests/recovery_vm.py /tmp/opencode/deploy-recovery docker deploy` dengan `VM_PREFIX` yang sesuai. Registry loopback guest menyediakan layer BusyBox sementara. Tes menggunakan fungsi pull, verifikasi digest, pergantian container dan pemulihan worker dengan argumen uji. Tes ini tidak menjalankan Adminer, Trivy atau unit systemd aktif.
