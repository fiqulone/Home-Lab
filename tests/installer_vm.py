import argparse
import os
import shutil
import subprocess
import tempfile
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
PREFIX = Path(os.environ.get("VM_PREFIX", "/"))
KERNEL = os.uname().release


def populate(root, package, public):
    dest = root / "opt/installer-test"
    dest.mkdir(parents=True)
    for directory in ("deploy", "scripts"):
        shutil.copytree(ROOT / directory, dest / directory, ignore=shutil.ignore_patterns("__pycache__"))
    for file in (ROOT / "install.sh", ROOT / "tests/installer_guest.sh"):
        shutil.copy(file, dest)
    shutil.copy(public, dest / "public.pem")
    for arch in ("amd64", "arm64"):
        target = dest / "package" / f"linux-{arch}"
        target.mkdir(parents=True)
        for program in ("homelabs", "homelabs-worker", "homelabs-recovery"):
            shutil.copy(package / target.name / program, target)
    for name in ("SHA256SUMS", "SHA256SUMS.sig"):
        shutil.copy(package / name, dest / "package" / name)
    shutil.copytree(Path("/lib/modules") / KERNEL, root / "usr/lib/modules" / KERNEL, symlinks=True)
    units = root / "etc/systemd/system"
    (units / "installtest.service").write_text(
        "[Unit]\nAfter=network.target homelabs.service homelabs-https.service homelabs-firewall.timer ufw.service\n"
        "[Service]\nType=oneshot\nTimeoutStartSec=900\n"
        "StandardOutput=journal+console\nStandardError=journal+console\n"
        "ExecStart=/bin/bash /opt/installer-test/installer_guest.sh\n")
    (units / "multi-user.target.wants/installtest.service").symlink_to("../installtest.service")
    (root / "etc/fstab").write_text("/dev/vda / ext4 defaults 0 1\n")


def boot(work, full, initrd):
    image = work / "disk.img"
    with image.open("xb") as disk:
        disk.truncate(6 * 1024**3)
    subprocess.run(["mkfs.ext4", "-q", "-F", "-d", work / "root", image], check=True)
    args = [PREFIX / "usr/bin/qemu-system-x86_64", "-machine", "accel=kvm:tcg", "-m", "2048",
            "-smp", "2", "-nodefaults", "-display", "none", "-no-reboot", "-serial", "stdio",
            "-kernel", f"/boot/vmlinuz-{KERNEL}", "-initrd", initrd,
            "-append", "root=/dev/vda rw noresume console=ttyS0 quiet panic=1 net.ifnames=0 homelabs.disposable=1"
            + (" homelabs.full=1" if full else ""), "-drive", "file=disk.img,format=raw,if=virtio"]
    if full:
        args.extend(["-netdev", "user,id=n", "-device", "virtio-net-pci,netdev=n,romfile="])
    else:
        args.extend(["-nic", "none"])
    env = dict(os.environ)
    if PREFIX != Path("/"):
        args.extend(["-L", PREFIX / "usr/share/qemu", "-bios", PREFIX / "usr/share/seabios/bios-256k.bin"])
        env["LD_LIBRARY_PATH"] = str(PREFIX / "usr/lib/x86_64-linux-gnu")
    result = subprocess.run(args, env=env, cwd=work, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, timeout=960)
    print(result.stdout.decode(errors="replace"))
    result.check_returncode()
    if b"INSTALL_TEST_PASSED" not in result.stdout or b"INSTALL_TEST_FAILED" in result.stdout:
        raise SystemExit("Installer VM gagal")
    args[args.index("-append") + 1] += " homelabs.recheck=1"
    result = subprocess.run(args, env=env, cwd=work, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, timeout=180)
    print(result.stdout.decode(errors="replace"))
    result.check_returncode()
    if b"REBOOT_TEST_PASSED" not in result.stdout or b"INSTALL_TEST_FAILED" in result.stdout:
        raise SystemExit("Boot ulang VM gagal")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("debian", type=Path)
    parser.add_argument("package", type=Path)
    parser.add_argument("public", type=Path)
    parser.add_argument("initrd", type=Path)
    parser.add_argument("--full", action="store_true")
    args = parser.parse_args()
    if os.geteuid() != 0 or os.uname().machine != "x86_64":
        parser.error("Gunakan host uji AMD64 sebagai root")
    if args.debian.resolve() == Path("/") or not (args.debian / "etc/debian_version").is_file():
        parser.error("Gunakan direktori debootstrap Debian terpisah")
    with tempfile.TemporaryDirectory() as folder:
        work = Path(folder)
        subprocess.run(["cp", "-a", args.debian, work / "root"], check=True)
        populate(work / "root", args.package, args.public)
        boot(work, args.full, args.initrd.resolve())
