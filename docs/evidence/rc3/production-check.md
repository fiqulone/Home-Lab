# Pemeriksaan prasyarat produksi RC3

Waktu: 27 Desember 2026, 04:29 WIB. Lingkup: mesin pengembangan yang terhubung ke workspace. Server produksi terpisah belum terhubung. Pemeriksaan hanya membaca status dan keberadaan berkas.

**Keputusan: verifikasi produksi tertahan.** Hasil ini tidak menyatakan kondisi mesin lain.

| Pemeriksaan lokal | Hasil |
|---|---|
| `systemctl show` untuk `homelabs.service`, `homelabs-worker@backup.service`, `homelabs-worker@database.service`, `nginx.service`, `docker.service` | Kelimanya `LoadState=not-found`, `ActiveState=inactive` |
| `/usr/local/bin/homelabs`, `/var/lib/homelabs/panel.db`, `/var/lib/homelabs/health.sock`, `/run/homelabs-access/access.sock` | Tidak ditemukan |
| `/run/docker.sock`, `/etc/homelabs/tls/fullchain.pem` | Tidak ditemukan |
| `/mnt/homelabs-archive`, `media-id` dan `/etc/credstore.encrypted/homelabs-archive` | Media tidak terpasang. Penanda dan berkas kredensial tidak ditemukan. Isi kredensial tidak dibaca. |
| `dist/p09-rc3/SHA256SUMS.sig` | Tidak ditemukan |
| `sha256sum -c SHA256SUMS` di `dist/p09-rc3` dan `docs/evidence/rc3` | Enam binary dan lima catatan uji lokal cocok. Pemeriksaan ini tidak memverifikasi penerbit. |

Untuk melanjutkan, hubungkan host tujuan melalui akses administratif yang disetujui atau sediakan laporan pemeriksaan host yang telah disensor. Bukti yang masih diperlukan mencakup identitas versi terpasang, layanan dan isolasi akun, TLS, integrasi, retensi dan pemulihan offsite, tinjauan [checklist keamanan](../../../SECURITY.md#11-checklist-rilis-production), serta persetujuan pemilik. Jangan mengirim password, kunci privat, token atau kode pemulihan.
