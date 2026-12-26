# backend/cmd/homelabs

Mode server lokal menerima opsi `-access` untuk socket autentikasi. Mode CLI terpisah: `-backup-panel`, `-setup-admin NAMA`, `-enroll-mfa NAMA` dan `-recover-mfa NAMA`. Setup dan MFA memakai terminal pengendali akun non-root dengan batas waktu dua menit. Kunci direktori memastikan server tidak sedang melayani direktori state tersebut.

Gunakan direktori state yang sama untuk setiap mode. Lihat [README proyek](../../../README.md) untuk contoh.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
