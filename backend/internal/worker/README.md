# backend/internal/worker

Worker Linux memeriksa UID panel sebelum menerima permintaan. Pemrosesan serial dengan tenggat I/O socket dua detik. Semua profil menyediakan pemeriksaan kesiapan. Profil `files` juga melayani [daftar dan transfer file](files/README.md). Profil `system` menjalankan [inventaris read-only](system/README.md) secara mandiri.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
