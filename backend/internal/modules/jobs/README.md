# backend/internal/modules/jobs

P01.06: antrean internal untuk `worker.readiness`. Satu runner memanggil broker secara serial. Maksimal 128 job aktif dan 16 per aktor. Kunci permintaan unik per aktor. Pembatalan berulang tidak menambah event. Retry eksplisit membuat satu turunan per job gagal atau terputus.

Server menandai job `running` sebagai `interrupted` setelah memperoleh kunci direktori. Job `queued` tetap dapat dijalankan. Operasi dengan efek eksternal memerlukan rekonsiliasi tersendiri sebelum retry.

`Stream` memerlukan pemeriksaan otorisasi dan konteks yang dibatalkan saat sesi dicabut. Maksimal 32 stream per layanan dan 32 event terakhir per job. Cursor terlalu lama menghasilkan `reset`. API `/lab/runs` dan SSE per job tersedia melalui socket akses privat. Hanya pemilik dapat membaca job. Pembatalan memeriksa sesi, peran dan pemilik di transaksi yang sama dengan perubahan status.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
