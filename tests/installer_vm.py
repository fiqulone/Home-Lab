import argparse
import os
import shutil
import subprocess
import tempfile
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
PREFIX = Path(os.environ.get("VM_PREFIX", "/"))
KERNEL = os.uname().release


def payload(root, package, public):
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


def unit():
    return ("[Unit]\nFailureAction=poweroff\nAfter=network.target homelabs.service homelabs-https.service homelabs-firewall.timer ufw.service\n"
            "[Service]\nType=oneshot\nTimeoutStartSec=900\n"
            "StandardOutput=journal+console\nStandardError=journal+console\n"
            "ExecStart=/bin/bash /opt/installer-test/installer_guest.sh\n")


def populate(root, package, public):
    payload(root, package, public)
    shutil.copytree(Path("/lib/modules") / KERNEL, root / "usr/lib/modules" / KERNEL, symlinks=True)
    units = root / "etc/systemd/system"
    (units / "installtest.service").write_text(unit())
    (units / "multi-user.target.wants/installtest.service").symlink_to("../installtest.service")
    (root / "etc/fstab").write_text("/dev/vda / ext4 defaults 0 1\n")


def arm_boot(work, source, package, public, kernel, initrd):
    payload(work, package, public)
    subprocess.run(["cp", "--sparse=always", source, work / "disk.img"], check=True)
    subprocess.run(["tar", "-cf", "payload.tar", "opt/installer-test"], cwd=work, check=True)
    (work / "fstab").write_text("/dev/vda / ext4 defaults 0 1\n")
    (work / "unit").write_text(unit().replace("ExecStart=", "ExecStartPre=/bin/tar -C / -xf /payload.tar\nExecStart="))
    subprocess.run(["debugfs", "-w", "-f", "-", "disk.img"], cwd=work, text=True, check=True,
                   input="rm /etc/fstab\nwrite fstab /etc/fstab\nwrite payload.tar /payload.tar\n"
                         "write unit /etc/systemd/system/installtest.service\n"
                         "symlink /etc/systemd/system/multi-user.target.wants/installtest.service ../installtest.service\n")
    args = [os.environ.get("ARM_QEMU", "qemu-system-aarch64"), "-machine", "virt", "-cpu", "max",
            "-m", "2048", "-smp", "2", "-nodefaults", "-display", "none", "-no-reboot", "-serial", "stdio",
            "-nic", "none", "-kernel", kernel, "-initrd", initrd, "-append",
            "root=/dev/vda rw noresume console=ttyAMA0 panic=1 homelabs.disposable=1 "
            "systemd.firstboot=no systemd.wants=installtest.service systemd.mask=systemd-networkd-wait-online.service",
            "-device", "virtio-rng-pci",
            "-drive", "file=disk.img,format=raw,if=virtio"]
    exercise(work, args, dict(os.environ))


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
    exercise(work, args, env)


def exercise(work, args, env):
    for marker, limit in ((b"INSTALL_TEST_PASSED", 300 if "-cpu" in args else 960), (b"REBOOT_TEST_PASSED", 240)):
        if marker == b"REBOOT_TEST_PASSED":
            args[args.index("-append") + 1] += " homelabs.recheck=1"
        try:
            result = subprocess.run(args, env=env, cwd=work, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                    stderr=subprocess.STDOUT, timeout=limit)
        except subprocess.TimeoutExpired as error:
            print((error.stdout or b"").decode(errors="replace"))
            raise SystemExit("Batas waktu VM terlampaui") from None
        print(result.stdout.decode(errors="replace"))
        result.check_returncode()
        if marker not in result.stdout or b"INSTALL_TEST_FAILED" in result.stdout:
            raise SystemExit(f"VM gagal: {marker.decode()}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("system", type=Path)
    parser.add_argument("package", type=Path)
    parser.add_argument("public", type=Path)
    parser.add_argument("initrd", type=Path)
    parser.add_argument("--full", action="store_true")
    parser.add_argument("--arm-kernel", type=Path)
    args = parser.parse_args()
    if os.geteuid() != 0 or os.uname().machine != "x86_64":
        parser.error("Gunakan host uji AMD64 sebagai root")
    with tempfile.TemporaryDirectory() as folder:
        work = Path(folder)
        if args.arm_kernel:
            if args.full or not args.system.is_file():
                parser.error("ARM64 memerlukan image ext4 dan profil panel")
            arm_boot(work, args.system, args.package, args.public, args.arm_kernel.resolve(), args.initrd.resolve())
        else:
            if args.system.resolve() == Path("/") or not (args.system / "etc/debian_version").is_file():
                parser.error("Gunakan direktori debootstrap terpisah")
            subprocess.run(["cp", "-a", args.system, work / "root"], check=True)
            populate(work / "root", args.package, args.public)
            boot(work, args.full, args.initrd.resolve())
