# Pemulihan disk dan container di VM uji

Gunakan hanya pada host Linux terisolasi yang dikelola sendiri. Pastikan backup terbaru dapat dipulihkan. Jalankan [setup dasar](../README.md) terlebih dahulu. Konfigurasi ini memerlukan Linux dengan openat2, util-linux yang mendukung `lsblk --properties-by blkid`, direktori induk pada filesystem yang mendukung atribut immutable, serta systemd. Jangan gunakan disk tidak tepercaya: UUID dan kapasitas bisa diduplikasi. Pengujian menggunakan ext4 pada Debian 13.

## Otorisasi lokal

Daftarkan disk ext4 yang belum dipasang dengan grant kelola, verifikasi ulang, lalu periksa UUID dan kapasitas byte secara terpisah dengan `lsblk -b -o NAME,UUID,FSTYPE,SIZE,MOUNTPOINTS`. Pastikan disk tidak digunakan sistem, fstab, RAID, enkripsi atau pengelola mount lain. Hanya volume `panel` dengan path tepat `/mnt/homelabs/<uuid>` yang diproses. Volume `external` tetap dikelola pemiliknya.

Salinan `approved.json` dibuat panel dari SQLite. Helper juga memerlukan kebijakan lokal di `/etc/homelabs/recovery.json` yang hanya dapat ditulis root. Gunakan UUID huruf kecil dan kapasitas tepat masing-masing disk atau partisi. Contoh sintetis:

```json
{
  "volumes": {
    "11111111-2222-4333-8444-555555555555": 67108864
  },
  "containers": {}
}
```

Format `containers` adalah peta ID Docker lengkap 64 digit heksadesimal ke array UUID yang wajib terpasang. Gunakan ID yang telah diperiksa administrator. Kebijakan berlaku sampai dicabut; tidak ada input shell, device atau path dari browser. Batasi kepercayaan pada host dan akun layanan. Setiap perubahan kebijakan memerlukan peninjauan lokal.

## Instalasi opsional

Jalankan dari root proyek di VM AMD64 sebagai administrator setelah menyiapkan kebijakan di direktori aman. Sesuaikan `linux-amd64` untuk ARM64. Jangan memberikan setuid atau file capability pada executable.

```sh
install -o root -g root -m 0755 dist/linux-amd64/homelabs-recovery /usr/local/bin/
install -d -o root -g root -m 0755 /mnt/homelabs /etc/homelabs/docker-empty
install -o root -g root -m 0644 recovery.json /etc/homelabs/recovery.json
install -m 0644 deploy/systemd/recovery/homelabs-recovery.* /etc/systemd/system/
systemctl daemon-reload
systemd-analyze verify homelabs-recovery.service homelabs-recovery.path homelabs-recovery.timer
systemctl enable --now homelabs-recovery.service homelabs-recovery.path homelabs-recovery.timer
```

Helper mount berjalan satu kali per pemicu sebagai root dengan kemampuan terbatas. Ia memeriksa proyeksi registry, policy, nomor perangkat, ukuran, UUID dan superblock. Target harus kosong, dimiliki root, tidak dapat ditulis grup atau publik dan bebas symlink. Atribut immutable diterapkan sebelum mount. Mount memakai `nodev,nosuid,noexec,errors=remount-ro`. Operasi tidak memformat, memperbaiki, memindahkan data atau melepas mount. `needs_check` memerlukan pemeriksaan offline oleh administrator. Jangan menghapus isi folder `blocked`. Selidiki UUID kembar pada `conflict`.

Urutan boot mengutamakan pemeriksaan sebelum Docker tanpa mewajibkan keberhasilan disk untuk boot. Unit path dan timer memeriksa kembali setelah perubahan dan setiap 30 detik. Hasil tersedia di `/run/homelabs-recovery/result.json`. Periksa `journalctl -u homelabs-recovery.service`. Jika proyeksi gagal diperbarui, periksa SQLite dan mulai ulang panel untuk mengekspor ulang sebelum mengaktifkan pemulihan.

## Container yang dikelola

Langkah ini terpisah dan opsional. Akses grup Docker setara kewenangan host. Gunakan akun khusus `homelabs-resume` tanpa login, tanpa akses dari HTTP. Jangan memberikan grup Docker ke panel atau worker inventaris. Tinjau risiko sebelum mengaktifkan. Pastikan Docker CLI di `/usr/bin/docker`, socket lokal `/run/docker.sock`, dan direktori `/etc/homelabs` dapat dilintasi akun tersebut tanpa membuka akses kunci TLS.

Pilih hanya container tepercaya dengan label `homelabs.recovery=managed`, `--restart=no`, dan bind mount eksplisit untuk setiap `/mnt/homelabs/<uuid>` yang diwajibkan. Jangan gunakan restart manager lain. Helper menolak bind tambahan, mode privileged, perangkat eksplisit dan jaringan atau PID host. Ia tidak membuat container atau menarik image. Verifikasi konfigurasi lain termasuk pengguna non-root dan image secara terpisah.

```sh
install -m 0644 deploy/systemd/recovery/resume.conf /etc/sysusers.d/homelabs-resume.conf
systemd-sysusers /etc/sysusers.d/homelabs-resume.conf
install -m 0644 deploy/systemd/recovery/homelabs-resume.* /etc/systemd/system/
systemctl daemon-reload
systemd-analyze verify homelabs-resume.service homelabs-resume.path homelabs-resume.timer
systemctl enable --now homelabs-resume.path homelabs-resume.timer
```

Helper memeriksa laporan berumur kurang dari satu menit dan mount aktif sebelum start atau restart. Container yang berjalan tanpa catatan mount yang sesuai di-restart sekali. Pemeriksaan berikutnya tidak me-restart lagi selama identitas mount tetap sama. Saat disk tidak tersedia, helper menunggu dan tidak menghentikan container yang sudah berjalan. Untuk penghentian manual, keluarkan ID dari policy terlebih dahulu agar timer tidak menjalankannya lagi.

## Menonaktifkan

Hentikan dan nonaktifkan unit `.path`, `.timer` dan `.service` yang dipasang sebelum mencabut kebijakan. Periksa `journalctl -u homelabs-resume.service` dan status container. Lepas mount hanya secara manual setelah seluruh konsumennya berhenti. Direktori kosong di bawah mount tetap immutable; pastikan tidak ada mount aktif sebelum mengubah atribut direktori itu secara lokal. Melepas pendaftaran di panel tidak menghapus data atau melakukan unmount.
