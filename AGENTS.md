# Aturan kode

- Tulis kode yang jelas tanpa komentar penjelas, TODO, pemisah dekoratif, atau kode yang dinonaktifkan. Gunakan nama yang jelas dan fungsi kecil. Simpan penjelasan di dokumentasi.
- Pertahankan shebang, direktif build yang diperlukan dan pemberitahuan lisensi wajib. Jika lisensi terdeteksi, tinjau manual dan jangan hapus.
- Jalankan `python3 scripts/check_comments.py` sebelum menyelesaikan perubahan. Periksa juga kode secara manual karena skrip memakai pola sederhana.

# Aturan endpoint untuk AI agent

Baca `docs/API.md` sebelum membuat endpoint, client API atau route frontend. `SECURITY.md` tetap berlaku untuk semuanya.

## Backend
- Semua endpoint diawali `/lab`. Jangan memakai `/api`, `/v1` atau `/v2`.
- Pakai method dan path persis seperti di `docs/API.md`. Jangan membuat alias atau nama lama (`/auth`, `/storage`, `/apps`, `/jobs`).
- Endpoint baru dicatat di `docs/API.md` sebelum dibuat, mengikuti nama domain di tabel bawah.
- `/lab/*` yang tidak dikenal menjawab 404 JSON, bukan `index.html`.

## Frontend
- Route halaman tidak memakai `/lab`. Path selain `/lab/*` dilayani SPA.
- Semua panggilan backend lewat `frontend/src/api/`. Proxy dev Vite hanya untuk `/lab`.
- Label di layar tetap nama biasa. Nama file Vue, folder modul dan folder feature tidak diganti.
- File di `frontend/design/` hanya referensi visual, bukan sumber nama route.

## Peta nama
| Fitur | Backend | Route halaman | File Vue |
|---|---|---|---|
| Login | `/lab/access` | `/access` | `LoginView.vue` |
| Home | `/lab/bench` | `/` | `HomeView.vue` |
| Applications | `/lab/kits` | `/kits` | `ApplicationsView.vue` |
| Deploy | `/lab/build` | di dalam `/kits` | |
| Storage | `/lab/shelves` | `/shelves` | `FileManagerView.vue` |
| Container | `/lab/capsules` | `/capsules` | `ContainerView.vue` |
| Database | `/lab/vaults` | `/vaults` | `DatabaseView.vue` |
| Backup | `/lab/archive` | `/archive` | `BackupView.vue` |
| Monitoring | `/lab/vitals` | `/vitals` | `MonitorView.vue` |
| Network | `/lab/links` | `/links` | `NetworkView.vue` |
| Terminal | `/lab/console` | `/console` | `TerminalView.vue` |
| Security | `/lab/shield` | `/shield` | `SecurityView.vue` |
| Sessions | `/lab/passes` | di dalam `/shield` | |
| Audit | `/lab/journal` | di dalam `/shield` | |
| Settings | `/lab/controls` | `/controls` | `SettingsView.vue` |
| Jobs | `/lab/runs` | komponen bersama | |
| Realtime | `/lab/signals` | komponen bersama | |
