# backend/internal/modules/storage

`approved_volumes` menyimpan UUID filesystem huruf kecil, filesystem, kapasitas awal, pengelola dan mount point tetap. Pendaftaran memerlukan grant `volume/manage` yang sesuai UUID serta verifikasi ulang administrator dalam lima menit. Grant dibuat melalui kebijakan lokal tepercaya. Belum ada editor grant di panel. Tanpa grant, administrator hanya menginventarisasi perangkat. Pendaftaran dan penghapusan tercatat dalam transaksi audit. Melepas pendaftaran menghapus grant volume terkait.

Untuk filesystem belum terpasang, target tetap `/mnt/homelabs/{uuid}`. Mount yang sudah ada di bawah `/mnt`, `/media` atau `/srv` dipantau sebagai external. API tidak mengirim path host. UUID kosong, konflik dan mount sistem tidak dapat didaftarkan. Volume tanpa perangkat tetap terlihat bagi pemilik grant. Tidak ada perubahan isi disk atau mount dalam tahap ini.

Setelah commit dan saat akses panel dimulai, panel menulis salinan metadata secara atomik di `/var/lib/homelabs-volumes/approved.json`. Worker tidak membaca database panel. Pelepasan membatalkan salinan lama sebelum commit dengan kunci direktori. Jika ekspor setelah commit gagal, API melaporkan kegagalan; muat ulang daftar dan periksa registry sebelum mencoba lagi. Panel membandingkan hasil worker dengan SQLite sebelum menampilkan status. Snapshot lebih dari 45 detik ditolak. Mount opsional dijalankan helper terpisah dengan persetujuan tambahan administrator host.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.

Registry volume (UUID filesystem, mount point tetap) dan status untuk UI. Lihat docs/DATA_AND_DEPLOYMENT.md bagian 6.
