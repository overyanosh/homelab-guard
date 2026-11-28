#!/usr/bin/env python3
"""Add guard.* labels to docker-compose files (idempotent, comment-preserving).

Usage: guard-labels.py [--apply] /w
Without --apply, only reports what would change.
"""
import os
import re
import shutil
import sys
import time
import zlib

import yaml

APPLY = "--apply" in sys.argv
ROOTS = [a for a in sys.argv[1:] if not a.startswith("--")] or ["/w"]

# compose project name per directory (from docker labels); fallback = sanitized
PROJECTS = {
    "Ai-front": "ai-front",
    "actual budget": "actualbudget",
    "netboot.xyz": "netbootxyz",
}

GROUPS = {
    "arr": "media", "immich": "media", "stash": "media", "pdf": "media",
    "ai-front": "ia", "hermes": "ia", "n8n": "ia", "openclaw": "ia",
    "authentik": "infra", "adguard": "infra", "portainer": "infra",
    "watchtower": "infra", "proxy": "infra", "socketproxy": "infra",
    "netbootxyz": "infra", "searxng": "infra", "homepage": "infra",
    "actualbudget": "apps", "bureautique": "apps", "dolibarr": "apps",
    "grocy": "apps", "it-tools": "apps", "linkwarden": "apps",
    "omnitools": "apps", "wiki": "apps", "dev": "apps",
}

CONTEXTS = {
    "arr": "Stack *arr : Radarr, Sonarr, Prowlarr, Bazarr, Sabnzbd, Seerr.",
    "immich": "Serveur photos Immich (server, ML, Postgres, Redis).",
    "authentik": "Fournisseur d'identité Authentik (server, worker, PostgreSQL).",
    "hermes": "Agent IA Hermes (dashboard/API 9119, LLM via OpenRouter).",
    "n8n": "Automatisation n8n + base PostgreSQL.",
    "adguard": "Filtrage DNS AdGuard Home.",
    "proxy": "Reverse proxy (nginx-proxy-manager / cloudflared).",
    "searxng": "Métamoteur SearXNG + Redis.",
    "portainer": "Console de gestion Docker (Portainer).",
    "watchtower": "Mises à jour automatiques d'images (Watchtower).",
    "homepage": "Tableau de bord Homepage.",
    "bureautique": "Suite bureautique Nextcloud + MariaDB.",
    "dolibarr": "ERP Dolibarr + base.",
    "grocy": "Gestion de stock Grocy.",
    "linkwarden": "Gestionnaire de favoris Linkwarden.",
    "actualbudget": "Budget personnel Actual Budget.",
    "it-tools": "Boîte à outils IT.",
    "omnitools": "Boîte à outils OmniTools.",
    "stash": "Gestionnaire de médias Stash.",
    "pdf": "Outils PDF.",
    "wiki": "Wiki.",
    "dev": "Environnement de développement.",
    "ai-front": "Front-end IA.",
    "netbootxyz": "Serveur de démarrage réseau Netboot.xyz.",
    "socketproxy": "Proxy du socket Docker.",
}

SVC_RE = re.compile(r"^  ([A-Za-z0-9._-]+):\s*$")
KEY_RE = re.compile(r"^    ([A-Za-z0-9._-]+):")

# Projects whose interruption can take down the whole infrastructure (DNS,
# reverse proxy, identity provider). They get guard.critical=true so Homelab
# Guard requires an explicit confirmation before any disruptive action.
CRITICAL_PROJECTS = {"adguard", "pihole", "proxy", "authentik", "socketproxy"}


def project_of(dirname: str) -> str:
    if dirname in PROJECTS:
        return PROJECTS[dirname]
    p = dirname.lower().replace(" ", "").replace("_", "-")
    return p


def guard_labels(project: str, service: str, ns: int) -> list[tuple[str, str]]:
    hour = 3 + (zlib.crc32(project.encode()) % 5)
    group = GROUPS.get(project, "apps")
    ctx = CONTEXTS.get(project, f"Projet {project} (docker compose).")
    labels = [
        ("guard.enable", "true"),
        ("guard.stack", project),
        ("guard.service", service),
        ("guard.group", group),
        ("guard.update.mode", "notify"),
        ("guard.update.schedule", f"0 {hour} * * *"),
        ("guard.test.strategy", "healthcheck"),
        ("guard.test.timeout", "120s"),
        ("guard.ai.context", ctx),
        ("guard.backup.pre-update", "false"),
    ]
    if project in CRITICAL_PROJECTS:
        labels.insert(1, ("guard.critical", "true"))
    return labels


def process(path: str) -> tuple[bool, str]:
    with open(path, encoding="utf-8") as f:
        original = f.read()
    # trailing tabs/spaces are harmless for compose but rejected by PyYAML
    original = re.sub(r"[ \t]+$", "", original, flags=re.M)

    dirname = os.path.basename(os.path.dirname(path))
    project = project_of(dirname)

    try:
        doc = yaml.safe_load(original)
    except yaml.YAMLError as e:
        return False, f"YAML invalide avant édition: {e}"
    services = (doc or {}).get("services") or {}
    if not services:
        return False, "aucun service"

    lines = original.splitlines()
    # locate the services: block
    start = next((i for i, l in enumerate(lines) if re.match(r"^services:\s*$", l)), None)
    if start is None:
        return False, "bloc 'services:' introuvable"

    # service blocks: from a 2-space key to the next 2-space key / dedent
    blocks = []
    i = start + 1
    while i < len(lines):
        m = SVC_RE.match(lines[i])
        if m:
            end = i + 1
            while end < len(lines):
                l = lines[end]
                if l.strip() == "" or l.lstrip().startswith("#"):
                    end += 1
                    continue
                indent = len(l) - len(l.lstrip(" "))
                if indent <= 2:
                    break
                end += 1
            blocks.append((m.group(1), i, end))
            i = end
        else:
            if lines[i].strip() and not lines[i].startswith(" "):
                break
            i += 1

    changed = False
    for svc, bstart, bend in reversed(blocks):
        block = lines[bstart:bend]
        annotated = any("guard." in l for l in block)
        needs_critical = project in CRITICAL_PROJECTS and not any(
            re.match(r"^\s+guard\.critical\s*[:=]", l) for l in block
        )
        if annotated and not needs_critical:
            continue

        labels_idx = next((k for k, l in enumerate(block) if re.match(r"^    labels:\s*$", l)), None)
        # On an already-annotated service only the missing critical flag is added.
        entries = guard_labels(project, svc, 0) if not annotated else [("guard.critical", "true")]

        if labels_idx is None:
            new = ["    labels:"]
            new += [f'      {k}: "{v}"' for k, v in entries]
            lines[bstart + 1:bstart + 1] = new
            changed = True
            continue

        # existing labels block: find its end and style
        # The labels block ends at the first blank line or dedent. Comments at
        # indent <= 4 belong to the parent mapping, not to the block.
        lend = labels_idx + 1
        while lend < len(block):
            l = block[lend]
            if l.strip() == "":
                break
            indent = len(l) - len(l.lstrip(" "))
            if indent <= 4:
                break
            lend += 1

        children = block[labels_idx + 1:lend]
        list_style = any(l.lstrip().startswith("- ") for l in children)
        if list_style:
            new = [f'      - "{k}={v}"' for k, v in entries]
        else:
            new = [f'      {k}: "{v}"' for k, v in entries]
        # append at the end of the existing labels block
        pos = bstart + lend
        lines[pos:pos] = new
        changed = True

    if not changed:
        return False, "déjà annoté"

    updated = "\n".join(lines) + "\n"
    try:
        yaml.safe_load(updated)
    except yaml.YAMLError as e:
        return False, f"YAML invalide après édition (abandon): {e}"

    if APPLY:
        backup = f"{path}.guard-bak-{time.strftime('%Y%m%d-%H%M%S')}"
        shutil.copy2(path, backup)
        with open(path, "w", encoding="utf-8") as f:
            f.write(updated)
        return True, f"annoté ({len(services)} service(s)) — sauvegarde {os.path.basename(backup)}"
    return True, f"à annoter ({len(services)} service(s))"


def main():
    mode = "APPLICATION" if APPLY else "SIMULATION"
    print(f"=== {mode} ===")
    total = changed = 0
    for root in ROOTS:
        for dirname in sorted(os.listdir(root)):
            d = os.path.join(root, dirname)
            if not os.path.isdir(d):
                continue
            for name in ("docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"):
                path = os.path.join(d, name)
                if not os.path.isfile(path):
                    continue
                total += 1
                try:
                    ok, msg = process(path)
                except Exception as e:  # noqa: BLE001
                    ok, msg = False, f"erreur: {e}"
                if ok:
                    changed += 1
                print(f"  {'✔' if ok else '·'} {dirname:<22} {msg}")
                break
    print(f"\n{changed}/{total} fichier(s) {'modifié(s)' if APPLY else 'à modifier'}")


if __name__ == "__main__":
    main()
