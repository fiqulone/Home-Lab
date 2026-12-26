# backend/internal/platform/broker

`broker.Check(ctx, profile)` memeriksa kesiapan profil melalui Unix `SOCK_SEQPACKET`. Klien wajib berjalan sebagai `homelabs` dan memeriksa UID worker melalui `SO_PEERCRED` sebelum mengirim paket. Batas waktu dua detik. Tidak ada route HTTP untuk broker.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
