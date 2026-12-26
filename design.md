# Home Labs — design.md
**Citrus Luxe · Light · referensi visual HTML v19 · 26 Desember 2026**

## 1. Sumber desain dan keputusan final

Desain yang sudah dipilih menjadi sumber kebenaran: `frontend/design/final.html`. Jangan mengganti desain dengan dashboard card generik, menambah text dekoratif, atau mengubah ikon yang sudah disepakati. Semua kode HTML ini simulasi. Implementasi Vue harus menggunakan API nyata; policy SECURITY.md mengalahkan perilaku simulasi yang tidak aman.

| Area | Keputusan pengguna |
|---|---|
| Tema | Citrus Luxe Light — warm orange + lime, permukaan terang dengan tint hijau sangat ringan |
| Home | Desktop Dock pilihan 1; full layar, tanpa card pembungkus desktop/icon |
| Monitoring | Live Pulse pilihan 3, hapus heading/tagline/status redundant; CPU/RAM/storage live |
| Icon Home | Citrus Balanced pilihan 2; stroke seragam, ikon murni tanpa kotak/card |
| Container | Service Cubes pilihan 3 |
| Backup | Ikon alternatif 2 yang sudah diterapkan |
| Header | Pilihan 3; nama Home Labs, hamburger animasi, dropdown profesional |
| Login | Pilihan 3, halaman tersendiri |
| Storage | Drive icon, layout 1 variasi final; SSD/HDD konsisten, USB berikon USB |
| Deploy | Form pilihan 2, deploy terminal pilihan 1, minimized indicator pusat atas |
| Terminal | Pilihan 1, dropdown target inline (bukan popup) |
| Database | Pilihan 1: connection manager, create database dan kredensial sesuai engine |
| Security | Konten account/TOTP/sessions/activities saja; SECURITY.md bukan isi layar |

## 2. Token visual

Gunakan nilai CSS aktual dari HTML final; berikut token utama yang sudah dipakai:
| Token | Nilai | Penggunaan |
|---|---|---|
| Background | #F8FAF5 | Canvas light |
| Paper | #FFFFFF | Surface/panel bila diperlukan |
| Ink | #253329 | Text utama |
| Muted | #66735E | Text sekunder |
| Faint | #84917A | Metadata |
| Line | #E2E8DB | Divider dan batas ringan |
| Accent | #F28C38 | Orange utama, fokus/aksi |
| Accent background | #FFF0E0 | Active tint |
| Lime | #B5D94C | Live Pulse, aksen |
| Green | #527A28 | Status positif |
| Drive palette | #D7853B, #87AC42, #D8A34C, #64885D | Drive usage |
| Pulse track | #E4EBDC | Monitoring track |

Simpan sebagai CSS variable di styles/tokens.css. Ambil ukuran, border radius, shadow dan responsive breakpoint dari CSS akhir prototype (override terakhir menang). Jaga ukuran optical icon, tidak hanya bounding box; aset transparan, tidak dipotong, tidak diberi background/card tambahan. Gunakan label yang diperlukan saja. Warna bukan satu-satunya penanda status.

## 3. Header, navigasi, layout
- Canvas penuh, header minimal dengan hamburger animasi dan nama Home Labs. Menu hamburger merupakan list navigasi dengan ikon/label konsisten; jangan menumpuk Database sebagai dekorasi di atas.
- Dock ikon murni; ukuran visual konsisten dari Citrus Balanced. State aktif harus jelas.
- Dropdown profesional inline/aligned, fokus dan keyboard support, escape/outside click. Jangan modal untuk pemilihan target sederhana.
- Hilangkan scrollbar visual pada menu/area yang dipilih tetapi tetap bisa scroll sentuh/keyboard. Jangan menyembunyikan overflow hingga konten tidak dapat diakses.
- Mobile: layout fluid, hit target cukup besar, detail responsif, tidak ada horizontal overflow tak disengaja. Jangan menghapus aksi utama saat layar kecil.

## 4. Halaman final (12 view)
| Halaman | Isi dan state |
|---|---|
| Login | Style 3, field login/password, reveal, MFA challenge production, error/loading, lock screen; tidak tampilkan shell dashboard sebelum autentikasi |
| Home | Desktop icons, dock, Live Pulse ringkas, drive usage, online web apps bagian bawah dengan visit action |
| Applications | Catalog kategori dan logo, installed/online status, Install Manual Container menggantikan filter All/Running/Stopped; deploy/edit/redeploy |
| File Manager | Root virtual langsung, breadcrumb, navigasi volume/folder, file listing, view/search, preview aman, scoped file actions |
| Container | Service Cubes, container inventory, running/stopped, port, resource, logs, lifecycle, inspect |
| Database | Connection engine, database/table/list, create DB/username/password auto generate sesuai engine, query read-only, reveal secured |
| Backup | Snapshot, plans, destinations, backup/verify/restore; status actual dan konfirmasi |
| Monitor | Live Pulse CPU/RAM/storage, drive icon berdasarkan jenis; tidak ada System utilization/nexus.local/Healthy/Last 60s Demo sebagai teks redundant |
| Network | Inventory network, status dan ports; restricted actions sesuai policy |
| Terminal | Target container dropdown inline sejajar, copy/clear/disconnect, host path/app data, console scoped |
| Security | Account/password/TOTP setup, sessions, activity, Guard indicators yang punya backend evidence; bukan seluruh SECURITY.md |
| Settings | Host/preferences, update/version, konfigurasi yang valid; Dev Lab bukan production control |

### Aplikasi katalog final (27)
- Media (2): Layar Rumah, Qucloud.
- Berkas (4): Nextcloud, Syncthing, Paperless-ngx, FileBrowser Quantum.
- Jaringan (8): Cloudflare Tunnel, AdGuard Home, Uptime Kuma, Tailscale, Network Server, VPN Manager, Nginx Proxy Manager, Pi-hole.
- Unduhan (3): Aria2 + AriaNg, qBittorrent, JDownloader 2.
- Database (8): MariaDB, MySQL, PostgreSQL, Redis, MongoDB, Adminer, phpMyAdmin, pgAdmin 4.
- Rumah (1): Home Assistant.
- Keamanan (1): Vaultwarden.

Logo dipertahankan dari HTML terbaru; cek ASSETS.md untuk identitas/lisensi yang belum terverifikasi. Layar Rumah dan Qucloud masih menggunakan ikon internal sementara sampai logo yang tepat diberikan. Network Server dan VPN Manager custom. SQLite adalah engine lokal, bukan aplikasi server yang harus diinstal; Jellyfin ada aset lama, tidak dihitung dalam daftar 27 final. Jangan memberi registry/image sembarang pada nama yang belum dikenali.

## 5. Deploy & terminal UX
1. Pilih app atau Install Manual Container → form (pilihan 2), config image, port, environment, volume/path, resources. Backend cek port ketika mengisi dan kembali sebelum binding.
2. Klik Deploy → console (pilihan 1) menampilkan event pull image, create, start dan health dari job backend. Tidak memalsukan progress. Error nyata, redaction, timestamp, job ID.
3. Minimize → indikator di tengah bagian atas; navigation bebas. Refresh → ambil job aktif dari server session, sambungkan SSE via cursor, rekonstruksi tampilan.
4. Klik indikator → kembalikan console yang sama. Jika selesai saat minimized, indikator hilang otomatis; jika masih di console, tampilkan hasil sampai user tutup. Failed tetap dapat diinspeksi. Jangan menutup job server karena UI ditutup.
5. App online → visit web, edit settings dan redeploy dengan data yang sama. Path standar: /Panel/HOME/aplikasi/<nama-aplikasi>/. Lihat DATA_AND_DEPLOYMENT.md.
6. Terminal menu berbeda dari console deploy: SSE = event/log searah, WebSocket = input/output shell dua arah. Target container yang diotorisasi, non-root default. Tidak ada shell host root generik.

## 6. State contract dan aksesibilitas
Setiap view memiliki loading, empty, ready, error, disconnected, forbidden; aksi mutasi waiting/confirmed/failed. Status berasal dari backend, bukan toggle atau timeout fake. Tampilkan skeleton sederhana saat perlu, jangan tambah heading redundant. Gunakan aria-label untuk icon-only, focus visible, kontras cukup, reduced-motion, native semantic controls, dialog focus trap. Perbaiki aksesibilitas tanpa mengganti visual inti.

## 7. File frontend dan migrasi
- frontend/design/final.html: satu file desain lengkap, inline CSS/JS/assets; buka offline. Tambah hanya opt-in parameter preview, default Home tetap asli.
- frontend/design/pages/*.html: file entry setiap view mengarahkan browser ke final.html?preview=<nama>; satu runtime bersama (hindari duplikasi aset 4 MB per view).
- frontend/design/fragments/*.html: markup asli per halaman. shell.template.html menyimpan seluruh HTML bersama dengan marker per fragment. File fragment bukan halaman standalone; gunakan page entry untuk preview.
- frontend/design/index.html: daftar semua preview.
- frontend/design/assets: referensi ikon/logos SVG dari HTML, belum disanitasi sebagai aset production. Jangan memasukkan prototype atau simulasi ke production/Vite build.
- Frontend production: route dan .vue file terpisah sesuai STRUCTURE.md; shared shell, composables, UI, job state, CSS. Vue template tidak memakai unsafe innerHTML pada data server. 
- Migrasi satu view sekaligus. Pertahankan CSS final sampai parity tercapai, lalu kurangi CSS lama yang tidak lagi dipakai secara terukur.

Untuk membangun ulang file HTML referensi dari template dan fragmen (opsional, jalankan dari frontend/design):
```python
from pathlib import Path
import re
p = Path("fragments")
s = (p / "shell.template.html").read_text(encoding="utf-8")
s = re.sub(r"<!-- HL_FRAGMENT:([\w-]+) -->",
           lambda m: (p / (m[1] + ".html")).read_text(encoding="utf-8"), s)
Path("final.html").write_text(s, encoding="utf-8")
```

## 8. Acceptance design
- Bandingkan semua 12 view pada desktop dan Android, hamburger dan dock, logo ukuran, scroll, login lock.
- Periksa file preview, deploy minimized/resume, terminal dropdown, create DB, TOTP dan backup.
- Pertahankan halaman final sebagai baseline visual; jangan menggunakan interaksi demo sebagai bukti keamanan. Semua status production dan operasi harus diuji sesuai SECURITY.md.
- Perubahan desain selanjutnya dicatat di sini dan disetujui sebelum update Vue.
