#!/usr/bin/env python3
"""Zips the Claude skill of skill/ into static/skills/<name>.zip: one folder, the example project copied in,
metadata.version stamped from cli/package.json, and fixed timestamps and modes, so the same tree gives the same bytes.

Python 3.11+, standard library only.
"""

from __future__ import annotations

import json
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent  # docs/
NAME = "sauron-cli-project-management"
SOURCE = Path("skill") / NAME  # relative to docs/
EXAMPLE = Path("integration-test/testdata/project/smoke")  # relative to the repository root
EXAMPLE_IN_SKILL = "assets/example-project"
OUTPUT = Path("static/skills") / f"{NAME}.zip"  # relative to docs/
EPOCH = (1980, 1, 1, 0, 0, 0)  # the earliest time a zip entry holds


def version(repo_root: Path) -> str:
    return str(json.loads((repo_root / "cli" / "package.json").read_text(encoding="utf-8"))["version"])


def stamp(skill_md: str, value: str) -> str:
    """The SKILL.md with `version: <value>` as the first key under the frontmatter's `metadata:`."""
    front = skill_md.split("---\n", 2)[1] if skill_md.startswith("---\n") else ""
    if "metadata:" not in front.splitlines():
        raise ValueError("SKILL.md has no metadata: in its frontmatter")
    return skill_md.replace("\nmetadata:\n", f'\nmetadata:\n  version: "{value}"\n', 1)


def kept(f: Path) -> bool:
    """A file of the tree, not a hidden one or an iCloud copy ("<name> 2.<ext>")."""
    return f.is_file() and not f.name.startswith(".") and " 2." not in f.name


def entries(root: Path) -> list[tuple[str, bytes]]:
    """Each file of the zip, by its path in it, sorted."""
    repo_root = root.parent
    files: dict[str, bytes] = {}
    for f in (root / SOURCE).rglob("*"):
        if kept(f):
            files[f.relative_to(root / SOURCE).as_posix()] = f.read_bytes()
    files["SKILL.md"] = stamp(files["SKILL.md"].decode("utf-8"), version(repo_root)).encode("utf-8")
    for f in (repo_root / EXAMPLE).rglob("*"):
        if kept(f):
            files[f"{EXAMPLE_IN_SKILL}/{f.relative_to(repo_root / EXAMPLE).as_posix()}"] = f.read_bytes()
    return sorted((f"{NAME}/{path}", data) for path, data in files.items())


def build(root: Path) -> Path:
    out = root / OUTPUT
    out.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for path, data in entries(root):
            info = zipfile.ZipInfo(path, EPOCH)
            info.external_attr = 0o644 << 16
            info.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(info, data, compresslevel=9)
    return out


if __name__ == "__main__":
    print(build(ROOT).relative_to(ROOT))
    sys.exit(0)
