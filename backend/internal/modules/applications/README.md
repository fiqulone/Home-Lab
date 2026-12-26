# backend/internal/modules/applications

`catalog.json` adalah snapshot 26 Desember 2026 untuk 27 aplikasi di `design.md`. `python3 scripts/catalog.py` memperbarui snapshot secara manual dari GitHub dan Docker Hub. Tinjau setiap perubahan digest, versi, arsitektur dan identitas penerbit sebelum build. Panel tidak menghubungi registry saat membuka katalog.

`observed` mencatat tag beserta digest yang dikembalikan registry. Data ini belum membuktikan provenance, keamanan image, kecocokan dengan perangkat atau izin deploy. Rujukan [Docker Official Images](https://github.com/docker-library/official-images/tree/fb68f6f191abe09e1bd662ec2396eefb2d8bbe24/library) digunakan untuk delapan repositori `library`. Entri `unresolved` tidak memiliki image. Lisensi berasal dari deteksi GitHub untuk repositori proyek saat pengambilan, bukan audit lisensi versi atau seluruh isi container. Nilai kosong memerlukan peninjauan manual.

Ikon antarmuka memakai Lucide lokal. Logo prototype belum disetujui untuk distribusi. Editor memakai identitas dan digest katalog sebagai isian awal template. Port, mount dan referensi secret diisi pengguna. Mode manual memilih image dari katalog yang sama. Validasi memeriksa struktur, arsitektur, izin baca volume aktif serta port TCP. Semua publikasi Docker termasuk konfigurasi container berhenti dianggap terpakai, terlepas dari alamat bind. Panel mencoba bind sementara di 127.0.0.1 tanpa listen dan memeriksa kembali seluruh pasangan sebelum melepas socket. Saran dibatasi 32 kandidat per konflik. Validasi draf saja tidak memberi izin runtime. Lihat [profil deploy](../../../../deploy/systemd/DEPLOY.md) untuk pemeriksaan lanjutan dan batas dukungan.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
