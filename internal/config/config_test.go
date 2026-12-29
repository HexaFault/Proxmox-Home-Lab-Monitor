package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadConfigYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := `
app:
  port: 8088
proxmox:
  enabled: true
  url: https://pve.example:8006/api2/json
  token_id: monitor@pam!dashboard
  token_secret: secret
  tls_ca_file: proxmox-ca.pem
  poll_interval: 45s
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.App.Port != 8088 || cfg.Proxmox.TokenID != "monitor@pam!dashboard" {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
	wantCAPath := filepath.Join(filepath.Dir(path), "proxmox-ca.pem")
	if cfg.Proxmox.TLSCAFile != wantCAPath {
		t.Fatalf("TLS CA path = %q, want %q", cfg.Proxmox.TLSCAFile, wantCAPath)
	}
	interval, err := time.ParseDuration(cfg.Proxmox.PollInterval)
	if err != nil || interval != 45*time.Second {
		t.Fatalf("poll interval = %v, error = %v", interval, err)
	}
}

func TestLoadRejectsIncompleteProxmoxToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := `
proxmox:
  enabled: true
  url: https://pve.example:8006/api2/json
  token_id: monitor@pam!dashboard
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "token_id and proxmox.token_secret") {
		t.Fatalf("Load() error = %v, want incomplete token error", err)
	}
}
