#!/usr/bin/env bash
set -Eeuo pipefail

REPOSITORY="HexaFault/Proxmox-Home-Lab-Monitor"
VERSION="${HOMELAB_MONITOR_VERSION:-latest}"

usage() {
    cat <<'EOF'
Usage: install.sh [--version latest|TAG]

Downloads and installs the published Linux amd64 release and systemd unit.
It does not build the Go application or start the service before configuration.

Set HOMELAB_MONITOR_VERSION or pass --version to select a release tag.
EOF
}

while (($#)); do
    case "$1" in
        --version)
            if (($# < 2)); then
                echo "Missing value for --version" >&2
                exit 2
            fi
            VERSION="$2"
            shift 2
            ;;
        --help|-h)
            usage
            exit 0
            ;;
        *)
            echo "Unknown argument: $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

if [[ "$(uname -s)" != "Linux" ]]; then
    echo "This installer supports Linux only." >&2
    exit 1
fi

case "$(uname -m)" in
    x86_64|amd64) ;;
    *)
        echo "This release provides Linux amd64 only; detected $(uname -m)." >&2
        echo "Build from source or use a release for this architecture." >&2
        exit 1
        ;;
esac

if [[ "$(id -u)" -ne 0 ]]; then
    echo "Run this installer as root (for example: sudo bash install.sh)." >&2
    exit 1
fi

for command in curl install systemctl useradd id; do
    if ! command -v "$command" >/dev/null 2>&1; then
        echo "Required command not found: $command" >&2
        exit 1
    fi
done

if [[ "$VERSION" == "latest" ]]; then
    RELEASE_URL="https://github.com/${REPOSITORY}/releases/latest/download"
else
    if [[ ! "$VERSION" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]]; then
        echo "Invalid release version: $VERSION" >&2
        exit 2
    fi
    RELEASE_URL="https://github.com/${REPOSITORY}/releases/download/${VERSION}"
fi

TMP_DIR="$(mktemp -d)"
cleanup() {
    rm -f "$TMP_DIR/homelab-monitor" \
        "$TMP_DIR/homelab-monitor.service" \
        "$TMP_DIR/homelab-monitor-permissions.service" \
        "$TMP_DIR/fix-permissions.sh" \
        "$TMP_DIR/config.yaml"
    rmdir "$TMP_DIR"
}
trap cleanup EXIT

curl --fail --location --silent --show-error --proto '=https' --tlsv1.2 \
    "$RELEASE_URL/homelab-monitor" -o "$TMP_DIR/homelab-monitor"
curl --fail --location --silent --show-error --proto '=https' --tlsv1.2 \
    "https://raw.githubusercontent.com/${REPOSITORY}/main/homelab-monitor.service" \
    -o "$TMP_DIR/homelab-monitor.service"
curl --fail --location --silent --show-error --proto '=https' --tlsv1.2 \
    "https://raw.githubusercontent.com/${REPOSITORY}/main/homelab-monitor-permissions.service" \
    -o "$TMP_DIR/homelab-monitor-permissions.service"
curl --fail --location --silent --show-error --proto '=https' --tlsv1.2 \
    "https://raw.githubusercontent.com/${REPOSITORY}/main/fix-permissions.sh" \
    -o "$TMP_DIR/fix-permissions.sh"
curl --fail --location --silent --show-error --proto '=https' --tlsv1.2 \
    "https://raw.githubusercontent.com/${REPOSITORY}/main/config.example.yaml" \
    -o "$TMP_DIR/config.yaml"

if [[ ! -s "$TMP_DIR/homelab-monitor" ]]; then
    echo "Downloaded release binary is empty." >&2
    exit 1
fi

if ! command -v groupadd >/dev/null 2>&1 || ! command -v getent >/dev/null 2>&1; then
    echo "Required commands not found: groupadd and getent" >&2
    exit 1
fi

if ! getent group homelab-monitor >/dev/null 2>&1; then
    groupadd --system homelab-monitor
fi
if ! id homelab-monitor >/dev/null 2>&1; then
    useradd --system --gid homelab-monitor --no-create-home \
        --shell /usr/sbin/nologin homelab-monitor
fi

install -d -o root -g homelab-monitor -m 0750 /etc/homelab-monitor
install -d -o root -g root -m 0755 /usr/local/libexec/homelab-monitor
install -o root -g root -m 0755 "$TMP_DIR/homelab-monitor" /usr/local/bin/homelab-monitor
install -o root -g root -m 0755 "$TMP_DIR/fix-permissions.sh" \
    /usr/local/libexec/homelab-monitor/fix-permissions.sh
install -o root -g root -m 0644 "$TMP_DIR/homelab-monitor.service" \
    /etc/systemd/system/homelab-monitor.service
install -o root -g root -m 0644 "$TMP_DIR/homelab-monitor-permissions.service" \
    /etc/systemd/system/homelab-monitor-permissions.service

if [[ ! -e /etc/homelab-monitor/config.yaml ]]; then
    install -o root -g homelab-monitor -m 0640 "$TMP_DIR/config.yaml" \
        /etc/homelab-monitor/config.yaml
else
    echo "Keeping existing /etc/homelab-monitor/config.yaml"
fi

systemctl daemon-reload

cat <<EOF
HomeLab Monitor ${VERSION} installed.

Edit /etc/homelab-monitor/config.yaml and set your Proxmox URL and API token.
For a private Proxmox CA, set proxmox.tls_ca_file and install the PEM there.
Then start the service:

  systemctl enable --now homelab-monitor

Check it with:

  systemctl status homelab-monitor
  journalctl -u homelab-monitor -f
EOF
