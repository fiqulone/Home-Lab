# backend/internal/modules/home

Home mengambil daftar aplikasi dari `application_inventory`. Syarat: grant `application/read` pengguna aktif untuk ID terkait, hasil pemeriksaan online berumur kurang dari 60 detik, dan URL HTTPS subdomain `home.arpa` selain alamat panel. URL tidak boleh memuat kredensial, port eksplisit, parameter atau fragmen. Maksimal 100 kandidat per permintaan. Belum ada produsen status aplikasi dari modul deployment P05. Tanpa data, daftar kosong.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
