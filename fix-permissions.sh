#!/bin/sh
set -eu

CONFIG_DIR=/etc/homelab-monitor
SERVICE_GROUP=homelab-monitor

if [ "$(id -u)" -ne 0 ]; then
    echo "Permission repair must run as root." >&2
    exit 1
fi

if ! getent group "$SERVICE_GROUP" >/dev/null 2>&1; then
    echo "Required group does not exist: $SERVICE_GROUP" >&2
    exit 1
fi

if [ -L "$CONFIG_DIR" ]; then
    echo "Refusing to repair symlinked config directory: $CONFIG_DIR" >&2
    exit 1
fi

if [ ! -d "$CONFIG_DIR" ]; then
    echo "Configuration directory does not exist: $CONFIG_DIR" >&2
    exit 1
fi

chown "root:$SERVICE_GROUP" "$CONFIG_DIR"
chmod 0750 "$CONFIG_DIR"

repair_file() {
    file=$1
    if [ -L "$file" ]; then
        echo "Refusing to repair symlinked configuration or certificate: $file" >&2
        exit 1
    fi
    if [ ! -f "$file" ]; then
        echo "Expected configuration or certificate file is missing: $file" >&2
        exit 1
    fi
    chown "root:$SERVICE_GROUP" "$file"
    chmod 0640 "$file"
}

repair_file "$CONFIG_DIR/config.yaml"

found_certificate=false
for certificate in "$CONFIG_DIR"/*.pem "$CONFIG_DIR"/*.crt; do
    if [ -L "$certificate" ]; then
        echo "Refusing to repair symlinked certificate: $certificate" >&2
        exit 1
    fi
    [ -f "$certificate" ] || continue
    repair_file "$certificate"
    found_certificate=true
done

if [ "$found_certificate" = false ]; then
    echo "No PEM/CRT certificate found in $CONFIG_DIR; skipping certificate repair." >&2
fi
