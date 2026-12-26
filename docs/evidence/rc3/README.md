# Home Labs P09 RC3 · 27 Desember 2026 WIB

[Paket Linux](../../../dist/homelabs-p09-rc3.tar) · [Manifest](../../../dist/p09-rc3/SHA256SUMS) · [Inventaris](../../../dist/p09-rc3-inventory.json)

Backup Manager merangkum 100 operasi terakhir yang boleh dilihat. Percobaan terbaru yang gagal ditampilkan bersama backup terakhir yang berhasil. Waktu retensi berasal dari catatan snapshot dan dibandingkan dengan jam browser. Salinan lokal tercatat saat backup dibuat; keberadaannya saat ini perlu diperiksa kembali. Staging hanya dihitung jika sumber, repositori dan ID snapshot cocok. Tetap lakukan uji baca di aplikasi terisolasi.

| Catatan | Hasil |
|---|---|
| [Arsip](archive.txt) | Dua build identik. Enam checksum binary setelah ekstraksi cocok dengan manifest. |
| [Panel](panel.txt) | Setup, MFA dan restart di AMD64 dan ARM64 emulasi. Browser HTTPS dengan panel AMD64 dan Nginx. Modul tanpa worker diuji dalam kondisi kosong atau tidak tersedia. |
| [Status](states.txt) | Empat ukuran Chromium dengan API simulasi: percobaan gagal setelah backup berhasil, retensi berakhir, salinan lokal dan riwayat tidak tersedia. |
| [Alur](workflow.txt) | Empat ukuran Chromium dengan API simulasi. Staging snapshot lain tidak dihitung; staging yang sesuai ditampilkan. |
| [SQLite dan file di QEMU](database-vm.txt) | Klien broker dengan akun panel dan worker RC3 terpisah. Sumber berisi dua baris dan hasil restore satu baris sebelum serta sesudah restart worker. Tujuan duplikat ditolak. Akun panel tidak dapat membaca direktori privat dan kunci worker. Uji file juga lulus. |

Periksa catatan dengan `(cd docs/evidence/rc3 && sha256sum -c SHA256SUMS)`. Untuk mengulang pengujian, ikuti [panduan tes](../../../tests/README.md) dengan direktori hasil ekstraksi RC3.

Kandidat uji lokal ini belum ditandatangani. [Persyaratan produksi](../../P09-RC2.md#bukti-yang-masih-diperlukan) masih berlaku, termasuk verifikasi retensi offsite, pemisahan media, uji terpadu di host tujuan, audit dan persetujuan pemilik.
