# tests/performance

Jalankan dari root proyek pada host uji Linux dengan binary AMD64 atau ARM64 yang sesuai sebagai akun non-root:

```sh
python3 tests/performance/panel.py /lokasi/homelabs
go -C backend test ./internal/httpapi -run '^TestAccess$' -count=3 -v
```

Simpan keluaran JSON setiap pengukuran. Cocokkan `binary_sha256` dengan baris panel dalam manifest kandidat. Laporan mencatat waktu UTC, arsitektur, kernel, jumlah CPU sesuai afinitas proses, frekuensi penghitung CPU dan permintaan per detik. Afinitas tidak mengukur kuota CPU cgroup. Gunakan host asli untuk pengukuran performa, tanpa emulator.

`panel.py` memulai proses panel dengan state sementara, mengukur waktu hingga HTML pertama, ukuran HTML dan JS/CSS langsung, lalu membaca `/proc` saat idle dan setelah 2.000 GET `/` melalui empat thread. Setiap permintaan memakai koneksi loopback baru. Persentase CPU dibanding satu inti. RSS diambil pada akhir interval. Estimasi gzip dihitung offline; Nginx proyek menonaktifkan gzip. Pengukuran ini tidak mencakup chunk lazy, TLS, render atau worker produksi.

Hasil lokal 27 Desember 2026, Linux AMD64, empat CPU logis, akun non-root:

| Metrik | Hasil |
|---|---|
| Startup hingga HTML pertama | 37,06 ms, resolusi percobaan koneksi 10 ms |
| HTML + aset langsung | 137.302 byte, estimasi gzip 50.686 byte |
| Idle 5,001 detik | RSS 20,40 MiB, CPU 0,00% pada resolusi penghitung kernel |
| Beban 2.000 permintaan, 0,530 detik | RSS 23,50 MiB, CPU 71,63% |
| Latensi p50 / p95 / p99 | 0,903 / 1,920 / 4,001 ms |
| Dua SSE dan satu WS dalam TestAccess | Median tiga uji: pembukaan SSE metrik sampai jenis event 0,582 ms, handshake WS 1,107 ms, diagnostik 0,838 ms |

TestAccess memakai server Go lokal, login MFA dan worker PTY simulasi. Angka ini merupakan baseline pengembangan. Pada pengukuran lain saat tes browser dan Go berjalan bersamaan, p95 mencapai 11,064 ms. Ulangi pada host tujuan dengan proxy, worker dan beban representatif sebelum menetapkan batas operasional.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
