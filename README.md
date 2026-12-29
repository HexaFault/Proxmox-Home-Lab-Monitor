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

## Prebuilt Linux amd64 binary

The repository includes a
[statically linked Linux amd64 executable](https://github.com/HexaFault/Proxmox-Home-Lab-Monitor/raw/refs/heads/main/cmd/server/homelab-monitor)
built from this source. On Linux amd64, make it executable if needed and run
it with your local YAML configuration:

```sh
chmod +x cmd/server/homelab-monitor
./cmd/server/homelab-monitor -config config.yaml
```

This binary is not for macOS, Windows, or Linux ARM devices. Build from source
on those systems, or cross-compile for the desired platform.

The server reads configuration only from YAML; it does not load `.env`.
`config.yaml` is intended to remain local because it contains credentials.
The dashboard has no user authentication, so expose it only to a trusted
network.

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
CPU, memory, disk, uptime, and available disk/network I/O counters. These are
infrastructure metrics reported by Proxmox, not application or operating
system health checks inside each guest. I/O counters are cumulative values
reported by Proxmox. The backend polls on the configured Proxmox interval;
the browser refreshes at least every 10 seconds and shows when the data was
last updated.

## Install as a Linux systemd service

After creating and configuring `config.yaml`, run these commands from the
project root. They install the binary and configuration under `/usr/local/bin`
and `/etc/homelab-monitor`, then enable the service at boot:

```sh
go build -o /tmp/homelab-monitor ./cmd/server
sudo useradd --system --no-create-home --shell /usr/sbin/nologin homelab-monitor
sudo install -d -o root -g homelab-monitor -m 0750 /etc/homelab-monitor
sudo install -o root -g root -m 0755 /tmp/homelab-monitor /usr/local/bin/homelab-monitor
sudo install -o root -g homelab-monitor -m 0640 config.yaml /etc/homelab-monitor/config.yaml
sudo install -o root -g root -m 0644 homelab-monitor.service /etc/systemd/system/homelab-monitor.service
sudo systemctl daemon-reload
sudo systemctl enable --now homelab-monitor
```

If using `proxmox.tls_ca_file`, install the CA certificate at that path too,
for example:

```sh
sudo install -o root -g root -m 0644 /path/to/proxmox-ca.pem /etc/homelab-monitor/proxmox-ca.pem
```

Check service health with `sudo systemctl status homelab-monitor` and view logs
with `sudo journalctl -u homelab-monitor -f`. After updating the app, rebuild
and reinstall the binary, then run `sudo systemctl restart homelab-monitor`.

## API

- `GET /api/v1/guests` — VM/LXC inventory and Proxmox collection status.
- `GET /api/v1/health` — backend and Proxmox status summary.
