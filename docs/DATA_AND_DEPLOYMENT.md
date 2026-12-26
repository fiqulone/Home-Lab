# Data, deployment dan backup Home Labs

Status: rencana, bukan installer. Semua path adalah rancangan Linux; admin menetapkan folder/volume aktual sebelum install.

## 1. Lokasi yang konsisten

| Lokasi | Fungsi |
|---|---|
| /usr/local/bin/homelabs | Binary HTTP (non-root) dan static UI embedded |
| /usr/local/bin/homelabs-worker | Binary worker dengan profil terbatas |
| /usr/local/bin/homelabs-recovery | Helper opsional untuk volume ext4 dan container berizin |
| /etc/homelabs/ | Config nonsecret, mode permission ketat |
| /var/lib/homelabs/panel.db | SQLite internal panel, akses hanya user layanan |
| /var/lib/homelabs/jobs/ | Staging persisten dan metadata job bila diperlukan; scope terpisah |
| /var/lib/homelabs/audit/ | Log audit restricted/append-only, atau sink terpisah |
| /run/homelabs/ | Socket Unix worker per profil, permission khusus |
| OS secret store / vault terpisah | Master key/credentials reference; tidak terlihat dari File Manager/DataRoot |
| /Panel/HOME/aplikasi/<AppName>/ | DataRoot aplikasi (sesuai keputusan pengguna), compose/config nonsecret dan data/ bila diperlukan |
| /Panel/HOME/aplikasi/Databases/<name>.db | SQLite file yang dikelola jika disetujui root |
| /Panel/HOME/restore/<restoreId>/ | Staging restore baru; tidak menimpa data hidup |
| /mnt/backup-usb/homelabs atau repo NAS/offsite | Contoh backup repository terpisah; konfigurasi oleh admin, bukan bagian app data |

Contoh Uptime Kuma: /Panel/HOME/aplikasi/UptimeKuma/data/kuma.db; path spesifik ditentukan image version/adapter template dan mount yang dikonfigurasi, jangan menebak path production. Simpan mapping ID aplikasi ke path kanonis dan validasi nama. Root virtual di UI menginventarisasi approved volumes dan data root; jangan memberinya akses tulis bebas ke root OS, keys, backup atau devices.

## 2. SQLite internal (panel.db)

Rancangan tabel; buat migrations setelah schema ditinjau, bukan membuat file DB manual.

| Tabel | Isi utama |
|---|---|
| schema_migrations | version, applied_at |
| users | id, username unik, role, password_hash+parameter, MFA status |
| mfa_credentials | user_id, encrypted seed reference/key id, setup status |
| recovery_codes | user_id, code_hash, used_at |
| sessions | token_hash, user_id, expires_at, idle_at, revoked_at |
| reauth_grants | user_id, scope, expiry/revocation, nonce hash |
| settings | typed preference/config safe, version |
| approved_volumes | id, fs_uuid (unik), partuuid, disk_serial, fstype, size_bytes, label, mount_point (unik, tetap), mount_options, managed_by (homelabs/external), permission scope, created_at, last_seen_at, last_state, last_error |
| application_volumes | app_id, volume_id, relative_path, required |
| application_templates | catalog id, versions/digest, reviewed metadata, custom flag |
| applications | app id, config/storage reference, desired/current state, assigned port |
| containers | inventory mapping to app; do not depend on stale cached actual state |
| port_reservations | protocol, bind/interface, host port, job id, status |
| db_connections | engine, endpoint/path ref, secret reference, scope |
| backup_repositories | repo id, type/path ref, secret reference, verified capability, retention |
| backup_schedules | repository, sources, timezone, schedule, retention, active |
| snapshots | repo snapshot ID, source, timestamp, integrity status, size, source availability |
| jobs | ID, actor/scope/type, state, progress, cancellation, created/updated/ended |
| job_events | job id, sequence, bounded redacted event |
| audit event index | event id, timestamp, actor, action, outcome, request/job ID; true log separately protected |

Use foreign keys, unique constraints, indexes on session hash/TTL, job state and event id. DB allowed on local filesystem, not shared network drive for concurrent access; keep transaction duration short, choose WAL/busy timeout after testing, bound writer contention, check migrations and backup before upgrades. No repository secrets plaintext. File content, actual DB rows and unbounded metric history are not stored in panel.db.

## 3. Build and run

Development:
1. Build modular HTTP/worker source and UI separately with pinned dependencies.
2. Frontend Vite development server uses same-origin proxy to backend (dev only), mock API fixtures separated from real paths.
3. Use disposable integration container/VM and temp volumes, never host root or existing data.
4. Type-check, Go unit/integration/race tests, frontend component and E2E tests, security tests.

Production:
1. Build Vue static dist via Vite; copy vetted build output into backend embed assets as reproducible build step.
2. Compile Go HTTP and worker binaries per supported linux/amd64 and linux/arm64 targets once tested. No Node runtime server necessary; SQLite driver does not require separate MySQL/Redis daemon for panel.
3. Run HTTP non-root via systemd and worker profiles through individual service accounts, permission-restricted sockets and capabilities. Privileged operations only approved allowlist; image/data/backup workers not broad root shell.
4. HTTPS private proxy, correct request/stream timeout for SSE/WS, allowed origin/Host, trusted proxy IP, private interface/ACL. No config claiming public exposure safe by default.
5. Setup local owner without default password; enforce MFA for administrator. Backup internal metadata and recovery keys independently, test recovery.
6. Do not deploy prototype final.html as production. Build Vite CSP-compatible assets without unsafe inline demo code, embedded sample secrets, or simulated success states.

## 4. Backup plan

Use repository snapshots with Restic for approved files and application data, plus engine-consistent backup adapters for databases (e.g. native dumps or engine-supported snapshots; SQLite Online Backup API). Quiesce/app-aware hooks if necessary. Do not naïvely copy a running database and assume consistency. Restic repository encryption is not ransomware immunity; isolated credentials, immutable/offline copy and restore testing are required.

Initial example schedule (owner config, not actual machine):
- Daily 03:00 WIB: Home Labs metadata/deployment manifests, app data according to app consistency policy, database dumps.
- Weekly: approved documents/volume scopes.
- Separate offline rotation weekly; retain multiple versions independent of normal panel delete permission.
- Monthly isolated restore exercise; daily/weekly retention selected by owner, job success measured by backend.
- Restore to /Panel/HOME/restore/<restoreId>/, verify integrity and inspect; switching restored data into live app is a separate scoped, confirmed, authenticated job.

Inventory must report actual storage capacity, repository availability, encryption/integrity/immutability capability only when verified. UI can show Not connected / Not verified until real backend status. For failure preserve prior verified backups, alert owner and track audit.

## 5. Performance budget and recovery

- One bounded metrics collector (interval configurable e.g. 2–5 sec), keep short bounded in-memory history; no per-browser rescans.
- Large directory lists paginated/virtualized; file upload/download streamed; cancellation, limits, no full file read into RAM; range support after authorization.
- SSE shared connection per client when practical; jobs persisted, bounded log queue; terminal/WebSocket sessions capped and idle expiry enforced.
- Delay loading Terminal/xterm.js, database and file preview modules until route use. Use static optimized assets, no large base64 library in production entry HTML; cache hashed assets only, no sensitive response cache.
- Measure idle RSS, CPU utilization, initial JS bytes, boot/load p50/p95 on actual host and Android, file transfer memory, many rows, concurrent SSE and job workloads. Record hardware, versions, dataset and results in TASKS.md. No performance figures assumed or claimed by prototype.
- Recovery: preserve audit; isolate scope, revoke sessions/rotate secrets from clean admin device, rebuild from trusted source and restore verified backup according to SECURITY.md.

## 6. Storage persisten: restart dan mati listrik

Status P03: inventaris dan registry tersedia. [Pemulihan opsional](../deploy/systemd/recovery/README.md) memerlukan kebijakan lokal selain pendaftaran. Hanya ext4 bersih yang dipasang otomatis. Filesystem lain dan mount eksternal dipantau saja.

### Identitas volume
- Kunci utama: UUID filesystem. PARTUUID, serial disk, tipe, ukuran dan label hanya pemeriksaan silang.
- `/dev/sdX` tidak pernah dipakai sebagai identitas.
- Mount point ditetapkan sekali saat pendaftaran dan tidak berubah otomatis.
- UUID ganda (disk kloning) berstatus `conflict` dan tidak di-mount.

### Reconciler (worker system)
- Sumber kebenaran: `approved_volumes`. Keadaan aktual: `lsblk -J -b` dan `/proc/self/mountinfo`.
- Pemicu: boot (sebelum `docker.service`), event udev add/remove/change, restart layanan, dan timer cadangan 30 detik.
- Idempotent, satu eksekusi pada satu waktu, debounce event, retry dengan backoff.
- Mencakup partisi dan filesystem langsung di disk tanpa partisi.
- Volume `managed_by=external` (fstab atau unit systemd milik user) hanya dipantau.
- Boot tidak boleh gagal atau tertahan karena disk tidak ada.
- Hanya volume yang sudah disetujui yang boleh di-mount.

### Pengaman mount point
- Folder mount point kosong diberi `chattr +i` sebelum mount, supaya tidak ada tulisan ke disk sistem saat drive hilang.
- Folder yang sudah berisi file membuat status `blocked`: tampilkan peringatan, jangan pindah path, jangan hapus isi.

### Aplikasi dan container
- Aplikasi tidak dijalankan sebelum semua volume wajibnya `mounted`.
- Container yang telanjur berjalan saat volume belum ada di-restart setelah volume terpasang.

### Setelah mati listrik
- Filesystem kotor atau gagal mount berstatus `needs_check` beserta alasan error.
- Tidak ada format, repair paksa atau mount paksa otomatis. NTFS dirty ditampilkan apa adanya.

### Status volume
| Status | Arti |
|---|---|
| mounted | Terpasang di path terdaftar dengan akses sesuai scope |
| mounting | Sedang dipasang |
| missing | Terdaftar, disk tidak terdeteksi |
| readonly | Terpasang tetapi hanya baca |
| needs_check | Gagal mount atau filesystem perlu diperiksa |
| blocked | Folder mount point tidak kosong atau dipakai mount lain |
| conflict | UUID ganda |
| unregistered | Terdeteksi, belum didaftarkan |

Volume `missing` tetap tampil di Home dan File Manager sebagai offline.

### Catatan referensi CasaOS-LocalStorage (commit a9b1280)
Diadopsi: pasangan UUID dan mount point di SQLite, remount sebelum Docker, pemantauan udev.
Diperbaiki: remount juga dipicu udev dan timer (bukan hanya `-init`), disk tanpa partisi ikut diproses, mount point tidak berpindah ke `path-1`.
