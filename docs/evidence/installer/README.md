# Installer · 27 Desember 2026 WIB

Dua VM Debian 13 AMD64 baru dengan systemd di QEMU. Paket lokal ditandatangani kunci uji sementara. [Prosedur pengulangan](../../../tests/README.md#installer-debian-13). Berkas berikut berisi cuplikan konsol terpilih. Percobaan curl pertama dapat mendahului pembuatan socket; percobaan ulang menghasilkan `status:ok`.

- [Panel saja](basic.txt): tanpa jaringan, Nginx atau Docker. Panel dan worker system aktif dan enabled. Instalasi ulang ditolak, hash credential TOTP tetap sama, health berhasil setelah restart panel.
- [Profil aplikasi, HTTPS dan UFW](full.txt): Docker CE 29.10.2, Trivy 0.77.0 dan Nginx 1.26.3 terpasang melalui APT. Socket deploy dan ports, timer firewall dan proxy aktif. Endpoint setup memberi `required:true` melalui TLS dengan sertifikat sementara. UFW nyata menerima aturan uji 19090, layanan mencabutnya ketika tidak ada aplikasi yang disetujui, aturan manual 19091 tetap ada.

## Boot kedua dan akses LAN

Pengujian diulang dengan mematikan setiap VM dan menyalakannya kembali dari disk yang sama. Penanda `INSTALL_TEST_PASSED` mengakhiri pengujian pertama. Waktu kernel dimulai kembali dari nol untuk tahap kedua.

- [Panel saja](basic-reboot.txt): kedua layanan otomatis aktif setelah boot, hash credential TOTP tetap sama dan health merespons `ok`.
- [Profil lengkap](full-reboot.txt): dua klien memakai network namespace terpisah di dalam guest. Sebelum izin diberikan, klien `192.168.10.3` gagal mengakses port 19090. Setelah izin diberikan, klien itu mendapat HTTP 200 dan klien `192.168.11.3` tetap diblokir. Setelah pencabutan, koneksi baru dari klien pertama kembali diblokir sementara permintaan lokal masih mendapat HTTP 200. Setelah boot kedua, endpoint setup HTTPS merespons, timer firewall aktif, aturan manual 19091 tetap ada dan aturan 19090 tidak muncul lagi.

Target aturan berasal dari fixture dan layanan HTTP sementara. Pengujian belum mencakup deploy terpadu dengan image yang disetujui, pemasangan dari GitHub Release resmi, Ubuntu atau ARM64 native. Hasil hanya berlaku untuk VM uji.
