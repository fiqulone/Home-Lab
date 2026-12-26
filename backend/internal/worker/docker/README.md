# backend/internal/worker/docker

`Resume` memakai Docker CLI pada socket Unix tetap khusus untuk container yang disetujui. Ia memeriksa seluruh mount, ID container, label, restart policy dan bind. Lihat [panduan instalasi](../../../../deploy/systemd/recovery/README.md). `ServeDeploy` memakai akun terpisah dan kebijakan lokal untuk [deployment terbatas](../../../../deploy/systemd/DEPLOY.md).

Lihat STRUCTURE.md, TASKS.md, design.md dan SECURITY.md di root proyek.
