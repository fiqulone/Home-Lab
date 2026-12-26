# Installer · 27 Desember 2026 WIB

Dua VM Debian 13 AMD64 baru dengan systemd di QEMU. Paket lokal ditandatangani kunci uji sementara. [Prosedur pengulangan](../../../tests/README.md#installer-debian-13). Berkas berikut berisi cuplikan konsol terpilih. Percobaan curl pertama dapat mendahului pembuatan socket; percobaan ulang menghasilkan `status:ok`.

- [Panel saja](basic.txt): tanpa jaringan, Nginx atau Docker. Panel dan worker system aktif dan enabled. Instalasi ulang ditolak, hash credential TOTP tetap sama, health berhasil setelah restart panel.
- [Profil aplikasi, HTTPS dan UFW](full.txt): Docker CE 29.10.2, Trivy 0.77.0 dan Nginx 1.26.3 terpasang melalui APT. Socket deploy dan ports, timer firewall dan proxy aktif. Endpoint setup memberi `required:true` melalui TLS dengan sertifikat sementara. UFW nyata menerima aturan uji 19090, layanan mencabutnya ketika tidak ada aplikasi yang disetujui, aturan manual 19091 tetap ada.

Uji menyuntikkan target aturan ke fungsi rekonsiliasi. Belum ada pengujian lalu lintas LAN dari klien lain, deploy terpadu dengan image yang disetujui, pemasangan dari GitHub Release resmi, boot ulang VM setelah instalasi, Ubuntu atau ARM64 native. Hasil hanya berlaku untuk VM uji.
