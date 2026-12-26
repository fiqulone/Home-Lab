# backend/internal/httpapi

`Router` menyajikan SPA dan aset melalui loopback. `Health` hanya dipasang di socket privat pemeriksaan kesehatan. `Access` melayani API autentikasi, sesi dan job di socket Nginx privat. Jalur tidak dikenal di bawah `/lab` tetap menghasilkan 404 JSON.

API privat membatasi 64 permintaan bersamaan, body JSON 4096 byte dan menolak CORS lintas origin. Lihat `docs/API.md` untuk metode, batas autentikasi dan protokol CSRF.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
