# deploy

Ikuti [prosedur rilis dan pemulihan](../docs/RELEASE.md) untuk verifikasi tanda tangan, pemasangan, pembaruan, rollback dan penghapusan layanan.

Gunakan [unit systemd](systemd/README.md) dan [proxy HTTPS privat](reverse-proxy/README.md) pada mesin uji Linux terisolasi. Backend autentikasi dan MFA tersedia melalui konfigurasi tambahan. UI, otorisasi modul dan pengujian keamanan menyeluruh belum selesai. Jangan membuka listener ke jaringan atau mengaktifkan akses jarak jauh.

Build dari root setelah `npm ci --prefix frontend` dan `npm run build --prefix frontend`:

```sh
go -C backend build -o homelabs ./cmd/homelabs
go -C backend build -o homelabs-worker ./cmd/homelabs-worker
go -C backend build -o homelabs-recovery ./cmd/homelabs-recovery
```

Gunakan binary lokal dari direktori `backend` hanya untuk pengujian. Jangan arahkan proxy ke Vite atau `frontend/design`.

Untuk VM uji pemulihan gunakan binary ketiga `homelabs-recovery` dari paket `dist` sesuai arsitektur dan [panduan khusus](systemd/recovery/README.md). Layanan ini tidak terpasang pada konfigurasi dasar.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
