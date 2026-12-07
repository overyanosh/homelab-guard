#!/bin/sh
# Installs the Homelab Guard agent natively on a Linux host.
# Base mode requires no Docker/Podman; Docker/Podman and Proxmox are optional.
set -eu

SERVICE="homelab-guard-agent"
BINARY="/usr/local/bin/homelab-guard-agent"
ENV_DIR="/etc/homelab-guard"
ENV_FILE="$ENV_DIR/agent.env"
UNIT="/etc/systemd/system/$SERVICE.service"

SERVER_URL=""
ENROLL_TOKEN=""
PROXMOX_URL=""
PROXMOX_TOKEN_ID=""
PROXMOX_TOKEN_SECRET=""
INSECURE_TLS="false"
DOCKER_HOST=""
DOCKER_GROUP=""
PODMAN_USER=""
PODMAN_SOCKET=""
SERVICE_USER="homelab-guard"
SERVICE_GROUP="homelab-guard"
UNINSTALL="false"
UPGRADE="false"

usage() {
  cat <<'USAGE'
Usage:
  install-linux-agent.sh --server URL --enroll-token TOKEN
    [--proxmox-url URL --proxmox-token-id ID --proxmox-token-secret SECRET
     [--insecure-tls]]
    [--docker-host URL] [--docker-group GROUP]
    [--podman-user USER [--podman-socket PATH]]
  install-linux-agent.sh --upgrade
  install-linux-agent.sh --uninstall

Base Linux mode provides the SSH relay and minimal heartbeat. Docker/Podman
access remains optional and requires explicit socket permissions. The Docker
group usually grants root-equivalent access on the host.
USAGE
}

fail() { echo "Error: $*" >&2; exit 1; }

while [ "$#" -gt 0 ]; do
  case "$1" in
    --server) [ "$#" -ge 2 ] || fail "--server requires a value"; SERVER_URL="$2"; shift 2 ;;
    --enroll-token) [ "$#" -ge 2 ] || fail "--enroll-token requires a value"; ENROLL_TOKEN="$2"; shift 2 ;;
    --proxmox-url) [ "$#" -ge 2 ] || fail "--proxmox-url requires a value"; PROXMOX_URL="$2"; shift 2 ;;
    --proxmox-token-id) [ "$#" -ge 2 ] || fail "--proxmox-token-id requires a value"; PROXMOX_TOKEN_ID="$2"; shift 2 ;;
    --proxmox-token-secret) [ "$#" -ge 2 ] || fail "--proxmox-token-secret requires a value"; PROXMOX_TOKEN_SECRET="$2"; shift 2 ;;
    --insecure-tls) INSECURE_TLS="true"; shift ;;
    --docker-host) [ "$#" -ge 2 ] || fail "--docker-host requires a value"; DOCKER_HOST="$2"; shift 2 ;;
    --docker-group) [ "$#" -ge 2 ] || fail "--docker-group requires a value"; DOCKER_GROUP="$2"; shift 2 ;;
    --podman-user) [ "$#" -ge 2 ] || fail "--podman-user requires a value"; PODMAN_USER="$2"; shift 2 ;;
    --podman-socket) [ "$#" -ge 2 ] || fail "--podman-socket requires a value"; PODMAN_SOCKET="$2"; shift 2 ;;
    --upgrade) UPGRADE="true"; shift ;;
    --uninstall) UNINSTALL="true"; shift ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; fail "unknown option: $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || fail "run this installer as root"
command -v systemctl >/dev/null 2>&1 || fail "systemd is required"
command -v sha256sum >/dev/null 2>&1 || fail "sha256sum is required"

if [ "$UNINSTALL" = "true" ]; then
  systemctl disable --now "$SERVICE" >/dev/null 2>&1 || true
  rm -f "$UNIT" "$BINARY" "$ENV_FILE"
  rmdir "$ENV_DIR" >/dev/null 2>&1 || true
  systemctl daemon-reload
  echo "Homelab Guard Linux agent uninstalled (identity directory preserved)."
  exit 0
fi

if [ "$UPGRADE" = "true" ]; then
  [ -f "$ENV_FILE" ] || fail "--upgrade requires $ENV_FILE"
  SERVER_URL="$(grep '^GUARD_SERVER_URL=' "$ENV_FILE" | head -1 | cut -d= -f2- | sed 's/^"//; s/"$//')"
  [ -n "$SERVER_URL" ] || fail "GUARD_SERVER_URL is missing from $ENV_FILE"
  if [ -f "$UNIT" ]; then
    EXISTING_USER="$(awk -F= '/^User=/{print $2; exit}' "$UNIT")"
    EXISTING_GROUP="$(awk -F= '/^Group=/{print $2; exit}' "$UNIT")"
    [ -n "$EXISTING_USER" ] && SERVICE_USER="$EXISTING_USER"
    [ -n "$EXISTING_GROUP" ] && SERVICE_GROUP="$EXISTING_GROUP"
  fi
  echo "Updating the existing agent (configuration preserved)..."
else
  [ -n "$SERVER_URL" ] || fail "--server is required"
  [ -n "$ENROLL_TOKEN" ] || fail "--enroll-token is required"
  if [ -n "$PROXMOX_URL" ] || [ -n "$PROXMOX_TOKEN_ID" ] || [ -n "$PROXMOX_TOKEN_SECRET" ]; then
    [ -n "$PROXMOX_URL" ] && [ -n "$PROXMOX_TOKEN_ID" ] && [ -n "$PROXMOX_TOKEN_SECRET" ] ||
      fail "Proxmox capability requires --proxmox-url, --proxmox-token-id and --proxmox-token-secret"
  fi
fi

if [ -n "$PODMAN_SOCKET" ] && [ -z "$PODMAN_USER" ]; then
  fail "--podman-socket requires --podman-user"
fi
if [ -n "$PODMAN_USER" ] && [ -n "$DOCKER_HOST" ]; then
  fail "choose --podman-user or --docker-host, not both"
fi

for value in "$SERVER_URL" "$ENROLL_TOKEN" "$PROXMOX_URL" "$PROXMOX_TOKEN_ID" "$PROXMOX_TOKEN_SECRET" "$DOCKER_HOST" "$DOCKER_GROUP" "$PODMAN_USER" "$PODMAN_SOCKET"; do
  if printf '%s' "$value" | LC_ALL=C grep -q '[[:cntrl:]]'; then
    fail "values must not contain control characters"
  fi
done
case "$SERVER_URL" in
  http://*|https://*) ;;
  *) fail "--server must start with http:// or https://" ;;
esac
case "$(uname -s)" in Linux) ;; *) fail "this installer only supports Linux" ;; esac
case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) fail "unsupported architecture: $(uname -m)" ;;
esac

TMP_BIN="$(mktemp)"
TMP_SUM="$(mktemp)"
trap 'rm -f "$TMP_BIN" "$TMP_SUM"' EXIT
BASE_URL="${SERVER_URL%/}"
BIN_URL="$BASE_URL/install/agent/$ARCH"
SUM_URL="$BASE_URL/install/agent/$ARCH/sha256"
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$BIN_URL" -o "$TMP_BIN" || fail "download failed: $BIN_URL"
  curl -fsSL "$SUM_URL" -o "$TMP_SUM" || fail "checksum download failed: $SUM_URL"
elif command -v wget >/dev/null 2>&1; then
  wget -qO "$TMP_BIN" "$BIN_URL" || fail "download failed: $BIN_URL"
  wget -qO "$TMP_SUM" "$SUM_URL" || fail "checksum download failed: $SUM_URL"
else
  fail "curl or wget is required"
fi
EXPECTED="$(awk 'NR==1 {print $1}' "$TMP_SUM")"
ACTUAL="$(sha256sum "$TMP_BIN" | awk '{print $1}')"
[ -n "$EXPECTED" ] && [ "$EXPECTED" = "$ACTUAL" ] || fail "checksum verification failed"

if [ -n "$PODMAN_USER" ]; then
  id "$PODMAN_USER" >/dev/null 2>&1 || fail "Podman rootless user not found: $PODMAN_USER"
  command -v runuser >/dev/null 2>&1 || fail "runuser is required to validate Podman socket access"
  PODMAN_UID="$(id -u "$PODMAN_USER")"
  SERVICE_USER="$PODMAN_USER"
  SERVICE_GROUP="$(id -gn "$PODMAN_USER")"
  PODMAN_SOCKET="${PODMAN_SOCKET:-/run/user/$PODMAN_UID/podman/podman.sock}"
  [ -S "$PODMAN_SOCKET" ] || fail "Podman rootless socket not found: $PODMAN_SOCKET (log in as $PODMAN_USER or enable linger)"
  runuser -u "$PODMAN_USER" -- test -r "$PODMAN_SOCKET" || fail "Podman socket is not readable by $PODMAN_USER: $PODMAN_SOCKET"
  if command -v curl >/dev/null 2>&1; then
    runuser -u "$PODMAN_USER" -- curl --unix-socket "$PODMAN_SOCKET" -fsS http://localhost/_ping >/dev/null 2>&1 ||
      fail "cannot connect to Podman rootless socket as $PODMAN_USER: $PODMAN_SOCKET"
  fi
  DOCKER_HOST="unix://$PODMAN_SOCKET"
  XDG_RUNTIME_DIR="/run/user/$PODMAN_UID"
  if command -v loginctl >/dev/null 2>&1; then
    LINGER="$(loginctl show-user "$PODMAN_USER" -p Linger --value 2>/dev/null || true)"
    [ "$LINGER" = "yes" ] || echo "WARNING: linger is not enabled for $PODMAN_USER; the socket may disappear after logout."
  fi
  echo "Podman rootless validated: user=$PODMAN_USER socket=$PODMAN_SOCKET"
else
  if ! getent group homelab-guard >/dev/null 2>&1; then groupadd --system homelab-guard; fi
  if ! id homelab-guard >/dev/null 2>&1; then
    useradd --system --gid homelab-guard --no-create-home --shell /usr/sbin/nologin homelab-guard
  fi
fi
mkdir -p "$ENV_DIR"
chown root:root "$ENV_DIR"
chmod 0750 "$ENV_DIR"

write_env() {
  key="$1"; value="$2"
  escaped="$(printf '%s' "$value" | sed 's/\\/\\\\/g; s/"/\\"/g')"
  printf '%s="%s"\n' "$key" "$escaped"
}

if [ "$UPGRADE" = "false" ]; then
  umask 027
  {
    write_env GUARD_SERVER_URL "$SERVER_URL"
    write_env GUARD_ENROLL_TOKEN "$ENROLL_TOKEN"
    if [ -n "$PROXMOX_URL" ]; then
      write_env GUARD_PROXMOX_URL "$PROXMOX_URL"
      write_env GUARD_PROXMOX_TOKEN_ID "$PROXMOX_TOKEN_ID"
      write_env GUARD_PROXMOX_TOKEN_SECRET "$PROXMOX_TOKEN_SECRET"
      write_env GUARD_PROXMOX_INSECURE_TLS "$INSECURE_TLS"
    fi
    if [ -n "$DOCKER_HOST" ]; then write_env DOCKER_HOST "$DOCKER_HOST"; fi
    if [ -n "${XDG_RUNTIME_DIR:-}" ]; then write_env XDG_RUNTIME_DIR "$XDG_RUNTIME_DIR"; fi
  } > "$ENV_FILE"
  chown root:root "$ENV_FILE"
  chmod 0640 "$ENV_FILE"
fi

if [ -n "$DOCKER_GROUP" ]; then
  getent group "$DOCKER_GROUP" >/dev/null 2>&1 || fail "group not found: $DOCKER_GROUP"
  echo "WARNING: adding homelab-guard to group $DOCKER_GROUP may grant root-equivalent host access."
  usermod -aG "$DOCKER_GROUP" homelab-guard
fi

systemctl stop "$SERVICE" >/dev/null 2>&1 || true
install -m 0755 "$TMP_BIN" "$BINARY"

cat > "$UNIT" <<'UNIT'
[Unit]
Description=Homelab Guard Linux agent
Documentation=https://github.com/overyanosh/homelab-guard
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=SERVICE_USER_PLACEHOLDER
Group=SERVICE_GROUP_PLACEHOLDER
StateDirectory=homelab-guard-agent
EnvironmentFile=/etc/homelab-guard/agent.env
ExecStart=/usr/local/bin/homelab-guard-agent
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ProtectKernelTunables=true
ProtectControlGroups=true
RestrictSUIDSGID=true

[Install]
WantedBy=multi-user.target
UNIT
sed -i "s/SERVICE_USER_PLACEHOLDER/$SERVICE_USER/; s/SERVICE_GROUP_PLACEHOLDER/$SERVICE_GROUP/" "$UNIT"
chmod 0644 "$UNIT"

systemctl daemon-reload
systemctl enable "$SERVICE" >/dev/null 2>&1 || true
systemctl restart "$SERVICE"
sleep 2
if systemctl is-active --quiet "$SERVICE"; then
  echo "Homelab Guard Linux agent installed and started."
  echo "Logs: journalctl -u $SERVICE -f"
else
  echo "Agent installed but failed to start." >&2
  echo "Check: journalctl -u $SERVICE -n 50 --no-pager" >&2
  exit 1
fi
