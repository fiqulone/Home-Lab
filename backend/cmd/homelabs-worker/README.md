# backend/cmd/homelabs-worker

Build dari root dengan `go -C backend build ./cmd/homelabs-worker`. Profil: `files`, `docker`, `database`, `backup`, `terminal`, `system`.

Setiap profil memerlukan akun dan grup primer berbeda bernama `homelabs-<profil>`. Akun panel `homelabs` mendapat keanggotaan tambahan hanya untuk grup profil yang diperlukan. Direktori induk `/run/homelabs` harus dikelola administrator. Direktori `/run/homelabs/<profil>` harus dimiliki akun dan grup worker dengan mode 0750. Worker membuat `worker.sock` dengan mode 0660.

Contoh setelah provisioning: `homelabs-worker -profile files` sebagai `homelabs-files`, lalu `homelabs-worker -profile files -check` sebagai `homelabs`. Kedua mode menolak root. Provisioning layanan systemd dijadwalkan pada P01.07.

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
