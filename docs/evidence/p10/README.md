# P10 RC1 · System Update

Kandidat lokal 27 Desember 2026. [Arsip](../../../dist/homelabs-p10-rc1.tar), [checksum](archive.txt), [inventaris](../../../dist/p10-rc1-inventory.json). Terapkan juga perubahan konfigurasi [Nginx](../../../deploy/reverse-proxy/homelabs.conf) agar permintaan status mencapai socket autentikasi. Validasi dengan `nginx -t` sebelum reload.

## Pengumuman lokal

Administrator dapat membuka Settings → System Update dan memilih Periksa pembaruan. Home memeriksa saat dibuka dan setiap 24 jam selama sesi tetap aktif dan Home terlihat. Saat memilih Ingatkan nanti, penundaan berlaku 24 jam dalam sesi halaman itu. Memuat ulang browser menghapus penundaan. Panel tidak menghubungi internet.

Operator memasang `publisher.pem` (Ed25519, SubjectPublicKeyInfo), `release.json` dan `release.json.sig` di `/etc/homelabs/releases/`. Direktori dan file harus milik root, hanya dapat ditulis root dan dapat dibaca akun panel. Kunci publik harus diperoleh melalui kanal tepercaya terpisah. Jangan memasang kunci privat di server.

`release.json` berisi empat kolom: `version` berupa versi stabil `vX.Y.Z`, `manifestSHA256` berupa 64 digit heksadesimal kecil dari SHA-256 `SHA256SUMS`, `notes` teks biasa hingga 4096 byte dan `expiresAt` waktu Unix detik di masa depan maksimal 30 hari. Ukuran JSON maksimal 8192 byte. Penerbit menandatangani byte persis file tersebut pada mesin terpisah setelah persetujuan:

```sh
openssl pkeyutl -sign -inkey "$SIGNING_KEY" -rawin -in release.json -out release.json.sig
```

Build stabil memakai `scripts/build.py --version vX.Y.Z --candidate DIREKTORI_BARU` dengan nomor versi yang disetujui. RC1 menggunakan `(devel)` sehingga tidak menebak urutan versi. Popup otomatis memerlukan build stabil dan versi lebih tinggi yang terverifikasi. Uji popup memakai respons simulasi. Tanda tangan pengumuman berbeda dari tanda tangan manifest paket.

## Pemeriksaan dan persiapan paket

```sh
python3 scripts/readiness.py
python3 scripts/stage_release.py "$STAGE" "$TRUSTED_PUBLIC_KEY" "$APPROVED_MANIFEST_SHA256" "$NEW_DIRECTORY"
```

Pemeriksaan hanya membaca status systemd, metadata jalur dan masa berlaku sertifikat. Kode keluar 1 berarti ada prasyarat yang belum terkonfirmasi. Status hijau untuk semua pemeriksaan lokal sekalipun masih memerlukan audit produksi. Staging memerlukan Python 3.11+, OpenSSL 3, akun non-root, direktori induk privat dengan satu penulis dan tujuan baru. Paket harus memiliki tanda tangan `SHA256SUMS.sig` terpisah. Tiga binary arsitektur host disalin setelah verifikasi dan diperiksa lagi. Ikuti [prosedur manual](../../RELEASE.md) untuk backup, instalasi dan rollback. Tidak ada perubahan layanan otomatis.

## Hasil

- [Build](build.txt), [Go](backend.txt), [verifikasi Ed25519](go.txt), [panel AMD64 dan ARM64 emulasi serta Nginx](panel.txt).
- Chromium empat lebar: [navigasi](navigation.txt), [popup dan status gagal](states.txt), [workflow simulasi](workflow.txt).
- [Prasyarat host pengembangan](readiness.json): 0/12 terkonfirmasi. Kunci sementara dipakai untuk uji staging pada salinan paket. Arsip distribusi tetap tanpa tanda tangan produksi.
- Jalankan `sha256sum -c SHA256SUMS` di direktori laporan untuk memeriksa catatan lokal.
