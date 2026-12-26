# deploy/reverse-proxy

Konfigurasi Nginx untuk `https://homelabs.home.arpa:8443`, bind `127.0.0.1` saja. Hanya TLS 1.3. Host, SNI dan Origin yang dikirim harus cocok. Permintaan tanpa Origin masih boleh untuk navigasi atau klien lokal; pemeriksaan CSRF dan Origin untuk mutasi tetap wajib di backend. Header alamat diterbitkan ulang oleh proxy. Jangan menganggap setiap koneksi loopback berasal dari proxy tepercaya.

### Prasyarat di VM uji

1. Siapkan DNS lokal `homelabs.home.arpa` menuju `127.0.0.1`. Gunakan hostname khusus yang terverifikasi karena HSTS aktif selama satu tahun.
2. Siapkan sertifikat tepercaya dengan SAN tersebut di `/etc/homelabs/tls/fullchain.pem` dan private key milik root dengan mode 0600 di `/etc/homelabs/tls/privkey.pem`. Simpan kunci di luar proyek.
3. Pastikan Nginx mendukung `ssl_reject_handshake` dan TLS 1.3. Periksa listener bawaan dan nonaktifkan situs publik yang tidak diperlukan pada VM. Pastikan tidak ada listener lain pada port 8443.
4. Salin `deploy/reverse-proxy/homelabs.conf` ke `/etc/nginx/conf.d/homelabs.conf` dalam konteks `http`. Jalankan `nginx -t`, lalu `systemctl reload nginx` hanya jika valid. Backend harus berjalan di `127.0.0.1:8080`.

Proxy tidak menyimpan log permintaan untuk kedua virtual host. Gunakan log JSON panel untuk diagnosis. Batas body 1 MiB. Buffer respons, cache dan gzip dimatikan. Timeout baca upstream 75 detik memerlukan heartbeat untuk koneksi lama. Upgrade WebSocket hanya diteruskan ke pola path terminal dengan Origin yang sesuai. Handler terminal dan sesi produksi belum tersedia.

### Autentikasi

Live Pulse memakai `/lab/vitals` dan `/lab/signals` pada socket akses privat yang sama. Perbarui konfigurasi Nginx bersama binary panel saat upgrade P03.

Inventaris privat mencakup `/lab/bench/online-kits`, `/lab/shelves/devices` dan `/lab/shelves/volumes` beserta rute pelepasan UUID. Health tetap hanya tersedia pada socket pemeriksaan lokal.

Nginx meneruskan `/lab/access`, `/lab/passes`, `/lab/journal` dan `/lab/runs` beserta subpath melalui `/run/homelabs-access/access.sock` (0660). Jalankan [konfigurasi akses systemd](../systemd/README.md) terlebih dahulu. Tanpa drop-in atau izin socket, proxy tidak bisa melayani login. Handler menolak Origin mutasi yang tidak cocok, IP non-loopback dan protokol selain HTTPS. Listener HTTP biasa menjawab 404 untuk API ini.

### Uji lokal

Jalankan `python3 tests/proxy_test.py` dengan Nginx, OpenSSL dan Python 3. Atur `NGINX_BIN` bila binary berada di luar PATH. Pengujian memakai port loopback acak, sertifikat sementara dan upstream sintetis untuk memeriksa TLS, Host, Origin, SSE serta penerusan upgrade. Tidak memerlukan sertifikat produksi.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
