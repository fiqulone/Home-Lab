import io
import os
import re
import sys
import tokenize
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
SKIP = {".git", ".venv", "node_modules", "dist", "vendor", "coverage", "__pycache__"}
GROUPS = {
    "code": "go js mjs cjs ts mts cts jsx tsx scss",
    "hash": "sh bash yaml yml toml py conf",
    "unit": "service timer path tmpfiles",
    "markup": "html vue",
    "css": "css",
    "sql": "sql",
}
KINDS = {f".{ext}": kind for kind, group in GROUPS.items() for ext in group.split()}
STRINGS = r'''"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`(?:\\.|[^`\\])*`'''
COMMENTS = {
    "code": r"//[^\n]*|/\*.*?(?:\*/|\Z)",
    "hash": r"(?<!\S)#[^\n]*",
    "unit": r"(?m:^[ \t]*[;#][^\n]*)",
    "markup": r"<!--.*?(?:-->|\Z)",
    "css": r"/\*.*?(?:\*/|\Z)",
    "sql": r"--[^\n]*|/\*.*?(?:\*/|\Z)",
}
BLOCK = re.compile(r"<(script|style)\b[^>]*>(.*?)</\1\s*>", re.I | re.S)


def scan(text, kind, suffix, base=1):
    if suffix == ".py":
        for token in tokenize.generate_tokens(io.StringIO(text).readline):
            if token.type == tokenize.COMMENT:
                if token.start != (1, 0) or not token.string.startswith("#!"):
                    yield token.start[0]
        return
    if kind == "markup":
        for match in BLOCK.finditer(text):
            child = "code" if match[1].lower() == "script" else "css"
            yield from scan(match[2], child, suffix, base + text.count("\n", 0, match.start(2)))
        text = BLOCK.sub(lambda m: "\n" * m[0].count("\n"), text)
    strings = "" if kind == "markup" else STRINGS + "|"
    pattern = strings + f"(?P<comment>{COMMENTS[kind]})"
    for match in re.finditer(pattern, text, re.S):
        if not match.lastgroup:
            continue
        if match.start() == 0 and match[0].startswith("#!"):
            continue
        if suffix == ".go" and match[0].startswith(("//go:build ", "//go:embed ", "// +build ")):
            continue
        yield base + text.count("\n", 0, match.start())


def main():
    count = checked = 0
    for folder, dirs, files in os.walk(ROOT, onerror=fail):
        dirs[:] = sorted(set(dirs) - SKIP)
        if Path(folder) == ROOT / "frontend":
            dirs[:] = [d for d in dirs if d != "design"]
        for name in sorted(files):
            path = Path(folder, name)
            kind = KINDS.get(path.suffix)
            if name in {"Dockerfile", "Makefile"}:
                kind = "hash"
            if not kind or path.is_symlink():
                continue
            checked += 1
            for line in sorted(scan(path.read_text(encoding="utf-8"), kind, path.suffix)):
                print(f"{path.relative_to(ROOT)}:{line}: komentar")
                count += 1
    print(f"{checked} file diperiksa, {count} komentar ditemukan.")
    return int(count > 0)


def fail(error):
    raise error


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, UnicodeError, tokenize.TokenError, SyntaxError) as error:
        print(error, file=sys.stderr)
        sys.exit(2)
