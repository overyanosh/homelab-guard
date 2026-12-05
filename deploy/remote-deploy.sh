#!/usr/bin/env bash
# Deploy Homelab Guard to a remote Docker host over SSH.
#
#   ./remote-deploy.sh agent user@host      # remote agent managed by this instance
#   ./remote-deploy.sh full  user@host      # complete second instance
#
# The image is built locally and transferred with "podman save | ssh docker load",
# so no registry access or GHCR login is required on the remote host.
#
# Environment:
#   GUARD_SERVER_URL    public HTTPS/WSS URL the agent must reach through the
#                       reverse proxy (default: https://guard.example.com)
#                       Never use http://<nas>:9015 for remote agents.
#   GUARD_BIND_ADDR     host bind address for the "full" mode (default:
#                       127.0.0.1; use a private Docker network instead of
#                       publishing Guard on the LAN)
#   GUARD_ENROLL_TOKEN  enrollment token (required for "agent"; create it from
#                       Settings -> Docker & Swarm -> "Déployer un nouvel agent")
#   MASTER_KEY          master key (required for "full")
#   SSH_KEY             path to the SSH private key (optional)
#   SSH_PORT            SSH port (default 22)
#   COMPOSE_DIR         read-only mount of the compose projects, e.g. /srv/stacks
#                       (enables reading the original docker-compose.yml and .env
#                       instead of rebuilding them)
set -euo pipefail

MODE="${1:-}"
TARGET="${2:-}"
SERVER_URL="${GUARD_SERVER_URL:-https://guard.example.com}"
BIND_ADDR="${GUARD_BIND_ADDR:-127.0.0.1}"
TOKEN="${GUARD_ENROLL_TOKEN:-}"
MASTER_KEY="${MASTER_KEY:-}"
REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

usage() {
  cat <<EOF
Usage: $0 <agent|full> <user@host>

  agent : deploy the lightweight agent on the remote host (Docker socket mounted)
          env: GUARD_SERVER_URL, GUARD_ENROLL_TOKEN
  full  : deploy a complete Homelab Guard instance (port 9015)
          env: MASTER_KEY

Examples:
  GUARD_ENROLL_TOKEN=hlg_xxx $0 agent root@192.0.2.40
  MASTER_KEY=\$(grep MASTER_KEY deploy/.env | cut -d= -f2) $0 full user@192.0.2.40
EOF
}

[[ -n "$MODE" && -n "$TARGET" ]] || { usage; exit 1; }

# Optional: read the original compose/.env files of the remote projects.
#   COMPOSE_DIR=/docker ./remote-deploy.sh agent|full user@host
COMPOSE_DIR="${COMPOSE_DIR:-}"
if [ -n "$COMPOSE_DIR" ]; then
  COMPOSE_OPTS="-v $COMPOSE_DIR:/host$COMPOSE_DIR:ro -e GUARD_HOST_ROOT=/host"
else
  COMPOSE_OPTS=""
fi

SSH_ARGS=(-o BatchMode=yes -o StrictHostKeyChecking=accept-new)
[[ -n "${SSH_KEY:-}" ]] && SSH_ARGS+=(-i "$SSH_KEY")
[[ -n "${SSH_PORT:-}" ]] && SSH_ARGS+=(-p "$SSH_PORT")

remote() { ssh "${SSH_ARGS[@]}" "$TARGET" "$@"; }

echo "==> Checking Docker on $TARGET"
remote 'command -v docker >/dev/null && docker version --format "{{.Server.Version}}" >/dev/null' \
  || { echo "Docker is not available on $TARGET"; exit 1; }

case "$MODE" in
  agent)
    [[ -n "$TOKEN" ]] || { echo "GUARD_ENROLL_TOKEN is required for mode=agent"; exit 1; }
    echo "==> Building agent image locally"
    podman build -q -t homelab-guard-agent:remote -f "$REPO_DIR/agent/Dockerfile" "$REPO_DIR"
    echo "==> Transferring image to $TARGET"
    podman save homelab-guard-agent:remote | remote 'docker load'
    remote 'docker tag localhost/homelab-guard-agent:remote homelab-guard-agent:remote 2>/dev/null || true'
    SOCK_GID="$(remote 'stat -c %g /var/run/docker.sock 2>/dev/null || echo 0' | tr -d '\r')"
    if [ -z "$SOCK_GID" ] || [ "$SOCK_GID" = "0" ]; then
      GROUP_OPT="--user 0:0"
    else
      GROUP_OPT="--group-add $SOCK_GID"
    fi
    echo "==> Starting agent container ($GROUP_OPT)"
    remote "docker rm -f homelab-guard-agent >/dev/null 2>&1 || true
      docker run -d --name homelab-guard-agent --restart unless-stopped \
        $GROUP_OPT \
        -v /var/run/docker.sock:/var/run/docker.sock \
        -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \
        -e GUARD_SERVER_URL='$SERVER_URL' \
        -e GUARD_ENROLL_TOKEN='$TOKEN' \
        homelab-guard-agent:remote >/dev/null"
    sleep 2
    remote 'docker ps --filter name=homelab-guard-agent --format "{{.Names}} | {{.Status}}"'
    echo "==> Agent logs"
    remote 'docker logs --tail 20 homelab-guard-agent 2>&1'
    ;;

  full)
    [[ -n "$MASTER_KEY" ]] || { echo "MASTER_KEY is required for mode=full"; exit 1; }
    # Refuse to silently change the key: stored secrets would become unreadable.
    EXISTING_KEY="$(remote "docker inspect homelab-guard --format '{{range .Config.Env}}{{println .}}{{end}}' 2>/dev/null | sed -n 's/^MASTER_KEY=//p'" | tr -d '\r' || true)"
    if [ -n "$EXISTING_KEY" ] && [ "$EXISTING_KEY" != "$MASTER_KEY" ]; then
      echo "ATTENTION: le MASTER_KEY fourni diffère de celui du conteneur existant."
      echo "  Les secrets stockés (clés SSH, jetons Proxmox) deviendraient illisibles."
      if [ "${FORCE_KEY_CHANGE:-0}" != "1" ]; then
        echo "  Utilisez la clé existante, ou FORCE_KEY_CHANGE=1 pour forcer."
        exit 1
      fi
      echo "  FORCE_KEY_CHANGE=1: poursuite malgré le changement de clé."
    fi
    echo "==> Building server image locally"
    podman build -q -t homelab-guard:remote -f "$REPO_DIR/Dockerfile" "$REPO_DIR"
    echo "==> Transferring image to $TARGET"
    podman save homelab-guard:remote | remote 'docker load'
    remote 'docker tag localhost/homelab-guard:remote homelab-guard:remote 2>/dev/null || true'
    echo "==> Starting Homelab Guard"
    remote "docker rm -f homelab-guard >/dev/null 2>&1 || true
      docker run -d --name homelab-guard --restart unless-stopped \
        --user 0:0 \
        -p ${BIND_ADDR}:9015:9015 \
        -v /var/run/docker.sock:/var/run/docker.sock \
        -v homelab-guard-data:/data \
        $COMPOSE_OPTS \
        -e DOCKER_HOST=unix:///var/run/docker.sock \
        -e MASTER_KEY='$MASTER_KEY' \
        -e TZ=Europe/Paris \
        -e GUARD_DEPLOY_HEALTH_GRACE=${GUARD_DEPLOY_HEALTH_GRACE:-10s} \
        --label homepage.group='Utilitaires' \
        --label homepage.name='Homelab Guard' \
        --label homepage.href='https://guard.lebas.me' \
        --label homepage.description='Gestion et supervision du NAS (SSO)' \
        --label homepage.icon='https://guard.lebas.me/logo-robot.png' \
        homelab-guard:remote >/dev/null"
    sleep 5
    remote 'docker ps --filter name=homelab-guard --format "{{.Names}} | {{.Status}} | {{.Ports}}"'
    echo "==> Web UI should be reachable at http://127.0.0.1:9015 on the remote host (or through the reverse proxy)"
    ;;

  *)
    usage
    exit 1
    ;;
esac
