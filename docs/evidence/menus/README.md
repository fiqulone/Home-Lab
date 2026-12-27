# Perbandingan sepuluh menu

| Ukuran Chromium | `frontend/design/final.html` | Vue dengan data uji |
|---|---|---|
| 1366 × 720 | [Referensi desktop](refs.png) | [Panel desktop](newdesktop.png) |
| 390 × 720 | [Referensi HP](mobile.png) | [Panel HP](newmobile.png) |

Urutan dari kiri ke kanan: Applications, File Manager, Container, Database, Backup, Monitor, Network, Terminal, Security dan Settings. Gambar diperkecil untuk perbandingan. Nilai sesi, port, statistik, volume dan daftar layanan menggunakan fixture. Tidak ada sesi pengguna yang direkam.

`tests/e2e/navigation.cjs`, `states.cjs` dan `workflow.cjs` lulus pada 1366, 768, 390 dan 320 piksel. Pengujian mencakup pemuatan 27 gambar berbeda, pengelompokan kategori, dialog, navigasi keyboard, status kosong/gagal, tab backup dan simulasi alur sampai logout. Ini bukan pengujian kesamaan piksel atau deployment produksi.

Panel memakai volume berizin, koneksi terdaftar, target diagnostik terbatas dan status verifikasi aktual. Contoh isi root sistem, statistik jaringan, terminal host bebas dan aksi yang tidak didukung server di prototipe tidak ditambahkan sebagai data atau kontrol palsu.
