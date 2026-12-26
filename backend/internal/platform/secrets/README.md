# backend/internal/platform/secrets

Kunci TOTP berasal dari credential OS `homelabs-totp` sepanjang 32 byte. Loader hanya menerima file biasa milik UID layanan tanpa izin grup atau publik. AES-256-GCM memakai nonce acak dan mengikat ciphertext ke versi format serta ID akun. Startup akses memeriksa seluruh seed.

### Rotasi offline

1. Hentikan panel. Simpan snapshot konsisten serta cadangan kunci lama secara terpisah dan terenkripsi. Verifikasi kemampuan pemulihan di VM terisolasi.
2. Siapkan credential baru acak 32 byte bernama `homelabs-totp-next` dengan systemd-creds. Gunakan prosedur `deploy/systemd/README.md` dengan nama baru. Jangan menimpa kunci aktif.
3. Jalankan sebagai administrator host melalui unit sementara:

```sh
systemd-run --wait --collect -p User=homelabs -p Group=homelabs -p LoadCredentialEncrypted=homelabs-totp:/etc/credstore.encrypted/homelabs-totp -p LoadCredentialEncrypted=homelabs-totp-next:/etc/credstore.encrypted/homelabs-totp-next /usr/local/bin/homelabs -state-dir /var/lib/homelabs -rotate-key
```

4. Setelah sukses, semua sesi dan challenge dicabut. Bungkus ulang credential baru dengan nama aktif melalui pipe privat Bash. Pastikan file staged belum ada. Ganti file aktif hanya jika pipeline sukses.

```bash
set -o pipefail
cd /etc/credstore.encrypted || exit 1
test ! -e homelabs-totp.staged || exit 1
systemd-creds decrypt --name=homelabs-totp-next homelabs-totp-next - | systemd-creds encrypt --name=homelabs-totp - homelabs-totp.staged && mv -T homelabs-totp.staged homelabs-totp
```

Mulai panel dan uji login. Penggantian berkas OS terpisah dari transaksi SQLite. Jika terputus setelah commit, selesaikan aktivasi kunci baru sebelum restart.
5. Untuk pemulihan, cocokkan versi cadangan database dan kunci. Jangan pakai snapshot berisi sesi lama langsung di jaringan. Jalankan rotasi lagi dengan kunci baru di lingkungan terisolasi untuk mencabut sesi hasil restore. Simpan kunci lama hanya selama snapshot terkait masih diperlukan.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
