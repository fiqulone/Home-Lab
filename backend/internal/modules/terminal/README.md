# backend/internal/modules/terminal

P08.01 menyediakan inventaris container terkelola di `/lab/console/targets` dan pratinjau log di `/console`. Administrator perlu verifikasi ulang di Security dalam lima menit terakhir dan grant aktif `container:read` serta `terminal:connect` untuk nama aplikasi yang sama. Izin dicek sebelum dan sesudah pembacaan inventaris. Daftar tidak memuat ID Docker mentah, environment atau lokasi data host.

Profil awal mengikuti deployment Adminer dengan `/data` hanya baca. Container berhenti tidak dapat dipilih. UI memuat log tersaring setiap delapan detik dan memeriksa ulang revisi serta izin sebelum menampilkan hasil. Maksimal 100 baris di memori. Berpindah target, menyembunyikan tab atau memutus pemantauan membersihkan tampilan. File Manager dibuka pada daftar volume pengguna. Pemetaan folder host container tidak diekspos.

## Diagnostik PTY P08.02

Gunakan **Diagnostik PTY** pada target aktif. Ketik perintah lalu tekan Enter atau gunakan tombol. `uid` memeriksa UID efektif 33, `pwd` memeriksa direktori fisik `/data`, dan `tty` memastikan proses mempunyai terminal. Satu sesi mempertahankan satu PTY Docker. Ukuran mengikuti layar. Worker hanya menerima tiga diagnostik dan instruksi ukuran yang tervalidasi. Browser hanya menerima hasil yang cocok dengan nilai yang diharapkan. Output mentah, environment dan pesan kesalahan worker tidak diteruskan.

Sesi membutuhkan origin panel, cookie login yang sama dan ID sekali pakai. Batasnya empat sesi per proses panel dan satu per sesi login. Koneksi berakhir setelah dua menit atau 60 detik tanpa input. Tombol Putuskan menutup koneksi dan meminta pembatalan sesi. Untuk menyambung lagi, pilih Diagnostik PTY kembali. Akses diperiksa sebelum operasi, sebelum pengiriman keluaran dan setiap detik selama terhubung. Logout dan pencabutan izin menutup koneksi. Saat socket ditutup, worker mengirim `exit` dan menunggu hingga dua detik sebelum menghentikan klien Docker. Jika koneksi ke daemon terputus, proses di container memiliki batas mandiri 125 detik. Image harus menyediakan `/bin/sh`, `timeout`, `stty` dan `/proc/self/status`.

Pasang `homelabs-console.socket` dan `homelabs-console@.service` dari `deploy/systemd/` bersama binary `homelabs-recovery` yang sesuai, kemudian aktifkan socket. Worker terpisah memakai akun deployment agar bisa membaca registri privat dan mengakses Docker. Keanggotaan grup Docker sangat sensitif; jangan berikan ke akun panel. Worker membutuhkan persetujuan deployment yang masih berlaku. Uji QEMU menggunakan image BusyBox sementara. Uji WebSocket memakai worker simulasi. Integrasi systemd dengan image Adminer aktual belum diverifikasi.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
