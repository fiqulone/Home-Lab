# backend/internal/httpapi/middleware

`Guard` memeriksa Host, Origin, Fetch Metadata, protokol dan alamat yang dipasang oleh proxy privat. Token CSRF memakai HMAC-SHA-256 dengan kunci acak dalam memori dan terikat pada cookie sesi. Header `X-CSRF-Token` diterbitkan setelah MFA, autentikasi ulang dan pembacaan identitas yang berhasil. Jangan menyimpan token di log atau penyimpanan browser. Restart memerlukan pengambilan token baru.

`Upload`, `Download` dan `WebSocket` menyediakan pemeriksaan awal untuk modul berikutnya. Belum ada handler yang mengakses file atau membuka terminal.

- Upload menerima satu body biner dengan panjang diketahui, hingga 1 MiB, setelah pemeriksaan izin dan CSRF. Modul penyimpanan harus memvalidasi direktori, kuota dan tujuan serta memeriksa kembali izin sebelum menyimpan.
- Download membutuhkan izin khusus volume dan memaksa attachment biner dengan nama tetap. Resolusi file, batas ukuran dan pemeriksaan tipe file tetap tanggung jawab modul penyimpanan.
- WebSocket memerlukan Origin, handshake HTTP/1.1, sesi panel aktif, target terminal berizin serta ikatan sesi yang diperoleh dari server. P08 harus memeriksa target, membatasi frame, menerapkan timeout, dan menghentikan koneksi saat sesi dicabut.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
