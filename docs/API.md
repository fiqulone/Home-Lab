# Rancangan kontrak API Home Labs

Status: health lokal, Access, Passes, Jobs dan SSE per job tersedia di backend. Route lain masih rencana. Semua route sensitif tunduk pada SECURITY.md. Jangan membuka endpoint Docker/terminal/file mentah secara publik.

## Konvensi

- Prefix backend `/lab`, tanpa segmen `api` atau nomor versi. Semua path di dokumen ini sudah lengkap. Session cookie server-side, same-origin HTTPS. Login dan initial setup lokal terbatas adalah pengecualian eksplisit, bukan pola wildcard.
- Auth/role/resource scope + CSRF/Origin untuk mutasi, termasuk download, SSE/WS dan setiap job. GET tidak mengubah data.
- DTO JSON bertipe; batas ukuran, validasi field, pagination cursor/limit, timeout, idempotency key untuk aksi job yang relevan. Tanggal UTC ISO 8601 dari backend, UI format WIB / timezone yang dipilih.
- Browser tidak mengirim path absolut bebas, shell command, Docker API body mentah, atau password dalam URL. Gunakan resource ID dan relative path tervalidasi.
- Response sukses biasa: { data, meta? }, job: HTTP 202 dengan jobId dan status; error: { error: { code, message, requestId } }. Tidak mengekspos stack trace/secret. Gunakan 401/403/404/409/422/429/503 sesuai kondisi.
- Saat verifikasi password terkena jeda singkat antarpengiriman, respons 429 menyertakan `Retry-After` dalam detik bulat, dibulatkan ke atas. Batas lain dapat mengembalikan 429 tanpa header tersebut. Pengguna mengirim ulang formulir sendiri.
- Operasi khusus seperti restore, redeploy, delete, credential reveal memerlukan autentikasi ulang, izin pendek dan audit; status sukses harus dikonfirmasi backend.

## Setup web sekali pakai

Untuk jaringan privat tepercaya, operator dapat menetapkan `HOMELABS_DIRECT_SETUP_UNTIL` ke waktu RFC3339 maksimal 15 menit ke depan. Saat `GET /lab/access/setup` memberi `direct:true`, `localCode` boleh dihilangkan dari `POST /lab/access/setup/start`. Siapa pun yang dapat mengakses panel selama jendela ini dapat menjadi admin pertama. Batasi jaringan sebelum mengaktifkan. Restart tidak memperpanjang waktu. Tanpa opsi ini, kode lokal tetap wajib.

Di `/access` melalui HTTPS privat, `GET /lab/access/setup` mengembalikan `{required,open}` berdasarkan SQLite dan jendela lokal. Hanya saat kosong, `POST /lab/access/setup/start` menerima `{username,localCode}` dan memberi seed TOTP sekali, cookie setup HttpOnly serta header CSRF. `POST /lab/access/setup/confirm` menerima `{password,code}` dengan cookie dan CSRF. Akun pertama, MFA dan hash delapan kode pemulihan disimpan dalam satu transaksi. Respons `{codes}` tampil sekali. Tidak ada sesi login otomatis. Kedua POST ditutup permanen setelah setup (409). Kode otorisasi lokal di `setup-code` pada direktori state privat berlaku 15 menit setelah layanan access dimulai, maksimal lima kegagalan. Restart layanan mengganti kode hanya bila belum ada akun.

Pengecualian setup lokal: `POST /lab/access/setup/confirm` dengan `{password,skipTotp:true}` tanpa kode TOTP menyimpan keputusan menunda dan mengembalikan `codes:[]`. Password minimal 12 karakter. Setup tetap tertutup. `POST /lab/shield/totp/enroll` menerima `{password}` dari sesi yang menunda, mengembalikan `{seed}`. `POST /lab/shield/totp/confirm` menerima `{code}` dalam lima menit, maksimal lima percobaan per pendaftaran. Keduanya memerlukan CSRF. Konfirmasi sukses memberi `{codes}`, mengganti sesi dan CSRF serta menutup sesi lain.

## Access dan Passes (P02.02–03)

Hanya melalui proxy HTTPS privat `https://homelabs.home.arpa:8443` dan credential OS `homelabs-totp`. Mutasi memerlukan Origin yang sama; body JSON maksimal 4096 byte. Pendaftaran awal TOTP tersedia saat setup web, melalui Security untuk akun yang menunda, atau melalui CLI lokal. Pemulihan hanya melalui CLI lokal.

- `POST /lab/access/login`: `username`, `password`. `data.mfaRequired=true` memberi cookie challenge HttpOnly selama 120 detik. Untuk penundaan eksplisit lokal, `false` memberi cookie sesi langsung.
- `POST /lab/access/mfa/verify`: `code` TOTP enam digit. Berhasil membuat sesi dan menghapus cookie challenge.
- `GET /lab/access/me`: identitas dan batas waktu sesi. Tidak memperpanjang sesi.
- `POST /lab/access/reauth`: `password` dan `code`. Verifikasi ulang dan rotasi token dengan batas absolut semula.
- `POST /lab/access/logout` dan `POST /lab/passes/revoke-others`: tanpa body. `GET /lab/passes` menampilkan sesi aktif akun sendiri. `DELETE /lab/passes/{id}` membatalkan satu sesi akun sendiri menggunakan ID publik, bukan token.

## Otorisasi dan CSRF (P02.04–05)

Ambil `X-CSRF-Token` dari header respons sukses verifikasi MFA, autentikasi ulang atau `GET /lab/access/me`. Simpan hanya di memori halaman. Semua mutasi sesi memerlukan header ini dan Origin HTTPS yang cocok. Login dan verifikasi challenge MFA memakai JSON dan pemeriksaan Origin sebelum sesi tersedia. Setelah restart atau rotasi sesi, ambil token baru. CORS lintas origin ditutup.

`GET /lab/runs` mengembalikan maksimal 100 job terbaru akun aktif. Detail dan SSE hanya untuk pemilik job. Pembatalan terbatas pada Operator dan Administrator untuk job milik sendiri. Mutasi tanpa parameter menerima body kosong atau objek JSON kosong. Tidak ada parameter actor dari klien.

## Security P02

`GET /lab/journal/events` mengembalikan `data.events` (50 aktivitas terbaru akun aktif dengan `action`, `at`, `outcome`), `data.totp` dan `data.recoveryCount`. Tanpa parameter. Filter lanjutan belum tersedia. Kunci layar memakai logout server. Pendaftaran dan pemulihan TOTP tetap lokal.

## Live Pulse P03

`GET /lab/vitals/current` mengembalikan snapshot dengan `at` UTC, `cpu` persen, `ram` dan `storage` berupa `{ used, total }` byte. Storage mengukur filesystem direktori state panel. Nilai tidak tersedia berupa `null`. `GET /lab/vitals/history` memuat sampel 60 detik terakhir saat dipantau. `GET /lab/signals` mengirim event `metrics` dengan `id`, `timestamp`, `type` dan `payload` snapshot terbaru. Setelah reconnect, klien mengambil ulang riwayat. Semua memerlukan sesi aktif; metrik agregat dapat dibaca semua peran.

## Inventaris P03

`GET /lab/bench/online-kits` mengembalikan daftar `{id,name,url}` aplikasi yang memiliki grant baca aktif dan bukti online dalam 60 detik terakhir. Hanya URL HTTPS subdomain `home.arpa` yang diizinkan.
`GET /lab/shelves/devices` khusus administrator menampilkan inventaris worker terbaru. `GET /lab/shelves/volumes` menampilkan volume yang terdaftar dengan grant baca atau kelola aktif. `POST /lab/shelves/volumes` menerima `{ "uuid": "..." }` untuk filesystem unik. `DELETE /lab/shelves/volumes/{volumeId}` memakai UUID huruf kecil. Keduanya memerlukan grant `volume:manage` untuk UUID tersebut, administrator, CSRF dan autentikasi ulang dalam lima menit. Pendaftaran mencatat metadata. Helper terpisah dapat memasang volume ext4 setelah pemeriksaan kebijakan root lokal. Data tidak tersedia menghasilkan 503. Tidak menerima path dari browser.

Status volume meliputi `missing`, `unmounted`, `mounted`, `readonly`, `blocked`, `needs_check`, `conflict`. Field `reason` opsional berisi kode alasan tetap tanpa path atau keluaran proses. `needs_check` berarti pemasangan dihentikan dan administrator perlu memeriksa filesystem atau perangkat. Tidak ada perbaikan otomatis.

`GET /lab/shelves/{volumeId}/entries` memerlukan grant `volume:read`. Header opsional `X-HL-Folder` berisi path relatif UTF-8 yang dikodekan dengan `encodeURIComponent`, maksimum 1024 byte setelah dekode. Tanpa header berarti direktori `HomeLabsFiles` pada volume. Respons `data` berisi `items` (name, directory, size dalam byte, modified UTC) dan `truncated` jika batas 128 entri mentah terlampaui. Tidak ada query string.

## Route inventaris (usulan)

| Domain | Method | Endpoint | Tanggung jawab |
|---|---|---|---|
| Home | GET | `/lab/bench/health` | Hanya lewat Unix socket `health.sock` di direktori privat panel, tanpa sesi. Cek SQLite dalam 1 detik. 200 `{"data":{"status":"ok"}}` atau 503 `UNAVAILABLE`. Port HTTP biasa selalu mengembalikan 404 untuk path ini. |
| Auth | POST | `/lab/access/login` | Login bertahap bila MFA; rotate/revoke session. |
| Auth | POST | `/lab/access/mfa/verify` | Login bertahap bila MFA; rotate/revoke session. |
| Auth | POST | `/lab/access/logout` | Login bertahap bila MFA; rotate/revoke session. |
| Auth | GET | `/lab/access/me` | Identity dan short-scope step-up. |
| Auth | POST | `/lab/access/reauth` | Identity dan short-scope step-up. |
| Security | POST | `/lab/shield/password` | Setup terotentikasi, secret tidak dilog, recovery aman. |
| Security | POST | `/lab/shield/totp/enroll` | Setup terotentikasi, secret tidak dilog, recovery aman. |
| Security | POST | `/lab/shield/totp/confirm` | Setup terotentikasi, secret tidak dilog, recovery aman. |
| Security | POST | `/lab/shield/totp/recovery` | Setup terotentikasi, secret tidak dilog, recovery aman. |
| Sessions | GET | `/lab/passes` | Revocation menutup koneksi/job interactive yang terkait. |
| Sessions | DELETE | `/lab/passes/{id}` | Revocation menutup koneksi/job interactive yang terkait. |
| Sessions | POST | `/lab/passes/revoke-others` | Revocation menutup koneksi/job interactive yang terkait. |
| Audit | GET | `/lab/journal/events` | Filter category, cursor, waktu, hasil; hak baca terbatas. |
| Home | GET | `/lab/bench/summary` | Inventory, metrics terakhir, URL yang diizinkan. |
| Home | GET | `/lab/bench/online-kits` | Inventory, metrics terakhir, URL yang diizinkan. |
| Monitor | GET | `/lab/vitals/current` | CPU/RAM/storage/temperature; history bounded. |
| Monitor | GET | `/lab/vitals/history` | CPU/RAM/storage/temperature; history bounded. |
| Storage | GET | `/lab/shelves/volumes` | Root virtual, approved mount, relative path allowed. Volume membawa status, termasuk offline. |
| Storage | GET | `/lab/shelves/{volumeId}/entries` | Root virtual, approved mount, relative path allowed. Volume membawa status, termasuk offline. |
| Storage | GET | `/lab/shelves/devices` | Inventaris disk terdeteksi beserta yang belum didaftarkan. |
| Storage | POST | `/lab/shelves/volumes` | Daftarkan atau lepas pendaftaran; reauth dan audit. Lepas pendaftaran tidak menghapus data. |
| Storage | DELETE | `/lab/shelves/volumes/{volumeId}` | Daftarkan atau lepas pendaftaran; reauth dan audit. Lepas pendaftaran tidak menghapus data. |
| Storage | POST | `/lab/shelves/volumes/{volumeId}/remount` | Coba pasang ulang volume terdaftar sebagai job. |
| Storage | GET | `/lab/shelves/{volumeId}/download` | Safe stream, MIME/headers, isolated preview. |
| Storage | GET | `/lab/shelves/{volumeId}/preview` | Safe stream, MIME/headers, isolated preview. |
| Storage | POST | `/lab/shelves/{volumeId}/upload` | Job copy/move/rename/trash/mkdir, write scope; permanent delete separate confirmation. |
| Storage | POST | `/lab/shelves/{volumeId}/operations` | Job copy/move/rename/trash/mkdir, write scope; permanent delete separate confirmation. |
| Apps | GET | `/lab/kits/catalog` | Catalog metadata, status, approved icon and version. |
| Apps | GET | `/lab/kits/installed` | Catalog metadata, status, approved icon and version. |
| Apps | GET | `/lab/kits/{id}` | Catalog metadata, status, approved icon and version. |
| Deploy | POST | `/lab/build/validate` | Validate approved image, volume, port and scope; detect/reserve port server-side when deploying. |
| Deploy | POST | `/lab/build/port-suggestions` | Validate approved image, volume, port and scope; detect/reserve port server-side when deploying. |
| Deploy | POST | `/lab/build/runs` | Typed config; persistent job. Do not embed arbitrary Docker requests. |
| Deploy | POST | `/lab/kits/{id}/redeploy` | Typed config; persistent job. Do not embed arbitrary Docker requests. |
| Containers | GET | `/lab/capsules` | Authorized inventory, filtered/bounded logs. |
| Containers | GET | `/lab/capsules/{id}` | Authorized inventory, filtered/bounded logs. |
| Containers | GET | `/lab/capsules/{id}/logs` | Authorized inventory, filtered/bounded logs. |
| Containers | POST | `/lab/capsules/{id}/actions` | start/stop/restart/remove/purge. `purge` memerlukan `confirm` sama dengan nama aplikasi, revisi aktif, container berhenti, izin manage dan verifikasi ulang. Menghapus data lokal aplikasi serta jaringan khusus; backup, database eksternal dan audit tetap disimpan. |
| Database | GET | `/lab/vaults/connections` | Approved engines and SQLite allowlisted paths; secrets reference. |
| Database | POST | `/lab/vaults/connections` | Approved engines and SQLite allowlisted paths; secrets reference. |
| Database | POST | `/lab/vaults/discover` | Approved engines and SQLite allowlisted paths; secrets reference. |
| Database | GET | `/lab/vaults/{connectionId}/catalog` | Logical DB; tables/collections/keys as appropriate. |
| Database | GET | `/lab/vaults/{connectionId}/objects` | Logical DB; tables/collections/keys as appropriate. |
| Database | GET | `/lab/vaults/{connectionId}/rows` | Pagination, bounded read-only backend role; no string filtering as sole guard. |
| Database | POST | `/lab/vaults/{connectionId}/query` | Pagination, bounded read-only backend role; no string filtering as sole guard. |
| Database | POST | `/lab/vaults/{connectionId}/create` | Scoped admin broker; password generator crypto/rand; reauth, no-store. |
| Database | POST | `/lab/vaults/{connectionId}/credentials/reveal` | Scoped admin broker; password generator crypto/rand; reauth, no-store. |
| Database | POST | `/lab/vaults/{connectionId}/credentials/rotate` | Scoped admin broker; password generator crypto/rand; reauth, no-store. |
| Database | POST | `/lab/vaults/{connectionId}/backup` | Engine-consistent backup via job; reference to Backup Manager. |
| Database | POST | `/lab/vaults/{connectionId}/restore` | Restore terisolasi ke target baru. |
| Database | POST | `/lab/vaults/{connectionId}/insert` | Tambah record baru tanpa overwrite setelah backup. |
| Database | POST | `/lab/vaults/{connectionId}/export` | Attachment JSON satu halaman. |
| Backup | GET | `/lab/archive/repositories` | Verify reachability, capacity, encryption/retention capability; no claims from client toggle. |
| Backup | POST | `/lab/archive/repositories` | Verify reachability, capacity, encryption/retention capability; no claims from client toggle. |
| Backup | POST | `/lab/archive/repositories/{id}/verify` | Verify reachability, capacity, encryption/retention capability; no claims from client toggle. |
| Backup | GET | `/lab/archive/snapshots` | Inventory and create backup. |
| Backup | GET | `/lab/archive/snapshots/{id}` | Inventory and create backup. |
| Backup | POST | `/lab/archive/runs` | Inventory and create backup. |
| Backup | GET | `/lab/archive/schedules` | Daily/weekly, timezone, retention, pause/resume. |
| Backup | POST | `/lab/archive/schedules` | Daily/weekly, timezone, retention, pause/resume. |
| Backup | PATCH | `/lab/archive/schedules/{id}` | Daily/weekly, timezone, retention, pause/resume. |
| Backup | POST | `/lab/archive/restore-runs` | Select snapshot/version/sources; restore to approved isolated staging root; explicit separate apply. |
| Backup | GET | `/lab/archive/guard` | Active volume suspensions for administrators. |
| Backup | POST | `/lab/archive/guard` | Suspend or release one approved volume after reauthentication. |
| Terminal | GET | `/lab/console/targets` | Only authorized targets; bounded session TTL/process. |
| Terminal | POST | `/lab/console/sessions` | Only authorized targets; bounded session TTL/process. |
| Terminal | DELETE | `/lab/console/sessions/{id}` | Only authorized targets; bounded session TTL/process. |
| Terminal | GET | `/lab/console/sessions/{id}/ws` | Authenticated same-origin upgrade, bidirectional PTY stream, close/logout/revoke. |
| Network | GET | `/lab/links/status` | Private IP/interface status, safe read-only inventory. |
| Network | GET | `/lab/links/interfaces` | Private IP/interface status, safe read-only inventory. |
| Network | PATCH | `/lab/links/interfaces` | Administrator with fresh MFA, CSRF and `{name,revision}`. Select an active private interface for monitoring or `auto`. No host routing changes. |
| Settings | GET | `/lab/controls` | Safe preferences; protected operations separate from generic PATCH. |
| Settings | GET | `/lab/controls/updates` | Administrator saja. Verifikasi pengumuman rilis lokal bertanda tangan. `current`, `status` (unconfigured, invalid, unknown, current, ahead, available), `checkedAt`, dan `release` opsional berisi `version`, `notes`, `manifestSHA256`, `expiresAt`. Waktu Unix detik. Tanpa unduhan atau instalasi. |
| Settings | PATCH | `/lab/controls` | Safe preferences; protected operations separate from generic PATCH. |
| Jobs | GET | `/lab/runs` | Restart/persistence, only jobs scoped to user; idempotency. |
| Jobs | GET | `/lab/runs/{id}` | Restart/persistence, only jobs scoped to user; idempotency. |
| Jobs | POST | `/lab/runs/{id}/cancel` | Restart/persistence, only jobs scoped to user; idempotency. |
| Signals | GET | `/lab/signals` | SSE: metrics, status dan job milik user saat ini. |
| Signals | GET | `/lab/runs/{id}/signals` | SSE: log terbatas untuk job yang diizinkan. |

Methods and final parameters can be refined while implementing. Default restrictive; do not expose admin secrets in GET inventory.

### Katalog P05

`GET /lab/kits/catalog` memerlukan sesi aktif. `data` berisi daftar `id`, `name`, `category`, `sources` (URL proyek dan lisensi terdeteksi atau null), `status`. Status `observed` menyertakan `registry`, `image`, `version`, `digest`, `architectures` dari snapshot Docker Hub. `unresolved` tidak memiliki referensi image. Keduanya belum mengizinkan deploy. Ikon lokal dipilih berdasarkan ID.

### Network dan Settings P08

Administrator membaca `/lab/links/status` untuk port Docker yang dipublikasikan, ketersediaan inventaris, dan alamat akses panel. `/lab/links/interfaces` memberi `items`, pilihan `name` dan `revision`. `/lab/controls` menampilkan hostname sistem, versi binary, status debug dan preferensi. PATCH menerima `{alias,locale,timezone,revision}` dengan CSRF dan verifikasi ulang dalam lima menit. Alias hanya untuk tampilan. Perubahan preferensi dan antarmuka memakai revisi bersama dan transaksi audit. Tidak ada opsi untuk mengaktifkan debug atau mengubah listener.

### Sesi diagnostik P08.02

`POST /lab/console/sessions` dengan `{name,revision}` menghasilkan `{id}` sekali pakai. `DELETE /lab/console/sessions/{id}` memutus sesi pemilik. Keduanya memerlukan CSRF. `GET /lab/console/sessions/{id}/ws` memakai WSS origin panel dan cookie sesi yang sama. Kirim `uid`, `pwd`, `tty` sebagai pesan teks atau satu karakter per pesan dengan Backspace (`\b`) dan Enter (`\r`). Ketiganya memakai satu PTY per sesi. Balasan teks hanya `33`, `/data`, `PTY`. `size <baris> <kolom>` menerima 8–80 baris dan 20–240 kolom tanpa balasan. Maksimum empat sesi, satu per sesi login, TTL dua menit, 60 detik tanpa input, 16 byte per pesan, 24 pesan per detik dan satu diagnostik per detik. Sambung ulang membutuhkan POST baru.

### Target Terminal P08.01

`GET /lab/console/targets` mengembalikan array `{name,revision,running,path}` untuk administrator setelah verifikasi ulang dalam lima menit. Setiap target memerlukan grant aktif `container:read` dan `terminal:connect` dengan ID container terkelola yang sama. `path` adalah `/data` di dalam container. Target berhenti tidak bisa dipilih. Pratinjau menggunakan `GET /lab/capsules/{id}/logs` dengan pemeriksaan revisi. Akses File Manager tetap terpisah.

### Pemulihan salinan lokal P07.07

`GET /lab/archive/schedules` menyertakan `lastStage` (waktu mulai staging sukses terbaru untuk sumber dan target yang sama, atau 0) dan `drillDue` (belum pernah atau sudah 30 hari). `GET /lab/archive/snapshots` dan detail snapshot menyertakan `evidence.localCopy` bila ciphertext telah disimpan dan dibaca ulang di volume kedua. Status tersebut historis. `POST /lab/archive/restore-runs` menerima `local:true` pada `review` dan `stage` untuk memilih salinan lokal. Tiket terikat ke pilihan tersebut. Tanpa flag ini worker hanya menggunakan versi S3 yang tercatat.

### Operasi P07.02–05

Administrator memerlukan izin lokal `backup` atau `restore` terpisah pada repositori. Semua perubahan menggunakan CSRF dan verifikasi ulang lima menit. GET `schedules` dan `snapshots` menampilkan daftar; GET `snapshots/{id}` menampilkan satu job. POST `schedules` dan PATCH `schedules/{id}` menerima `{repository,source,period,zone,hour,days,rpoHours,rtoHours,paused}`. ID plan sama dengan ID repositori. `period` adalah `daily` atau `weekly` (Senin), `zone` zona IANA. Retensi minimum tidak dapat dikurangi dari konfigurasi worker. POST `runs` menerima `{repository}`. POST `restore-runs` menerima `{snapshot,phase:"review"}` lalu `{snapshot,phase:"stage",ticket,confirm}` sesudah autentikasi ulang baru; confirm sama dengan ID snapshot. Ticket berlaku lima menit sekali pakai. Kedua POST job memakai `Idempotency-Key` UUID. Restore hanya ke staging privat.

POST `guard` menerima `{volume,action,confirm}` dengan `action` berupa `suspend`, `release` atau `false-positive`, `confirm` sama dengan UUID volume, grant `volume:manage`. GET `guard` memerlukan administrator. Guard otomatis membatasi operasi tulis baru File Manager pada volume terkait.

### Repositori P07.01

`GET /lab/archive/repositories` untuk administrator menampilkan tujuan AWS S3 yang dikonfigurasi lokal, status pendaftaran dan bukti pemeriksaan terakhir. `POST /lab/archive/repositories` menerima `{id}` untuk mendaftarkan tujuan setelah pemeriksaan berhasil. `POST /lab/archive/repositories/{id}/verify` menerima `{}` untuk memeriksa ulang tujuan terdaftar. Keduanya memerlukan CSRF dan autentikasi ulang dalam lima menit, menulis objek uji terenkripsi dengan retensi default bucket, maksimum sekali per menit per tujuan. Ukuran objek yang diuji bukan estimasi kapasitas tersisa. Tidak ada endpoint penghapusan.

### Profil database terkelola P06.02–06

`GET /lab/vaults/{connectionId}/catalog` menampilkan database yang disetujui dan workspace terkelola. `GET /lab/vaults/{connectionId}/rows` memakai header `X-HL-Database` dan `X-HL-Object` untuk halaman pertama. POST `query` dan `export` menerima `{name,object,offset}` (offset 0–10000, maksimal 25 baris per halaman). `name` kosong untuk koneksi sumber, nama workspace untuk data terkelola. Izin `database_object:read` untuk ID objek sumber atau `managed:nama` serta `database:read` wajib. Query berbentuk pilihan objek, tanpa SQL bebas. Untuk workspace, `object` selalu `records`.

POST `create`, `credentials/reveal`, `credentials/rotate`, `backup`, `restore`, `insert` memakai `{name,confirm}` dengan `confirm` sama persis dengan nama. `restore` juga memerlukan `destination` baru, `insert` memerlukan `key`, `value` dan `backup:true`. Mutasi dan akses kredensial memerlukan CSRF, `Idempotency-Key` UUID, administrator, `database:read`, `database:manage`, verifikasi ulang lima menit dan audit. Job dijalankan selama request dan mengembalikan `jobId` setelah selesai. Satu snapshot terakhir per workspace, khusus tabel/collection/hash `records` yang dikelola, SQLite melalui Online Backup API. Restore tidak menimpa target aktif. Redis menggunakan namespace ACL pada DB 0 di instance khusus.

### Katalog P06.02

`GET /lab/vaults/{connectionId}/objects` memerlukan koneksi terdaftar dan grant `database:read`. Respons `{objects,truncated}` berisi maksimal 100 nama tabel, koleksi atau key dari target yang didaftarkan. Redis memakai satu halaman SCAN dengan ACL khusus instance, tanpa nilai. Akses data objek terpisah. Endpoint ini tidak menerima SQL atau command dari browser.

### Registri Database P06.01

`GET /lab/vaults/connections` memberi daftar `{id,engine,registered}` yang disetujui operator dan memiliki grant `database:read`. `POST /lab/vaults/discover` menerima `{id}` untuk memeriksa satu koneksi dengan grant baca, mengembalikan `{id,engine,registered,online}`. `POST /lab/vaults/connections` menerima `{id}` untuk mendaftarkan koneksi yang berhasil diperiksa. Memerlukan administrator, grant baca dan `database:manage`, autentikasi ulang lima menit dan audit. Kedua POST memerlukan CSRF. Host, path, nama akun dan password ditentukan lokal di worker. Tidak ada pemindaian jaringan.

### Container P05.09

Administrator dengan grant `container:read` per nama aplikasi dapat membaca `GET /lab/capsules` (array), `GET /lab/capsules/{id}` (konfigurasi terkelola dan `runtime` dari Docker) serta `GET /lab/capsules/{id}/logs` (`revision`, `logs` berisi waktu dan kategori saja, maksimal 50 baris dan 64 KiB input). ID mentah Docker, environment, argumen dan pesan mentah tidak dikirim. `POST /lab/capsules/{id}/actions` juga menerima `remove` untuk container berhenti. Semua tindakan memerlukan `application:manage`, verifikasi ulang dan revisi yang cocok dengan manifest worker. Remove mempertahankan direktori data.

### Deployment lokal P05.04–08

Setiap mutasi deployment memakai `Idempotency-Key` UUID 36 karakter, mengembalikan HTTP 202 dengan `data.jobId`, `id`, `state`, `progress`, `profile` dan `sequence`. Untuk pengulangan request identik gunakan kunci sama. Satu deployment aktif pada satu waktu.

`GET /lab/kits/installed` memberi `{items,latest}` untuk administrator, item terfilter grant baca, `latest` job deployment milik sendiri. `POST /lab/build/runs` menerima `{action:"install",draft}`. `POST /lab/kits/{id}/redeploy` menerima `{action:"redeploy"|"rollback",draft,revision}`. `POST /lab/capsules/{id}/actions` menerima `{action:"start"|"stop"|"restart",revision,draft}`. ID adalah nama aplikasi, revision ID acak konfigurasi aktif. Semua mutasi memerlukan CSRF, grant application:manage, admin dan verifikasi ulang 5 menit. Respons job dipantau melalui `GET /lab/runs/{id}/signals`. Profil awal Adminer saja, satu port TCP loopback ke 8080, tanpa mount tambahan atau secret. Persetujuan operator lokal terpisah wajib.

### Validasi draf dan port P05.02–03

`POST /lab/build/port-suggestions` memakai sesi administrator, CSRF dan body draf yang sama dengan validasi. Kedua endpoint memeriksa maksimal empat bind TCP IPv4 loopback dan publikasi Docker. `conflicts` berisi `{index,host,suggestion}` dengan indeks mulai nol, saran 0 jika pencarian terbatas gagal. Jika inventaris gagal, draf dengan port tidak valid. Saran tidak mengunci port; periksa ulang saat deploy.

`POST /lab/build/validate` memerlukan sesi administrator dan CSRF. JSON maksimal 4096 byte: `name`, `image`, `digest`, `template` (ID katalog atau kosong untuk manual), `ports` (pasangan `host`, `container` TCP, hanya loopback), `mounts` (`volume` UUID yang diizinkan dan `target` direktori container di bawah `/data`), `secrets` (`env` dan `ref` berupa ID `secret:<alias>`), `cpu` dalam millicore dan `memory` dalam MiB. Respons `data` berisi `valid`, daftar `issues` dan `deployable:false`. Pemeriksaan ini tidak mengambil secret, mereservasi port, menyimpan draf atau menyetujui image untuk runtime.

### Transfer File Manager

`GET /lab/shelves/{volumeId}/preview` dan `GET /lab/shelves/{volumeId}/download` menggunakan `X-HL-Path` relatif dengan encoding seperti `X-HL-Folder`. Keduanya memerlukan read dan download. Batas 1 MiB, tanpa Range. Preview hanya untuk teks UTF-8, PNG/JPEG, PDF dan media yang dikenali. Respons biner selalu attachment, UI merender PDF pada canvas.

`POST /lab/shelves/{volumeId}/upload` memakai octet-stream 1–1048576 byte dan `X-HL-Path` tujuan. `POST /lab/shelves/{volumeId}/operations` memakai JSON `{action,path,target}`. Aksi `mkdir` dan `trash` hanya memakai path, `rename`, `move`, `copy` memakai target relatif lengkap di volume sama. Keduanya memerlukan CSRF, `X-HL-Confirm: yes`, `Idempotency-Key` berupa UUID acak baru, read dan upload. Rename, move dan trash memerlukan manage dengan reauth. Job berjalan dalam request, tanpa overwrite, retry otomatis atau ekstraksi arsip. Respons sukses berisi ID job. Jika koneksi putus, periksa status dan isi folder sebelum mencoba lagi.

## SSE and job lifecycle

`GET /lab/runs/{id}/signals` memerlukan sesi dan scope job. `/lab/signals` saat ini hanya mengirim metrik. Pada stream per job, `Last-Event-ID` adalah nomor urut event. Jendela replay menyimpan 32 status terakhir. Jika cursor tertinggal, event `reset` membawa status terbaru. Retry masih internal.

Native EventSource for same-origin session cookie; no token in query string. Suggested endpoints GET /lab/signals (metrics/status/current user's jobs) and GET /lab/runs/{id}/signals (bounded logs of authorized job). Separate SSE consumers if needed; avoid opening per-cell stream. Event types: metrics, inventory.updated, job.status, job.log, session.revoked, heartbeat. Each event has id, timestamp, type, payload, jobId optional. Implement replay from Last-Event-ID where available; if cursor too old send reset/reload event. Persist job status, progress, bounded log sequence and outcome before publishing; avoid duplicate work after reconnect.

Job state: queued → running → success | failed | cancelled | interrupted. On process restart reconcile actual external side effect before retry; a stale job is not automatically successful. A minimized install UI remains an indicator based on current backend job; when navigation/refresh rehydrate active jobs; hide minimized finished successful indicator, but allow terminal view open if user remains there. Failed jobs maintain review affordance. Log lines stripped of credentials and bounded.

SSE heartbeat never renews human idle timeout. Close on expiry/logout/revoke; no data to a revoked session. Upgrade WebSocket independently and bind authorized session/target. Terminal uses WS for keystrokes/PTY resize/output; SSE log view is not an interactive input terminal.

## Data requests and security acceptance

- Backend resource IDs and scope checks, not DOM IDs.
- File preview: allowlisted type, streaming size/range bounds, nosniff/sandbox or isolated origin; no arbitrary active content.
- Database query: engine-level read-only privileges and resource limits; SQL/Mongo/Redis operations differ.
- Backup restore: verified source, new isolated destination, plan preview and approval to overwrite/live switch separately.
- Same-site cookie and CSRF; response no-store for sensitive metadata/content; generic login failures.
- Test every route including unauthorized, revoked, cross-origin, IDOR, malformed input, oversized request, timeout, duplicate job, worker denial. SSE and WS terminate on revocation.
