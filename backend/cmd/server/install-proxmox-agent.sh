#!/bin/sh
# Installs the Homelab Guard Proxmox agent as a systemd service.
# No Docker or Podman is required on the Proxmox node.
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
UNINSTALL="false"
UPGRADE="false"

usage() {
  cat <<'EOF'
Usage:
  install-proxmox-agent.sh --server URL --enroll-token TOKEN \
    --proxmox-url URL --proxmox-token-id ID --proxmox-token-secret SECRET \
    [--insecure-tls]
  install-proxmox-agent.sh --uninstall
  install-proxmox-agent.sh --upgrade

--upgrade reuses /etc/homelab-guard/agent.env and only updates the binary.
EOF
}

fail() {
  echo "Error: $*" >&2
  exit 1
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --server)
      [ "$#" -ge 2 ] || fail "--server requires a value"
      SERVER_URL="$2"
      shift 2
      ;;
    --enroll-token)
      [ "$#" -ge 2 ] || fail "--enroll-token requires a value"
      ENROLL_TOKEN="$2"
      shift 2
      ;;
    --proxmox-url)
      [ "$#" -ge 2 ] || fail "--proxmox-url requires a value"
      PROXMOX_URL="$2"
      shift 2
      ;;
    --proxmox-token-id)
      [ "$#" -ge 2 ] || fail "--proxmox-token-id requires a value"
      PROXMOX_TOKEN_ID="$2"
      shift 2
      ;;
    --proxmox-token-secret)
      [ "$#" -ge 2 ] || fail "--proxmox-token-secret requires a value"
      PROXMOX_TOKEN_SECRET="$2"
      shift 2
      ;;
    --insecure-tls)
      INSECURE_TLS="true"
      shift
      ;;
    --uninstall)
      UNINSTALL="true"
      shift
      ;;
    --upgrade)
      UPGRADE="true"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      usage >&2
      fail "unknown option: $1"
      ;;
  esac
done

[ "$(id -u)" -eq 0 ] || fail "run this installer as root (on Proxmox: root shell)"
command -v systemctl >/dev/null 2>&1 || fail "systemd is required"

if [ "$UNINSTALL" = "true" ]; then
  systemctl disable --now "$SERVICE" >/dev/null 2>&1 || true
  rm -f "$UNIT" "$BINARY" "$ENV_FILE"
  rmdir "$ENV_DIR" >/dev/null 2>&1 || true
  systemctl daemon-reload
  echo "Homelab Guard Proxmox agent uninstalled."
  exit 0
fi

if [ "$UPGRADE" = "true" ]; then
  [ -f "$ENV_FILE" ] || fail "--upgrade requires $ENV_FILE; run the full install command instead"
  SERVER_URL="$(grep '^GUARD_SERVER_URL=' "$ENV_FILE" | head -1 | cut -d= -f2- | sed 's/^"//; s/"$//')"
  [ -n "$SERVER_URL" ] || fail "GUARD_SERVER_URL is missing from $ENV_FILE"
  echo "Updating the existing agent (configuration preserved)..."
else
  [ -n "$SERVER_URL" ] || fail "--server is required"
  [ -n "$ENROLL_TOKEN" ] || fail "--enroll-token is required"
  [ -n "$PROXMOX_URL" ] || fail "--proxmox-url is required"
  [ -n "$PROXMOX_TOKEN_ID" ] || fail "--proxmox-token-id is required"
  [ -n "$PROXMOX_TOKEN_SECRET" ] || fail "--proxmox-token-secret is required"
fi

for value in "$SERVER_URL" "$ENROLL_TOKEN" "$PROXMOX_URL" "$PROXMOX_TOKEN_ID" "$PROXMOX_TOKEN_SECRET"; do
  if printf '%s' "$value" | LC_ALL=C grep -q '[[:cntrl:]]'; then
    fail "values must not contain control characters"
  fi
done

case "$SERVER_URL" in
  http://*|https://*) ;;
  *) fail "--server must start with http:// or https://" ;;
esac
BASE_URL="${SERVER_URL%/}"

case "$(uname -s)" in
  Linux) ;;
  *) fail "this installer only supports Linux" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) fail "unsupported architecture: $(uname -m)" ;;
esac

TMP_BIN="$(mktemp)"
TMP_SUM="$(mktemp)"
trap 'rm -f "$TMP_BIN" "$TMP_SUM"' EXIT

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

command -v sha256sum >/dev/null 2>&1 || fail "sha256sum is required"
EXPECTED="$(awk 'NR==1 {print $1}' "$TMP_SUM")"
ACTUAL="$(sha256sum "$TMP_BIN" | awk '{print $1}')"
[ -n "$EXPECTED" ] && [ "$EXPECTED" = "$ACTUAL" ] || fail "checksum verification failed"

if ! getent group homelab-guard >/dev/null 2>&1; then
  groupadd --system homelab-guard
fi
if ! id homelab-guard >/dev/null 2>&1; then
  useradd --system --gid homelab-guard --no-create-home --shell /usr/sbin/nologin homelab-guard
fi

mkdir -p "$ENV_DIR"
chown root:homelab-guard "$ENV_DIR"
chmod 0750 "$ENV_DIR"

write_env() {
  key="$1"
  value="$2"
  escaped="$(printf '%s' "$value" | sed 's/\\/\\\\/g; s/"/\\"/g')"
  printf '%s="%s"\n' "$key" "$escaped"
}

if [ "$UPGRADE" = "false" ]; then
  umask 027
  {
    write_env GUARD_SERVER_URL "$SERVER_URL"
    write_env GUARD_ENROLL_TOKEN "$ENROLL_TOKEN"
    write_env GUARD_PROXMOX_URL "$PROXMOX_URL"
    write_env GUARD_PROXMOX_TOKEN_ID "$PROXMOX_TOKEN_ID"
    write_env GUARD_PROXMOX_TOKEN_SECRET "$PROXMOX_TOKEN_SECRET"
    write_env GUARD_PROXMOX_INSECURE_TLS "$INSECURE_TLS"
  } > "$ENV_FILE"
  chown root:homelab-guard "$ENV_FILE"
  chmod 0640 "$ENV_FILE"
fi

systemctl stop "$SERVICE" >/dev/null 2>&1 || true
install -m 0755 "$TMP_BIN" "$BINARY"

cat > "$UNIT" <<'UNIT'
[Unit]
Description=Homelab Guard Proxmox agent
Documentation=https://github.com/overyanosh/homelab-guard
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=homelab-guard
Group=homelab-guard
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
chmod 0644 "$UNIT"

systemctl daemon-reload
systemctl enable "$SERVICE" >/dev/null 2>&1 || true
systemctl restart "$SERVICE"

sleep 2
if systemctl is-active --quiet "$SERVICE"; then
  if [ "$UPGRADE" = "true" ]; then
    echo "Homelab Guard Proxmox agent binary updated and service restarted."
  else
    echo "Homelab Guard Proxmox agent installed and started."
  fi
  echo "It should appear online in Guard within a few seconds."
  echo "Logs: journalctl -u $SERVICE -f"
else
  echo "Agent installed but failed to start." >&2
  echo "Check: journalctl -u $SERVICE -n 50 --no-pager" >&2
  exit 1
fi
