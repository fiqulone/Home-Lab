# Home Labs melalui GitHub Releases

Sumber bawaan: [fiqulone/Home-Lab](https://github.com/fiqulone/Home-Lab/releases). Untuk perintah di bawah, tetapkan `REPOSITORY=fiqulone/Home-Lab` atau hilangkan argumen `"$REPOSITORY"` untuk menggunakan sumber bawaan. Gunakan satu kunci Ed25519 khusus untuk Home Labs. Tidak ada token GitHub, kunci privat, unggahan otomatis atau akses internet tambahan di proses panel.

## Penerbit

1. Siapkan catatan rilis UTF-8 `releases/vX.Y.Z.md` sebelum membuat tag stabil yang disetujui. Gunakan versi yang sama persis, maksimal 4096 byte. Panel menampilkan catatan sebagai teks biasa.
2. Workflow `Build and verify` membangun tag stabil dua kali dengan versi tertanam, menguji binary, lalu menghasilkan artefak `unsigned-vX.Y.Z`. Izin GitHub Actions tetap `contents: read`. Artefak Actions hanya bahan peninjauan. Jangan mengunggah ZIP artefak sebagai pengganti file individual.
3. Bandingkan tag, sumber, hash manifest, enam binary dan catatan dengan build independen yang disetujui. Pembuatan aset secara lokal menggunakan `python3 scripts/github_assets.py "$CANDIDATE" "$TAG" "releases/$TAG.md" "$ASSETS"`. `ASSETS` harus direktori baru. Masa berlaku pengumuman 14 hari sejak dibuat.
4. Setelah persetujuan, tanda tangani kedua berkas pada mesin penandatanganan terpisah:

```sh
openssl pkeyutl -sign -inkey "$SIGNING_KEY" -rawin -in "$ASSETS/release.json" -out "$ASSETS/release.json.sig"
openssl pkeyutl -sign -inkey "$SIGNING_KEY" -rawin -in "$ASSETS/SHA256SUMS" -out "$ASSETS/SHA256SUMS.sig"
```

5. Buat draft GitHub Release pada tag yang sama. Lampirkan sepuluh file dengan nama tepat: `release.json`, `release.json.sig`, `SHA256SUMS`, `SHA256SUMS.sig`, serta `homelabs-linux-amd64`, `homelabs-worker-linux-amd64`, `homelabs-recovery-linux-amd64` dan ketiga padanan `arm64`. Periksa kembali sebelum menjadikannya rilis stabil Latest. Jangan sertakan kunci privat. Pengumuman yang kedaluwarsa memerlukan pengumuman baru bertanda tangan; jangan memperpanjang tanggal tanpa peninjauan.

## Operator server

Gunakan Python 3.11+, OpenSSL 3, sertifikat CA sistem, akun non-root dan direktori kerja privat dengan satu penulis. Dapatkan kunci publik PEM secara independen. `CURRENT` harus versi stabil aktual dari Settings. Build `(devel)` dan kandidat tanpa versi stabil memerlukan pemasangan awal manual dari [paket terverifikasi](RELEASE.md).

```sh
python3 scripts/github_release.py "$REPOSITORY" "$CURRENT" "$TRUSTED_PUBLIC_KEY" "$NOTICE" --metadata-only
```

`REPOSITORY` berbentuk `OWNER/REPO`. `NOTICE` harus direktori baru. Periksa versi dan hash yang dicetak. Untuk menampilkan popup, operator menempatkan kedua berkas `release.json` dan `release.json.sig` yang telah ditinjau bersama kunci publik tepercaya `publisher.pem` di `/etc/homelabs/releases/` sesuai [panduan panel](evidence/p10/README.md). Jangan memberikan hak tulis direktori itu kepada pengunduh atau panel. Pemeriksaan 24 jam di Home hanya membaca metadata lokal. Sinkronisasi GitHub saat ini dipicu operator.

```sh
python3 scripts/github_release.py "$REPOSITORY" "$CURRENT" "$TRUSTED_PUBLIC_KEY" "$DOWNLOAD"
python3 scripts/stage_release.py "$DOWNLOAD" "$TRUSTED_PUBLIC_KEY" "$APPROVED_MANIFEST_SHA256" "$NEW_DIRECTORY"
```

`DOWNLOAD` dan `NEW_DIRECTORY` harus baru. Pengunduh mengambil metadata Latest dan mengikat unduhan berikutnya ke tag dalam pengumuman terverifikasi. Jika Latest berubah, pastikan hash persetujuan tetap cocok. Enam binary dibatasi masing-masing 96 MiB. Kegagalan verifikasi menghentikan proses sebelum hasil dipindahkan ke direktori tujuan. Staging menggunakan hash persetujuan terpisah. Layanan aktif tidak diubah. Ikuti prosedur backup, instalasi, verifikasi dan rollback dalam panduan operasi.

## Batas pengujian

Jalankan `python3 -m unittest discover -s scripts -p 'test_*.py'`. Tes memakai aset sintetis dan kunci sementara dengan unduhan simulasi. Verifikasi GitHub Actions serta pengunduhan langsung memerlukan repositori dan rilis nyata yang disetujui.
