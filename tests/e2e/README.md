# tests/e2e

## Panel dan proxy nyata

Pada VM uji terisolasi, jalankan sebagai akun non-root dengan port loopback 8443 kosong, Nginx, OpenSSL, oathtool, Node, Playwright dan Chromium. `NGINX_BIN` dan `HL_CHROMIUM` dapat menunjuk executable alternatif.

```sh
npm run build --prefix frontend
go -C backend build -o homelabs ./cmd/homelabs
python3 tests/live_panel.py backend/homelabs
```

Tes memakai konfigurasi proxy proyek dengan sertifikat sementara, pin kunci publik khusus browser uji, socket privat dan state SQLite baru untuk tiap jalur. Browser memuat aset dari binary. Uji mencakup TOTP langsung dan penundaan melalui Security, penghapusan cookie, login MFA, katalog Adminer, logout, konteks baru serta restart dengan state yang sama. Input password diisi instan. Saat menerima 429 dengan `Retry-After`, tes memeriksa pesan di layar, menunggu sesuai respons lalu mengisi ulang formulir sekali. Panel tidak mengirim ulang password secara otomatis. Docker, database aplikasi dan S3 tidak diperlukan atau diuji di sini.

Setelah login, browser memeriksa katalog, status volume, container, database, repositori, terminal, jaringan, detail sistem, jumlah kode cadangan dan metrik. Pada host uji tanpa worker opsional, pesan kosong atau layanan tidak tersedia adalah hasil yang diharapkan untuk modul tersebut. Jangan menggunakannya sebagai bukti transaksi deploy atau restore.

## Browser dengan API simulasi

`navigation.cjs` menguji hasil build Vue di Chromium. Siapkan Playwright yang dapat dimuat oleh Node dan Chromium yang sesuai. Jika memakai browser eksternal, tetapkan `HL_CHROMIUM` ke path absolut executable.

```sh
npm run build --prefix frontend
node tests/e2e/navigation.cjs
node tests/e2e/states.cjs
node tests/e2e/workflow.cjs
```

Tes memuat Login, lalu memakai sesi administrator simulasi untuk mengunjungi 11 halaman melalui keyboard pada lebar 1366, 768, 390 dan 320 piksel. API modul mengembalikan 503 untuk menguji tampilan saat layanan tidak tersedia. Tes memeriksa fokus, isi halaman, lebar dokumen, dan pemulihan konsol deploy dengan event simulasi. Tidak perlu menjalankan server, Docker atau basis data. Pemeriksaan ini belum mencakup perbandingan gambar dengan desain maupun transaksi lintas modul pada layanan nyata.

`HL_VISUAL_DIR` opsional menyimpan screenshot desain, panel dengan data simulasi dan keadaan layanan gagal untuk setiap lebar pada tes navigasi. Pilih direktori sementara kosong. Gambar digunakan untuk peninjauan manual; tes tidak menganggap kesamaan lebar sebagai kesamaan visual.

`states.cjs` menahan respons katalog, volume, container, koneksi database, repositori, jadwal dan target terminal sampai indikator pemuatan muncul. Untuk setiap sumber dan lebar, tes memeriksa bahwa respons 503 dan daftar kosong menghasilkan pesan berbeda serta tidak menyebabkan gulir horizontal.

`workflow.cjs` menjalankan satu sesi browser per ukuran: login, MFA, instalasi Adminer, Visit, pratinjau file, query SQLite, backup, review, verifikasi ulang, staging dan logout. Semua respons API, aplikasi tujuan dan SSE disimulasikan. Tes ini tidak mengukur transfer data antarlayanan nyata.

Dengan `HL_VISUAL_DIR`, workflow juga menyimpan `storage-folder.png` setelah volume dan folder dibuka, daftar diganti ke kisi dan detail file dipilih. Bandingkan dengan `storage-design.png`. Halaman awal File Manager membatasi pilihan pada volume terdaftar yang dapat diakses.
