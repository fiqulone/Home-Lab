# backend/internal/modules/backup

P07.01–05 mendukung satu tujuan AWS S3 dan satu aplikasi yang seluruh state-nya berada di satu database SQLite maksimal 4 MiB. Pemeriksaan repositori hanya mengirim data acak. Eksekusi plan mengirim salinan database terenkripsi dan dapat menimbulkan biaya AWS.

## Persiapan operator

1. Sediakan bucket khusus tanpa titik di akun AWS terpisah dengan versioning, Object Lock dan retensi default COMPLIANCE. Pilih durasi bersama pemilik data. Aktifkan lifecycle sesuai kebijakan setelah retensi berakhir.
2. Buat identitas khusus untuk worker. Izinkan `s3:PutObject`, `s3:GetObjectVersion` dan `s3:GetObjectRetention` hanya pada `arn:aws:s3:::BUCKET/homelabs/ID/checks/*` serta `arn:aws:s3:::BUCKET/homelabs/ID/snapshots/*`. Larang penghapusan versi, pengaturan retention, perubahan konfigurasi bucket dan bypass di AWS. Gunakan SSE-S3 untuk profil ini.
3. Buat pasangan kunci age X25519 secara offline. Simpan identitas privat di tempat pemulihan terpisah. Hanya recipient publik `age1…` yang masuk ke worker.
4. Siapkan satu objek JSON privat dengan field `id`, `source`, `bucket`, `region`, `owner` (string ID akun AWS 12 digit), `recipient`, `days` (angka 1–3650), `accessKey`, `secretKey`. ID dan source diawali huruf kecil lalu huruf kecil, angka atau tanda hubung, maksimum 40 karakter. Enkripsi dari stdin privat dengan `systemd-creds encrypt --name=homelabs-archive - /etc/credstore.encrypted/homelabs-archive`. Tambahkan credential `homelabs-archive-sign` dengan seed Ed25519 acak 32 byte biner, simpan kunci publik 32 byte dan identitas age terpisah dari server. Jangan menaruh secret di argumen, log, panel atau repositori kode.
5. Pasang drop-in `homelabs-worker@backup.service.d/archive.conf` dan `homelabs.service.d/archive.conf`, muat ulang unit, aktifkan worker backup dan restart panel. Worker memerlukan DNS dan HTTPS keluar menuju S3. Batasi egress di firewall host.
6. Setelah verifikasi ulang di Security, buka `/archive`. Pendaftaran dan verifikasi menulis objek dengan nama acak, tanpa overwrite. Setiap unggahan dapat dikenai biaya dan tetap tersimpan meskipun pembacaan bukti gagal.

Worker memeriksa ukuran ciphertext, SHA-256, ID versi dan masa retensi melalui HEAD versi yang baru dibuat. Mode Governance ditolak. Verifikasi tidak mengukur kuota tersisa, menguji hak hapus, atau membuktikan bahwa pemilik menyimpan kunci privat yang benar. Perubahan tujuan, recipient atau durasi memerlukan pendaftaran ulang. Uji lokal memakai AWS SDK dengan transport simulasi dan kunci uji temporer.

## Sumber dan jadwal

Gunakan `/var/lib/homelabs-archive-source/<source>.db`. Direktori harus milik root tanpa akses tulis grup atau umum. Gunakan file reguler dengan satu hard link, tanpa symlink. Beri worker akses baca minimal termasuk WAL dan SHM yang sudah tersedia bila menggunakan WAL. Untuk aplikasi aktif, pasang direktori sumber terpercaya secara read-only agar SQLite melihat file pendamping yang sama. Jangan menyalin file SQLite aktif secara manual. Worker menggunakan SQLite Online Backup API dan `integrity_check`. Batas waktu satu operasi 8 detik. Profil ini tidak mencakup aplikasi multi-file atau database server.

Setelah registrasi, operator lokal memberikan izin di tabel `archive_permissions` melalui pemeliharaan panel: `user_id` administrator, `repository` sesuai ID, `capability` berisi `backup` atau `restore`, `expires` Unix dalam detik. Gunakan masa berlaku dan akun berbeda sesuai tanggung jawab. Grant biasa pada volume tidak memberikan izin restore. Perubahan peran membatalkan grant. Untuk instalasi lama, verifikasi ulang repositori setelah mengisi source.

Contoh body POST `/lab/archive/schedules`:

```json
{"repository":"safe","source":"notes","period":"daily","zone":"Asia/Jakarta","hour":2,"days":30,"rpoHours":24,"rtoHours":4,"paused":false}
```

Scheduler berjalan ketika layanan akses panel aktif. Interval pemeriksaan 30 detik, satu job aktif, satu eksekusi susulan jika jadwal terlewat. Jadwal mingguan dijalankan Senin. Jam yang tidak ada pada perubahan DST dilewati. Pause menghentikan jadwal otomatis. RPO dibandingkan terhadap backup sukses terakhir; RTO adalah target operator yang perlu diuji. Retensi aktual mengikuti aturan default S3 dan harus memenuhi `days`. Panel tidak menghapus objek. Job gagal muncul di `/archive` setelah pemuatan ulang, di audit serta log layanan untuk kegagalan terjadwal. Restart menandai job yang terputus sebagai `interrupted`. Periksa S3 jika koneksi putus setelah upload.

## Restore terisolasi

Simpan salinan katalog `archive_runs` dan konfigurasi tujuan secara aman di luar host. Restore membutuhkan ID, versi, sidik target serta SHA-256 yang sesuai. Manifest berisi ID repositori, sidik tujuan, sumber, ID snapshot, ukuran dan SHA-256 data asli. Worker menandatangani manifest Ed25519 dan mengenkripsi tanda tangan, manifest dan salinan SQLite dengan age.

Hanya selama jendela pemulihan, berikan credential `homelabs-archive-recovery` berisi identitas age privat dan `homelabs-archive-public` berisi kunci publik Ed25519 biner dari penyimpanan tepercaya. Gunakan dua `LoadCredentialEncrypted` tambahan melalui drop-in sementara worker backup dan restart worker. Hapus akses ke kedua credential dan restart kembali sesudah selesai. Jangan memasukkan kunci pemulihan ke browser. Lindungi direktori staging dengan izin 0700, enkripsi disk dan kuota.

Ikuti [API](../../../../docs/API.md) untuk `review`, periksa sumber, versi dan checksum, lalu autentikasi ulang dalam sesi yang sama dan jalankan `stage`. Worker membaca ulang versi tersebut dan mengulangi verifikasi. Salinan plaintext disimpan secara eksklusif ke `/var/lib/homelabs-archive/<id-job-stage>.db`. Operator perlu memeriksa hasil, memulihkan secara terpisah dan membersihkan staging secara lokal. Tidak ada API untuk menimpa data aktif. Setelah penghentian paksa periksa juga file sementara `.online-*` dan `.review-*` di direktori privat.

## Guard

Guard menghitung permintaan perubahan yang diizinkan per sesi dan volume pada jendela 60 detik. Permintaan ke-61, atau perubahan nama, pemindahan dan pembuangan ke-13 secara gabungan, menahan penulisan baru pada volume dan mencabut sesi pemicu. Operasi yang sudah dimulai dapat selesai. Guard tidak mengawasi proses host atau perubahan langsung dari container. Periksa audit, login dari perangkat tepercaya, verifikasi ulang dan gunakan `/archive` dengan `volume:manage` untuk pemulihan atau pelaporan salah deteksi. Tindakan ini menghapus penghitung volume dan mempertahankan audit.

## Pengoperasian melalui `/archive`

Verifikasi ulang dengan password dan TOTP. Pilih repositori terverifikasi, buat jadwal dengan ID sumber yang sudah disetujui. Jadwal baru dijeda secara default. Tinjau jam dan zona waktu sebelum mengaktifkannya. Waktu eksekusi berikutnya ditampilkan dalam zona waktu browser. Backup manual dapat berjalan ketika jadwal dijeda. Ketik ID tujuan untuk menyetujui unggahan.

Pilih snapshot dari riwayat atau masukkan ID yang disimpan di katalog terpisah. Verifikasi snapshot, cocokkan versi dan SHA-256, gunakan TOTP baru lalu ketik ID snapshot untuk menyetujui staging. Tiket hanya ada di memori selama maksimal lima menit; setelah memuat ulang, ulangi review. Jika permintaan terputus, periksa aktivitas sebelum menjalankan operasi lagi.

## Salinan terenkripsi pada disk kedua

Profil ini opsional. Tanpa field `media`, backup tetap hanya dikirim ke S3. Untuk mengaktifkannya:

1. Siapkan disk khusus ext4 atau XFS dan mount berdasarkan UUID di `/mnt/homelabs-archive` sebelum worker berjalan. Jangan daftarkan disk itu di File Manager atau pasang pada container. Direktori mount dimiliki root, tanpa izin tulis grup dan publik.
2. Buat file reguler `media-id` di root disk, milik root, mode 0644, dengan isi ID unik seperti `backup-b` dan satu newline opsional. Buat direktori `copies` di sampingnya, pemilik `homelabs-backup`, mode 0700. Batasi akses tulis worker ke direktori tersebut dengan drop-in yang tersedia.
3. Tambahkan `"media":"backup-b"` ke JSON `homelabs-archive`, enkripsi ulang credential dan restart worker. ID mengikuti format ID repositori. Perubahan ini mengubah sidik target. Simpan konfigurasi lama untuk restore snapshot lama, verifikasi dan daftarkan kembali tujuan, lalu perbarui jadwal agar menunjuk target baru.
4. Jalankan backup dan periksa detail snapshot. Worker memeriksa ID media dan device filesystem yang berbeda dari sumber dan direktori induk. Pemeriksaan device tidak dapat membedakan dua partisi pada satu disk dari dua perangkat fisik. Catat identitas perangkat aktual secara terpisah.

Worker menyimpan ciphertext yang sama di `copies/<id>.age`, menyinkronkan file dan direktori, lalu memeriksa ulang isi sebelum mengirim ke S3. Media yang hilang, salah atau penuh menggagalkan job. Jika unggahan S3 gagal, salinan lokal dapat tertinggal tetapi tidak tercatat sebagai snapshot sukses. Jangan mengandalkan salinan seperti itu untuk restore melalui panel. Tidak ada penghapusan otomatis pada media lokal; pantau kapasitas serta kelola retensi melalui prosedur operator terpisah. Salinan lokal bisa ditulis oleh worker, sehingga perlindungan immutable tetap bergantung pada S3.

Untuk recovery tanpa jaringan, pertahankan konfigurasi tujuan, katalog dan credential yang diperlukan untuk memulai worker. Pilih **Salinan lokal terenkripsi** pada detail snapshot yang memiliki bukti salinan lokal. Worker memeriksa SHA-256, signature dan SQLite tanpa memanggil S3. Review dan staging harus menggunakan sumber yang sama. Restore harus tetap masuk ke direktori privat. Bila disk gagal, pilih versi S3 secara eksplisit untuk review baru.

## Uji pemulihan bulanan

Panel menandai latihan diperlukan jika belum ada staging sukses untuk target dan sumber yang sama atau jika sudah 30 hari. Waktu ini dihitung dari awal job staging yang berhasil. Review saja tidak memperbarui tanggal. Periksa hasil aplikasi secara manual walaupun pengingat sudah hilang.

Uji regresi `go -C backend test -count=1 -run TestIsolatedRestore ./internal/worker/archive` menghapus file sumber sementara dan seed uji setelah backup, memulihkan ke direktori baru dan memeriksa nilai baris. Penyimpanan S3 uji berada di memori proses yang sama. Uji ini tidak membuktikan pemisahan media.

Untuk latihan dua disk virtual, gunakan prasyarat QEMU di `tests/README.md`. Bangun binary `homelabs-recovery` dan `archive.test` di direktori kerja sementara yang sama. Jalankan dari root proyek:

```sh
CGO_ENABLED=0 go -C backend build -o "$WORK/homelabs-recovery" ./cmd/homelabs-recovery
CGO_ENABLED=0 go -C backend test -c -o "$WORK/archive.test" ./internal/worker/archive
python3 tests/recovery_vm.py "$WORK/homelabs-recovery" archive
```

`WORK` harus berisi path absolut direktori sementara. Skenario `archive` menggunakan dua disk ext4 virtual sementara, klien S3 simulasi, proses worker non-root dan akun panel berbeda. Uji harus menolak media salah dan sumber pada device yang sama, memulihkan isi tanpa sumber dan tanpa klien S3, serta menolak akses akun panel ke direktori salinan.

Setiap bulan pilih satu snapshot produksi menggunakan prosedur berizin di lingkungan pemulihan terisolasi. Catat bukti berikut dalam jurnal operasional di luar host. Jangan masukkan kunci, token, data aplikasi atau kredensial.

| Bukti | Informasi yang perlu dicatat |
|---|---|
| Tiga salinan | Sumber aktif, salinan lokal terpisah yang konsisten, versi objek offsite. File sementara staging tidak dihitung sebagai backup berkala. |
| Dua media | Identitas sistem atau media fisik berbeda, pemilik dan batas akses setiap salinan. |
| Satu lokasi terpisah | Akun dan lokasi offsite, kebijakan IAM efektif, versi dan waktu berakhir Object Lock COMPLIANCE. |
| Pemulihan | Waktu mulai dan selesai UTC, ID snapshot dan job staging, checksum, pemeriksaan integritas dan hasil uji baca aplikasi. |
| Sasaran | Umur data terakhir yang dipulihkan dibanding target RPO, durasi sampai aplikasi uji siap dibanding target RTO, temuan, operator dan tanggal uji berikutnya. |

Simpan katalog dan material pemulihan tepercaya di lokasi terpisah sebelum simulasi. Jangan menghapus data produksi untuk latihan. Setelah pemeriksaan, bersihkan salinan staging sesuai kebijakan dan cabut akses sementara ke kunci.

### Latihan lokal 27 Desember 2026

QEMU AMD64 tanpa jaringan, dua disk ext4 virtual, akun worker non-root. Sumber dan seed penandatanganan sementara dihapus. Worker memulihkan snapshot `dpt4urwh6q734yuujptdvqmr6i` dari S3 simulasi, lalu isi objek simulasi dikosongkan dan klien dilepas sebelum pemulihan kedua. SHA-256 ciphertext `4fefd44f4cb0069bb92b651f4cb0c237b4aefde668f7c19bbc2b3d6775b409b7`.

| Sumber | Job staging | Review hingga baca ulang | Integritas SQLite dan nilai baris |
|---|---|---|---|
| S3 dalam memori | `nfrmlhzaeabdar44iiec5mtncg` | 4 ms | Lulus |
| Disk virtual kedua | `xbjxfsu7yvmy3gwbe6jmd5vpdp` | 4 ms | Lulus |

Panel biasa tidak dapat membaca direktori backup. Setelah disk kedua penuh, penyimpanan baru gagal tanpa sisa file parsial dan SHA-256 backup yang ada tetap cocok. Angka di atas hanya waktu uji data sintetis. RPO/RTO aplikasi, pemisahan perangkat fisik, IAM dan Object Lock offsite belum terbukti. Arsip uji bersifat sementara. Jadwalkan pemeriksaan berikutnya paling lambat 26 Januari 2027 dan simpan bukti produksi di jurnal operator.
