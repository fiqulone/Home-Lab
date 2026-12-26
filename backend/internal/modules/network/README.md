# backend/internal/modules/network

`/links` menampilkan status administratif antarmuka, alamat privat dan loopback, serta port Docker yang dikonfigurasi atau aktif. Gunakan Muat ulang untuk mengambil inventaris baru. Jika socket `homelabs-ports` tidak tersedia, panel menandai inventaris tidak tersedia. Nomor port tidak membuktikan layanan dapat diakses dari luar.

Panel memerlukan `AF_NETLINK` untuk inventaris Linux. Akses manajemen tetap melalui proxy loopback. Administrator yang baru melakukan verifikasi ulang dapat memilih `auto` atau satu antarmuka aktif dengan alamat yang diizinkan. Pilihan memfilter tampilan bersama. Jika antarmuka hilang, pilih semua antarmuka. Perubahan dan audit berada dalam satu transaksi; kegagalan audit membatalkan perubahan. Tidak ada modifikasi IP, DNS, firewall, rute atau port host.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
