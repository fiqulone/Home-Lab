# backend/internal/modules/sessions

Setelah faktor pertama, challenge terikat alamat peer berlaku 120 detik dengan maksimal lima percobaan. Pengecualian hanya untuk login lokal dengan penanda `deferred_totp` yang dibuat saat memilih Skip for now. Aktivasi TOTP menghapus penanda, mencabut sesi lama dan menerbitkan sesi baru. Token sesi acak 32 byte dikirim melalui cookie `__Host-session` dengan Secure, HttpOnly, SameSite=Strict dan Path=/. SQLite menyimpan digest SHA-256 dan ID publik yang berbeda.

Maksimal 16 sesi aktif per akun. Batas idle 30 menit dan absolut 12 jam. Pembacaan identitas dan daftar sesi tidak memperbarui idle. Autentikasi ulang memakai kata sandi dan kode TOTP baru, mengganti token dan mempertahankan batas absolut. Logout, pencabutan, perubahan role, kata sandi dan pendaftaran ulang MFA menghapus sesi terkait.

### Otorisasi

`Authorize` membaca sesi dan role terbaru dari SQLite. `AuthorizeTx` juga tersedia untuk keputusan yang harus dilakukan di dalam transaksi mutasi. Permission dibentuk oleh handler dari jenis operasi dan ID objek yang divalidasi. Hanya server yang menentukan identitas aktor.

| Peran | Batas izin |
|---|---|
| Viewer | Membaca job sendiri, membaca sumber daya dan mengunduh pada volume berizin |
| Operator | Tambahan pembatalan job sendiri, upload, operasi aplikasi/container dan koneksi terminal yang disetujui |
| Administrator | Tambahan pengelolaan terbatas untuk aplikasi, volume dan database berizin |

Selain job sendiri, setiap tindakan pada sumber daya memerlukan baris `resource_grants` yang sesuai dan belum kedaluwarsa. Tidak ada wildcard atau izin otomatis untuk administrator. Objek database memerlukan hak baca koneksi serta objek terkait. `manage` dan `connect` memerlukan autentikasi ulang dalam lima menit terakhir. Aksi berisiko tetap memerlukan verifikasi spesifik dan audit di modul masing-masing. Pergantian peran menghapus izin lama. Pengelolaan grant melalui UI/API belum tersedia.

`Watch` menghentikan konteks stream saat sesi tidak valid. Logout, rotasi dan revoke memicu evaluasi ulang; pemeriksaan berkala berjalan tanpa memperpanjang idle. SSE memeriksa izin sebelum mengirim setiap event.

## Login LAN opsional

Login dengan TOTP ditunda hanya berlaku di loopback secara bawaan. Untuk preview di jaringan rumah tepercaya, `HOMELABS_LOCAL_LOGIN_SUBNET` dapat membatasi pengecualian tambahan ke satu subnet IPv4 privat `/24` atau lebih sempit. Proxy harus menimpa `X-Real-IP` dengan alamat klien asli, tanpa penerusan dari internet atau NAT bersama. Opsi ini tidak membuka listener atau mengubah firewall. Setelah aktivasi TOTP, pengecualian berakhir.
