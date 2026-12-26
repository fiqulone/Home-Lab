# backend/internal/platform/sqlite

SQLite lokal untuk metadata panel. `Open` memeriksa izin, menjalankan migrasi dan membuat snapshot sebelum upgrade. `Transaction` memakai satu koneksi dengan batas tunggu kunci 3 detik. Gunakan objek transaksi untuk seluruh kueri di dalam callback.

`Backup` memakai `VACUUM INTO` untuk menghasilkan snapshot lokal konsisten. Snapshot hanya untuk pemulihan lokal, belum terenkripsi dan tidak menggantikan backup offsite. Simpan direktori di filesystem lokal privat.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
