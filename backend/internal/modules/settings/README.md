# backend/internal/modules/settings

`/controls` menampilkan hostname dari sistem operasi dan versi dari metadata build Go. `(devel)` berarti build lokal tanpa versi rilis. Debug dan Dev Lab nonaktif dan tidak dapat diaktifkan melalui PATCH.

Administrator dapat menyimpan alias tampilan host, format waktu dan zona waktu untuk halaman Network. Alias satu label DNS kecil maksimal 63 karakter. Perubahan memerlukan verifikasi ulang dalam lima menit terakhir dan revisi yang sama dengan database. Bila revisi sudah berubah, muat ulang untuk mengambil konfigurasi terbaru. Preferensi dan audit disimpan dalam satu transaksi. Alias tidak mengganti hostname sistem, origin panel, DNS atau sertifikat.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
