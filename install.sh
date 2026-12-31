#!/usr/bin/env bash
set -Eeuo pipefail

REPOSITORY="HexaFault/Proxmox-Home-Lab-Monitor"
VERSION="${HOMELAB_MONITOR_VERSION:-latest}"

usage() {
    cat <<'EOF'
Usage: install.sh [--version latest|TAG]

Downloads and installs the published Linux amd64 release and systemd unit.
On upgrades, asks for confirmation before downloading and restarts the service
after installation. Fresh installs are not started before configuration.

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

IS_UPGRADE=false
if [[ -e /usr/local/bin/homelab-monitor ||
    -e /etc/systemd/system/homelab-monitor.service ||
    -e /usr/lib/systemd/system/homelab-monitor.service ||
    -e /lib/systemd/system/homelab-monitor.service ]]; then
    IS_UPGRADE=true
    if [[ ! -t 0 ]]; then
        echo "Existing HomeLab Monitor installation detected, but upgrade confirmation requires an interactive terminal." >&2
        echo "No files were downloaded or changed. Run this installer interactively to confirm the upgrade." >&2
        exit 1
    fi

    if [[ "$VERSION" == "latest" ]]; then
        printf 'Existing HomeLab Monitor installation detected. Download and install the latest release, then restart the service? [y/N] '
    else
        printf 'Existing HomeLab Monitor installation detected. Download and install %s, then restart the service? [y/N] ' "$VERSION"
    fi
    read -r PROCEED_WITH_UPGRADE
    case "$PROCEED_WITH_UPGRADE" in
        y|Y|yes|YES) ;;
        *)
            echo "Upgrade cancelled. Nothing was downloaded or changed."
            exit 0
            ;;
    esac
fi

TMP_DIR="$(mktemp -d)"
cleanup() {
    rm -f "$TMP_DIR/homelab-monitor" \
        "$TMP_DIR/homelab-monitor.service" \
        "$TMP_DIR/homelab-monitor-permissions.service" \
        "$TMP_DIR/fix-permissions.sh" \
        "$TMP_DIR/config.yaml" \
        "$TMP_DIR/proxmox-ca.pem"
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

if [[ -e /etc/homelab-monitor/config.yaml ]]; then
    echo "Keeping existing /etc/homelab-monitor/config.yaml"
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
    if [[ -t 0 ]]; then
        printf 'Fetch and trust the Proxmox HTTPS certificate during setup? [y/N] '
        read -r FETCH_CERT
        case "$FETCH_CERT" in
            y|Y|yes|YES)
                if ! command -v openssl >/dev/null 2>&1; then
                    echo "OpenSSL is required to fetch the Proxmox certificate." >&2
                    exit 1
                fi
                if ! command -v timeout >/dev/null 2>&1; then
                    echo "The timeout command is required for a bounded certificate fetch." >&2
                    exit 1
                fi

                read -r -p "Proxmox server IP or hostname: " PROXMOX_HOST
                if [[ ! "$PROXMOX_HOST" =~ ^[A-Za-z0-9.-]+$ || "$PROXMOX_HOST" == .* || "$PROXMOX_HOST" == *..* ]]; then
                    echo "Enter a valid IP address or DNS hostname." >&2
                    exit 1
                fi
                read -r -p "Proxmox HTTPS port [8006]: " PROXMOX_PORT
                PROXMOX_PORT="${PROXMOX_PORT:-8006}"
                if [[ ! "$PROXMOX_PORT" =~ ^[0-9]+$ ]] || ((PROXMOX_PORT < 1 || PROXMOX_PORT > 65535)); then
                    echo "Port must be a number from 1 to 65535." >&2
                    exit 1
                fi

                if ! timeout 15s openssl s_client \
                    -connect "${PROXMOX_HOST}:${PROXMOX_PORT}" \
                    -servername "$PROXMOX_HOST" \
                    -showcerts \
                    </dev/null 2>/dev/null |
                    openssl x509 -outform PEM > "$TMP_DIR/proxmox-ca.pem"; then
                    echo "Could not retrieve a TLS certificate from ${PROXMOX_HOST}:${PROXMOX_PORT}." >&2
                    exit 1
                fi
                if [[ ! -s "$TMP_DIR/proxmox-ca.pem" ]]; then
                    echo "The Proxmox server did not provide a readable TLS certificate." >&2
                    exit 1
                fi

                CERT_FINGERPRINT="$(openssl x509 -in "$TMP_DIR/proxmox-ca.pem" -noout -fingerprint -sha256 |
                    sed 's/^[^=]*=//; s/://g')"
                echo
                echo "Proxmox certificate SHA-256 fingerprint:"
                echo "$CERT_FINGERPRINT"
                echo "Compare this fingerprint with a trusted source before accepting it."
                read -r -p "Type TRUST to trust and pin this certificate: " TRUST_CERT
                if [[ "$TRUST_CERT" != "TRUST" ]]; then
                    echo "Certificate was not trusted; installation cancelled." >&2
                    exit 1
                fi

                sed -i \
                    "s|^  url: https://proxmox.example:8006/api2/json$|  url: https://${PROXMOX_HOST}:${PROXMOX_PORT}/api2/json|" \
                    "$TMP_DIR/config.yaml"
                sed -i \
                    's|^  # tls_ca_file: /etc/homelab-monitor/proxmox-ca.pem$|  tls_ca_file: /etc/homelab-monitor/proxmox-ca.pem|' \
                    "$TMP_DIR/config.yaml"
                install -o root -g homelab-monitor -m 0640 "$TMP_DIR/proxmox-ca.pem" \
                    /etc/homelab-monitor/proxmox-ca.pem
                echo "Pinned Proxmox server certificate at /etc/homelab-monitor/proxmox-ca.pem"
                ;;
            *)
                echo "Skipping certificate fetch; configure Proxmox URL and TLS trust in the YAML file."
                ;;
        esac
    else
        echo "No interactive terminal; skipping optional Proxmox certificate fetch."
    fi

    install -o root -g homelab-monitor -m 0640 "$TMP_DIR/config.yaml" \
        /etc/homelab-monitor/config.yaml
fi

systemctl daemon-reload

if [[ "$IS_UPGRADE" == true ]]; then
    systemctl restart homelab-monitor
    echo "HomeLab Monitor upgrade complete; homelab-monitor has been restarted."
    echo "Check service status with: systemctl status homelab-monitor"
    echo "View logs with: journalctl -u homelab-monitor -f"
else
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
fi
