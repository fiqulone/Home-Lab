# backend/internal/worker/protocol

Protokol lokal HL1 menggunakan satu paket ASCII tanpa newline, maksimal 127 byte. Hanya `HL1 <profil> readiness <profil>:self` yang diterima. Contoh: `HL1 files readiness files:self`. Balasan `HL1 ready` atau `HL1 denied`. Peer dengan UID salah diputus tanpa respons.

Scope ini hanya berlaku untuk pemeriksaan kesiapan. Operasi pada objek pengguna memerlukan otorisasi tambahan sebelum ditambahkan.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
