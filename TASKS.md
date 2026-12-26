# Home Labs — TASKS & progress

Baseline: 26 Desember 2026 · prototype HTML v19. Gunakan dokumen ini sebagai satu sumber status pekerjaan. 
**Design dan production adalah dua progress berbeda.** Preview yang bekerja bukan bukti koneksi server, keamanan, atau deployment nyata.

## Cara update progress

- [x] = selesai dan diperiksa sesuai lingkup tugas; [ ] = belum selesai.
- Saat memulai, tulis `IN PROGRESS` di catatan pekerjaan. Jangan centang sampai acceptance criteria terpenuhi. Tulis nomor commit, tanggal, bukti test dan sisa masalah.
- Progress tahap = tugas yang dicentang / jumlah tugas tahap, bukan persentase perkiraan dari desain.
- **Production awal = 0%**. D00 adalah paket desain. Status implementasi dan bukti pengujian dicatat per tahap.
- Prioritas: P0 = release blocker; P1 = fitur inti; P2 = peningkatan setelah fitur inti.

| Tahap | Target | Status | Depends on |
|---|---|---|---|
| D00 | Blueprint & HTML visual | Selesai sebagai referensi | — |
| P01 | Fondasi Go/Vue, build, DB, worker | 8/8, verifikasi lokal | D00 |
| P02 | Login, Security, authorization | 8/8 | P01 |
| P03 | Home, Live Pulse, Storage discovery | 10/10, verifikasi lokal | P02 |
| P04 | File Manager | 6/6, verifikasi lokal | P02–03 |
| P05 | Applications, Container, Deploy | 10/10, profil lokal terbatas | P02–03 |
| P06 | Database Manager | 6/6 lokal, profil terkelola terbatas | P02, P05 |
| P07 | Backup, Restore, Guard | 7/7 diuji lokal; 6/7 selesai, bukti 3-2-1 nyata tertunda | P04–06 |
| P08 | Terminal, Network, Settings | 5/5 lokal, PTY diagnostik dan pemantauan privat | P02, P05 |
| P09 | Integrasi, performance, release | 2/7 selesai lokal (09.05–06); 09.01–04 parsial, 09.07 menunggu bukti dan persetujuan | P01–08 |
| P10 | Installer dan System Update | 3/7 lokal | P09 |

## D00 — desain & dokumentasi
- [x] D01 · Salin SECURITY.md terbaru sebagai kebijakan, tidak mengubah isinya.
- [x] D02 · Dokumentasi arsitektur modular dan struktur target.
- [x] D03 · Kontrak API, SSE/WS, model data, deployment, backup.
- [x] D04 · Simpan desain Citrus Luxe yang dipilih menjadi final HTML.
- [x] D05 · Indeks preview dan HTML entry terpisah 12 view + fragmen asli.
- [x] D06 · Aset ikon terpilih diekstrak dan inventarisasi.
- [x] D07 · Verifikasi halaman preview dan integritas reassembly.

## P01 — Fondasi (P0)
- [x] 01.01 · Bootstrap Go module dan Vue 3 + TypeScript + Vite; pin dependensi, lockfile, build CI.
- [x] 01.02 · Struktur router, layout, lazy views, CSS tokens dan embed frontend dist dalam HTTP binary.
- [x] 01.03 · SQLite panel: migrasi/version, transaksi, backup metadata, test; tidak menyimpan data aplikasi.
- [x] 01.04 · Config tervalidasi, structured logging dengan redaction, request IDs, health lokal, graceful shutdown.
- [x] 01.05 · Broker Unix socket, identitas/izin worker per profil, schema operasi, scope dan penolakan allowlist.
- [x] 01.06 · Job persistence, SSE event cursor/replay, pembatasan buffer, cancel/retry idempotent, recover setelah restart.
- [x] 01.07 · Unit systemd non-root terpisah; private HTTPS reverse proxy, streaming tanpa buffering.
- [x] 01.08 · CI unit/integration, dependency scan, build amd64/arm64.
**Acceptance:** build reproducible; hanya HTTP/worker yang diperlukan, tidak ada Docker socket di HTTP, tes broker dan job restart berhasil.

## P02 — Login & Security (P0)
- [x] 02.01 · First setup lokal tanpa kredensial bawaan, Argon2id, batas paralel hashing dan login rate limit.
- [x] 02.02 · TOTP admin/jarak jauh, recovery hashes, autentikasi ulang, optional WebAuthn teruji.
- [x] 02.03 · Server-side opaque session, cookie Secure/HttpOnly/Strict, rotasi, idle/absolute expiry, revoke.
- [x] 02.04 · Role Viewer/Operator/Admin dan otorisasi object/job/volume/DB di server, bukan hiding UI saja.
- [x] 02.05 · Origin/CSRF, CORS tertutup, headers CSP, no-store, limits, secure upload/download/WS.
- [x] 02.06 · Secret store AES-256-GCM, nonce dan rotasi; kunci OS terpisah; audit append-only redacted.
- [x] 02.07 · Login style 3, lock, Security account/TOTP/session/activity UI; status berdasarkan backend.
- [x] 02.08 · Uji revocation SSE/WS, authz/IDOR, CSRF, role, brute force, key recovery dan audit failure.
**Acceptance:** semua route privat terlindungi; tidak ada password/token mentah pada HTML, browser storage atau log.

## P03 — Home, monitoring & drive discovery (P1)
- [x] 03.01 · Desktop Dock, hamburger animasi, Home icon grid Citrus Balanced, Service Cubes, mobile scrolling.
- [x] 03.02 · CPU/RAM/volume live stats, bounded 60s history; satu SSE stream status, rate adaptif.
- [x] 03.03 · Deteksi volume/mount dan jenis SSD/HDD/USB; volume identity stabil, used/total/health sesuai data.
- [x] 03.04 · Online apps bagian bawah Home; link aman dari inventory endpoint yang authorized.
- [x] 03.05 · Loading/empty/error/unknown states; tidak ada status Healthy palsu.
- [x] 03.06 · Registry volume berbasis UUID filesystem; pendaftaran dengan reauth dan audit.
- [x] 03.07 · Reconciler worker system: boot sebelum Docker, event udev, restart layanan, timer 30 detik.
- [x] 03.08 · Pengaman mount point, status missing/needs_check/blocked/conflict, tanpa repair otomatis.
- [x] 03.09 · Aplikasi menunggu volume wajib; container di-restart setelah volume terpasang.
- [x] 03.10 · Uji VM/disk uji: reboot, listrik putus, disk telat 2 menit, urutan /dev/sdX tertukar, disk hilang, filesystem tanpa partisi.
**Acceptance:** stats aktual, hotplug terpantau, discovery read-only (mount hanya untuk volume yang disetujui), volume terdaftar kembali di path yang sama setelah restart; visual sama prototype desktop dan Android.

## P04 — File Manager (P0)
- [x] 04.01 · Root virtual tampil langsung: daftar root host/volume yang disetujui, read-only default.
- [x] 04.02 · Breadcrumb, list/grid, search/sort, detail, file size dan timestamp, navigation back/forward.
- [x] 04.03 · Preview aman gambar/PDF/text/media yang diizinkan, attachment download, metadata, error.
- [x] 04.04 · Upload progress/cancel, mkdir/rename/copy/move/trash dengan quota, authorization dan confirmation.
- [x] 04.05 · Mount identity dan os.Root; tolak protected paths, symlink/races, bind mount escape, archive traversal.
- [x] 04.06 · Scope writes, reauth destructive, audit dan rollback/backup jika perlu.
**Acceptance:** root virtual bukan / host unrestricted, file aktif tidak menjalankan script origin panel, uji traversal lulus.

## P05 — Applications, Container & Deploy (P0)
- [x] 05.01 · Catalog 27 aplikasi dan ikon; metadata registry yang dibuktikan, sumber/versi, lisensi, placeholders unresolved.
- [x] 05.02 · Install Manual Container serta template deploy edit: image/digest, ports, mounts, env secret refs, limits.
- [x] 05.03 · Deteksi port terpakai real host/container, saran port, recheck saat bind; conflict aman.
- [x] 05.04 · Path standar /Panel/HOME/aplikasi/<nama-aplikasi>/ dan mapping aman; jangan hapus data saat redeploy.
- [x] 05.05 · Docker worker scoped, registry allowlist, image verification, rootless bila cocok, deny privileged/root mount/socket.
- [x] 05.06 · Deploy real pull/create/start/health melalui Docker; SSE log terfilter dan checkpoint persistent job.
- [x] 05.07 · Deploy UI pilihan 1: console, minimize indikator tengah atas, kembali dari menu atau refresh, sukses saat minimized hide setelah confirmed; jika expanded tetap tampil.
- [x] 05.08 · Aplikasi installed/online/visit, settings, restart/stop/start, redeploy dengan diff, rollback dan error.
- [x] 05.09 · Container list, inspect, resource usage, logs & scoped lifecycle, sumber status runtime.
- [x] 05.10 · Test concurrent ports, pull failures, restart service, reconnect SSE, redaction, double deploy, permissions.
**Acceptance:** job nyata dan survive refresh, tidak ada dummy progress pada production, volume tetap, unsafe config ditolak.

## P06 — Database Manager (P0)
- [x] 06.01 · Connection registry + adapters MariaDB/MySQL/PostgreSQL/MongoDB/Redis/SQLite.
- [x] 06.02 · Status aktual, daftar database/schema/table/collection sesuai engine, query read-only role enforced.
- [x] 06.03 · Create DB, unique username, password 28+ CSPRNG, grant minimum, secret reveal/copy reauth, rotate.
- [x] 06.04 · SQLite file local approved root (tanpa username/password), Online Backup API; Redis ACL dan Mongo semantics tepat.
- [x] 06.05 · Query limit/timeout/pagination, export attachment, admin mutasi scoped + confirm backup + audit.
- [x] 06.06 · Consistent per-engine backup/restore integration dan test isolation.

Lingkup lokal: [profil terkelola](backend/internal/modules/database/README.md), satu objek `records` per workspace, pembacaan objek sumber yang disetujui, insert tanpa overwrite, satu snapshot lokal dan restore ke target baru. Integrasi systemd produksi dan repositori Backup Manager belum diverifikasi.
**Acceptance:** tidak memakai root DB untuk aplikasi, tidak menampilkan credential tanpa izin, setiap engine benar secara semantik.

## P07 — Backup, Restore & Guard (P0)
- [x] 07.01 · Backup destination/repository terpisah dengan kredensial scoped, enkripsi dan immutable/offline copy.
- [x] 07.02 · Plan/schedule/retention/RPO-RTO, snapshot app & DB consistent, job monitoring.
- [x] 07.03 · Manifest authenticated, SHA-256 checksum dan verify, alert failures, recovery key terpisah.
- [x] 07.04 · Staged restore verify→review→reauth→execute, uji restore terisolasi; no bulk destructive unguarded actions.
- [x] 07.05 · Guard/containment scoped write suspension, anomalous changes, false positive handling dan recovery route.
- [x] 07.06 · Backup UI: snapshots/plans/destinations, create backup, verify/restore/status actual.
- [ ] 07.07 · Simulasi kehilangan data, restore bulanan dan bukti strategi 3-2-1.
**Acceptance:** panel biasa tidak bisa menghapus backup terlindung; uji restore berhasil, tidak mengklaim anti ransomware 100%.

## P08 — Terminal, Network & Settings (P1)
- [x] 08.01 · Terminal target container dropdown inline sejajar, copy/clear/disconnect, scoped path dan buka File Manager.
- [x] 08.02 · WebSocket PTY non-root container, origin/session/scope, kill on logout/expiry, reconnect dan redaction.
- [x] 08.03 · Network inventory interface/IP/status/ports, private access, admin config melalui allowlist.
- [x] 08.04 · Settings hostname/preferences/version, validation, audit; debug/Dev Lab disabled production default.
- [x] 08.05 · Uji resource exhaustion terminal, unauthorized host shell, invalid target, network config rollback.
**Acceptance:** tidak ada arbitrary host root shell, port management tidak dibuka publik default, semua status nyata.

## P09 — Release (P0)
- [ ] 09.01 · Visual parity setiap halaman desktop/mobile; keyboard/focus, empty/loading/error, minimize/log recovery.
- [ ] 09.02 · Integration E2E login→deploy→visit→file→DB→backup→restore→logout.
- [ ] 09.03 · Seluruh checklist SECURITY.md lulus, threat review dan scan OS/Go/Docker/images/frontend.
- [ ] 09.04 · Benchmark idle dan load target host: RSS, CPU, latency, SSE/WS connections, bundle startup; tetapkan angka berdasarkan pengukuran, bukan janji.
- [x] 09.05 · Uji recovery power loss, crash dan migration/rollback, backup metadata, disk penuh, unavailable broker.
- [x] 09.06 · Dokumentasi instalasi, update signed release, config, pemulihan dan uninstall aman.
- [ ] 09.07 · Owner approval + tag release; tidak memberi label Protected jika gate belum lulus.

## P10 — Installer dan System Update
- [x] 10.01 · Verifikasi pengumuman lokal Ed25519, versi stabil dan kedaluwarsa.
- [x] 10.02 · Settings, pemeriksaan manual dan berkala, popup dan catatan rilis.
- [x] 10.03 · Pemeriksaan prasyarat dan staging lokal paket bertanda tangan.
- [ ] 10.04 · Installer layanan dan konfigurasi host yang disetujui.
- [ ] 10.05 · [GitHub Releases](docs/GITHUB-RELEASES.md): sumber bawaan `fiqulone/Home-Lab`. Menunggu tag, penandatanganan dan uji unduh rilis nyata.
- [ ] 10.06 · Instalasi dengan MFA, backup, progres, riwayat dan rollback otomatis.
- [ ] 10.07 · Penerimaan produksi, audit dan persetujuan pemilik.

## Format log progress
| Tanggal | Task ID | Status | Commit/test evidence | Catatan |
|---|---|---|---|---|
| 2026-12-26 | D00 | Referensi desain | ZIP + HTML v19 + dokumen | Production belum dimulai |
| 2026-12-26 | 01.01–02 | IN PROGRESS | Tanpa Git | Bootstrap Go dan Vue, router dan embed |
| 2026-12-26 | 01.01 | Selesai | npm ci, build Vue, go test dan build lokal lulus | Workflow tersedia, GitHub Actions belum dijalankan |
| 2026-12-26 | 01.02 | IN PROGRESS | Tes router dan HTTP lokal /kits, JS, CSS lulus | Layout awal, lazy views dan embed tersedia; tampilan modul masih sementara, belum diuji di browser |
| 2026-12-26 | 01.02 | Selesai | Tanpa Git; build Vue dan Go, go test, Chromium 1366/390/320 px lulus | Navigasi Home, menu, dock dan Login diuji lokal. Autentikasi, metrik dan isi modul belum tersedia. |
| 2026-12-26 | 01.03 | IN PROGRESS | Tanpa Git | SQLite internal dan snapshot metadata |
| 2026-12-26 | 01.03 | Selesai | Tanpa Git; go test, vet, mod verify, build dan uji CLI snapshot saat server aktif lulus | Restore di direktori sementara dan integrity_check OK; snapshot lokal belum terenkripsi |
| 2026-12-26 | 01.04 | IN PROGRESS | Tanpa Git | Validasi, log, health lokal dan shutdown |
| 2026-12-26 | 01.04 | Selesai | Tanpa Git; go test, vet, build, tests/server_test.py, pemeriksaan komentar lulus | Health privat 200/503, HTTP 404, SIGTERM saat SQLite terkunci, log tanpa nilai sensitif uji |
| 2026-12-26 | 01.05 | IN PROGRESS | Tanpa Git | Protokol, broker dan worker Linux |
| 2026-12-26 | 01.05 | Selesai | Tanpa Git; go test, vet, build worker, tes non-root dan uji dua UID pada profil files lulus | Hanya readiness; scope salah, paket berlebih dan UID asing ditolak. Provisioning systemd di 01.07. |
| 2026-12-26 | 01.06 | IN PROGRESS | Tanpa Git | Job persisten dan replay SSE |
| 2026-12-26 | 01.06 | Selesai | Tanpa Git; go test -count=5, vet, build, tests/server_test.py, 40 file tanpa temuan | Restart binary dengan fixture running, replay/reset SSE, cancel/retry dan scope aktor. Hanya worker.readiness; route HTTP menunggu P02. |
| 2026-12-26 | 01.07 | IN PROGRESS | Tanpa Git | Unit systemd dan proxy HTTPS privat |
| 2026-12-26 | 01.07 | Selesai | Tanpa Git; systemd-analyze verify offline, sysusers --root sementara, nginx -t, tests/proxy_test.py, tests/server_test.py, go test dan 45 file tanpa temuan | Panel dan 6 profil diverifikasi offline. TLS 1.3, SSE dan upgrade diuji pada loopback dengan upstream sintetis. Belum dipasang di host. |
| 2026-12-26 | 01.08 | IN PROGRESS | Tanpa Git | CI, pemeriksaan dependensi dan build reproducible lintas arsitektur |
| 2026-12-26 | 01.08 | Selesai lokal | Tanpa Git; actionlint, tes Go -race, vet, integrasi AMD64 dan ARM64 (QEMU), Nginx, mod verify, 52 tanda tangan npm dan 4 binary identik pada dua build | GitHub Actions belum dijalankan. Pemeriksaan dependensi mencakup integritas, bukan kerentanan versi. |
| 2026-12-26 | 02.01 | IN PROGRESS | Tanpa Git | Setup lokal dan verifikasi faktor pertama |
| 2026-12-26 | 02.01 | Selesai lokal | Tanpa Git; tes PTY non-root, go test -race, vet, pembatas setelah restart, 52 file tanpa temuan | Benchmark lokal 3 verifikasi rata-rata 245 ms, alokasi sekitar 64 MiB per operasi. Verifikasi internal; belum ada sesi, MFA atau login HTTP. |
| 2026-12-26 | 02.02–03 | IN PROGRESS | Tanpa Git | TOTP lokal, recovery, autentikasi ulang dan sesi server |
| 2026-12-26 | 02.02 | Selesai lokal | Tanpa Git; tes MFA, recovery, replay, autentikasi ulang, PTY non-root dan oathtool lulus | TOTP wajib untuk semua login; WebAuthn opsional belum diterapkan. Akses jarak jauh tetap tertutup. |
| 2026-12-26 | 02.03 | Selesai lokal | Tanpa Git; Go race, vet, login/logout via socket, tes rotasi, expiry, revoke, Nginx, build AMD64/ARM64 dan 63 file tanpa temuan | Unit systemd diverifikasi offline; belum dipasang. Integrasi UI dan pencabutan stream aktif menunggu tahap terkait. |
| 2026-12-26 | 02.04–05 | IN PROGRESS | Tanpa Git | Izin per objek, perlindungan HTTP dan batas stream |
| 2026-12-26 | 02.04 | Selesai lokal | Tanpa Git; tes SQLite ketiga role, izin volume dan objek DB, expiry, job dan SSE lulus | Izin eksplisit, scope job per pemilik, konfigurasi grant belum memiliki UI. |
| 2026-12-26 | 02.05 | Selesai lokal | Tanpa Git; go test -race, vet, uji login non-root, CSRF, Origin, limit JSON, SSE logout, Nginx dan pemeriksa 70 file lulus | Middleware transfer dan handshake diuji terpisah. Handler file dan terminal belum dibuka; integrasi modul di P04 dan P08. |

| 2026-12-26 | 02.06 | Selesai lokal | Rotasi TOTP non-root, pemulihan kunci uji, rollback saat audit gagal | Audit SQLite lokal, tanpa ekspor dan retensi otomatis. |
| 2026-12-26 | 02.07 | Selesai lokal | Chromium 1366/390/320 dengan respons simulasi, API lewat socket dengan akun sementara | Kunci memakai logout; enrollment dan recovery lokal. |
| 2026-12-26 | 02.08 | Selesai lokal | Go race, vet, Nginx, build reproducible AMD64/ARM64, 76 file tanpa komentar | SSE HTTP dan transport WS net.Pipe; terminal produksi belum dibuka. |

| 2026-12-26 | 03.01 | Selesai lokal | Chromium 1366/768/390/320 dengan API simulasi | Dock, grid, menu dan pergantian halaman. Belum diuji pada Android fisik. |
| 2026-12-26 | 03.02 | Selesai lokal | Tes Linux non-root, Go race, vet, SSE logout, Nginx, build AMD64/ARM64 dan 82 file tanpa komentar | Storage untuk filesystem state panel. Inventaris drive terpisah di 03.03. |

| 2026-12-26 | 03.03–07 | IN PROGRESS | Tanpa Git | Inventaris read-only, registry, aplikasi online dan rekonsiliasi worker. |
| 2026-12-26 | 03.03 | Selesai lokal | lsblk non-root: 6 entri disk/partisi; tes UUID, USB, HDD, SSD | Kesehatan tidak diketahui tanpa diagnostik. |
| 2026-12-26 | 03.04 | Selesai lokal | Tes grant aplikasi, kedaluwarsa, URL dan API | Pengisian inventaris aplikasi oleh deployment menunggu P05. |
| 2026-12-26 | 03.05 | Selesai lokal | Chromium 1366/768/390/320 dengan respons simulasi, offline, 503 dan coba ulang | Belum diuji pada Android fisik. |
| 2026-12-26 | 03.06 | Selesai lokal | SQLite, reauth, izin UUID, rollback audit dan ekspor metadata lulus | Grant harus disediakan terpisah. |
| 2026-12-26 | 03.07 | Selesai lokal | Tes inotify temporer, timer, systemd offline, Nginx, Go race, vet, AMD64/ARM64 dan 97 file tanpa komentar | Rekonsiliasi status read-only. Boot Docker, hotplug fisik dan mati listrik belum diuji. |

| 2026-12-26 | 03.08–10 | IN PROGRESS | Tanpa Git | Pengamanan mount, dependensi volume dan uji VM terisolasi. |
| 2026-12-26 | 03.08 | Selesai lokal | Tanpa Git; VM menolak direktori berisi data, mencegah penulisan saat disk hilang, menandai ext4 kotor needs_check; konflik UUID diuji di Go | Helper opsional khusus ext4 bersih, persetujuan panel dan kebijakan root lokal. |
| 2026-12-26 | 03.09 | Selesai lokal | Docker 26.1.5 di QEMU tanpa jaringan, dua bind mount; wait, restart satu kali, pemeriksaan idempoten dan start lulus | Hanya container terdaftar dengan label managed dan restart policy no. Unit systemd diverifikasi offline. |
| 2026-12-26 | 03.10 | Selesai lokal | QEMU 10 AMD64 Linux 6.12.122, 2 vCPU, 1536 MiB, dua filesystem ext4 64 MiB. Boot ulang sda/sdb terbalik, partisi dan disk utuh, disk hilang, hotplug QMP setelah 120 detik, penghentian paksa VM dan boot berikutnya lulus | Go race, vet, Chromium simulasi 4 lebar layar, 114 file tanpa komentar, 6 binary reproducible AMD64/ARM64. Belum diuji pada Android fisik atau sebagai deployment produksi. |

| 2026-12-26 | 04.01 | Selesai lokal | Go sessions, storage dan HTTP; Chromium dengan API simulasi pada 1366/768/390/320 px | Root hanya menampilkan volume berizin termasuk mount eksternal. Kontrol admin terpisah. Pencarian dan pengurutan baru untuk volume. |

| 2026-12-26 | 04.02 | Selesai lokal | Go, vet, build Vue, proxy dan Chromium API simulasi empat lebar layar | Worker files hanya membaca metadata HomeLabsFiles, batas 128 entri mentah. Belum diuji end-to-end pada mount systemd. |

| 2026-12-26 | 04.03 | Selesai lokal | Chromium API simulasi 1366/768/390/320 px, teks literal dan PDF canvas; Go menguji PNG dan penolakan tipe aktif | PDF halaman pertama, teks hingga 256 KiB. Pemutaran media tergantung codec browser. |
| 2026-12-26 | 04.04 | Selesai lokal | Broker dan worker non-root di QEMU dengan disk ext4, transfer 1 MiB, mkdir, rename, copy, move, trash, tolak overwrite | Kuota 64 MiB termasuk sampah, 4096 entri. Pembatalan berlaku selama unggah. |
| 2026-12-26 | 04.05 | Selesai lokal | Uji bind mount guest, perubahan kapasitas, symlink konkuren, hard link, traversal dan kuota | Arsip tidak diekstrak. Workspace khusus satu penulis. |
| 2026-12-26 | 04.06 | Selesai lokal | Uji grant, reauth, rollback saat audit gagal, idempotensi, Go race, vet, Nginx, systemd offline dan 129 file tanpa komentar | Tanpa overwrite, staging atomik dan pemulihan manual dari sampah. Integrasi produksi belum diuji. |

| 2026-12-26 | 05.01 | Selesai lokal | Katalog 27 aplikasi, 19 digest Docker Hub, 8 image belum dikonfirmasi. Go, Vue, Nginx dan Chromium API simulasi empat lebar layar lulus. | Ikon Lucide lokal. Lisensi belum terdeteksi untuk 13 entri. Tidak ada izin deploy otomatis. |

| 2026-12-26 | 02.01 · Welcome | Selesai lokal | Chromium 1366/768/390/320 px, backend Go non-root via socket uji, SQLite sementara. Pembuatan akun dengan TOTP, delapan kode pemulihan, login setelah cookie dihapus, uji Go buka ulang DB, pembatasan percobaan dan kedaluwarsa lulus. | Desain pengguna, minimal 15 karakter dan kode otorisasi lokal. Setup web serta CLI saling mengunci melalui transaksi SQLite. |
| 2026-12-26 | 05.02 | Selesai lokal | Editor template PostgreSQL dan manual di Chromium, penolakan input tidak aman, uji Go race, vet, Nginx dan build Vue; 142 file tanpa komentar. | Validasi struktur draf saja; inventaris volume tidak tersedia pada sesi uji Chromium. Belum ada deploy Docker. |

| 2026-12-26 | 02.01 · Penundaan TOTP | Selesai lokal | Password 11 ditolak, 12 diterima. Chromium dan backend non-root menguji kedua pilihan setup, login setelah skip, aktivasi di Security dan login dengan MFA. Go menguji pencabutan sesi serta penolakan login password jarak jauh. | Keputusan pemilik terbaru menggantikan minimum 15 karakter. Hanya setup web lokal menawarkan penundaan. Verifikasi ulang sensitif tetap memerlukan TOTP. |

| 2026-12-26 | 05.03 | Selesai lokal | Go menguji bind TCP loopback, saran unik dan konflik terlambat; QEMU Docker mendeteksi publikasi 16543 dan penghapusan container. Build Vue, vet, proxy dan verifikasi unit offline lulus. | Bind sementara tanpa reservasi. Uji layanan systemd aktif dan pemeriksaan akhir saat deploy masih menunggu integrasi. |

| 2026-12-26 | 05.04 | Selesai lokal | Uji path traversal, symlink dan isi data saat direktori dipakai ulang. | Bind data hanya baca. |
| 2026-12-26 | 05.05 | Implementasi lokal terbatas | Uji argumen CLI, izin, input tidak aman dan digest registry guest. Unit systemd diverifikasi offline. | [Profil Adminer](deploy/systemd/DEPLOY.md) perlu persetujuan lokal dan Trivy. Adminer, Trivy dan daemon rootless belum diuji bersama. |
| 2026-12-26 | 05.06 | Selesai lokal | Docker QEMU dengan registry loopback BusyBox: pull digest, create/start/health. SQLite menguji replay, pemilik, interupsi dan idempotensi. | Pengujian worker dan HTTP terpisah. Setelah crash, cek kondisi runtime sebelum retry. |
| 2026-12-26 | 05.07 | Selesai lokal | Chromium 1366/768/390/320 px dengan API dan SSE simulasi: minimize, refresh, sukses dan buka ulang. | Konsol memakai event checkpoint backend, tanpa output mentah Docker. |
| 2026-12-26 | 05.08 | Selesai lokal | Docker QEMU menguji restart, stop, start, penggantian dan pemulihan otomatis ketika health gagal. Chromium menguji diff CPU dan pilihan rollback. Go race, vet, build Vue, ARM64, Nginx dan 159 file tanpa komentar lulus. | Visit memerlukan URL HTTPS privat dari operator. Integrasi produksi dan rilis belum dilakukan. |

| 2026-12-26 | 05.09 | Selesai lokal | Docker QEMU: inspect, stats, log stderr tersaring, tolak penghapusan saat aktif, hapus saat berhenti dan pertahankan data. Chromium 1366/768/390/320 px dengan API simulasi. | Hanya container terkelola. Grant baca per nama, tindakan melalui job dengan izin kelola aplikasi. |
| 2026-12-26 | 05.10 | Selesai lokal | Delapan bind dan delapan deploy bersamaan, pull digest tidak dikenal, restart proses panel, replay SSE setelah buka ulang SQLite, pembatasan log, CSRF dan penolakan akses tanpa grant. Go race, vet, Vue, Nginx dan pemeriksaan komentar lulus. | Registry dan BusyBox sementara di QEMU. Profil produksi Adminer, Trivy dan systemd aktif belum diuji bersama. |

| 2026-12-26 | 06.01 | Selesai lokal | Registri SQLite, enam adapter untuk pemeriksaan koneksi, grant dan verifikasi ulang. Chromium 1366/768/390/320 px dengan API simulasi. | SQLite dan Redis 8 diuji lokal. Server nyata MariaDB, MySQL, MongoDB dan PostgreSQL belum diuji. |
| 2026-12-26 | 06.02 | Berjalan | Pemeriksaan koneksi dan nama objek terbatas; SQLite dan Redis dengan ACL penolak tulis lulus. | Katalog lintas database, query terbatas dan verifikasi role tiap engine masih terbuka. |
| 2026-12-26 | 06.02 | Selesai lokal | Katalog sumber dan workspace, query terstruktur, pembaca terkelola ditolak saat menulis pada enam engine. | Grant sumber eksternal diatur operator. |
| 2026-12-26 | 06.03 | Selesai lokal | Provisioning, enkripsi credential, audit dan rotasi; login lama ditolak pada lima engine server. | Operasi terputus dapat memerlukan rekonsiliasi manual. |
| 2026-12-26 | 06.04 | Selesai lokal | SQLite Online Backup API, Redis 8 ACL per hash, MongoDB 8 replica set. | Direktori privat worker; Redis DB 0 khusus. |
| 2026-12-26 | 06.05 | Selesai lokal | Grant objek, job, konfirmasi, insert setelah snapshot, ekspor JSON. Chromium 1366/768/390/320 px memakai API simulasi. | 25 baris per halaman, 120 KiB. |
| 2026-12-26 | 06.06 | Selesai lokal | Restore terpisah, penolakan overwrite dan snapshot rusak: SQLite, PostgreSQL 17, MariaDB 11.8, MySQL 8.4, Redis 8 dan MongoDB 8 sementara. | Snapshot terkelola maksimum 8 MiB, 1.000 record pada server. |

| 2026-12-26 | 07.01 | Berjalan | Pendaftaran S3 dan objek uji age, pemeriksaan versi, SHA-256 dan COMPLIANCE dengan AWS SDK simulasi. | Belum ada bukti bucket nyata, IAM terpisah atau salinan data aplikasi. |

| 2026-12-26 | 07.01 | Implementasi lokal | Worker khusus, age dan S3 versi terkunci, PUT bersyarat serta HEAD. | S3 simulasi; IAM dan imutabilitas aktual belum dibuktikan. |
| 2026-12-26 | 07.02 | Selesai lokal | Plan harian/mingguan, zona waktu, pause, grant, job persisten dan Online Backup API. | Satu aplikasi SQLite sampai 4 MiB; RTO target saja. |
| 2026-12-26 | 07.03 | Selesai lokal | Manifest Ed25519, SHA-256, penolakan kunci salah dan data rusak, audit dan peringatan. | Kunci pemulihan dipasang sementara oleh operator. |
| 2026-12-26 | 07.04 | Selesai lokal | Review, tiket per sesi, reauth baru, anti-replay, restore WAL terisolasi tanpa overwrite. | Staging privat; penerapan ke sumber manual. |
| 2026-12-26 | 07.05 | Selesai lokal | Guard satu volume, pencabutan sesi, uji volume lain, penanganan salah deteksi dan pemulihan. Chromium 1366/768/390/320 px dengan API simulasi. | Hanya permintaan tulis baru File Manager. |

| 2026-12-26 | 07.06 | Selesai lokal | UI jadwal, backup manual, detail snapshot, review, verifikasi ulang dan staging. Chromium 1366/768/390/320 px. | API simulasi di Chromium; belum diuji dengan bucket nyata. |
| 2026-12-26 | 07.07 | Berjalan | Uji kehilangan sumber SQLite dan seed penandatanganan sementara berhasil; [prosedur bulanan](backend/internal/modules/backup/README.md) tersedia. | Perlu bukti salinan lokal terpisah, akun dan retensi offsite nyata serta hasil latihan bulanan. |

| 2026-12-26 | 07.07 | Berjalan | QEMU dua disk ext4 virtual: worker non-root memulihkan SQLite dari salinan age setelah sumber dan seed dihapus serta S3 simulasi diputus. Akun panel ditolak. UI memilih sumber dan mengingatkan staging 30 hari. | Bukti disk fisik berbeda, Object Lock di akun offsite nyata dan hasil latihan bulanan produksi masih diperlukan. |

| 2026-12-26 | 08.01 | Selesai lokal | Target terfilter dua grant, reauth, pratinjau log dan kontrol, tautan File Manager. Chromium API simulasi 1366/768/390/320 px menguji target berhenti dan revisi berubah. | Pratinjau hanya baca. PTY dan WebSocket di 08.02. |

| 2026-12-26 | 08.02 | Berjalan | WebSocket sekali pakai dengan uji origin, pencabutan izin, koneksi ulang dan logout. QEMU Docker BusyBox memverifikasi PTY per diagnostik, UID 33 dan `/data`. Chromium empat lebar layar dengan API simulasi. | Input per karakter, resize, penghentian proses di container dan uji terpadu systemd/Adminer belum selesai. |

| 2026-12-26 | 08.02 | Selesai lokal | Sesi PTY diagnostik persisten, input per karakter, resize, kontrol akses dan penutupan. Docker BusyBox di QEMU menguji UID 33, resize dan exit; WebSocket diuji dengan worker simulasi. | Tiga diagnostik tetap. Unit systemd diverifikasi statis; integrasi produksi dengan Adminer belum diuji. |
| 2026-12-26 | 08.03 | Selesai lokal | Inventaris antarmuka, IP privat, port Docker dan pemilihan antarmuka aktif untuk pemantauan. | Akses panel loopback. Tidak mengubah jaringan host. |
| 2026-12-26 | 08.04 | Selesai lokal | Hostname sistem, versi build, alias dan preferensi waktu Network. Validasi, revisi, audit dan migrasi 016. | Hostname sistem hanya baca; Debug dan Dev Lab nonaktif. |
| 2026-12-26 | 08.05 | Selesai lokal | Batas sesi, pesan terlalu besar, shell dan revisi salah ditolak. Rollback jaringan dan preferensi saat audit gagal. Go race, vet, Nginx, AMD64/ARM64 dan Chromium 1366/768/390/320 px lulus. | Chromium memakai API simulasi. Pengujian batas lokal belum mengukur kapasitas produksi. |

| 2026-12-27 | 09.01 | Berjalan | Fokus keyboard, pintasan ke konten, navigasi menu dan pemulihan log deploy. `tests/e2e/navigation.cjs` lulus di Chromium 1366/768/390/320 px untuk Login dan 11 halaman panel. Build Vue dan Go test lulus. | API dan SSE simulasi. Perbandingan visual dengan referensi dan pemeriksaan semua keadaan halaman masih diperlukan. |

| 2026-12-27 | 07.07 | Simulasi lulus | [Latihan dua sumber](backend/internal/modules/backup/README.md): setelah sumber hilang, kedua staging lulus integrity_check dan baca baris, termasuk disk kedua tanpa S3. | Perlu media fisik terpisah, IAM, Object Lock dan bukti offsite nyata. |
| 2026-12-27 | 09.01 | Parsial | 12 halaman × 4 lebar lulus navigasi Chromium. Perbandingan manual desktop dan ponsel, revisi Login, Monitor, Backup, File Manager, Applications, Container dan Database. | Tata letak File Manager, Backup dan Settings masih berbeda. Belum semua kondisi memuat, kosong dan gagal ditinjau. |
| 2026-12-27 | 09.02 | Simulasi lulus | [Alur browser](tests/e2e/workflow.cjs) dari login MFA sampai logout melalui deploy, Visit, file, query, backup, review dan staging lulus di empat lebar. | Perlu pengujian antarlayanan nyata. |
| 2026-12-27 | 09.04 | Parsial | [Benchmark lokal](tests/performance/README.md): RSS idle 20,40 MiB, p95 1,920 ms untuk 2.000 GET loopback. SSE/WS diuji terpisah. | Ulangi pada host tujuan. |
| 2026-12-27 | 09.05 | Selesai lokal | QEMU power CUT, dirty PASS, ENOSPC dan checksum lulus. Crash panel, job interrupted, snapshot metadata, rollback migrasi dan broker non-root lulus. | Disk dan state sementara. |
| 2026-12-27 | 09.06 | Selesai lokal | [Panduan operasi](docs/RELEASE.md), verifikasi enam binary AMD64/ARM64 dengan kunci sementara dan uji penolakan perubahan paket lulus. | Belum ada penandatanganan atau persetujuan produksi. |

| 2026-12-27 | 09.01 | Parsial | `states.cjs` lulus pada 1366, 768, 390 dan 320 px untuk tujuh sumber data. Pesan pemuatan, hasil kosong dan kegagalan dibedakan. Navigasi, workflow dan Archive lulus ulang. | Paritas visual penuh masih terbuka. |
| 2026-12-27 | 09.02–03 | Parsial | `access_test.py` non-root dengan oathtool lulus pada panel lokal, mencakup rotasi kunci, MFA, sesi, audit, metrik dan logout. Nginx, Go test, vet dan verifikasi modul lulus. | Belum ada alur terpadu dengan Docker dan AWS nyata atau laporan audit lengkap. |
| 2026-12-27 | 09.07 | Tertahan | `scripts/build.py --candidate` memisahkan kandidat dari paket lama. Tes menolak direktori yang sudah ada dan hasil kompilasi yang berbeda. | Git dan repositori rilis tidak tersedia. Persetujuan pemilik atas versi dan hash manifest belum ada. |

| 2026-12-27 | 09.03–04 | Kandidat lokal | `dist/p09-inventory.json` mencatat metadata Go dan 116 komponen npm. Panel AMD64 non-root lulus tes akses dan restart. RSS idle 20,57 MiB, startup 57,56 ms, p95 1,897 ms untuk 2.000 GET lokal. | Inventaris belum diaudit; host uji lokal. |
| 2026-12-27 | 09.07 | Kandidat tersedia | Dua build identik, enam checksum AMD64/ARM64 valid. SHA-256 `dist/p09-candidate/SHA256SUMS`: `b54b53e8d14db419b8755168e801ad518aae086d7685958fc8b8cbcd9cb46610`. | Belum ditandatangani, disetujui atau diberi tag. |

| 2026-12-27 | 09.01–02 | Revisi setelah kandidat | File Manager: navigasi folder, kisi/daftar, detail dan pengembalian fokus dengan Escape. Settings dan riwayat backup memakai baris responsif. Build Vue, Go test, workflow, states, profil dan backup lulus pada empat lebar Chromium untuk tes UI. | API browser simulasi. `dist/p09-candidate` tetap identik dan belum mencakup revisi ini. Perlu build dan peninjauan visual ulang sebelum persetujuan. |

| 2026-12-27 | 09.01–02 | Regresi lokal | Navigasi dan workflow Chromium lulus pada empat lebar. Tangkapan layar folder dengan detail ditinjau pada 1366 dan 390 px. Setup, akses MFA, rotasi kunci, health dan crash/restart panel `p09-candidate` ARM64 lulus non-root melalui QEMU user mode 10.0.13. | Halaman awal tetap memilih volume terdaftar. Backup dan Settings masih berbeda dari referensi. QEMU memakai kernel AMD64. |
| 2026-12-27 | 09.04 | Pengukuran lokal | Benchmark mencatat SHA-256 binary, UTC, kernel, arsitektur, afinitas CPU dan throughput; 2.000 GET tetap dijalankan dengan Python `-O`. | Belum ada pengukuran pada server tujuan. |

| 2026-12-27 | 09.04–07 | Kandidat UI lokal | `dist/p09-ui` dibangun dua kali identik, enam checksum valid. SHA-256 manifest `05882603fc20433cd7e812c6cd3457848bae69313ac14f93a40fd5305856f745`. Inventaris `dist/p09-ui-inventory.json`. Setup, akses dan server lulus AMD64 native dan ARM64 QEMU. AMD64: RSS idle 20,43 MiB, startup 35,63 ms, p95 1,805 ms untuk 2.000 GET loopback. | Belum ada pengesahan pemilik, tanda tangan produksi atau tag. |

| 2026-12-27 | 09.02 | Integrasi parsial | `tests/live_panel.py` lulus pada `p09-ui` AMD64 non-root dengan Chromium, Nginx TLS, socket dan SQLite nyata. TOTP langsung dan aktivasi lewat Security lulus, termasuk login MFA, katalog, logout dan penutupan Welcome setelah hapus cookie, konteks baru dan restart. | Pengisian password instan pada jalur tunda sempat timeout; pengetikan bertahap lulus. Deploy, Visit, file, DB dan restore belum diuji bersama pada layanan nyata. |

| 2026-12-27 | 09.02 | Timeout terdiagnosis | Chromium dan Nginx dengan panel AMD64 hasil build baru mengonfirmasi 429 saat pengisian instan: aktivasi TOTP 1 detik, login berikutnya 2 detik. Pesan sesuai `Retry-After`, pengisian ulang, kedua alur MFA dan restart lulus. Go test, vet, build Vue dan pemeriksaan 235 file lulus. | Batas percobaan tetap. Perubahan ini belum ada dalam `dist/p09-ui`. |

| 2026-12-27 | 09.01–07 | [RC1 lokal](docs/P09-RC1.md) | Dua build dan dua pengemasan identik. Tes panel dari arsip pada AMD64 dan ARM64 QEMU, browser HTTPS kedua alur MFA dan 11 halaman, regresi VM file, Docker, backup, power loss, Go race dan vet lulus. Snapshot QEMU mengisolasi disk uji file dan arsip dari skenario boot. | Pengujian modul terpisah; syarat rilis yang tersisa dicatat dalam laporan RC1. |

| 2026-12-27 | 09.03 | [RC2 lokal](docs/P09-RC2.md) | Lima status keamanan akun, masa berlaku hasil pemeriksaan, penyembunyian TOTP dan penghapusan tampilan password database. Uji Chromium empat lebar, Go test dan paket AMD64/ARM64 QEMU lulus. | Belum ada verifikasi produksi, laporan audit independen atau persetujuan rilis. |

| 2026-12-27 | 09.01–02 | [RC3 lokal](docs/evidence/rc3/README.md) | Ringkasan bukti per snapshot, retensi, salinan lokal, kegagalan terbaru dan staging. Empat lebar Chromium, Go test, panel dari arsip dan enam checksum lulus. | Data backup browser disimulasikan. Belum memverifikasi penyimpanan produksi. |

| 2026-12-27 | 09.02 | Integrasi broker SQLite | [QEMU RC3](docs/evidence/rc3/database-vm.txt): create, insert, backup, restore, query, restart dan penolakan tujuan duplikat lulus. UID panel dan worker berbeda. Regresi file lulus. | Database SQLite nyata melalui socket broker. Belum satu alur browser dengan deploy dan S3. |

| 2026-12-27 | 09.03–07 | Verifikasi produksi tertahan | [Pemeriksaan RC3](docs/evidence/rc3/production-check.md): enam checksum binary dan lima log lokal cocok. Unit produksi tidak ditemukan di mesin pengembangan. | Host tujuan belum terhubung. Belum ada pengesahan produksi. |

| 2026-12-27 | 10.01–03 | [P10 RC1 lokal](docs/evidence/p10/README.md) | Verifikasi metadata, popup simulasi, pemeriksaan kesiapan dan staging non-root dengan kunci sementara. Enam checksum paket cocok. | 0/12 prasyarat host terkonfirmasi. Tidak ada perubahan instalasi produksi. |

| 2026-12-27 | 10.05 | Parsial | GitHub Actions untuk tag stabil, pengumuman bertanda tangan, unduhan enam binary dari tag terikat dan pemeriksaan checksum. | Pengujian lokal menggunakan jaringan simulasi. Belum ada rilis yang dipublikasikan. |

| 2026-12-27 | 10.05 | Sumber GitHub | Repositori publik `fiqulone/Home-Lab` terkonfirmasi, remote lokal origin dikonfigurasi. | Latest dan release.json mengembalikan HTTP 404. |

| 2026-12-27 | 10.04 | Parsial | Push awal `ba6d26a` terverifikasi di GitHub. Persiapan direktori instalasi dengan binary terverifikasi dan konfigurasi systemd. | Aktivasi layanan belum otomatis. |

| 2026-12-27 | 10.04 | `install.sh` eksperimental | Pemeriksaan paket dan instalasi awal panel serta worker system. | Uji aktivasi systemd di VM, proxy TLS dan rollback otomatis masih tertunda. |

| 2026-12-27 | 10.04–05 | Installer dan lifecycle | Opsi HTTPS, APT, tag GitHub, UFW LAN, konfirmasi purge. Docker QEMU memverifikasi penghapusan data dan jaringan; Chromium empat lebar dan 18 tes skrip lulus. | UFW dan GitHub diuji dengan simulasi. Instalasi penuh pada VM systemd belum diuji. |

| 2026-12-27 | 10.04 | [Uji installer Debian 13 AMD64](docs/evidence/installer/README.md) | Dua VM lulus. Perbaikan deteksi kandidat APT dan akses ACL kredensial systemd. Restart panel, penolakan instalasi ulang, HTTPS privat, Docker CE, Trivy dan UFW nyata. | Target aturan dari fixture. Uji host tujuan dan rilis resmi tertunda. |

| 2026-12-27 | 10.04 | [Boot kedua dan akses LAN](docs/evidence/installer/README.md#boot-kedua-dan-akses-lan) | Dua VM Debian 13 AMD64 lulus boot ulang. UFW mengizinkan klien dari subnet yang disetujui dan menutup akses setelah aturan dicabut. Aturan manual bertahan. | Layanan HTTP dan target aturan dari fixture. |

| 2026-12-27 | 10.04–06 | [Installer interaktif dan pemulihan](docs/evidence/installer/README.md) | Debian dan Ubuntu AMD64 profil lengkap, Debian ARM64 emulasi panel, perbaikan revisi firewall dan latihan rollback dua kandidat lulus. | Belum ada rilis resmi, MFA untuk pembaruan layanan aktif, atau verifikasi host tujuan. |

Tambahkan baris setelah setiap unit pekerjaan. Jangan mengubah status release sebelum bukti tersedia.
