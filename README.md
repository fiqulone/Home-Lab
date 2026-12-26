# Home Labs

**Installer interaktif untuk VM uji:** `sudo ./install.sh` dari checkout yang sudah ditinjau. Pilih paket lokal bertanda tangan atau tag GitHub, masukkan kunci publik dan hash manifest tepercaya, lalu pilih Docker, UFW dan HTTPS. Belum ada rilis stabil resmi. [Panduan](docs/RELEASE.md#instalasi-awal) · [Hasil uji](docs/evidence/installer/README.md).

**Kandidat uji lokal P10 RC1:** [paket Linux AMD64 dan ARM64](dist/homelabs-p10-rc1.tar) · [System Update dan hasil pengujian](docs/evidence/p10/README.md) · [panduan operasi](docs/RELEASE.md). Paket belum ditandatangani atau disetujui untuk produksi. `dist/homelabs-linux.tar` adalah paket lama.

**v1 · baseline desain 19 · 26 Desember 2026**

Home Labs adalah panel web untuk home server Linux. Tema final: **Citrus Luxe Light**, dengan Desktop Dock, Live Pulse, ikon Citrus Balanced dan Service Cubes.

## Keputusan teknologi

Panduan [distribusi lewat GitHub Releases](docs/GITHUB-RELEASES.md) mencakup penyiapan aset, tanda tangan, unduhan dan staging oleh operator.

- Backend: Go (toolchain yang masih didukung, minimum API Go 1.25), native net/http.
- Frontend: Vue 3 Composition API, TypeScript, Vite, Vue Router, Pinia, native CSS, Lucide dan aset aplikasi yang sudah dipilih.
- Data panel: SQLite menggunakan database/sql + modernc.org/sqlite; domain database aplikasi tetap terpisah.
- Realtime: SSE untuk statistik, status dan job/log; WebSocket terautentikasi untuk terminal interaktif.
- Operasi Docker melalui worker terbatas. Backup terjadwal mendukung satu sumber SQLite hingga 4 MiB, enkripsi age, manifest Ed25519, AWS S3 Object Lock dan salinan lokal opsional. Lihat [cakupan backup](backend/internal/modules/backup/README.md). Layanan dipisahkan melalui systemd.
- Build production: Vite static assets disematkan ke binary HTTP Go; Node tidak menjadi runtime panel. Worker/broker tetap proses terpisah sesuai SECURITY.md.

## Mulai dari mana?

| Urutan | File | Kegunaan |
|---|---|---|
| 1 | [STRUCTURE.md](STRUCTURE.md) | Arsitektur, folder, modul dan tanggung jawab. |
| 2 | [SECURITY.md](SECURITY.md) | Kebijakan production yang tidak boleh dilemahkan. |
| 3 | [design.md](design.md) | Spesifikasi visual final dan perilaku setiap menu. |
| 4 | [TASKS.md](TASKS.md) | Roadmap, checklist implementasi dan progress. |
| 5 | [docs/API.md](docs/API.md) | Rancangan kontrak API, SSE, WebSocket dan kesalahan. |
| 6 | [docs/DATA_AND_DEPLOYMENT.md](docs/DATA_AND_DEPLOYMENT.md) | Penyimpanan, database internal, deployment dan backup. |

## Buka desain

- **frontend/design/final.html** adalah satu file HTML offline lengkap dari desain terakhir. Semua menu berfungsi sebagai simulasi UI.
- **frontend/design/index.html** adalah indeks preview per halaman.
- **frontend/design/pages/** berisi entry preview HTML terpisah untuk Login, Home, Applications, File Manager, Container, Database, Backup, Monitor, Network, Terminal, Security dan Settings. Entry membuka view yang sesuai dari runtime final bersama agar desain tidak bercabang.
- **frontend/design/fragments/** berisi markup HTML nyata yang diekstrak per halaman dan shared shell template. Gunakan ini untuk memahami layout sebelum migrasi menjadi komponen Vue. Fragment bukan aplikasi mandiri.
- **frontend/design/assets/** berisi salinan ikon dari prototype untuk migrasi aset. Periksa ASSETS.md sebelum distribusi resmi.
- Jika ingin melihat referensi login: buka frontend/design/pages/login.html. Kredensial demo bawaan hanya untuk contoh UI (admin / citrus123); jangan gunakan di production.

## Status paket

Pratinjau HTTP lokal menampilkan layar login terkunci. Login dan Security memerlukan HTTPS privat. Gunakan Node 24, Go 1.27.5 dan Python 3 dari root proyek:

```sh
npm ci --prefix frontend
npm run build --prefix frontend
python3 scripts/check_comments.py
go -C backend test ./...
go -C backend run ./cmd/homelabs
```

Buka `http://127.0.0.1:8080`. Ulangi build frontend setelah perubahan Vue sebelum menjalankan Go karena aset disematkan saat kompilasi.

Server lokal membuat `~/.local/state/homelabs/panel.db` saat pertama dijalankan. Gunakan `-state-dir /path/absolut` untuk memilih direktori lokal privat milik akun layanan (0700; database 0600). Jalankan `go -C backend run ./cmd/homelabs -backup-panel` untuk membuat snapshot lokal saat server aktif. Gunakan direktori yang sama dengan server. Snapshot belum terenkripsi dan tetap berada di disk yang sama. Mode ini juga menjalankan migrasi tertunda setelah membuat snapshot pra-upgrade.

Jangan hosting prototype HTML dengan akun demo sebagai panel server. Seluruh tindakan production harus melalui backend terautentikasi/terotorisasi sesuai SECURITY.md.

### Setup administrator pertama di browser

Aktifkan [akses HTTPS privat](deploy/systemd/README.md) dengan credential TOTP, lalu buka `https://homelabs.home.arpa:8443/`. Jika SQLite belum memiliki pengguna dan penanda setup, pilih **Get started**. Pada terminal privat server, baca kode lokal dengan `sudo -u homelabs cat /var/lib/homelabs/setup-code`. Kode ini hanya untuk pemilik server. Masa berlaku 15 menit sejak layanan dimulai, maksimal lima kegagalan. Bila kedaluwarsa, restart layanan lokal lalu muat ulang. Jangan mengirim kode ke pihak lain.

Isi username dan password minimal 12 karakter, lalu masukkan kode lokal. Pilih **Set up TOTP** untuk memverifikasi autentikator sekarang atau **Skip for now** untuk login lokal dengan password saja. Keduanya menutup Welcome secara permanen pada database tersebut. HTTP biasa tidak melayani setup.

Jika ditunda, buka **Security → Siapkan TOTP**, masukkan password, lalu tambahkan kunci ke aplikasi autentikator dan verifikasi enam digit dalam lima menit. Simpan delapan kode pemulihan secara offline sebelum menutup halaman. Sesi lain dicabut dan login berikutnya memerlukan kode baru. Tindakan sensitif yang memerlukan verifikasi ulang tetap membutuhkan TOTP.

### Alternatif setup administrator lewat CLI

Pada mesin uji Linux, hentikan panel lalu gunakan akun non-root pemilik direktori state. Jalankan dari terminal interaktif dengan nama akun pilihan sendiri. Contoh `pemilik` di bawah hanya nama yang diberikan saat perintah dijalankan.

```sh
go -C backend run ./cmd/homelabs -setup-admin pemilik
```

Jika memakai unit systemd, pilih direktori yang sama dengan layanan: `homelabs -state-dir /var/lib/homelabs -setup-admin pemilik` sebagai pengguna `homelabs`. Nama akun 3–64 karakter ASCII, diawali huruf atau angka, boleh memuat titik, garis bawah dan tanda hubung. Huruf besar dan kecil dianggap sama. Kata sandi minimal 12 karakter setelah spasi tepi diabaikan dalam penghitungan, maksimal 256 byte. Masukkan dua kali dalam waktu dua menit. Jangan menuliskannya di argumen, variabel lingkungan atau berkas.

Setup hanya berlaku sekali pada database kosong tanpa pengguna. Snapshot lokal berisi hash dan harus dijaga privat.

### Home dan drive

Home menampilkan metrik Linux, volume terdaftar sesuai izin dan aplikasi dengan bukti online terbaru. File Manager menampilkan inventaris drive dan pendaftaran UUID. Instal [worker system dan files](deploy/systemd/README.md) untuk inventaris dan akses folder. [Registry](backend/internal/modules/storage/README.md) memerlukan grant eksplisit dan autentikasi ulang. [Pemulihan volume dan container](deploy/systemd/recovery/README.md) memerlukan konfigurasi terpisah di host. Mount otomatis terbatas pada ext4 bersih yang disetujui. Pengisian inventaris aplikasi oleh modul deployment menunggu P05.

File Manager membuka `HomeLabsFiles` dengan hak baca secara default. Daftar memeriksa 128 entri pertama. Transfer dan salin file dibatasi 1 MiB, pratinjau teks 256 KiB dan PDF satu halaman. Unduhan bernama `download.bin`. [Operasi tulis](backend/internal/worker/files/README.md) memerlukan izin tambahan, volume ext4 panel dan workspace khusus. Sampah tetap memakai kuota dan dipulihkan manual.

### MFA dan sesi

Setelah setup lewat CLI, daftarkan TOTP dari terminal lokal. Lihat [panduan systemd](deploy/systemd/README.md) untuk credential terenkripsi, pendaftaran dan pemulihan. Simpan delapan kode pemulihan di tempat terpisah. Setiap pemulihan mengganti seluruh kumpulan kode dan membatalkan semua sesi akun.

Gunakan [Nginx HTTPS privat](deploy/reverse-proxy/README.md) dan `-access`, lalu buka `https://homelabs.home.arpa:8443/access`. Masuk dengan kata sandi dan TOTP. Di Security, periksa akun, kode cadangan tersisa, sesi dan aktivitas. Ikon gembok mencabut sesi saat ini. Lihat [kontrak API](docs/API.md), [kebijakan akses](backend/internal/modules/sessions/README.md) dan [rotasi kunci](backend/internal/platform/secrets/README.md). Layanan file dan terminal belum dibuka.

### Konfigurasi server lokal

`-listen` menerima IP loopback dan port 1–65535, default `127.0.0.1:8080`. `-shutdown-timeout` menerima `1s` hingga `60s`, default `10s`. SIGINT dan SIGTERM menghentikan penerimaan koneksi baru dan memberi waktu pada permintaan aktif sebelum koneksi ditutup paksa.

Jalankan sebagai pengguna layanan yang sama:

```sh
curl --unix-socket "$HOME/.local/state/homelabs/health.sock" http://localhost/lab/bench/health
```

Sesuaikan lokasi socket bila memakai `-state-dir`. Health memeriksa akses SQLite. Log JSON di stderr hanya mencatat ID buatan server, status dan durasi permintaan. Uji integrasi lokal setelah build: `python3 tests/server_test.py backend/homelabs` (Linux).

### Build Linux dan CI

Jalankan `python3 scripts/build.py` dari root di Linux dengan Python 3.11+, Node 24.24.0, npm 11 dan Go 1.27.5 di `PATH`. Skrip menjalankan dua build di direktori sementara terpisah dengan cache kompilasi Go baru. Setiap build menginstal paket frontend dari lockfile tanpa lifecycle script, memeriksa tipe Vue dan mengompilasi panel, worker dan helper pemulihan dengan `CGO_ENABLED=0`. Skrip memeriksa target ELF dan membandingkan semua byte sebelum menyalin hasil ke `dist/linux-amd64/` dan `dist/linux-arm64/`.

Verifikasi dari direktori `dist` dengan `sha256sum -c SHA256SUMS`. Checksum memeriksa konsistensi file terhadap manifest lokal. Gunakan sumber artefak tepercaya.

Workflow `.github/workflows/build.yml` memeriksa tanda tangan registry npm, konsistensi lockfile dan checksum modul Go. Pemeriksaan integritas ini tidak menilai kerentanan versi dependensi. CI menjalankan `go vet`, tes dengan pendeteksi race, integrasi panel pada AMD64 dan ARM64 lewat QEMU, serta uji Nginx. Arsip `homelabs-linux.tar` disimpan selama tujuh hari setelah workflow berhasil.

## Aturan pengembangan

1. Jangan ubah desain yang disepakati tanpa persetujuan pemilik.
2. Pertahankan metadata dan otorisasi di backend; jangan memindahkan pemeriksaan keamanan ke client.
3. Bangun fitur per vertical slice (view → API → service → repository/worker → test).
4. Update TASKS.md hanya berdasarkan bukti test dan hasil implementasi yang terverifikasi.
5. Pisahkan perubahan desain, implementasi, dan keamanan dalam commit terpisah. Tidak ada secret di repo.

## Pemeriksaan komentar

Jalankan `python3 scripts/check_comments.py` dari root proyek. Tidak perlu instalasi paket. Skrip hanya membaca file dan melaporkan lokasi komentar. Kode keluar: `0` bersih, `1` ada temuan, `2` pemeriksaan gagal. Jalankan `python3 scripts/test_comments.py` untuk menguji pemeriksa.

Pemeriksaan mencakup Go, JS/TS, Vue, HTML, CSS/SCSS, SQL, Python, shell, YAML, TOML, Dockerfile dan Makefile. Referensi `frontend/design`, dependensi dan hasil build umum dilewati. Pola sederhana bisa keliru pada regex JavaScript, interpolasi template atau sintaks shell kompleks.

