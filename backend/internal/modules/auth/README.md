# backend/internal/modules/auth

`VerifyPassword` hanya mengembalikan ID akun untuk melanjutkan ke MFA. ID ini tidak memberikan hak akses atau sesi. Handler HTTPS memakai layanan sesi dan pemeriksaan TOTP.

`-enroll-mfa` dan `-recover-mfa` memerlukan terminal lokal non-root, panel berhenti, kata sandi, credential OS, dan konfirmasi kode TOTP baru dalam dua menit. Pemulihan juga memerlukan kode cadangan yang masih berlaku. Kode cadangan acak disimpan sebagai digest SHA-256. TOTP memakai periode 30 detik, enam digit dan toleransi satu langkah waktu. Setiap langkah yang diterima dicatat dalam transaksi untuk mencegah penggunaan ulang.

Argon2id v19 menggunakan 64 MiB, 3 iterasi, paralelisme 2, salt acak 16 byte dan hasil 32 byte. Maksimal dua operasi per proses, tanpa antrean. Akun yang tidak ditemukan tetap menjalankan Argon2id. Ukur di perangkat target dengan `go -C backend test -run '^$' -bench FirstFactor -benchmem ./internal/modules/auth`.

Jendela bergulir 15 menit menghitung semua verifikasi yang diterima, termasuk faktor pertama yang benar. Batas 5 per nama akun, 5 per IP dan 120 total. Jeda per pasangan akun dan IP naik dari 1 menjadi 8 detik. Permintaan yang ditolak pembatas tidak menambah durasi blokir. Nama akun dan IP disimpan di SQLite, dibersihkan saat verifikasi berikutnya setelah jendela berakhir. Panggilan dari HTTP nantinya harus memakai alamat peer tepercaya.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
