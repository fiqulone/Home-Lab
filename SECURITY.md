# SECURITY.md — Home Labs

**Kebijakan keamanan proyek · v1.0 · 26 Desember 2026**

Persyaratan production untuk Home Labs berbasis Go: Dashboard, File Manager, Applications, Container, Database, Backup, Terminal, Network dan Security. Aturan wajib tidak boleh dilemahkan tanpa persetujuan pemilik proyek dan penilaian risiko. Dokumen ini adalah persyaratan implementasi, bukan bukti kontrol sudah aktif. Demo HTML tidak melindungi host atau melakukan autentikasi production.

## 1. Prinsip dan batas kepercayaan

- Deny by default. Autentikasi, otorisasi, validasi dan batas akses diterapkan di server untuk setiap aksi; UI bukan batas keamanan.
- Backend HTTP berjalan sebagai akun layanan non-root khusus. Pisahkan worker/broker untuk file, container, database, backup dan terminal.
- Role Viewer (baca), Operator (aksi yang diizinkan), Administrator (pengelolaan terbatas). Verifikasi hak akses per objek, volume, aplikasi, database dan tugas.
- Aksi sensitif memakai autentikasi ulang/MFA dan izin singkat untuk operasi tertentu. Administrator bukan izin otomatis mengakses seluruh host.
- Jika pemeriksaan keamanan atau otorisasi gagal, tolak mutasi dengan aman; jangan menyatakan sukses palsu.
- Tidak ada jaminan 100% bebas ransomware. Tujuan: mengurangi risiko, membatasi dampak, mendeteksi insiden dan memulihkan data.

## 2. Login dan identitas

- Hash password menggunakan **Argon2id**: parameter awal memory 64 MiB, iterasi 3, parallelism 2, salt acak unik 16 byte, output 32 byte. Simpan versi dan parameter hash, ukur beban nyata, dan tingkatkan biaya secara terencana.
- Maksimum dua operasi hash bersamaan sebagai batas awal; antrean/request dibatasi, overload ditolak dengan aman. Gunakan subtle.ConstantTimeCompare untuk hasil hash berukuran tetap.
- Password login dilarang disimpan dalam plaintext, SHA-256 biasa, kode, log, repo maupun browser storage. Dilarang membuat algoritma kriptografi sendiri.
- MFA wajib untuk akses jarak jauh. Atas keputusan pemilik, admin pertama boleh menunda TOTP secara eksplisit saat setup web lokal, dengan password minimal 12 karakter. Hanya akun yang menunda boleh login lokal dengan password saja. Security menyediakan aktivasi dengan verifikasi password dan TOTP; setelah aktif, MFA wajib dan sesi lama dicabut. Simpan recovery code sebagai hash dan batasi percobaan recovery.
- Pesan gagal login generik. Rate limit awal: 5 percobaan dalam 15 menit per akun dan IP, dengan backoff, batas global, dan mitigasi penguncian akun oleh pihak lain. Percayai IP dari reverse proxy hanya jika proxy dikonfigurasi sebagai tepercaya.
- Tidak ada akun/password bawaan production. Setup pertama dan recovery melalui jalur lokal berizin dan terbatas waktu; audit perubahan password, MFA dan role.

## 3. Sesi server-side

- Sesi server-side (tanpa JWT untuk sesi browser panel). Token opaque acak 32 byte dari crypto/rand; server menyimpan **SHA-256(token)** beserta metadata, bukan token mentah.
- Cookie: __Host-session, HttpOnly, Secure, SameSite=Strict, Path=/, tanpa Domain. Transport HTTPS; jangan menonaktifkan atribut hanya demi HTTP lokal.
- Rotasi ID sesi setelah login, autentikasi ulang, perubahan hak atau recovery. Idle timeout 30 menit dan usia absolut 12 jam sebagai default.
- Logout, perubahan kredensial berisiko, atau pencabutan akses membatalkan sesi server-side; tutup SSE, WebSocket, dan proses terminal terkait.
- Statistik, heartbeat SSE, auto-refresh dan trafik latar belakang tidak memperpanjang idle/batas absolut. Hanya aktivitas pengguna yang diotorisasi sesuai kebijakan.
- Jangan simpan token dalam URL, log, localStorage, sessionStorage atau cache. Sediakan daftar/revoke sesi untuk admin.

## 4. Backend, request dan jaringan

- Gunakan rilis Go yang masih didukung dengan patch terbaru; minimum API Go 1.25 untuk http.CrossOriginProtection dan os.Root. Jalankan govulncheck dan audit dependensi secara rutin.
- Semua route sensitif, termasuk download, preview, SSE, WebSocket, job deployment dan recovery, melewati autentikasi/otorisasi, bukan hanya /api/*. Pengecualian publik eksplisit: halaman login dan aset statis nonrahasia.
- Gunakan http.CrossOriginProtection, validasi Origin yang ketat, CSRF token bila alur membutuhkan, dan pemeriksaan sesi. Validasi handshake WebSocket secara terpisah. Jangan memakai bypass origin yang luas.
- GET, HEAD, OPTIONS tidak mengubah data. Mutasi memakai metode yang sesuai dan otorisasi server. CORS ditolak secara default kecuali origin yang diperlukan.
- Batasi ukuran request (http.MaxBytesReader), upload, query, response, koneksi, job, rate dan antrean. Terapkan timeout yang sesuai SSE/stream dan pembatalan konteks.
- Gunakan SQL/API terparameterisasi, validasi schema, allowlist identifier/parameter berisiko, dan jangan menyusun perintah shell dari input pengguna.
- Default bind internal 127.0.0.1 di belakang reverse proxy HTTPS. Akses jarak jauh melalui WireGuard/Tailscale dengan ACL dan HTTPS pada proxy privat. Jika bind interface privat diperlukan, izinkan hanya interface/jaringan yang disetujui.
- TLS 1.3 sebagai target; TLS 1.2 hanya bila kompatibilitas mengharuskan dan disetujui. Database, Docker API, terminal dan backup tidak dibuka ke internet secara default.
- CSP ketat tanpa script inline tak terkontrol, frame-ancestors 'none', nosniff, referrer policy dan HSTS pada hostname HTTPS yang sudah tervalidasi.

## 5. Enkripsi, integritas dan secrets

| Data | Perlindungan wajib |
|---|---|
| Password dashboard | Argon2id + salt unik |
| Token sesi acak | SHA-256 server-side |
| Password koneksi DB, API key, token aplikasi, seed TOTP | AES-256-GCM melalui secret store jika perlu dibaca kembali |
| Backup dan ekspor sensitif | Enkripsi terautentikasi dengan format/tool backup teruji |
| Checksum backup/release | SHA-256; manifest terautentikasi menggunakan HMAC-SHA256 atau tanda tangan digital |
| Koneksi | HTTPS/TLS |

- Gunakan pustaka kriptografi/secret store teruji; kunci acak 256 bit, nonce unik per kunci GCM, metadata versi kunci dan associated data sesuai konteks. Patuhi batas pemakaian kunci/nonce. Jangan gunakan data jika autentikasi ciphertext gagal.
- Master key/KEK disimpan terpisah dengan izin minimal di OS secret store/key vault; bukan source, HTML, browser, repo atau folder File Manager. Simpan recovery key terpisah, uji recovery, sediakan rotasi dan pencabutan.
- Jangan log secret, password, token, seed TOTP, recovery code, atau isi/query yang mengandung kredensial.
- SHA-256 hanya memeriksa integritas terhadap manifest tepercaya; hash tidak mengenkripsi dan tidak menghentikan ransomware. Pisahkan kunci autentikasi manifest dan akun backup dari akun panel.
- Jangan mengenkripsi/obfuscate HTML sebagai pengganti kontrol keamanan server.

## 6. File Manager dan penyimpanan

- Halaman Root adalah **root virtual** yang menginventarisasi volume dan lokasi host yang diizinkan, bukan akses tulis tanpa batas ke /.
- Backend mendeteksi volume/mount; gunakan os.Root per direktori/volume yang disetujui untuk operasi file. Periksa identitas mount, symlink, batas path dan hak akses; os.Root tidak otomatis mencegah semua bind mount.
- Default read-only. Tulis hanya pada scope yang diizinkan, dengan konfirmasi tujuan, ukuran, kuota dan pemeriksaan server. Hapus permanen, overwrite massal, format disk, mount/unmount dan akses sistem memerlukan otorisasi, autentikasi ulang dan audit. Gunakan trash/snapshot bila didukung.
- Tolak akses generik ke /proc, /sys, /dev, socket Docker, key store, token, file kredensial dan backup terlindung. Periksa tipe file, traversal, symlink/race, archive traversal dan resource exhaustion.
- Download: Content-Disposition attachment, nosniff, nama file aman. Preview hanya tipe yang disetujui, dirender dengan aman; HTML/SVG/script aktif tidak dieksekusi pada origin panel. Gunakan sandbox/origin terpisah bila diperlukan.
- Data deployment standar: /Panel/HOME/aplikasi/<nama-aplikasi>/ dengan data/ bila diperlukan. Validasi nama dan canonical mapping; master key tidak disimpan di root data ini.

## 7. Applications, Docker dan Terminal

- Akses Docker socket dan Docker group dapat memberi kemampuan host yang besar. Backend HTTP tidak diberi socket langsung; gunakan worker/broker terbatas dengan identitas dan kebijakan terpisah. Rootless Docker bila kompatibel.
- Deployment memakai schema Compose/parameter tervalidasi, registry yang disetujui, image/digest tepercaya, pemeriksaan kerentanan, pin digest dan verifikasi provenance/tanda tangan bila tersedia. Update/redeploy terkontrol.
- Default non-privileged, no-new-privileges, capability minimum, non-root user bila didukung, batas resource. Tolak host root mount, socket Docker, device dan namespace host yang tidak disetujui. Pengecualian istimewa melalui prosedur administrasi lokal terpisah dan penilaian risiko.
- Deteksi port di backend, cek konflik pada deploy dan fail safely bila bentrok. Jangan publish port publik tanpa pilihan eksplisit; isolasi jaringan aplikasi/database.
- Job deploy/redeploy memiliki ID dan status persisten. SSE menampilkan log terfilter, otorisasi per job, reconnect dan batas ukuran. Jangan tampilkan secret environment, perintah berkredensial atau token registry.
- Terminal default pada container terpilih sebagai user non-root. Tidak menyediakan shell host root umum di web. Operasi istimewa lewat broker allowlist khusus, bukan arbitrary shell. Terminal interaktif memakai kanal dua arah terautentikasi (misalnya WebSocket terproteksi); SSE untuk log satu arah. Cabut saat logout/expiry dan audit pembukaan/penutupan serta aksi admin tanpa merekam secret mentah.

## 8. Database Manager

- Kelola MariaDB, MySQL, PostgreSQL, MongoDB, Redis dan SQLite sesuai modelnya. Interface serta query console read-only secara default, ditegakkan oleh role/policy database, bukan regex client.
- Buat database lewat koneksi admin terpisah pada broker berizin. Generate password 28+ karakter dengan CSPRNG sesuai batas engine, username unik dan grant khusus database. Aplikasi tidak memakai akun root database.
- Password aplikasi yang perlu dibaca ulang disimpan terenkripsi dalam secret store. Tampilkan/copy hanya setelah autentikasi ulang, audit tanpa nilai secret, sediakan rotasi.
- SQLite berupa file lokal, tidak memiliki username/password server. Gunakan root yang disetujui, misalnya /Panel/HOME/aplikasi/Databases/<nama>.db, izin OS dan API. Backup SQLite live dengan Online Backup API atau mekanisme konsisten, bukan salin file aktif sembarangan.
- Redis memakai ACL dan logical DB tergantung konfigurasi, bukan database bernama independen. Batasi ACL key/command. MongoDB membuat database secara efektif ketika koleksi/data dibuat; laporkan status aktual.
- Batasi query, timeout, row/response size, koneksi, ekspor dan operasi destruktif. Jangan tampilkan sukses sebelum backend mengonfirmasi.
- Backup/restore memakai mekanisme konsisten per engine. Restore/drop memerlukan konfirmasi target, backup/snapshot terverifikasi bila relevan, hak singkat dan audit.

## 9. Backup, ransomware dan pemulihan

- Terapkan strategi 3-2-1: tiga salinan termasuk data aktif; dua media/sistem penyimpanan berbeda; satu salinan terpisah/offsite. Minimal satu salinan offline atau immutable dengan akun terpisah dan retention yang tidak dapat diubah oleh panel biasa.
- Enkripsi backup, lindungi key/recovery key terpisah, verifikasi integritas dengan manifest terautentikasi, uji restore berkala. Rancangan default: backup harian data penting, uji restore bulanan; pemilik menentukan RPO/RTO dan retention. Sinkronisasi biasa bukan backup.
- Snapshot/backup aplikasi dan DB harus konsisten. Backup tidak dapat ditimpa/dihapus massal melalui Docker, File Manager biasa atau terminal aplikasi; izin restore dan backup terpisah.
- Pantau lonjakan perubahan/rename/hapus file, anomali autentikasi, akses secret, perubahan volume/config, gagal backup dan aktivitas privilege. Deteksi heuristik bisa false positive/negative.
- Mode Guard/Containment dirancang untuk menghentikan operasi tulis mencurigakan yang dikelola panel, mencabut sesi berisiko dan memberi notifikasi. Aktivasi otomatis harus terbatas scope, diaudit, diuji, dan tidak menghambat jalur pemulihan. Ini tidak menghentikan seluruh malware host.
- Saat dugaan insiden: isolasi host/segmen lewat jalur admin tepercaya, cabut akses berisiko, pertahankan bukti/log, rotasi kredensial dari perangkat bersih, identifikasi cakupan, rebuild dari sumber bersih dan restore backup terverifikasi. Jangan langsung menghapus bukti atau backup.

## 10. Frontend, realtime dan audit

- Jangan simpan token, password, secret, file listing/content, DB records atau log di localStorage/sessionStorage. Cache statistik nonrahasia boleh; hapus saat logout, 401 atau pergantian pengguna. Respons sensitif memakai Cache-Control: no-store.
- Escape data server dan filename menggunakan textContent/escaping framework, bukan HTML tak tepercaya. Validasi link; isolasi preview aktif. Kirim secret ke client hanya saat diperlukan dan berizin.
- SSE terautentikasi untuk status/job; server menghentikan pada session expiry/logout. Aksi berisiko dianggap berhasil hanya setelah backend mengonfirmasi.
- Status Security membedakan Not connected, Not verified, Configured, Warning dan Failed berdasarkan bukti backend. Demo, toggle, atau target kebijakan bukan bukti kontrol aktif.
- Audit event: waktu UTC, actor ID, role, tindakan, resource, outcome, request/job ID dan sumber jaringan yang relevan. Jangan mencatat secret. Log append-only/terpisah dengan retention dan akses terbatas; monitor kegagalan audit. Sinkronkan waktu server.
- Skeleton, tema visual, komentar kode dan layout bukan aturan keamanan, sehingga tidak dimasukkan sebagai kewajiban security.

## 11. Checklist rilis production

Jangan memberi label **Protected** sebelum implementasi dan pengujian kontrol tersedia.

- [ ] Login Argon2id, MFA, rate limit, sesi server-side, revocation dan timeout lulus uji.
- [ ] Route, SSE/WS, download, preview dan job memeriksa hak akses; CSRF/Origin dan CORS lulus uji.
- [ ] Backend non-root, broker terbatas; Docker socket dan host root tidak terekspos.
- [ ] Root virtual, protected paths, symlink/bind mount, upload/archive dan preview lulus uji.
- [ ] AES-GCM, nonce unik, secret store, key rotation/recovery lulus uji; tidak ada secret di log/HTML/browser.
- [ ] Database read-only default, grant terbatas dan mutasi destruktif terotorisasi.
- [ ] Backup konsisten, immutable/offline, manifest terverifikasi; restore terisolasi berhasil.
- [ ] Audit, alert, containment dan prosedur recovery diuji termasuk false positive dan kegagalan backend.
- [ ] Patch OS, Go, Docker, image, dependensi; vulnerability scan dan uji authz/IDOR, injection serta integrasi ditinjau.

## Referensi teknis

- OWASP — [Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html), [Session Management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html), [Cryptographic Storage](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html), [Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html).
- Go — [Traversal-resistant file APIs](https://go.dev/blog/osroot), [net/http CrossOriginProtection](https://pkg.go.dev/net/http#CrossOriginProtection).
- Docker — [Engine security](https://docs.docker.com/engine/security/), [Rootless mode](https://docs.docker.com/engine/security/rootless/).
- SQLite — [Online Backup API](https://sqlite.org/backup.html).
- CISA — [StopRansomware Guide](https://www.cisa.gov/sites/default/files/2025-03/StopRansomware-Guide%20508.pdf).
