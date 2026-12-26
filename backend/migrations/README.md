# backend/migrations

Migrasi SQL disematkan dalam binary. Tambahkan nomor berurutan `NNN.sql` tanpa mengubah file yang sudah diterapkan. Store mencatat versi dalam transaksi yang sama. Versi 001 membuat riwayat migrasi, 002 menambahkan preferensi bahasa dan zona waktu.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.

Versi 003 menambahkan `jobs`, `job_events` dan trigger pencatatan status transaksional. Hanya 32 event terakhir per job yang disimpan.

Versi 004 menambahkan `users`, `initial_setup` dan `login_attempts`. Perlakukan database dan snapshot lokal sebagai data sensitif karena berisi hash kata sandi, identitas dan alamat IP.

Versi 005 menambahkan `mfa_credentials`, `recovery_codes`, `login_challenges` dan `sessions`. Trigger `credentials_changed` membatalkan sesi dan challenge ketika role, hash kata sandi atau status MFA berubah.

Versi 006 menambahkan waktu autentikasi ulang pada sesi dan `resource_grants`. Izin dibatasi per akun, jenis sumber daya, ID, objek, aksi dan kedaluwarsa. Perubahan role membersihkan grant akun tersebut.

Versi 007 menambahkan jurnal `audit_events`. Trigger menolak UPDATE dan DELETE serta mencatat perubahan akun, sesi dan pembatalan job dalam transaksi yang sama. Aktivitas akun hanya memuat waktu, aksi dan hasil. Audit berada di database panel; pemilik host yang mengubah skema atau mengganti database dapat mengubah riwayat. Pantau kapasitas dan arsipkan snapshot terenkripsi di lokasi terpisah. Belum ada ekspor audit atau retensi otomatis.

Versi 008 menambahkan `approved_volumes` dan `application_inventory`. Keduanya kosong saat instalasi. Tidak ada grant atau aplikasi otomatis.

Versi 009 memperluas jenis job dengan `files.change`. Job lama tetap `worker.readiness`. File diproses selama request; job yang terputus diperiksa manual dan tidak dijalankan ulang otomatis.

Versi 010 mencatat penundaan TOTP eksplisit pada setup web dan pendaftaran sementara terenkripsi per sesi. Tidak ada akun lama yang ditandai otomatis. Aktivasi menghapus penundaan dan perubahan kredensial membersihkan pendaftaran melalui pencabutan sesi.

Versi 011 mempertahankan jenis job lama, menambah `application.deploy`, menyimpan operasi beserta ID sesi publik, membatasi deployment aktif menjadi satu dan mencatat hasil ke audit. Payload tidak menerima secret.

Versi 012 menambah `db_connections` untuk ID, engine, sidik target tanpa password dan waktu pendaftaran. Koneksi harus didaftarkan ulang bila target lokal berubah.

Versi 013 menambahkan `database.operation` untuk job administratif Database Manager, mempertahankan jenis job sebelumnya dan trigger audit deployment.

Versi 014 menyimpan status pendaftaran repositori, sidik tujuan tanpa kredensial, waktu percobaan dan bukti retensi objek uji terakhir.

Versi 015 menambahkan sumber serta batas retensi, izin backup dan restore, jadwal, riwayat job, tiket review sekali pakai dan penangguhan volume Guard. Kunci dan isi snapshot tidak disimpan dalam database panel.

Versi 016 membuat `panel_profile` untuk alias tampilan, pilihan antarmuka dan revisi konfigurasi. Locale dan zona waktu tetap menggunakan tabel `settings`.
