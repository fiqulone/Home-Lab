# backend/internal/worker/files

Panel memeriksa grant dan registrasi SQLite. Worker `files` memeriksa ulang UUID, kapasitas, jenis filesystem, path dan major:minor melalui inventaris Linux. `openat2` menahan akses di dalam `HomeLabsFiles` dengan `RESOLVE_BENEATH`, `RESOLVE_NO_SYMLINKS` dan `RESOLVE_NO_XDEV`. Listing memakai `os.Root` pada descriptor direktori terverifikasi. File biasa dengan lebih dari satu hard link dan objek khusus ditolak. Arsip hanya disimpan sebagai byte; tidak ada ekstraksi.

Tulis hanya pada ext4 panel di `/mnt/homelabs/<uuid>` dengan `nodev,nosuid,noexec`, mount root milik root, dan isi workspace milik akun worker tanpa izin tulis grup/publik. Akun khusus harus menjadi satu-satunya penulis. Jangan membagikan direktori ini ke container atau layanan lain. Pemindaian kuota menyertakan sampah dan staging. Maksimum 64 MiB data logis, 4096 entri, kedalaman 32 dan cadangan 4 MiB. Ini kuota aplikasi per workspace. Salin hanya file biasa hingga 1 MiB. Pemindahan direktori ke tingkat lebih dalam ditolak.

Publikasi file memakai staging eksklusif, fsync dan rename tanpa penimpaan. Trash memindahkan entri ke `.trash-<acak>` di pangkal workspace. Pemulihan manual: hentikan worker, cocokkan isi dan waktu dengan audit, lalu pindahkan ke nama kosong di volume yang sama tanpa overwrite. Audit tidak menyimpan nama asli. Jangan menganggap kegagalan koneksi setelah commit sebagai rollback. Periksa hasil sebelum mengulang. Tidak ada hapus permanen melalui panel.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
