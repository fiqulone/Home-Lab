# backend/internal/modules/database

P06.01 menyediakan registri koneksi dan uji konektivitas. P06.02 menyediakan katalog objek terbatas. Worker `database` terpisah membaca credential systemd. Panel hanya menerima ID, engine, sidik target tanpa password, hasil pemeriksaan dan nama objek. Perubahan target memerlukan pendaftaran ulang. Perubahan password untuk target identik tidak mengubah pendaftaran.

## Konfigurasi lokal

Pasang `homelabs-worker` dan panel versi sama, konfigurasi Nginx terbaru, serta drop-in `deploy/systemd/homelabs.service.d/vaults.conf` dan `deploy/systemd/homelabs-worker@database.service.d/vaults.conf` di bawah `/etc/systemd/system`. Pastikan akun dan grup `homelabs-database` sudah dibuat melalui sysusers. Akses jaringan worker dibatasi ke 127.0.0.1. Gunakan hanya daemon lokal tepercaya pada port tetap. Akses lintas mesin belum didukung.

Sediakan array JSON melalui `systemd-creds encrypt --name=homelabs-vaults - /etc/credstore.encrypted/homelabs-vaults` dari sumber privat tanpa log. Jangan menaruh password dalam argumen shell, konfigurasi frontend atau repositori. Maksimum 64 entri dan 64 KiB. Contoh untuk SQLite:

```json
[{"id":"notes","engine":"sqlite"}]
```

ID unik diawali huruf kecil, maksimal 48 karakter dengan huruf kecil, angka, `_` dan `-`. SQLite menggunakan `/var/lib/homelabs-databases/<id>.db`, direktori lokal khusus milik root tanpa hak tulis grup atau publik. File harus sudah ada, memiliki satu hard link dan bisa dibaca worker. Driver memakai `mode=ro`, `query_only` dan `trusted_schema=0`. Jangan gunakan direktori state panel.

Untuk `mysql`, `mariadb`, `postgresql` dan `mongodb`, tambahkan `port` (1024–65535), `database`, `user` dan `password`. Buat role baca khusus dengan awalan `hl_read_`, maksimum 32 karakter. PostgreSQL memakai sesi baca saja. MongoDB memakai database yang ditentukan sebagai auth source dan hanya meminta nama koleksi yang diizinkan. Untuk `redis`, gunakan `index` (0–15) menggantikan `database`, ACL khusus dengan PING serta SELECT bila diperlukan. Katalog key memerlukan SCAN dan `dedicated:true`. SCAN dapat memperlihatkan nama key di luar pola ACL. Aktifkan hanya jika seluruh nama key pada instance memang boleh dilihat. Jangan gunakan key yang mengandung rahasia.

Setelah menyiapkan credential, lakukan `systemctl daemon-reload`, aktifkan `homelabs-worker@database.service` dan restart panel. Berikan grant `database:read` berjangka sesuai ID target. Untuk pendaftaran, administrator juga membutuhkan `database:manage` dan verifikasi ulang di Security. Uji koneksi melaporkan hasil pada saat tombol ditekan. Koneksi gagal tidak dianggap terdaftar baru.

Katalog hanya menjalankan perintah metadata tetap. Worker membatasi waktu pemeriksaan hingga 1,4 detik, daftar hingga 100 nama dan paket balasan di bawah 32 KiB. Administrator engine wajib mengatur grant baca minimum pada sumber sebelum mengaktifkan koneksi.

## Profil terkelola P06

Drop-in memerlukan dua credential systemd tambahan di `/etc/credstore.encrypted/`. Gunakan `systemd-creds encrypt` dengan nama masing-masing seperti di atas. `homelabs-vault-key` berisi tepat 32 byte acak biner, tanpa newline. Simpan cadangan kunci secara terpisah dan aman. `homelabs-vault-admin` berisi objek JSON dengan ID koneksi sebagai key dan objek `user` serta `password` sebagai nilai. Gunakan `{}` untuk SQLite saja. Akun pengelola `hl_manage_…` harus terpisah dari pembaca dan aplikasi. Gunakan instance lokal khusus dengan log pernyataan sensitif dinonaktifkan atau disamarkan. Batasi akses port dan cabut hak publik pada database lain.

Worker menyimpan metadata dan snapshot terenkripsi AES-GCM di `/var/lib/homelabs-vaults/<sidik-target>/` dengan izin direktori 0700. File SQLite terkelola berada di direktori privat yang sama. Direktori ini menjadi root khusus yang disetujui untuk pembuatan SQLite. Sumber SQLite tetap hanya-baca. Password acak 36 karakter hanya ditampilkan setelah verifikasi ulang, disembunyikan setelah 30 detik; clipboard milik pengguna tidak dihapus otomatis. Rotasi berlaku untuk login berikutnya. Jika operasi terputus dan meninggalkan `.pending`, hentikan operasi pada workspace tersebut dan cocokkan akun serta target dengan administrator engine sebelum pemulihan manual. Provisioning lintas layanan tidak atomik.

Setiap workspace memiliki satu objek `records` dengan key dan nilai teks. Berikan `database_object:read` pada `managed:nama` atau nama objek sumber yang persis sesuai katalog. Gunakan `database:manage` hanya untuk administrator yang boleh mengelola semua workspace pada koneksi itu. Query memilih objek dengan identifier sederhana, maksimal 25 baris dan 120 KiB per halaman, waktu worker 8 detik. Ekspor membaca ulang halaman saat diminta. Perubahan data selama pagination dapat menggeser baris.

| Engine | Hak pengelola dan batas snapshot |
|---|---|
| PostgreSQL | CREATEDB, CREATEROLE dan akses database sumber. GRANT hanya pada tabel records; snapshot satu SELECT. |
| MySQL dan MariaDB | CREATE USER, akses sumber dan CREATE serta hak DML dengan GRANT OPTION untuk database berawalan `hl`. Gunakan akun host 127.0.0.1. Snapshot satu SELECT pada InnoDB. |
| MongoDB | Kelola role, user dan koleksi di database terkelola. Auth source sesuai konfigurasi. Memerlukan replica set dengan snapshot read. Dokumen hanya `_id` dan `v` string. |
| Redis | Instance khusus DB 0 dengan aclfile, ACL GETUSER, SETUSER dan SAVE. Satu hash per workspace, pembacaan atomik HGETALL. Hash kosong belum menghasilkan key. Sumber mendukung pembacaan hash saja. |
| SQLite | Tanpa akun. Online Backup API, pemeriksaan integritas saat restore. |

Setiap insert panel menggantikan snapshot sebelumnya sebelum mencoba menulis. Satu snapshot lokal per workspace, maksimal 8 MiB dan untuk engine server maksimal 1.000 record. Restore selalu membuat workspace baru. Perubahan langsung dari aplikasi dapat terjadi di antara snapshot dan insert. Snapshot lokal tidak mencakup objek eksternal atau konfigurasi server. Replikasi backup ke repositori Backup Manager belum tersedia.

Uji lokal: `go -C backend test ./internal/worker/vaults`. Sertakan variabel `HL_TEST_REDIS` berisi path absolut binary Redis untuk menjalankan uji ACL dengan instance sementara.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
