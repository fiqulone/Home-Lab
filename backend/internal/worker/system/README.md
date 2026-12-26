# backend/internal/worker/system

Worker non-root menjalankan `/usr/bin/lsblk` dengan argumen tetap dan mencocokkan major:minor dengan `/proc/self/mountinfo`. Nama perangkat hanya dipakai untuk mencari transport induk. Kapasitas filesystem dihitung memakai descriptor direktori setelah verifikasi nomor perangkat. Kesehatan tetap `unknown` tanpa sumber diagnostik. Status hanya baca mencerminkan namespace worker, yang dapat lebih ketat dari host.

Pemindaian pertama berjalan saat startup dan restart. Worker memantau perubahan entri blok pada `/run/udev/data` serta salinan registry dengan inotify. Perubahan berdekatan digabung selama 500 ms. Pemindaian serial setiap 30 detik menjadi cadangan; kegagalan dicoba ulang dengan jeda 1 hingga 30 detik. Hasil ditulis atomik ke `/run/homelabs/system/inventory.json`. `READY=1` dikirim setelah percobaan pertama sehingga disk hilang tidak menghalangi boot. Pemantauan ini tidak memanggil mount, fsck atau Docker.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.

`Recover` dipanggil hanya oleh program lokal `homelabs-recovery recovery`. Program ini melakukan pemeriksaan terpisah dengan `lsblk --properties-by blkid` dan membaca superblock langsung melalui descriptor perangkat. Policy root membatasi UUID dan kapasitas; hanya entri panel aktif dengan target tetap dan ext4 bersih yang dapat dipasang. Hasil disampaikan ke inventaris lewat laporan root berumur kurang dari satu menit. Lihat [panduan pemulihan](../../../../deploy/systemd/recovery/README.md).
