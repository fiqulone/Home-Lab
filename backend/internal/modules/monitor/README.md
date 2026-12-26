# backend/internal/modules/monitor

Live Pulse membaca selisih waktu CPU dari `/proc/stat`, RAM dari `MemTotal` dan `MemAvailable`, dan kapasitas filesystem direktori state melalui `statfs`. CPU perlu dua sampel. Nilai yang tidak tersedia dikirim sebagai null.

Sampel dibagi antarklien, diambil sesuai permintaan paling sering sekali per detik dan disimpan di memori selama jendela 60 detik. SSE mengirim setiap detik atau setiap tiga detik saat perubahan CPU di bawah tiga poin persentase. Maksimal 16 stream metrik bersamaan. Tab tersembunyi menutup koneksi. Setelah tersambung kembali, klien mengambil ulang riwayat. Belum ada inventaris disk fisik.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
