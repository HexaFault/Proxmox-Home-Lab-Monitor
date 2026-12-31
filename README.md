# HomeLab Monitor

A Go web server that polls a Proxmox cluster and serves a live infrastructure
dashboard for its VMs and LXC containers.

## Configure and run

1. Copy `config.example.yaml` to `config.yaml`.
2. Set the Proxmox URL and API token ID/secret. The token must have read access
   to the cluster resources shown on the dashboard.
3. Set `proxmox.poll_interval` to control how often the backend refreshes guest
   inventory and resource status. New VMs and containers appear automatically
   on the next poll; no per-guest configuration is needed.
4. Run `go run ./cmd/server -config config.yaml`.
5. Open `http://<server-host>:8080` from a machine that can reach the server.

## Linux amd64 binary

Download the statically linked Linux amd64 executable from the
[latest GitHub release](https://github.com/HexaFault/Proxmox-Home-Lab-Monitor/releases/latest).
On Linux amd64, make it executable if needed and run it with your local YAML
configuration:

```sh
chmod +x homelab-monitor
./homelab-monitor -config config.yaml
```

This binary is not for macOS, Windows, or Linux ARM devices. Build from source
on those systems, or cross-compile for the desired platform.

The server reads configuration only from YAML; it does not load `.env`.
`config.yaml` is intended to remain local because it contains credentials.
The dashboard has no user authentication, so expose it only to a trusted
network.

The dashboard checks GitHub for the latest stable release every 12 hours by
default and shows a release link when an update is available. It never
downloads or installs updates automatically. Set `updates.check_enabled:
false` to disable these checks, or change `updates.check_interval` to adjust
the normal cadence; after a failed check it retries every five minutes until
the check succeeds. To install an update on a systemd host, download the
`install.sh` script and run `sudo bash install.sh --version <release-tag>`;
the installer preserves the existing configuration. Release binaries are
Linux amd64 only.

If the Proxmox HTTPS certificate is signed by a private or self-signed CA,
install that CA certificate as a PEM file readable by the service and set
`proxmox.tls_ca_file` to its path. For example, copy the Proxmox cluster CA to
`/etc/homelab-monitor/proxmox-ca.pem` and set:

```yaml
proxmox:
  tls_ca_file: /etc/homelab-monitor/proxmox-ca.pem
```

TLS verification stays enabled; the CA file adds a trusted issuer rather than
disabling certificate checks.

If the guest list is empty, check `GET /api/v1/health` or the service logs.
An `x509` certificate error means the configured CA file is missing or is not
the CA that signed the Proxmox API certificate. An HTTP 401/403 means the API
token or its Proxmox permissions need attention.

The dashboard uses Proxmox's cluster resources API to show VM/LXC state, node,
CPU, memory, Proxmox disk metrics, uptime, and available cumulative disk/network
I/O counters. For running QEMU VMs, it also queries QEMU Guest Agent and shows
the root filesystem (`/`) used and total capacity. Only the exact `/`
mountpoint is displayed, excluding snap mounts and other virtual filesystems.
This needs a running Guest Agent and the `VM.GuestAgent.Audit` permission on
the VM; LXC containers do not expose this QEMU Guest Agent metric. These are
infrastructure metrics, not application health checks. The backend polls on
the configured Proxmox interval; the browser refreshes at least every 10
seconds and shows when the data was last updated.

## Install as a Linux systemd service

The installer downloads the published Linux amd64 binary; it does not install
Go or build from source. Review the script, then run:

```sh
curl -fsSLO https://raw.githubusercontent.com/HexaFault/Proxmox-Home-Lab-Monitor/main/install.sh
less install.sh
sudo bash install.sh
rm install.sh
```

The installer creates `/etc/homelab-monitor/config.yaml` from the example only
if a config does not already exist. During an interactive first install, it
can optionally fetch the Proxmox TLS certificate. Enter the Proxmox server IP
or hostname and HTTPS port (default `8006`); the installer displays the
certificate SHA-256 fingerprint and asks you to type `TRUST` to accept it.
Compare the fingerprint with a trusted source first. The fetched server
certificate is pinned in the config directory and the Proxmox URL is set to
the entered address. Use a hostname matching the certificate if its SAN does
not include the server's IP address. This is trust-on-first-use: certificate
renewals require updating the pinned certificate. Declining the prompt leaves
the example values for manual configuration. Existing configuration is never
replaced.

When rerun on an existing installation, the installer identifies it as an
upgrade and asks before downloading the selected release (latest by default).
Answer `y` to install it and automatically restart `homelab-monitor`; answer
`n` to cancel without downloading or changing anything. Upgrade confirmation
requires an interactive terminal.

Edit the generated config with your Proxmox API token, then start the service:

```sh
sudoedit /etc/homelab-monitor/config.yaml
sudo systemctl enable --now homelab-monitor
```

For a private Proxmox CA, install its PEM at the path configured by
`proxmox.tls_ca_file`. Check service health with
`sudo systemctl status homelab-monitor` and view logs with
`sudo journalctl -u homelab-monitor -f`.

Before every service start or restart, a separate hardened root oneshot service
repairs `/etc/homelab-monitor` to `root:homelab-monitor` mode `0750`, and sets
`config.yaml` plus PEM/CRT certificates in that directory to
`root:homelab-monitor` mode `0640`. Keep the configured Proxmox CA certificate
in this directory so the service can read it. The pre-start helper refuses
symlinked config/certificate files; the monitor itself retains its read-only
filesystem sandbox.

To install a specific release, pass `--version v0.1.0` to the script. The
installer supports Linux amd64 with systemd; it does not build or install on
macOS, Windows, or Linux ARM.

When building a release binary from source, embed its release tag so the
dashboard can compare versions, for example:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -ldflags "-X main.version=v0.1.2" -o homelab-monitor ./cmd/server
```

Unversioned source builds identify themselves as `dev`, so the dashboard shows
the latest release without claiming whether that development build is outdated.

## API

- `GET /api/v1/guests` — VM/LXC inventory and Proxmox collection status.
- `GET /api/v1/health` — backend and Proxmox status summary.
- `GET /api/v1/updates` — cached stable-release version check.
