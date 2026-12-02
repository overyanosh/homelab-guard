#!/usr/bin/env python3
"""Vérifie les liens Markdown relatifs et les ancres internes.

Usage:
    python3 scripts/check-docs-links.py [--root .]

Le script parcourt les fichiers Markdown du dépôt, ignore les liens externes
(http, https, mailto, tel) et les liens situés dans des blocs de code, puis
vérifie :
  - l'existence des fichiers cibles ;
  - la présence des ancres internes (#section) dans le fichier cible.

Code de sortie : 0 si tout est valide, 1 sinon.
"""

from __future__ import annotations

import argparse
import re
import sys
import unicodedata
from pathlib import Path

MARKDOWN_GLOBS = [
    "*.md",
    "docs/**/*.md",
    "deploy/**/*.md",
]

LINK_RE = re.compile(r"!?\[[^\]]*\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)")
HEADING_RE = re.compile(r"^(#{1,6})\s+(.*)$")
FENCE_RE = re.compile(r"^\s*(```|~~~)")


def slugify(text: str) -> str:
    """Reproduit approximativement le slug d'ancre de GitHub."""
    text = re.sub(r"`([^`]*)`", r"\1", text)
    text = re.sub(r"!\[[^\]]*\]\([^)]*\)", "", text)
    text = re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", text)
    text = html_unescape(text).strip().lower()
    text = unicodedata.normalize("NFKC", text)
    text = re.sub(r"[^\w\s\-]", "", text, flags=re.UNICODE)
    return text.replace(" ", "-")


def html_unescape(text: str) -> str:
    return (
        text.replace("&amp;", "&")
        .replace("&lt;", "<")
        .replace("&gt;", ">")
        .replace("&quot;", '"')
    )


def headings_for(path: Path) -> set[str]:
    """Retourne les ancres disponibles, y compris les doublons suffixés -1."""
    anchors: set[str] = set()
    counts: dict[str, int] = {}
    in_fence = False
    for line in path.read_text(encoding="utf-8").splitlines():
        if FENCE_RE.match(line):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        match = HEADING_RE.match(line)
        if not match:
            continue
        base = slugify(match.group(2))
        if not base:
            continue
        count = counts.get(base, 0)
        anchors.add(base if count == 0 else f"{base}-{count}")
        counts[base] = count + 1
    return anchors


def iter_markdown_files(root: Path) -> list[Path]:
    files: set[Path] = set()
    for pattern in MARKDOWN_GLOBS:
        files.update(root.glob(pattern))
    return sorted(path for path in files if path.is_file())


def check_file(path: Path, root: Path) -> list[str]:
    errors: list[str] = []
    in_fence = False
    anchor_cache: dict[Path, set[str]] = {}
    for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        if FENCE_RE.match(line):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        for raw_target in LINK_RE.findall(line):
            target = raw_target.strip()
            if not target:
                continue
            if target.startswith(("http://", "https://", "mailto:", "tel:", "data:")):
                continue
            if target.startswith("#"):
                anchor = target[1:]
                if anchor and anchor not in headings_for(path):
                    errors.append(f"{path}:{lineno}: ancre introuvable #{anchor}")
                continue
            file_part, _, anchor = target.partition("#")
            if not file_part:
                continue
            candidate = (path.parent / file_part).resolve()
            if root not in candidate.parents and candidate != root:
                errors.append(f"{path}:{lineno}: lien hors dépôt {target}")
                continue
            if not candidate.exists():
                errors.append(f"{path}:{lineno}: fichier introuvable {target}")
                continue
            if anchor and candidate.suffix.lower() == ".md":
                if candidate not in anchor_cache:
                    anchor_cache[candidate] = headings_for(candidate)
                if anchor not in anchor_cache[candidate]:
                    errors.append(f"{path}:{lineno}: ancre introuvable {target}")
    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", default=".", help="racine du dépôt (défaut: .)")
    args = parser.parse_args()
    root = Path(args.root).resolve()
    files = iter_markdown_files(root)
    if not files:
        print(f"Aucun fichier Markdown trouvé sous {root}", file=sys.stderr)
        return 1
    errors: list[str] = []
    for path in files:
        errors.extend(check_file(path, root))
    if errors:
        print("Liens Markdown invalides :", file=sys.stderr)
        for error in errors:
            print(f"  - {error}", file=sys.stderr)
        return 1
    print(f"Liens Markdown valides ({len(files)} fichiers).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
