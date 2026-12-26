import json
import lzma
import os
import select
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from pathlib import Path


ROOT = Path(__file__).resolve().parent
PREFIX = Path(os.environ.get("VM_PREFIX", "/"))
KERNEL = os.uname().release
SIZE = 64 * 1024 * 1024
FIRST = "11111111-2222-4333-8444-555555555555"
SECOND = "aaaa1111-2222-4333-8444-555555555555"


def command(*args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def image(path, size, uuid=None, offset=0):
    with path.open("xb") as disk:
        disk.truncate(size + offset)
    if offset:
        command("sfdisk", path, input=b"2048,,83\n", stdout=subprocess.DEVNULL)
    args = ["-U", uuid] if uuid else []
    command("mkfs.ext4", "-q", "-F", "-b", "4096", *args, "-E", f"offset={offset}", path, str(size // 4096))


def copy_tool(root, path):
    source = PREFIX / path.lstrip("/")
    if not source.exists():
        source = Path(path)
    dest = root / path.lstrip("/")
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy(source, dest)
    output = subprocess.run(["ldd", source], capture_output=True, text=True).stdout
    for line in output.splitlines():
        for token in line.split():
            if token.startswith("/"):
                lib = root / token.lstrip("/")
                lib.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy(token, lib)


def archive(work, binary):
    root = work / "root"
    for name in "bin dev sys proc tmp run mnt etc/homelabs/docker-empty var/lib/homelabs-volumes modules".split():
        (root / name).mkdir(parents=True, exist_ok=True)
    shutil.copy(binary, root / "bin/recover")
    if "archive" in sys.argv[2:]:
        shutil.copy(binary.with_name("archive.test"), root / "bin/archive.test")
    if "deploy" in sys.argv[2:]:
        shutil.copy(binary.with_name("deploy.test"), root / "bin/deploy.test")
    if {"files", "database"}.intersection(sys.argv[2:]):
        shutil.copy(binary.with_name("homelabs-worker"), root / "bin/worker")
        shutil.copy(binary.with_name("broker.test"), root / "bin/broker.test")
    shutil.copy(ROOT / "recovery_init.sh", root / "init")
    (root / "init").chmod(0o755)
    shutil.copy(PREFIX / "usr/bin/busybox", root / "bin/busybox")
    (root / "bin/sh").symlink_to("busybox")
    for path in ["/usr/bin/lsblk", "/usr/bin/docker", "/usr/sbin/dockerd", "/usr/sbin/runc",
                 "/usr/bin/containerd", "/usr/bin/containerd-shim-runc-v2", "/usr/bin/docker-init"]:
        copy_tool(root, path)
    modules = {}
    for driver in ["virtio_blk", "virtio_scsi", "sd_mod", "ext4", "loop", "bridge", "veth"]:
        for line in subprocess.check_output(["modprobe", "--show-depends", driver], text=True).splitlines():
            if not line.startswith("insmod "):
                continue
            source = Path(line.split()[1])
            if source in modules:
                continue
            target = root / "modules" / f"{len(modules):03}.ko"
            modules[source] = target
            if source.suffix == ".xz":
                target.write_bytes(lzma.decompress(source.read_bytes()))
            elif source.suffix == ".zst":
                target.write_bytes(subprocess.check_output(["zstd", "-dc", source]))
            else:
                shutil.copy(source, target)
    entries = [{"UUID": key, "Capacity": SIZE, "Manager": "panel", "Filesystem": "ext4",
                "Path": "/mnt/homelabs/" + key} for key in (FIRST, SECOND)]
    (root / "var/lib/homelabs-volumes/approved.json").write_text(json.dumps(entries))
    (root / "etc/homelabs/recovery.json").write_text(json.dumps({"volumes": {FIRST: SIZE, SECOND: SIZE}}))
    (root / "ids").write_text(f"A={FIRST}\nB={SECOND}\n")
    with (work / "initrd").open("wb") as output:
        names = "\n".join(str(p.relative_to(root)) for p in root.rglob("*")) + "\n"
        command("cpio", "--quiet", "-o", "-H", "newc", cwd=root, input=names.encode(), stdout=output)


def attach(work, name):
    with socket.socket(socket.AF_UNIX) as sock:
        sock.connect(str(work / "qmp"))
        sock.settimeout(10)
        stream = sock.makefile("rb")
        assert "QMP" in json.loads(stream.readline())
        for request in [{"execute": "qmp_capabilities"}, {"execute": "device_add", "arguments": {
            "driver": "scsi-hd", "drive": name, "bus": "scsi0.0", "scsi-id": 2}}]:
            sock.sendall(json.dumps(request).encode() + b"\n")
            while True:
                reply = json.loads(stream.readline())
                if "event" not in reply:
                    assert "return" in reply, reply
                    break


def boot(work, case, order):
    qmp = work / "qmp"
    qmp.unlink(missing_ok=True)
    args = [PREFIX / "usr/bin/qemu-system-x86_64", "-machine", "accel=kvm:tcg", "-m", "1536",
            "-smp", "2", "-no-reboot", "-nodefaults", "-display", "none", "-nic", "none",
            "-serial", "stdio", "-qmp", "unix:qmp,server=on,wait=off", "-kernel", f"/boot/vmlinuz-{KERNEL}",
            "-initrd", "initrd", "-append", f"console=ttyS0 quiet panic=1 scsi_mod.scan=sync test={case}",
            "-drive", "file=base,if=virtio,format=raw", "-device", "virtio-scsi-pci,id=scsi0"]
    if case in ("archive", "files", "database"):
        args.append("-snapshot")
    if PREFIX != Path("/"):
        args.extend(["-L", PREFIX / "usr/share/qemu", "-bios", PREFIX / "usr/share/seabios/bios-256k.bin"])
    for name in "ab":
        args.extend(["-drive", f"file={name},if=none,id={name},format=raw"])
    for i, name in enumerate(order[:1] if case in ("start","reboot") else order):
        args.extend(["-device", f"scsi-hd,drive={name},bus=scsi0.0,scsi-id={i}"])
    env = dict(os.environ)
    if PREFIX != Path("/"):
        env["LD_LIBRARY_PATH"] = str(PREFIX / "usr/lib/x86_64-linux-gnu")
    with subprocess.Popen(args, cwd=work, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                          stdin=subprocess.DEVNULL, bufsize=0) as vm:
        try:
            end = time.monotonic() + 260
            while time.monotonic() < end:
                if not select.select([vm.stdout], [], [], max(0, end - time.monotonic()))[0]:
                    break
                line = vm.stdout.readline().decode(errors="replace").strip()
                if not line:
                    if vm.poll() is not None:
                        break
                    continue
                print(case, line, flush=True)
                if line == "ATTACH":
                    attach(work, order[1] if case in ("start","reboot") else "a")
                if line == "CUT" and case == "power":
                    vm.kill()
                    vm.wait()
                    return
                if line == "PASS":
                    assert vm.wait(timeout=20) == 0
                    return
                if line == "FAIL":
                    break
            raise RuntimeError("VM failed: " + case)
        finally:
            if vm.poll() is None:
                vm.kill()


def main():
    with tempfile.TemporaryDirectory() as d:
        work = Path(d)
        image(work / "base", 384 * 1024 * 1024)
        image(work / "a", SIZE, FIRST)
        image(work / "b", SIZE, SECOND, 1048576)
        archive(work, Path(sys.argv[1]).resolve())
        if "archive" in sys.argv[2:]:
            boot(work, "archive", "ab")
        if "database" in sys.argv[2:]:
            boot(work, "database", "ab")
        for case, order in [("start", "ab"), ("reboot", "ba"), ("missing", "b"), ("docker","ab"), ("late", "b"),
                            ("power", "ab"), ("dirty", "ba")]:
            if case == "start" and "files" in sys.argv[2:]:
                boot(work, "files", "ab")
            if len(sys.argv)>2 and case not in sys.argv[2:]:
                continue
            boot(work, case, order)


if __name__ == "__main__":
    main()
