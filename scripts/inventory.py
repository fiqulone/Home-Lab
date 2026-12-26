import argparse
import hashlib
import json
import subprocess
import tempfile
from pathlib import Path

from verify_release import ARCHES, PROGRAMS


ROOT = Path(__file__).resolve().parents[1]


def frontend_inventory():
    with tempfile.TemporaryDirectory() as folder:
        for name in ("package.json", "package-lock.json"):
            data = json.loads((ROOT / "frontend" / name).read_text())
            data.setdefault("version", "0.0.0-local")
            if name == "package-lock.json":
                data["packages"][""].setdefault("version", data["version"])
            (Path(folder) / name).write_text(json.dumps(data))
        return json.loads(subprocess.check_output([
            "npm", "sbom", "--offline", "--package-lock-only", "--sbom-format=cyclonedx"
        ], cwd=folder))


def inventory(candidate):
    manifest = (candidate / "SHA256SUMS").read_bytes()
    binaries = {}
    lines = []
    for arch in ARCHES:
        for program in PROGRAMS:
            name = f"linux-{arch}/{program}"
            binary = candidate / name
            with binary.open("rb") as source:
                digest = hashlib.file_digest(source, "sha256").hexdigest()
            lines.append(f"{digest}  {name}\n")
            info = subprocess.check_output(["go", "version", "-m", str(binary)], text=True)
            header, *metadata = info.splitlines()
            if f"\tbuild\tGOARCH={arch}" not in metadata:
                raise ValueError(f"Arsitektur tidak cocok: {name}")
            binaries[name] = {"toolchain": header.rsplit(": ", 1)[-1], "metadata": metadata}
    if manifest != "".join(lines).encode():
        raise ValueError("Checksum kandidat tidak cocok")
    return {
        "manifest_sha256": hashlib.sha256(manifest).hexdigest(),
        "frontend_lock_sha256": hashlib.sha256((ROOT / "frontend/package-lock.json").read_bytes()).hexdigest(),
        "frontend": frontend_inventory(),
        "go_build_info": binaries
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("candidate", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    report = inventory(args.candidate)
    with args.output.open("x") as output:
        json.dump(report, output, indent=2)
