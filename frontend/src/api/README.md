# frontend/src/api

`access.ts` menangani login, MFA, sesi, aktivitas dan autentikasi ulang pada origin HTTPS privat. Token CSRF hanya berada di memori dan dibuang saat sesi berakhir.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.

Base path `/lab`. Daftar endpoint ada di docs/API.md, aturannya di AGENTS.md.
