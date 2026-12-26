# Pengujian ulang RC2 · 27 Desember 2026 WIB

| Catatan | Cakupan |
|---|---|
| [Arsip](archive.txt) | Hash tar, manifest, dan kecocokan enam binary di dalam tar serta direktori ekstraksi. |
| [Panel](panel.txt) | Panel dari arsip, akun non-root, AMD64 asli dan ARM64 emulasi. Chromium dengan Nginx TLS pada AMD64. Status akun baris 14, 19 dan 31, penundaan serta penyembunyian data baris 20–23. Perubahan visibilitas disimulasikan. Benchmark berjalan bersamaan dengan VM. |
| [Go](go.txt) | 37 tes utama lulus dari kode sumber. `TestFullMedia` dilewati di host dan lulus di guest. |
| [VM](vm.txt) | Worker dan recovery AMD64 dari arsip, pendamping tes Go lokal. S3 simulasi dan disk virtual kedua, pemeriksaan SQLite, disk penuh, file, reboot, Docker BusyBox, rollback dan pemutusan daya. |
| [Lingkungan](environment.txt) | Status unit systemd dan keberadaan jalur lokal. Pemeriksaan hanya mencakup mesin uji ini. |

Periksa integritas catatan dari root proyek:

```sh
(cd docs/evidence/rc2 && sha256sum -c SHA256SUMS)
sha256sum dist/homelabs-p09-rc2.tar dist/p09-rc2/SHA256SUMS
```

Untuk mengulang pada VM privat dengan [prasyarat tes](../../../tests/README.md), gunakan akun non-root. `$RC2` adalah direktori ekstraksi kandidat tepercaya. `$WORK` berisi salinan worker dan recovery AMD64 dari kandidat serta `broker.test`, `deploy.test` dan `archive.test` yang dikompilasi dari sumber.

```sh
(cd "$RC2" && sha256sum -c SHA256SUMS)
python3 tests/candidate_test.py "$RC2" --live --qemu-aarch64 /usr/bin/qemu-aarch64
go -C backend test -count=1 -v ./internal/modules/auth ./internal/modules/sessions ./internal/httpapi ./internal/worker/archive
python3 tests/recovery_vm.py "$WORK/homelabs-recovery" archive files start reboot missing docker deploy power dirty
```

Hasil ini dibuat secara lokal tanpa pengesahan eksternal. Hash mendeteksi perubahan relatif terhadap manifest. Hasil ini tidak membuktikan kondisi server produksi, IAM AWS, retensi offsite, pemisahan fisik media atau kelulusan audit independen.
